package stream

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"xl-duanju/internal/transcode"
)

func TestTranscodeProgressiveEndpoint(t *testing.T) {
	e := transcode.New(t.TempDir())
	if !e.Ready() {
		t.Skip("ffmpeg not found")
	}
	src := filepath.Join(t.TempDir(), "source.mp4")
	cmd := exec.Command(e.FFmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=24:duration=45",
		"-c:v", "libx264", "-preset", "ultrafast", "-b:v", "1200k", "-pix_fmt", "yuv420p",
		"-movflags", "+faststart", src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate source: %v: %s", err, string(out))
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := int64(0)
		if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
			parts := strings.SplitN(strings.TrimPrefix(rng, "bytes="), "-", 2)
			start, _ = strconv.ParseInt(parts[0], 10, 64)
		}
		end := start + 4*1024*1024 - 1
		if end >= int64(len(data)) {
			end = int64(len(data) - 1)
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(data[start : end+1])
	}))
	defer up.Close()

	svc, err := Start(2097152)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	target := up.URL + "/media/1080p"
	req, _ := http.NewRequest("GET", svc.URL()+"/transcode?u="+url.QueryEscape(target), nil)
	req.Header.Set("Range", "bytes=0-1023")
	t0 := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 1024)
	_, _ = io.ReadFull(resp.Body, buf)
	elapsed := time.Since(t0)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "video/mp4" {
		t.Fatalf("content-type=%s", ct)
	}
	if eng := resp.Header.Get("X-XL-Engine"); eng != "custom-stream-h264" {
		t.Fatalf("engine=%s", eng)
	}
	if len(buf) < 64 || !strings.Contains(string(buf[:32]), "ftyp") {
		t.Fatalf("bad mp4 head: %q", buf[:min(32, len(buf))])
	}
	t.Logf("first 1 KiB in %v, content-range=%s head=%q", elapsed, resp.Header.Get("Content-Range"), buf[4:12])

	stResp, err := http.Get(svc.URL() + "/transcode/status?u=" + url.QueryEscape(target))
	if err != nil {
		t.Fatal(err)
	}
	defer stResp.Body.Close()
	st, _ := io.ReadAll(stResp.Body)
	t.Logf("status=%s", string(st))
	if !strings.Contains(string(st), `"streamReady":true`) {
		t.Fatalf("stream not ready: %s", string(st))
	}
	if elapsed > 8*time.Second {
		t.Fatalf("first response too slow: %v", elapsed)
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		r, err := http.Get(svc.URL() + "/transcode/status?u=" + url.QueryEscape(target))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if strings.Contains(string(body), `"ready":true`) {
			t.Logf("completed: %s", string(body))
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("transcode did not complete")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
