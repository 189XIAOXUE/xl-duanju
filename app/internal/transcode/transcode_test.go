package transcode

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestEnsure(t *testing.T) {
	e := New(filepath.Join(os.TempDir(), "xl-transcode-test"))
	if !e.Ready() {
		t.Fatalf("ffmpeg not found")
	}
	src := filepath.Join(t.TempDir(), "source.mp4")
	cmd := exec.Command(e.FFmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=15:duration=3",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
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
	p, err := e.Ensure(srv.URL + "/media/1080p")
	if err != nil {
		t.Fatalf("Ensure failed: %v", err)
	}
	st, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	t.Logf("OK path=%s size=%d elapsed=%v", p, st.Size(), time.Since(t0))
}
