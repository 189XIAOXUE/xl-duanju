package stream

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"xl-duanju/internal/transcode"
)

type cacheEntry struct {
	data  []byte
	total int64
}

// Service is the loopback media engine that feeds the WebView2 <video> element.
// The custom engine performs background head prefetch, Range-aware prefix caching,
// retry and loopback/CDN passthrough for smooth playback.
type Service struct {
	ln            net.Listener
	srv           *http.Server
	client        *http.Client
	requests      atomic.Int64
	bytesOut      atomic.Int64
	cacheHits     atomic.Int64
	prefetches    atomic.Int64
	prefetchSize  int
	mu            sync.Mutex
	prefix        map[string]cacheEntry
	cacheBytes    int
	inflightPref  map[string]bool
	enc           *transcode.Engine
}

var allowedHosts = []string{
	"qznovelvod.com",
	"fqnovelpic.com",
	"fqnovelstatic.com",
	"byteimg.com",
	"zijieapi.com",
	"ixigua.com",
	"douyinpic.com",
}

func Start(prefetchSize int) (*Service, error) {
	if prefetchSize <= 0 {
		prefetchSize = 2097152
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
		MaxIdleConns:      64,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:   60 * time.Second,
	}
	cacheDir := filepath.Join(os.Getenv("APPDATA"), "XL短剧", "cache")
	s := &Service{
		ln:           ln,
		client:       &http.Client{Transport: tr, Timeout: 0},
		prefetchSize: prefetchSize,
		prefix:       map[string]cacheEntry{},
		inflightPref: map[string]bool{},
		enc:          transcode.New(cacheDir),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/proxy", s.handleProxy)
	mux.HandleFunc("/media/", s.handleMedia)
	mux.HandleFunc("/custom/play", s.handleCustomPlay)
	mux.HandleFunc("/transcode", s.handleTranscode)
	mux.HandleFunc("/transcode/status", s.handleTranscodeStatus)
	mux.HandleFunc("/dash/", s.handleDash)
	s.srv = &http.Server{Handler: withCORS(mux), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

func (s *Service) Addr() string { return s.ln.Addr().String() }
func (s *Service) URL() string  { return "http://" + s.ln.Addr().String() }
func (s *Service) Close() error { return s.srv.Close() }

func (s *Service) WarmTranscode(target string) {
	if !allowed(target) || s.enc == nil || !s.enc.Ready() {
		return
	}
	go func() { _, _ = s.enc.StartStream(target) }()
}

func (s *Service) SetPrefetchSize(n int) {
	if n > 0 {
		s.prefetchSize = n
	}
}

func (s *Service) Stats() map[string]any {
	return map[string]any{
		"addr":        s.Addr(),
		"mode":        "custom-engine",
		"requests":    s.requests.Load(),
		"bytesOut":    s.bytesOut.Load(),
		"cacheHits":   s.cacheHits.Load(),
		"prefetches":  s.prefetches.Load(),
		"cacheBytes":  s.cacheBytes,
		"prefetchSize": s.prefetchSize,
		"ffmpeg":      s.enc.FFmpeg,
		"transcode":   s.enc.Ready(),
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Range, Content-Type")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Range, Content-Length, Accept-Ranges, X-XL-Engine")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) handleHealth(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "service": "xl-duanju-stream", "stats": s.Stats()})
}

func allowed(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if h == "127.0.0.1" || h == "localhost" {
		return true
	}
	for _, suf := range allowedHosts {
		if h == suf || strings.HasSuffix(h, "."+suf) {
			return true
		}
	}
	return false
}

func parseRange(rng string) (start, end int64, hasEnd bool, ok bool) {
	if !strings.HasPrefix(rng, "bytes=") {
		return 0, 0, false, false
	}
	part := strings.TrimPrefix(rng, "bytes=")
	pieces := strings.SplitN(part, "-", 2)
	if len(pieces) != 2 {
		return 0, 0, false, false
	}
	start, err := strconv.ParseInt(pieces[0], 10, 64)
	if err != nil || start < 0 {
		return 0, 0, false, false
	}
	if pieces[1] == "" {
		return start, 0, false, true
	}
	end, err = strconv.ParseInt(pieces[1], 10, 64)
	if err != nil || end < start {
		return 0, 0, false, false
	}
	return start, end, true, true
}

func parseTotal(cr string) int64 {
	if i := strings.LastIndex(cr, "/"); i >= 0 {
		n, _ := strconv.ParseInt(strings.TrimSpace(cr[i+1:]), 10, 64)
		return n
	}
	return 0
}

// Prefetch warms the head of a media source in the background.
func (s *Service) Prefetch(target string) {
	if !allowed(target) {
		return
	}
	s.mu.Lock()
	if s.inflightPref[target] || s.prefetchSize <= 0 {
		s.mu.Unlock()
		return
	}
	if e, ok := s.prefix[target]; ok && len(e.data) >= s.prefetchSize {
		s.mu.Unlock()
		return
	}
	s.inflightPref[target] = true
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.inflightPref, target)
			s.mu.Unlock()
		}()
		size := s.prefetchSize
		req, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			return
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", size-1))
		resp, err := s.client.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, int64(size)))
		if err != nil || len(data) == 0 {
			return
		}
		total := parseTotal(resp.Header.Get("Content-Range"))
		s.mu.Lock()
		s.prefix[target] = cacheEntry{data: data, total: total}
		s.cacheBytes += len(data)
		s.mu.Unlock()
		s.prefetches.Add(1)
	}()
}

