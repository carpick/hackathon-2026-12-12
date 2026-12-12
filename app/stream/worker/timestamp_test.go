package worker

import (
	"testing"
	"time"
)

func TestParseWSTimestampFractionalUnix(t *testing.T) {
	ts, err := parseWSTimestamp(1734012345.5)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Unix(1734012345, 500_000_000).UTC()
	if !ts.Equal(want) {
		t.Fatalf("got %v want %v", ts, want)
	}
}

func TestRefineFeedTimestamp(t *testing.T) {
	minute := time.Date(2026, 12, 12, 12, 27, 0, 0, time.UTC)
	cases := []struct {
		name       string
		feed, recv time.Time
		want       time.Time
	}{
		{"minute-floored feed uses receive time", minute, minute.Add(31*time.Second + 58*time.Millisecond), minute.Add(31*time.Second + 58*time.Millisecond)},
		{"receive time is truncated to ms", minute, minute.Add(6*time.Second + 758_400*time.Microsecond), minute.Add(6*time.Second + 758*time.Millisecond)},
		{"late delivery stays in the feed minute", minute, minute.Add(90 * time.Second), minute.Add(time.Minute - time.Millisecond)},
		{"receive clock behind feed keeps feed", minute, minute.Add(-2 * time.Second), minute},
		{"feed with seconds is kept", minute.Add(17 * time.Second), minute.Add(17*time.Second + 300*time.Millisecond), minute.Add(17 * time.Second)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := refineFeedTimestamp(tc.feed, tc.recv)
			if !got.Equal(tc.want) {
				t.Fatalf("got %s want %s", got.Format(time.RFC3339Nano), tc.want.Format(time.RFC3339Nano))
			}
			if got.Truncate(time.Minute) != tc.feed.Truncate(time.Minute) {
				t.Fatalf("tick moved out of its feed minute: %s", got)
			}
		})
	}
}
