package api

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"xl-duanju/internal/device"
)

type Client struct {
	Device *device.Device
	HTTP   *http.Client
	Host   string
}

func New(dev *device.Device, proxyURL string) *Client {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		MaxIdleConns:    32,
		IdleConnTimeout: 30 * time.Second,
	}
	if proxyURL != "" {
		if pu, err := url.Parse(proxyURL); err == nil {
			tr.Proxy = http.ProxyURL(pu)
		}
	}
	return &Client{
		Device: dev,
		HTTP:   &http.Client{Transport: tr, Timeout: 20 * time.Second},
		Host:   device.DefaultHost,
	}
}

type Tab struct {
	TabType int    `json:"tabType"`
	Title   string `json:"title"`
	CellID  string `json:"cellId"`
}

type Episode struct {
	VID      string `json:"vid"`
	Title    string `json:"title"`
	Cover    string `json:"cover"`
	Duration int    `json:"duration"`
	Index    int    `json:"index"`
	VidIndex int    `json:"vidIndex"`
}

type Drama struct {
	SeriesID    string    `json:"seriesId"`
	Title       string    `json:"title"`
	Intro       string    `json:"intro"`
	Cover       string    `json:"cover"`
	ColorHex    string    `json:"colorHex"`
	EpisodeCnt  int       `json:"episodeCount"`
	PlayCount   int64     `json:"playCount"`
	FirstVID    string    `json:"firstVid"`
	Episodes    []Episode `json:"episodes"`
	VideoID     string    `json:"videoId"`
	Duration    int       `json:"duration"`
	VideoCover  string    `json:"videoCover"`
}

type HistoryItem struct {
	BookID   string `json:"bookId"`
	BookName string `json:"bookName"`
	Cover    string `json:"cover"`
	ReadAt   int64  `json:"readAt"`
}

// Get performs an unsigned GET using the validated common query template.
func (c *Client) Get(path, host string, extra map[string]string) (map[string]any, error) {
	if host == "" {
		host = c.Host
	}
	q := c.Device.CommonParams()
	for k, v := range extra {
		if v != "" {
			q[k] = v
		}
	}
	vals := url.Values{}
	for k, v := range q {
		vals.Set(k, v)
	}
	full := "https://" + host + path + "?" + vals.Encode()
	req, err := http.NewRequest(http.MethodGet, full, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.Device.UserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 24<<20))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, fmt.Errorf("empty response from %s (HTTP %d): endpoint may require POST", path, resp.StatusCode)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	if code := num(out["code"]); code != 0 && code != 110001 {
		return nil, fmt.Errorf("api %s code=%d msg=%s", path, code, str(out["message"]))
	}
	return out, nil
}

func (c *Client) Tabs() ([]Tab, error) {
	j, err := c.Get("/reading/bookapi/bookmall/tab/v", "", nil)
	if err != nil {
		return nil, err
	}
	items := arr(obj(j["data"])["tab_item"])
	tabs := make([]Tab, 0, len(items))
	for _, it := range items {
		m := obj(it)
		t := Tab{TabType: int(num(m["tab_type"])), Title: str(m["title"])}
		for _, cell := range arr(m["cell_data"]) {
			if id := str(obj(cell)["cell_id"]); id != "" {
				t.CellID = id
			}
		}
		tabs = append(tabs, t)
	}
	return tabs, nil
}

func (c *Client) Recommend(cellID, offset string) ([]Drama, error) {
	if cellID == "" {
		cellID = "7294257141911650341"
	}
	extra := map[string]string{
		"cell_id":       cellID,
		"cell_sub_id":   "0",
		"change_type":   "0",
		"bottom_tab_type": "7",
		"category_id":   "0",
		"client_req_type": "2",
		"client_template": "7",
	}
	if offset != "" {
		extra["offset"] = offset
	}
	j, err := c.Get("/reading/bookapi/bookmall/cell/change/v", "", extra)
	if err != nil {
		return nil, err
	}
	data := obj(j["data"])
	cv := obj(data["cell_view"])
	out := make([]Drama, 0, 16)
	for _, item := range arr(cv["cell_data"]) {
		for _, vd := range arr(obj(item)["video_data"]) {
			vm := obj(vd)
			detail := obj(vm["video_detail"])
			if str(detail["series_id"]) == "" {
				continue
			}
			d := Drama{
				SeriesID:   str(detail["series_id"]),
				Title:      str(detail["series_title"]),
				Intro:      str(detail["series_intro"]),
				Cover:      str(detail["series_cover"]),
				ColorHex:   str(detail["series_color_hex"]),
				EpisodeCnt: int(num(detail["episode_cnt"])),
				PlayCount:  num(detail["series_play_cnt"]),
				FirstVID:   str(detail["first_vid"]),
				VideoID:    str(vm["vid"]),
				Duration:   int(num(vm["duration"])),
				VideoCover: str(vm["cover"]),
			}
			for i, ep := range arr(detail["video_list"]) {
				em := obj(ep)
				vid := str(em["vid"])
				if vid == "" {
					continue
				}
				d.Episodes = append(d.Episodes, Episode{
					VID:      vid,
					Title:    str(em["title"]),
					Cover:    str(em["cover"]),
					Duration: int(num(em["duration"])),
					Index:    i + 1,
					VidIndex: int(num(em["vid_index"])),
				})
			}
			out = append(out, d)
		}
	}
	return out, nil
}

func (c *Client) History() ([]HistoryItem, error) {
	j, err := c.Get("/reading/bookapi/read_history/list/v", "", map[string]string{
		"book_type": "2",
		"limit":     "30",
	})
	if err != nil {
		return nil, err
	}
	items := arr(obj(j["data"])["data_list"])
	out := make([]HistoryItem, 0, len(items))
	for _, it := range items {
		m := obj(it)
		out = append(out, HistoryItem{
			BookID:   str(m["book_id_str"]),
			BookName: str(m["book_name"]),
			Cover:    str(m["thumb_url"]),
			ReadAt:   num(m["read_timestamp_ms"]),
		})
	}
	return out, nil
}

func (c *Client) VideoDetail(vid string) (map[string]any, error) {
	return c.Get("/novel/player/video_detail/v1/", "", map[string]string{"vid": vid})
}

func obj(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func arr(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatInt(int64(x), 10)
	default:
		return ""
	}
}

func num(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	default:
		return 0
	}
}
