package cmd

import (
	"strings"
	"testing"
)

func TestArchiveChecksumRequiresExactAssetAndValidSHA256(t *testing.T) {
	const name = "govm_linux_amd64.tar.gz"
	sum := strings.Repeat("a1", 32)
	manifest := sum + "  " + name + ".extra\n" + strings.ToUpper(sum) + "  " + name + "\n"
	if got, err := archiveChecksum(strings.NewReader(manifest), name); err != nil || got != sum {
		t.Fatalf("checksum: %q, %v", got, err)
	}
	for _, invalid := range []string{"", "bad  " + name, sum + "  " + name + ".extra"} {
		if _, err := archiveChecksum(strings.NewReader(invalid), name); err == nil {
			t.Fatalf("accepted invalid manifest %q", invalid)
		}
	}
}
