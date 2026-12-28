package transcode

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const chunkSize = 4 * 1024 * 1024 // upstream media service serves at most 4 MiB per Range
const minPlayable = 65536

// StreamJob tracks a progressive HEVC -> H.264/fMP4 transcode. The output file
// grows while the source is being downloaded, so the HTTP layer can serve the
// first playable fragments within ~2 s instead of waiting for the whole episode.
type StreamJob struct {
	Key       string
	FinalPath string
	started   time.Time

	mu   sync.Mutex
	size int64
	done bool
	err  error
	ch   chan struct{}
}

func (j *StreamJob) Done() <-chan struct{} { return j.ch }

func (j *StreamJob) IsDone() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.done
}

func (j *StreamJob) Err() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.err
}

func (j *StreamJob) Size() int64 {
	if st, err := os.Stat(j.FinalPath); err == nil {
		j.mu.Lock()
		j.size = st.Size()
		j.mu.Unlock()
		return st.Size()
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.size
}

func (j *StreamJob) finish(err error) {
	var size int64
	if st, statErr := os.Stat(j.FinalPath); statErr == nil {
		size = st.Size()
	}
	j.mu.Lock()
	j.err = err
	j.size = size
	j.done = true
	j.mu.Unlock()
	if err == nil {
		_ = os.WriteFile(j.FinalPath+".done", []byte("ok"), 0644)
	}
	close(j.ch)
}

// WaitReady waits until at least minBytes of playable fMP4 exist or the job ends.
func (j *StreamJob) WaitReady(minBytes int64, timeout time.Duration) int64 {
	deadline := time.Now().Add(timeout)
	for {
		if n := j.Size(); n >= minBytes {
			return n
		}
		select {
		case <-j.ch:
			return j.Size()
		case <-time.After(25 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			return j.Size()
		}
	}
}

// Engine converts upstream HEVC (hvc1/bytevc1) MP4 into H.264/MP4 that
// WebView2 can decode without the Microsoft HEVC Video Extension.
type Engine struct {
	CacheDir string
	FFmpeg   string
	Client   *http.Client

	mu      sync.Mutex
	running map[string]chan error
	streams map[string]*StreamJob
}

func New(cacheDir string) *Engine {
	_ = os.MkdirAll(cacheDir, 0755)
	return &Engine{
		CacheDir: cacheDir,
		FFmpeg:   findFFmpeg(),
		Client:   &http.Client{Timeout: 0},
		running:  map[string]chan error{},
		streams:  map[string]*StreamJob{},
	}
}

func findFFmpeg() string {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "ffmpeg.exe"))
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "resources", "ffmpeg.exe"))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "resources", "ffmpeg.exe"))
	}
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		candidates = append(candidates, filepath.Join(appdata, "XL短剧", "ffmpeg.exe"))
	}
	if env := os.Getenv("FFMPEG_PATH"); env != "" {
		candidates = append(candidates, env)
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		candidates = append(candidates, p)
	}
	for _, c := range candidates {
		if c != "" {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
		}
	}
	return ""
}

func cacheKey(source string) string {
	h := sha1.Sum([]byte(source))
	return hex.EncodeToString(h[:])[:16]
}

func (e *Engine) Ready() bool { return e.FFmpeg != "" }

// cachedFile returns the final path when a completed (or legacy) cache exists.
func (e *Engine) cachedFile(key string) string {
	final := filepath.Join(e.CacheDir, key+".mp4")
	if _, err := os.Stat(final + ".done"); err == nil {
		if st, err := os.Stat(final); err == nil && st.Size() > minPlayable {
			return final
		}
	}
	e.mu.Lock()
	_, active := e.streams[key]
	_, busy := e.running[key]
	e.mu.Unlock()
	if active || busy {
		return ""
	}
	if st, err := os.Stat(final); err == nil && st.Size() > minPlayable {
		return final
	}
	return ""
}

// StartStream starts (or joins) a progressive streaming transcode for source.
// The returned job exposes the growing H.264/fMP4 file immediately.
func (e *Engine) StartStream(source string) (*StreamJob, error) {
	if e.FFmpeg == "" {
		return nil, fmt.Errorf("ffmpeg.exe not found (place it next to XL短剧.exe or set FFMPEG_PATH)")
	}
	key := cacheKey(source)
	final := filepath.Join(e.CacheDir, key+".mp4")
	if cached := e.cachedFile(key); cached != "" {
		job := &StreamJob{Key: key, FinalPath: cached, started: time.Now(), ch: make(chan struct{})}
		job.finish(nil)
		return job, nil
	}

	e.mu.Lock()
	if job, ok := e.streams[key]; ok {
		e.mu.Unlock()
		return job, nil
	}
	job := &StreamJob{
		Key:       key,
		FinalPath: final,
		started:   time.Now(),
		ch:        make(chan struct{}),
	}
	e.streams[key] = job
	e.mu.Unlock()

	go func() {
		e.runStream(source, job)
		e.mu.Lock()
		delete(e.streams, key)
		e.mu.Unlock()
		e.prune()
	}()
	return job, nil
}

// Ensure returns a fully transcoded H.264 MP4 path for source, downloading and
// transcoding it once. Concurrent callers share the same streaming job.
func (e *Engine) Ensure(source string) (string, error) {
	job, err := e.StartStream(source)
	if err != nil {
		return "", err
	}
	<-job.Done()
	if err := job.Err(); err != nil {
		return "", err
	}
	return job.FinalPath, nil
}

