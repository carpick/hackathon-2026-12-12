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
