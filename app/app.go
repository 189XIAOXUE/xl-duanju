package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"


	"github.com/wailsapp/wails/v2/pkg/runtime"
	"xl-duanju/internal/api"
	"xl-duanju/internal/config"
	"xl-duanju/internal/device"
	"xl-duanju/internal/playback"
	"xl-duanju/internal/storage"
	"xl-duanju/internal/stream"
)

type App struct {
	ctx    context.Context
	cfg    config.Settings
	dev    *device.Device
	api    *api.Client
	store  *storage.Store
	stream *stream.Service
	bridge *playback.Bridge
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if err := config.Init(); err != nil {
		fmt.Println("config init failed:", err)
		return
	}
	a.cfg = config.Get()
	a.dev = device.Load()
	a.api = api.New(a.dev, a.cfg.ProxyURL)
	if st, err := storage.Open(a.cfg.DataDir); err == nil {
		a.store = st
	} else {
		fmt.Println("storage open failed:", err)
	}
	if svc, err := stream.Start(a.cfg.PrefetchSize); err == nil {
		a.stream = svc
	} else {
		fmt.Println("stream start failed:", err)
	}
	a.bridge = playback.NewBridge(a.cfg.UpstreamCDP)
	if a.cfg.Layout == "landscape" && a.ctx != nil {
		runtime.WindowSetSize(a.ctx, 960, 540)
	}
	fmt.Println("XL短剧 M1 ready:", a.streamAddr(), "data:", a.cfg.DataDir)
}

func (a *App) shutdown(ctx context.Context) {
	if a.store != nil {
		_ = a.store.Close()
	}
	if a.stream != nil {
		_ = a.stream.Close()
	}
}

func (a *App) streamAddr() string {
	if a.stream == nil {
		return ""
	}
	return a.stream.URL()
}

func (a *App) AppInfo() map[string]string {
	return map[string]string{
		"name":         config.AppName,
		"version":      config.AppVersion,
		"dataDir":      a.cfg.DataDir,
		"updateSource": a.cfg.UpdateSource,
		"repo":         a.cfg.Repo,
		"localService": a.streamAddr(),
		"deviceId":     a.devID(),
	}
}

func (a *App) devID() string {
	if a.dev == nil {
		return ""
	}
	return a.dev.DeviceID
}

func (a *App) Status() string {
	if a.api == nil || a.store == nil || a.stream == nil {
		return "M1 bootstrap incomplete"
	}
	return "M1 playback loop: API unsigned GET verified; local stream " + a.streamAddr()
}

func (a *App) Settings() config.Settings {
	if a.cfg.DataDir == "" {
		a.cfg = config.Get()
	}
	return a.cfg
}

func (a *App) UpdateSettings(patch map[string]any) config.Settings {
	a.cfg = config.Update(patch)
	if a.api != nil {
		a.api = api.New(a.dev, a.cfg.ProxyURL)
	}
	if a.bridge != nil {
		a.bridge = playback.NewBridge(a.cfg.UpstreamCDP)
	}
	if a.stream != nil {
		a.stream.SetPrefetchSize(a.cfg.PrefetchSize)
	}
	return a.cfg
}

func (a *App) Tabs() ([]api.Tab, error) {
	if a.api == nil {
		return nil, fmt.Errorf("api not initialized")
	}
	return a.api.Tabs()
}

func (a *App) proxyImage(u string) string {
	if u == "" || a.stream == nil || strings.HasPrefix(u, "http://127.0.0.1") {
		return u
	}
	return a.stream.URL() + "/proxy?u=" + url.QueryEscape(u)
}

func (a *App) wrapDramas(list []api.Drama) []api.Drama {
	for i := range list {
		list[i].Cover = a.proxyImage(list[i].Cover)
		list[i].VideoCover = a.proxyImage(list[i].VideoCover)
		for j := range list[i].Episodes {
			list[i].Episodes[j].Cover = a.proxyImage(list[i].Episodes[j].Cover)
		}
	}
	return list
}

func (a *App) Recommend(cellID, offset string) ([]api.Drama, error) {
	if a.api == nil {
		return nil, fmt.Errorf("api not initialized")
	}
	list, err := a.api.Recommend(cellID, offset)
	if err != nil {
		return nil, err
	}
	return a.wrapDramas(list), nil
}

func (a *App) CloudHistory() ([]api.HistoryItem, error) {
	if a.api == nil {
		return nil, fmt.Errorf("api not initialized")
	}
	list, err := a.api.History()
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Cover = a.proxyImage(list[i].Cover)
	}
	return list, nil
}

func (a *App) LocalHistory() ([]storage.HistoryRecord, error) {
	if a.store == nil {
		return nil, fmt.Errorf("storage not initialized")
	}
	return a.store.History(60)
}

func (a *App) SaveProgress(seriesID, videoID, title, cover string, position, duration int) error {
	if a.store == nil {
		return fmt.Errorf("storage not initialized")
	}
	return a.store.SaveProgress(storage.HistoryRecord{
		SeriesID:  seriesID,
		VideoID:   videoID,
		Title:     title,
		Cover:     cover,
		Position:  position,
		Duration:  duration,
		UpdatedAt: time.Now().UnixMilli(),
	})
}

