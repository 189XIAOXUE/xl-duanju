package transcode

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// cappedServer mimics the upstream media service: at most 4 MiB per Range.
func cappedServer(t *testing.T, data []byte) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, end, hasEnd, ok := parseRangeHeader(r.Header.Get("Range"))
		if !ok {
			start, end, hasEnd = 0, int64(len(data)-1), true
		}
		if !hasEnd || end-start+1 > chunkSize {
			end = start + chunkSize - 1
		}
		if end >= int64(len(data)) {
			end = int64(len(data) - 1)
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(data[start : end+1])
	}))
}

func parseRangeHeader(rng string) (start, end int64, hasEnd, ok bool) {
	if !strings.HasPrefix(rng, "bytes=") {
		return 0, 0, false, false
	}
	parts := strings.SplitN(strings.TrimPrefix(rng, "bytes="), "-", 2)
	if len(parts) != 2 {
		return 0, 0, false, false
	}
	var err error
	start, err = strconv.ParseInt(parts[0], 10, 64)
	if err != nil || start < 0 {
		return 0, 0, false, false
	}
	if parts[1] == "" {
		return start, 0, false, true
	}
	end, err = strconv.ParseInt(parts[1], 10, 64)
	if err != nil || end < start {
		return 0, 0, false, false
	}
	return start, end, true, true
}

func TestStreamFirstFragmentBeforeFullTranscode(t *testing.T) {
	e := New(t.TempDir())
	if !e.Ready() {
		t.Fatal("ffmpeg not found")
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
	srv := cappedServer(t, data)
	defer srv.Close()

	t0 := time.Now()
	job, err := e.StartStream(srv.URL + "/media/1080p")
	if err != nil {
		t.Fatal(err)
	}
	first := job.WaitReady(minPlayable, 20*time.Second)
	firstElapsed := time.Since(t0)
	if first < minPlayable {
		t.Fatalf("no playable fragment: size=%d err=%v", first, job.Err())
	}
	<-job.Done()
	fullElapsed := time.Since(t0)
	if err := job.Err(); err != nil {
		t.Fatalf("stream failed: %v", err)
	}
	if _, err := os.Stat(job.FinalPath + ".done"); err != nil {
		t.Fatalf("done marker missing: %v", err)
	}
	t.Logf("first playable=%v (%d bytes), full=%v, source=%d bytes", firstElapsed, first, fullElapsed, len(data))
	if firstElapsed >= fullElapsed {
		t.Fatalf("streaming gave no latency win: first=%v full=%v", firstElapsed, fullElapsed)
	}
	if firstElapsed > 5*time.Second {
		t.Fatalf("first fragment too slow: %v", firstElapsed)
	}
}