func (s *Service) handleProxy(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("u")
	if !allowed(target) {
		http.Error(w, "invalid or disallowed upstream url", http.StatusBadRequest)
		return
	}
	s.passthrough(w, r, target)
}

func (s *Service) handleCustomPlay(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("u")
	if !allowed(target) {
		http.Error(w, "invalid or disallowed source url", http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("prefetch") != "0" {
		s.Prefetch(target)
	}
	s.passthrough(w, r, target)
}

func (s *Service) handleTranscode(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("u")
	if !allowed(target) {
		http.Error(w, "invalid or disallowed source url", http.StatusBadRequest)
		return
	}
	job, err := s.enc.StartStream(target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.serveJob(w, r, job)
}

// serveJob serves the growing fragmented MP4. While the job is active it uses
// a single chunked response (no Content-Length / Content-Range) so Chromium
// treats it as a live fMP4 stream and never sees inconsistent range totals.
// Once cached, it falls back to http.ServeFile for full seeking support.
func (s *Service) serveJob(w http.ResponseWriter, r *http.Request, job *transcode.StreamJob) {
	size := job.WaitReady(65536, 8*time.Second)
	if size <= 0 {
		if err := job.Err(); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		} else {
			http.Error(w, "transcode not ready", http.StatusGatewayTimeout)
		}
		return
	}
	if job.IsDone() {
		s.requests.Add(1)
		w.Header().Set("X-XL-Engine", "custom-transcode-h264")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeFile(&countWriter{ResponseWriter: w, n: &s.bytesOut}, r, job.FinalPath)
		return
	}
	f, err := os.Open(job.FinalPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("X-XL-Engine", "custom-stream-h264")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	s.requests.Add(1)
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 64*1024)
	var pos int64
	for {
		select {
		case <-r.Context().Done():
			return
		default:
		}
		size = job.Size()
		for pos < size {
			n := int64(len(buf))
			if pos+n > size {
				n = size - pos
			}
			rn, err := f.ReadAt(buf[:n], pos)
			if err != nil && err != io.EOF {
				return
			}
			if rn <= 0 {
				break
			}
			wn, err := w.Write(buf[:rn])
			s.bytesOut.Add(int64(wn))
			if err != nil {
				return
			}
			pos += int64(rn)
		}
		if flusher != nil {
			flusher.Flush()
		}
		if job.IsDone() && pos >= job.Size() {
			return
		}
		select {
		case <-job.Done():
		case <-r.Context().Done():
			return
		case <-time.After(25 * time.Millisecond):
		}
	}
}

type countWriter struct {
	http.ResponseWriter
	n *atomic.Int64
}

func (c *countWriter) Write(b []byte) (int, error) {
	n, err := c.ResponseWriter.Write(b)
	c.n.Add(int64(n))
	return n, err
}

func (s *Service) handleTranscodeStatus(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("u")
	if !allowed(target) {
		http.Error(w, "invalid or disallowed source url", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(s.enc.Status(target))
}

func (s *Service) handleMedia(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("u")
	if target == "" {
		http.Error(w, "pass plaintext source via ?u= or use upstream PlayInfo bridge", http.StatusNotImplemented)
		return
	}
	if !allowed(target) {
		http.Error(w, "invalid or disallowed upstream url", http.StatusBadRequest)
		return
	}
	s.Prefetch(target)
	s.passthrough(w, r, target)
}

func (s *Service) handleDash(w http.ResponseWriter, r *http.Request) {
	http.Error(w, fmt.Sprintf("DASH endpoint %s: upstream exposes plaintext MP4 at /media/{vid}/{quality}", r.URL.Path), http.StatusNotImplemented)
}

func (s *Service) passthrough(w http.ResponseWriter, r *http.Request, target string) {
	s.requests.Add(1)
	start, end, hasEnd, ok := parseRange(r.Header.Get("Range"))
	if ok && start == 0 {
		s.mu.Lock()
		entry, found := s.prefix[target]
		s.mu.Unlock()
		if found && hasEnd && end < int64(len(entry.data)) {
			chunk := entry.data[start : end+1]
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Accept-Ranges", "bytes")
			if entry.total > 0 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, entry.total))
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(chunk)))
			w.Header().Set("X-XL-Engine", "custom-cache")
			w.WriteHeader(http.StatusPartialContent)
			n, _ := w.Write(chunk)
			s.cacheHits.Add(1)
			s.bytesOut.Add(int64(n))
			return
		}
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", "com.phoenix.read/73932 (Linux; U; Android 14; zh_CN; Xiaomi 14; Build/UKQ1.230804.001; Cronet/TTNetVersion:8d40f833 QuicVersion:462f352c 2026-08-31)")
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for _, k := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.Header().Set("X-XL-Engine", "custom")
	w.WriteHeader(resp.StatusCode)
	n, _ := io.Copy(w, resp.Body)
	s.bytesOut.Add(n)
}
