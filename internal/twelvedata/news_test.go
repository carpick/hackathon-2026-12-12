package twelvedata

import "testing"

func TestParseNewsArticles(t *testing.T) {
	raw := []byte(`{"data":[{"id":"x1","title":"Fed cuts rates","summary":"Markets rally","url":"https://example.com/1","published_at":"2026-12-11T10:00:00Z"}]}`)
	arts, err := ParseNewsArticles(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 1 || arts[0].Key != "https://example.com/1" {
		t.Fatalf("%+v", arts)
	}
}
