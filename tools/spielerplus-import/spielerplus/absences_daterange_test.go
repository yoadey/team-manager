package spielerplus

import (
	"testing"
	"time"
)

func TestParseAbsenceDateRange_LiveFormats(t *testing.T) {
	d := func(y, m, day int) time.Time { return time.Date(y, time.Month(m), day, 0, 0, 0, 0, time.UTC) }
	tests := []struct {
		in       string
		from, to time.Time
	}{
		{"02.08 - 09.08.26", d(2026, 8, 2), d(2026, 8, 9)},
		{"28.12 - 03.01.27", d(2026, 12, 28), d(2027, 1, 3)},
		{"Samstags (11.10.26 - 07.02.27)", d(2026, 10, 11), d(2027, 2, 7)},
		{"ab 01.03.27", d(2027, 3, 1), d(2028, 3, 1)},
	}
	for _, tt := range tests {
		from, to, err := parseAbsenceDateRange(tt.in)
		if err != nil || !from.Equal(tt.from) || !to.Equal(tt.to) {
			t.Errorf("parseAbsenceDateRange(%q) = %v, %v, %v; want %v, %v", tt.in, from, to, err, tt.from, tt.to)
		}
	}
	for _, bad := range []string{"", "irgendwann", "ab 01.03", "09.08.26 - 02.08.26", "31.02 - 01.03.26"} {
		if _, _, err := parseAbsenceDateRange(bad); err == nil {
			t.Errorf("parseAbsenceDateRange(%q) accepted invalid input", bad)
		}
	}
}

func TestExpandAbsences_WeekdayFromDateText(t *testing.T) {
	raw := rawAbsence{
		id: "9", memberID: "1", recurring: true, reason: "Studium",
		dateText: "Samstags (11.10.26 - 25.10.26)",
		from:     time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC),
		to:       time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC),
	}
	out := expandAbsences([]rawAbsence{raw}, time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	if len(out) != 2 || out[0].From.Weekday() != time.Saturday || out[0].From.Day() != 17 || out[1].From.Day() != 24 {
		t.Errorf("expandAbsences() = %+v, want the two Saturdays 17.10./24.10.", out)
	}
}
