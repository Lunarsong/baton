package cli

import "testing"

// The command names a size as Server admin does: the values and the words are
// those of bytesText's test (web/src/lib/attachments.test.ts).
func TestSizeTextIsThePages(t *testing.T) {
	for n, want := range map[int64]string{1: "1 byte", 860: "860 bytes", 1000: "1 KB", 312_000: "312 KB", 1_200_000: "1.2 MB", 3_000_000: "3 MB", 31_400_000: "31.4 MB",
		610_140_000: "610 MB", 1_400_000_000: "1.4 GB", 2_500_000_000_000: "2.5 TB"} {
		if got := sizeText(n); got != want {
			t.Errorf("%d bytes: %q, want %q", n, got, want)
		}
	}
}
