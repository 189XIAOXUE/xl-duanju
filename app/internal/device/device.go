package device

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Device mirrors the Android device identity observed in the v1.2.40 baseline.
type Device struct {
	DeviceID     string `json:"device_id"`
	InstallID    string `json:"install_id"`
	IID          string `json:"iid"`
	CDID         string `json:"cdid"`
	OpenUDID     string `json:"openudid"`
	DeviceToken  string `json:"device_token"`
	Ttreq        string `json:"ttreq"`
	Channel      string `json:"channel"`
	Brand        string `json:"device_brand"`
	Type         string `json:"device_type"`
	OSVersion    string `json:"os_version"`
	OSAPI        string `json:"os_api"`
	Resolution   string `json:"resolution"`
	DPI          string `json:"dpi"`
	StoreRegion  string `json:"store_region"`
	UserAgent    string `json:"user_agent"`
	Aid          string `json:"aid"`
	VersionCode  string `json:"version_code"`
	VersionName  string `json:"version_name"`
	HostABI      string `json:"host_abi"`
	SessionID    string `json:"session_id"`
}

const (
	DefaultHost = "api5-normal-lq.fqnovel.com"
	AltHost     = "api5-normal-sinfonlinea.fqnovel.com"
)

// Load reads the local device identity from the upstream data dir when present,
// otherwise falls back to the M0 baseline identity.
func Load() *Device {
	d := &Device{
		DeviceID:    "2706322460515337",
		InstallID:   "2706322460519433",
		IID:         "2706322460519433",
		CDID:        "d352dc85-70af-48e8-b345-38b3bea23d64",
		OpenUDID:    "b33d395b87322b8f",
		DeviceToken: "AAA36CDE3NVLDXLT256ZOVR3KI5I2TQZUZ25CYJUGCBNSYXOF3AO4CDFS4HUPJ7NY5UOZ752J3C6M5UNONKKZWIZ7HAMGYLUDXLZ5CQJXFTSYNKQWNJUE3272QBTW",
		Ttreq:       "1$35e5dac0f540dea57563b5ba49f49ccf14cd44ee",
		Channel:     "xiaomi_8662_64",
		Brand:       "xiaomi",
		Type:        "23127PN0CC",
		OSVersion:   "14",
		OSAPI:       "34",
		Resolution:  "1200*2670",
		DPI:         "460",
		StoreRegion: "cn-cq",
		UserAgent:   "com.phoenix.read/73932 (Linux; U; Android 14; zh_CN; Xiaomi 14; Build/UKQ1.230804.001; Cronet/TTNetVersion:8d40f833 QuicVersion:462f352c 2026-08-31)",
		Aid:         "8662",
		VersionCode: "73932",
		VersionName: "7.3.9.32",
		HostABI:     "arm64-v8a",
		SessionID:   strconv.FormatInt(time.Now().UnixNano()/1e6, 10),
	}
	base := os.Getenv("APPDATA")
	if base != "" {
		if b, err := os.ReadFile(filepath.Join(base, "hgplayer", "device.json")); err == nil {
			var raw map[string]any
			if json.Unmarshal(b, &raw) == nil {
				assign(raw, "device_id", &d.DeviceID)
				assign(raw, "install_id", &d.InstallID)
				assign(raw, "iid", &d.IID)
				assign(raw, "cdid", &d.CDID)
				assign(raw, "openudid", &d.OpenUDID)
				assign(raw, "device_token", &d.DeviceToken)
				assign(raw, "ttreq", &d.Ttreq)
				assign(raw, "channel", &d.Channel)
				assign(raw, "device_brand", &d.Brand)
				assign(raw, "device_type", &d.Type)
				assign(raw, "os_version", &d.OSVersion)
				assign(raw, "os_api", &d.OSAPI)
				assign(raw, "resolution", &d.Resolution)
				assign(raw, "dpi", &d.DPI)
				assign(raw, "store_region", &d.StoreRegion)
				assign(raw, "user_agent", &d.UserAgent)
			}
		}
	}
	if d.IID == "" {
		d.IID = d.InstallID
	}
	return d
}

func assign(m map[string]any, key string, target *string) {
	if v, ok := m[key]; ok {
		switch x := v.(type) {
		case string:
			if x != "" {
				*target = x
			}
		case float64:
			*target = strconv.FormatInt(int64(x), 10)
		}
	}
}

// CommonParams returns the query template validated by M0 direct-connect probes.
func (d *Device) CommonParams() map[string]string {
	return map[string]string{
		"_rticket":               strconv.FormatInt(time.Now().UnixMilli(), 10),
		"ac":                     "wifi",
		"aid":                    d.Aid,
		"app_name":               "novelread",
		"cdid":                   d.CDID,
		"channel":                d.Channel,
		"compliance_status":      "0",
		"device_brand":           d.Brand,
		"device_id":              d.DeviceID,
		"device_platform":        "android",
		"device_type":            d.Type,
		"dpi":                    d.DPI,
		"dragon_device_type":     "phone",
		"host_abi":               d.HostABI,
		"iid":                    d.IID,
		"is_android_pad_screen":  "0",
		"language":               "zh",
		"manifest_version_code":  d.VersionCode,
		"need_personal_recommend": "1",
		"os":                     "android",
		"os_api":                 d.OSAPI,
		"os_version":             d.OSVersion,
		"player_so_load":         "1",
		"pv_player":              d.VersionCode,
		"resolution":             d.Resolution,
		"ssmix":                  "a",
		"update_version_code":    d.VersionCode,
		"version_code":           d.VersionCode,
		"version_name":           d.VersionName,
	}
}
