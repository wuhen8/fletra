package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSFTPPanelCollapseStress(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h, err := NewHosts(d.app).Save(HostInput{Name: "stress", Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	ts := d.termFor(h.ID)
	for i := 0; i < 4000; i++ {
		if i%50 == 0 {
			// A trimmed history row whose last cell is a wide glyph has no
			// placeholder cell, the shape that used to panic when closing the
			// dock widened the terminal (#reflow).
			ts.emu.WriteString(strings.Repeat("a", 14) + "中\r\n")
			continue
		}
		ts.emu.WriteString("history line with wide 中文 and a tail\r\n")
	}
	d.screen, d.current = screenHost, h.ID
	d.bottomPanel = ""
	d.hostStats[h.ID] = &hostStatsState{FetchedAt: time.Now(), Data: hostStats{Host: "stress", CPUPct: 12.5}}
	d.sidePanel = sidePanelStats
	tt := ui.NewTester(d.rootView, 948, 440)
	frameT(d, tt)
	for i := 0; i < 120; i++ {
		if err := clickT(d, tt, "收起侧栏"); err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
		frameT(d, tt)
		if d.sidePanel != "" {
			t.Fatalf("iteration %d: panel %q", i, d.sidePanel)
		}
		d.sidePanel = sidePanelStats
		frameT(d, tt)
	}
}
