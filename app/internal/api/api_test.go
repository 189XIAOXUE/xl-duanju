package api

import (
	"testing"

	"xl-duanju/internal/device"
)

func TestUnsignedDirectConnect(t *testing.T) {
	c := New(device.Load(), "")
	tabs, err := c.Tabs()
	if err != nil {
		t.Fatalf("Tabs: %v", err)
	}
	if len(tabs) == 0 {
		t.Fatal("Tabs returned empty")
	}
	t.Logf("tabs=%d first=%+v", len(tabs), tabs[0])

	dramas, err := c.Recommend("7294257141911650341", "")
	if err != nil {
		t.Fatalf("Recommend: %v", err)
	}
	if len(dramas) == 0 {
		t.Fatal("Recommend returned empty")
	}
	d := dramas[0]
	if d.SeriesID == "" || len(d.Episodes) == 0 {
		t.Fatalf("invalid drama: %+v", d)
	}
	t.Logf("dramas=%d first=%s episodes=%d firstVid=%s", len(dramas), d.Title, len(d.Episodes), d.Episodes[0].VID)

	hist, err := c.History()
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	t.Logf("cloudHistory=%d", len(hist))
}
