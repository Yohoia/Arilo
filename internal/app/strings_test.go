package app

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"arilo/internal/l10n"
)

// TestStrings checks that every string the code asks for by its key is in
// the catalog, which keeps only the strings Arilo uses.
func TestStrings(t *testing.T) {
	re := regexp.MustCompile(`l10n\.[TF]\("([^"]+)"`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllSubmatch(b, -1) {
			// A key ending in "." is a prefix the code completes.
			if k := string(m[1]); k[len(k)-1] != '.' && !l10n.Has(k) {
				t.Errorf("%s: no string %q", f, k)
			}
		}
	}
}
