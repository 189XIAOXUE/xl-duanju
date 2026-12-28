package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const AppName = "XL短剧"
const AppVersion = "1.0.2"
const DefaultRepo = "https://github.com/189XIAOXUE/xl-duanju"
const DefaultUpdateSource = "https://raw.githubusercontent.com/189XIAOXUE/xl-duanju/main/updates/latest.json"

// Settings holds user-facing configuration persisted under the independent XL短剧 data dir.
type Settings struct {
	DataDir      string `json:"dataDir"`
	UpdateSource string `json:"updateSource"`
	Repo         string `json:"repo"`
	Quality      string `json:"quality"`
	Speed        float64 `json:"speed"`
	Volume       int    `json:"volume"`
	Theme        string `json:"theme"`
	ProxyURL     string `json:"proxyUrl"`
	AutoNext     bool   `json:"autoNext"`
	Prefetch     bool   `json:"prefetch"`
	Danmaku      bool   `json:"danmaku"`
	MiniMode     bool   `json:"miniMode"`
	AlwaysOnTop  bool   `json:"alwaysOnTop"`
	PlayEngine   string `json:"playEngine"`
	Layout       string `json:"layout"`
	UpstreamCDP  string `json:"upstreamCdp"`
	PrefetchSize int    `json:"prefetchSize"`
}

var (
	mu       sync.Mutex
	settings Settings
)

func DefaultDataDir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(base, AppName)
}

func Init() error {
	mu.Lock()
	defer mu.Unlock()
	dir := DefaultDataDir()
	if err := os.MkdirAll(filepath.Join(dir, "cache"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "downloads"), 0o755); err != nil {
		return err
	}
	settings = Settings{
		DataDir:      dir,
		UpdateSource: DefaultUpdateSource,
		Repo:         DefaultRepo,
		Quality:      "1080p",
		Speed:        1.0,
		Volume:       80,
		Theme:        "dark",
		AutoNext:     true,
		Prefetch:     true,
		Danmaku:      true,
		MiniMode:     false,
		AlwaysOnTop:  false,
		PlayEngine:   "custom",
		Layout:       "portrait",
		UpstreamCDP:  "127.0.0.1:9222",
		PrefetchSize: 2097152,
	}
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err == nil {
		_ = json.Unmarshal(b, &settings)
	}
	settings.DataDir = dir
	return SaveLocked()
}

func Get() Settings {
	mu.Lock()
	defer mu.Unlock()
	return settings
}

func Update(patch map[string]any) Settings {
	mu.Lock()
	defer mu.Unlock()
	b, _ := json.Marshal(patch)
	_ = json.Unmarshal(b, &settings)
	settings.DataDir = DefaultDataDir()
	_ = SaveLocked()
	return settings
}

func SaveLocked() error {
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(settings.DataDir, "settings.json"), b, 0o644)
}
