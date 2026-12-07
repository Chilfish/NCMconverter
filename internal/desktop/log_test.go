package desktop

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestLogFollowsEnd locks that the log starts at its newest entries, as a log
// should.
func TestLogFollowsEnd(t *testing.T) {
	a := newApp()
	a.section.Set(sectionLog)
	logs := make([]Report, 0, 60)
	for i := range 60 {
		logs = append(logs, Report{Seq: i + 1, Source: fmt.Sprintf("/music/%02d.ncm", i), Outcome: "converted"})
	}
	a.logs.Set(logs)

	tt := ui.NewTester(a.view, 900, 640)
	for range 3 {
		tt.Frame()
	}

	if !hasText(tt, "/music/59.ncm") {
		t.Errorf("the log does not start at its newest entry; texts = %q", tt.Texts())
	}
}
