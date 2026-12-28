package playback

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"xl-duanju/internal/stream"
)

func TestBridgeAndCustomEngine(t *testing.T) {
	b := NewBridge("127.0.0.1:9222")
	st := b.Status()
	if st["reachable"] != true {
		t.Skipf("upstream cdp not reachable: %v", st)
	}
	pi, err := b.PlayInfo("7694245205234437182", "7694310351327743038")
	if err != nil {
		t.Fatalf("PlayInfo: %v", err)
	}
	if len(pi.Qualities) == 0 || pi.Duration <= 0 {
		t.Fatalf("empty PlayInfo: %+v", pi)
	}
	t.Logf("video=%s duration=%.2f qualities=%d default=%s upstream=%s",
		pi.VideoID, pi.Duration, len(pi.Qualities), pi.Default, pi.LocalBase)

	svc, err := stream.Start(2097152)
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	defer svc.Close()
	q := pi.Qualities[len(pi.Qualities)-1]
	proxied := svc.URL() + "/custom/play?u=" + url.QueryEscape(q.URL)
	req, _ := http.NewRequest("GET", proxied, nil)
	req.Header.Set("Range", "bytes=0-1023")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("custom play: %v", err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 1024)
	n, _ := resp.Body.Read(buf)
	if resp.StatusCode != http.StatusPartialContent || n < 16 || !strings.Contains(string(buf[:16]), "ftyp") {
		t.Fatalf("unexpected response: %d n=%d head=%q", resp.StatusCode, n, buf[:min(n, 32)])
	}
	t.Logf("custom engine: %d bytes=%d content-range=%s head=%q", resp.StatusCode, n, resp.Header.Get("Content-Range"), buf[4:12])
	svc.Prefetch(q.URL)
	t.Logf("stats=%v", svc.Stats())
	fmt.Println("OK")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