func (a *App) DeleteHistory(seriesID string) error {
	if a.store == nil {
		return fmt.Errorf("storage not initialized")
	}
	return a.store.DeleteHistory(seriesID)
}

func (a *App) Favorites() ([]storage.HistoryRecord, error) {
	if a.store == nil {
		return nil, fmt.Errorf("storage not initialized")
	}
	return a.store.Favorites()
}

func (a *App) SetFavorite(seriesID, title, cover string, on bool) error {
	if a.store == nil {
		return fmt.Errorf("storage not initialized")
	}
	return a.store.SetFavorite(seriesID, title, cover, on)
}

// StreamURL wraps an upstream signed media/image URL with the loopback proxy.
func (a *App) StreamURL(source string) (string, error) {
	if a.stream == nil {
		return "", fmt.Errorf("local stream service not initialized")
	}
	if _, err := url.Parse(source); err != nil {
		return "", err
	}
	return a.stream.URL() + "/proxy?u=" + url.QueryEscape(source), nil
}

// PlayInfo resolves the upstream PlayInfo(series_id, video_id) contract and
// routes media through either the custom smooth-playback engine or the upstream
// native endpoint according to settings.playEngine.
func (a *App) PlayInfo(seriesID, videoID string) (map[string]any, error) {
	if a.stream == nil {
		return nil, fmt.Errorf("local stream service not initialized")
	}
	if a.bridge == nil {
		return nil, fmt.Errorf("upstream playback bridge not initialized")
	}
	pi, err := a.bridge.PlayInfo(seriesID, videoID)
	if err != nil {
		return nil, err
	}
	engine := a.cfg.PlayEngine
	if engine != "upstream" {
		engine = "custom"
	}
	qualities := make([]map[string]any, 0, len(pi.Qualities))
	for _, q := range pi.Qualities {
		u := q.URL
		if engine == "custom" {
			u = a.stream.URL() + "/transcode?u=" + url.QueryEscape(q.URL)
		}
		qualities = append(qualities, map[string]any{
			"name": q.Name, "width": q.Width, "height": q.Height,
			"codec": q.Codec, "url": u,
		})
		if engine == "custom" && (q.Name == pi.Default || len(qualities) == 1) {
			a.stream.WarmTranscode(q.URL)
			a.stream.Prefetch(q.URL)
		}
	}
	resume := pi.ResumeSec
	if a.store != nil {
		rows, err := a.store.History(100)
		if err == nil {
			for _, r := range rows {
				if r.VideoID == videoID && float64(r.Position) > resume {
					resume = float64(r.Position)
					break
				}
			}
		}
	}
	return map[string]any{
		"videoId":   pi.VideoID,
		"duration":  pi.Duration,
		"qualities": qualities,
		"default":   pi.Default,
		"resumeSec": resume,
		"loudness":  pi.Loudness,
		"engine":    engine,
		"localBase": a.stream.URL(),
		"upstream":  pi.LocalBase,
	}, nil
}

func (a *App) SetPlayEngine(engine string) map[string]any {
	if engine != "upstream" {
		engine = "custom"
	}
	a.cfg = config.Update(map[string]any{"playEngine": engine})
	return map[string]any{"playEngine": engine}
}

func (a *App) SetLayout(layout string) map[string]any {
	if layout != "landscape" {
		layout = "portrait"
	}
	a.cfg = config.Update(map[string]any{"layout": layout})
	if a.ctx != nil {
		if layout == "landscape" {
			if a.cfg.MiniMode {
				runtime.WindowSetSize(a.ctx, 720, 405)
			} else {
				runtime.WindowSetSize(a.ctx, 960, 540)
			}
		} else if a.cfg.MiniMode {
			runtime.WindowSetSize(a.ctx, 300, 534)
		} else {
			runtime.WindowSetSize(a.ctx, 480, 854)
		}
	}
	return map[string]any{"layout": layout}
}

func (a *App) ToggleLayout() map[string]any {
	next := "landscape"
	if a.cfg.Layout == "landscape" {
		next = "portrait"
	}
	return a.SetLayout(next)
}

func (a *App) UpstreamStatus() map[string]any {
	if a.bridge == nil {
		return map[string]any{"reachable": false}
	}
	st := a.bridge.Status()
	st["playEngine"] = a.cfg.PlayEngine
	st["cdp"] = a.cfg.UpstreamCDP
	return st
}

func (a *App) DiagnoseLocalPlay() map[string]any {
	out := map[string]any{
		"app":       config.AppName,
		"version":   config.AppVersion,
		"apiHost":   a.apiHost(),
		"dataDir":   a.cfg.DataDir,
		"stream":    map[string]any{},
		"storeReady": a.store != nil,
		"deviceId":  a.devID(),
	}
	if a.stream != nil {
		out["stream"] = a.stream.Stats()
	}
	return out
}

