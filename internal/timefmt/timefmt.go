package timefmt

import (
	"strings"
	"time"
)

const LayoutMillisZ = "2006-01-02T15:04:05.000Z"

func FormatUTC(t time.Time) string {
	return t.UTC().Format(LayoutMillisZ)
}

func Now() time.Time {
	return time.Now().UTC()
}

func ParseMust(s string) time.Time {
	t, err := ParseRFC3339(s)
	if err != nil {
		panic(err)
	}
	return t
}

func ParseRFC3339(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	return time.Parse(time.RFC3339, s)
}
