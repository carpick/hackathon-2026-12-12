package twelvedata

import "testing"

func TestResolveNumericEarningsPath(t *testing.T) {
	raw := []byte(`{"earnings":[{"surprise_prc":6.06,"eps_actual":"2.1"}],"status":"ok"}`)
	v, ok := ResolveNumeric(raw, []string{"earnings", "0", "surprise_prc"})
	if !ok || v != 6.06 {
		t.Fatalf("surprise_prc got %v ok=%v", v, ok)
	}
	v2, ok2 := ResolveNumeric(raw, []string{"earnings", "0", "eps_actual"})
	if !ok2 || v2 != 2.1 {
		t.Fatalf("eps_actual got %v ok=%v", v2, ok2)
	}
}

func TestResolveNumericMissing(t *testing.T) {
	raw := []byte(`{"status":"error","code":404}`)
	if _, ok := ResolveNumeric(raw, []string{"earnings", "0", "surprise_prc"}); ok {
		t.Fatal("expected false on missing path")
	}
}
