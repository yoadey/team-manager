package db

import (
	"testing"
	"time"

	"github.com/yoadey/team-manager/tools/spielerplus-import/spielerplus"
)

func TestEndTimeNotAfterStart(t *testing.T) {
	at := func(d, h int) time.Time { return time.Date(2026, 5, d, h, 0, 0, 0, time.UTC) }
	tests := []struct {
		name string
		ev   spielerplus.Event
		want bool
	}{
		{"normal", spielerplus.Event{Start: at(1, 18), End: at(1, 20)}, false},
		{"multi-day ending earlier in the day", spielerplus.Event{Start: at(1, 18), End: at(3, 14), EndDate: at(3, 0)}, true},
		{"equal times", spielerplus.Event{Start: at(1, 18), End: at(2, 18), EndDate: at(2, 0)}, true},
		{"no end", spielerplus.Event{Start: at(1, 18)}, false},
		{"time unknown", spielerplus.Event{Start: at(1, 0), End: at(1, 0), TimeUnknown: true}, false},
	}
	for _, tt := range tests {
		if got := endTimeNotAfterStart(tt.ev); got != tt.want {
			t.Errorf("%s: endTimeNotAfterStart() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
