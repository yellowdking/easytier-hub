package installer

import "testing"

func TestParseSHA256Sums(t *testing.T) {
	sample := []byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  easytier-linux-x86_64-v2.7.2.zip\n" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb  *easytier-linux-aarch64-v2.7.2.zip\n")

	if got := ParseSHA256Sums(sample, "easytier-linux-x86_64-v2.7.2.zip"); got != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("unexpected amd64 sum: %q", got)
	}
	if got := ParseSHA256Sums(sample, "easytier-linux-aarch64-v2.7.2.zip"); got != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("unexpected arm64 sum: %q", got)
	}
	if got := ParseSHA256Sums(sample, "missing.zip"); got != "" {
		t.Fatalf("expected empty for missing asset, got %q", got)
	}
}
