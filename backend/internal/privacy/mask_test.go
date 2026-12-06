package privacy

import "testing"

func TestMaskThaiName(t *testing.T) {
	full := "สมชาย ใจดี"
	if got := MaskThaiName(full, true); got != full {
		t.Fatalf("expected unmasked name for authorized user, got %q", got)
	}
	if got := MaskThaiName(full, false); got == full || got == "" {
		t.Fatalf("expected masked name for non-PII user, got %q", got)
	}
}
