package playback

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type Quality struct {
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	URL    string `json:"url"`
	Codec  string `json:"codec"`
}

type PlayInfo struct {
	VideoID   string    `json:"videoId"`
	Duration  float64   `json:"duration"`
	Qualities []Quality `json:"qualities"`
	Default   string    `json:"default"`
	ResumeSec float64   `json:"resumeSec"`
	Loudness  float64   `json:"loudness"`
	LocalBase string    `json:"localBase"`
	Engine    string    `json:"engine"`
}

// Bridge talks to the upstream Wails WebView2 CDP endpoint to obtain the
// verified PlayInfo contract (series_id, video_id) -> plaintext local MP4 URLs.
type Bridge struct {
	CDPEndpoint string
	Client      *http.Client
}

func NewBridge(endpoint string) *Bridge {
	if endpoint == "" {
		endpoint = "127.0.0.1:9222"
	}
	return &Bridge{CDPEndpoint: endpoint, Client: &http.Client{Timeout: 3 * time.Second}}
}

func (b *Bridge) pageWS() (string, error) {
	resp, err := b.Client.Get("http://" + b.CDPEndpoint + "/json/list")
	if err != nil {
		return "", fmt.Errorf("cdp %s unreachable: %w", b.CDPEndpoint, err)
	}
	defer resp.Body.Close()
	var pages []struct {
		Type                  string `json:"type"`
		URL                   string `json:"url"`
		WebsocketDebuggerURL  string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&pages); err != nil {
		return "", err
	}
	for _, p := range pages {
		if p.Type == "page" && p.WebsocketDebuggerURL != "" && strings.Contains(p.URL, "wails.localhost") {
			return p.WebsocketDebuggerURL, nil
		}
	}
	return "", fmt.Errorf("no wails page found on cdp %s", b.CDPEndpoint)
}

func (b *Bridge) PlayInfo(seriesID, videoID string) (*PlayInfo, error) {
	wsURL, err := b.pageWS()
	if err != nil {
		return nil, err
	}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	expr := fmt.Sprintf("window.go.app.App.PlayInfo(%q,%q)", seriesID, videoID)
	msg := map[string]any{
		"id":     1,
		"method": "Runtime.evaluate",
		"params": map[string]any{
			"expression":    expr,
			"returnByValue": true,
			"awaitPromise":  true,
		},
	}
	if err := conn.WriteJSON(msg); err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	var raw struct {
		Result struct {
			Result struct {
				Value json.RawMessage `json:"value"`
			} `json:"result"`
			ExceptionDetails struct {
				Text      string `json:"text"`
				Exception struct {
					Value string `json:"value"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		} `json:"result"`
		Error any `json:"error"`
	}
	if err := conn.ReadJSON(&raw); err != nil {
		return nil, err
	}
	if raw.Error != nil {
		return nil, fmt.Errorf("cdp error: %v", raw.Error)
	}
	if raw.Result.ExceptionDetails.Text != "" {
		msg := raw.Result.ExceptionDetails.Exception.Value
		if msg == "" {
			msg = raw.Result.ExceptionDetails.Text
		}
		return nil, fmt.Errorf("upstream PlayInfo: %s", msg)
	}
	var pi PlayInfo
	if err := json.Unmarshal(raw.Result.Result.Value, &pi); err != nil {
		return nil, fmt.Errorf("decode PlayInfo: %w", err)
	}
	if len(pi.Qualities) > 0 {
		if u, err := url.Parse(pi.Qualities[0].URL); err == nil {
			pi.LocalBase = u.Scheme + "://" + u.Host
		}
	}
	if pi.VideoID == "" {
		pi.VideoID = videoID
	}
	return &pi, nil
}

// Status reports whether the upstream bridge is reachable.
func (b *Bridge) Status() map[string]any {
	wsURL, err := b.pageWS()
	return map[string]any{
		"cdp":       b.CDPEndpoint,
		"reachable": err == nil,
		"page":      wsURL != "",
	}
}