func (e *Engine) Status(source string) map[string]any {
	key := cacheKey(source)
	final := filepath.Join(e.CacheDir, key+".mp4")
	e.mu.Lock()
	job, streaming := e.streams[key]
	_, busy := e.running[key]
	e.mu.Unlock()
	done := e.cachedFile(key) != ""
	var size int64
	var elapsed float64
	stage := "idle"
	if streaming {
		size = job.Size()
		elapsed = time.Since(job.started).Seconds()
		stage = "streaming"
	} else if busy {
		stage = "transcoding"
	} else if done {
		stage = "cached"
	}
	if st, err := os.Stat(final); err == nil && size == 0 {
		size = st.Size()
	}
	return map[string]any{
		"ready":       done,
		"streamReady": size >= minPlayable || done,
		"busy":        streaming || busy,
		"stage":       stage,
		"bytes":       size,
		"elapsed":     elapsed,
		"cache":       final,
		"ffmpeg":      e.FFmpeg,
		"size":        size,
	}
}

func (e *Engine) runStream(source string, job *StreamJob) {
	_ = os.Remove(job.FinalPath)
	_ = os.Remove(job.FinalPath + ".done")
	total, err := e.probeSize(source)
	if err != nil {
		job.finish(fmt.Errorf("probe source: %w", err))
		return
	}
	err = e.streamToMP4(source, job.FinalPath, total, true)
	if err != nil && job.Size() < minPlayable {
		_ = os.Remove(job.FinalPath)
		err2 := e.streamToMP4(source, job.FinalPath, total, false)
		if err2 != nil {
			_ = os.Remove(job.FinalPath)
			job.finish(fmt.Errorf("ffmpeg stream: cuda=%v; cpu=%v", err, err2))
			return
		}
		err = nil
	}
	if err != nil {
		_ = os.Remove(job.FinalPath)
		job.finish(err)
		return
	}
	if job.Size() < minPlayable {
		_ = os.Remove(job.FinalPath)
		job.finish(fmt.Errorf("transcode output too small: %d bytes", job.Size()))
		return
	}
	job.finish(nil)
}

func (e *Engine) streamToMP4(source, out string, total int64, hw bool) error {
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if hw {
		args = append(args, "-hwaccel", "cuda")
	}
	args = append(args, "-i", "pipe:0", "-c:v")
	if hw {
		args = append(args, "h264_nvenc", "-preset", "p4")
	} else {
		args = append(args, "libx264", "-preset", "ultrafast")
	}
	args = append(args,
		"-b:v", "2500k", "-maxrate", "3500k", "-bufsize", "5000k",
		"-pix_fmt", "yuv420p", "-c:a", "copy",
		"-movflags", "+frag_keyframe+empty_moov+default_base_moof",
		"-f", "mp4", out,
	)
	cmd := exec.Command(e.FFmpeg, args...)
	cmd.Stdout = io.Discard
	var errBuf strings.Builder
	cmd.Stderr = &errBuf
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	var feedErr error
	for start := int64(0); start < total && feedErr == nil; start += chunkSize {
		end := start + chunkSize - 1
		if end >= total {
			end = total - 1
		}
		req, err := http.NewRequest(http.MethodGet, source, nil)
		if err != nil {
			feedErr = err
			break
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
		resp, err := e.Client.Do(req)
		if err != nil {
			feedErr = err
			break
		}
		n, err := io.Copy(stdin, io.LimitReader(resp.Body, end-start+1))
		resp.Body.Close()
		if err != nil {
			feedErr = fmt.Errorf("feed stdin: %w", err)
			break
		}
		if n != end-start+1 {
			feedErr = fmt.Errorf("short chunk %d-%d: got %d", start, end, n)
			break
		}
	}
	_ = stdin.Close()
	waitErr := <-waitCh
	if feedErr != nil {
		return feedErr
	}
	if waitErr != nil {
		msg := strings.TrimSpace(errBuf.String())
		if len(msg) > 600 {
			msg = msg[:600]
		}
		return fmt.Errorf("%w: %s", waitErr, msg)
	}
	return nil
}

func (e *Engine) probeSize(source string) (int64, error) {
	probe, err := http.NewRequest(http.MethodGet, source, nil)
	if err != nil {
		return 0, err
	}
	probe.Header.Set("Range", "bytes=0-0")
	resp, err := e.Client.Do(probe)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var total int64
	cr := resp.Header.Get("Content-Range")
	if resp.StatusCode == http.StatusPartialContent && cr != "" {
		if i := strings.LastIndex(cr, "/"); i >= 0 {
			total, _ = strconv.ParseInt(strings.TrimSpace(cr[i+1:]), 10, 64)
		}
	}
	if total <= 0 {
		if resp.ContentLength > 0 {
			total = resp.ContentLength
		} else {
			return 0, fmt.Errorf("cannot determine source size")
		}
	}
	if resp.StatusCode == http.StatusPartialContent {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1))
	}
	return total, nil
}

func (e *Engine) prune() {
	entries, err := os.ReadDir(e.CacheDir)
	if err != nil {
		return
	}
	type item struct {
		path string
		size int64
		mod  time.Time
	}
	var files []item
	var total int64
	for _, d := range entries {
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".mp4") {
			continue
		}
		e.mu.Lock()
		_, active := e.streams[strings.TrimSuffix(d.Name(), ".mp4")]
		e.mu.Unlock()
		if active {
			continue
		}
		st, err := d.Info()
		if err != nil {
			continue
		}
		files = append(files, item{filepath.Join(e.CacheDir, d.Name()), st.Size(), st.ModTime()})
		total += st.Size()
	}
	if total < 1536*1024*1024 {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	for _, f := range files {
		if total < 1024*1024*1024 {
			break
		}
		if err := os.Remove(f.path); err == nil {
			_ = os.Remove(f.path + ".done")
			total -= f.size
		}
	}
}