func (a *App) apiHost() string {
	if a.api == nil {
		return ""
	}
	return a.api.Host
}

// Search filters the loaded recommendation pool by title or synopsis.
func (a *App) Search(keyword string) ([]api.Drama, error) {
	list, err := a.Recommend("7294257141911650341", "")
	if err != nil {
		return nil, err
	}
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return list, nil
	}
	out := make([]api.Drama, 0, len(list))
	for _, d := range list {
		if strings.Contains(d.Title, kw) || strings.Contains(d.Intro, kw) {
			out = append(out, d)
		}
	}
	return out, nil
}

// Rank returns dramas ordered by play count.
func (a *App) Rank() ([]api.Drama, error) {
	list, err := a.Recommend("7294257141911650341", "")
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].PlayCount > list[j].PlayCount })
	return list, nil
}

func (a *App) SetLike(vid string, on bool) error {
	if a.store == nil {
		return fmt.Errorf("storage not initialized")
	}
	v := "0"
	if on {
		v = "1"
	}
	return a.store.SetKV("like:"+vid, v)
}

func (a *App) IsLiked(vid string) bool {
	if a.store == nil {
		return false
	}
	return a.store.GetKV("like:"+vid) == "1"
}

// Danmaku returns the danmaku track for a video id. Source endpoint pending M0.
func (a *App) Danmaku(vid string) []string {
	return []string{}
}

// ToggleMiniMode switches between the full portrait window and a compact always-on-top mini player.
func (a *App) ToggleMiniMode() map[string]any {
	cfg := config.Get()
	next := !cfg.MiniMode
	a.cfg = config.Update(map[string]any{"miniMode": next})
	if a.ctx != nil {
		if next {
			if cfg.Layout == "landscape" {
				runtime.WindowSetSize(a.ctx, 720, 405)
			} else {
				runtime.WindowSetSize(a.ctx, 300, 534)
			}
		} else if cfg.Layout == "landscape" {
			runtime.WindowSetSize(a.ctx, 960, 540)
		} else {
			runtime.WindowSetSize(a.ctx, 480, 854)
		}
		runtime.WindowSetAlwaysOnTop(a.ctx, next || cfg.AlwaysOnTop)
	}
	return map[string]any{
		"miniMode":    next,
		"alwaysOnTop": next || cfg.AlwaysOnTop,
	}
}

func (a *App) SetAlwaysOnTop(on bool) error {
	a.cfg = config.Update(map[string]any{"alwaysOnTop": on})
	if a.ctx != nil {
		runtime.WindowSetAlwaysOnTop(a.ctx, on)
	}
	return nil
}

func (a *App) ToggleFullscreen() string {
	if a.ctx == nil {
		return "unknown"
	}
	if runtime.WindowIsFullscreen(a.ctx) {
		runtime.WindowUnfullscreen(a.ctx)
		return "normal"
	}
	runtime.WindowFullscreen(a.ctx)
	return "fullscreen"
}

// CheckUpdate queries the self-hosted update manifest and reports whether a newer build exists.
func (a *App) CheckUpdate() map[string]any {
	source := a.cfg.UpdateSource
	if source == "" {
		source = config.DefaultUpdateSource
	}
	out := map[string]any{
		"currentVersion": config.AppVersion,
		"updateSource":   source,
		"hasUpdate":      false,
		"error":          "",
	}
	client := &http.Client{Timeout: 6 * time.Second}
	req, err := http.NewRequest(http.MethodGet, source, nil)
	if err != nil {
		out["error"] = err.Error()
		return out
	}
	req.Header.Set("User-Agent", "XL-Duanju/"+config.AppVersion)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		out["error"] = err.Error()
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		out["error"] = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return out
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		out["error"] = err.Error()
		return out
	}
	var m struct {
		Version     string `json:"version"`
		File        string `json:"file"`
		SHA256      string `json:"sha256"`
		Size        int64  `json:"size"`
		DownloadURL string `json:"downloadUrl"`
		ReleaseURL  string `json:"releaseUrl"`
		Notes       string `json:"notes"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		out["error"] = err.Error()
		return out
	}
	out["latestVersion"] = m.Version
	out["file"] = m.File
	out["downloadUrl"] = m.DownloadURL
	out["releaseUrl"] = m.ReleaseURL
	out["sha256"] = m.SHA256
	out["size"] = m.Size
	out["notes"] = m.Notes
	out["hasUpdate"] = compareVersion(m.Version, config.AppVersion) > 0
	return out
}

func compareVersion(x, y string) int {
	px, py := strings.Split(x, "."), strings.Split(y, ".")
	for i := 0; i < 3; i++ {
		var ax, ay int
		if i < len(px) {
			_, _ = fmt.Sscanf(px[i], "%d", &ax)
		}
		if i < len(py) {
			_, _ = fmt.Sscanf(py[i], "%d", &ay)
		}
		if ax > ay {
			return 1
		}
		if ax < ay {
			return -1
		}
	}
	return 0
}
