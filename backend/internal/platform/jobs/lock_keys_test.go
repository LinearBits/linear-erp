package jobs

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Two jobs with one lock key keep each other from running: whichever starts
// second finds the lock taken and skips its turn without a word.
func TestEveryJobHasALockKeyOfItsOwn(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	key := regexp.MustCompile(`(\w+)\s+int64 = (0x6c62_6a6f_\w+)`)
	owner := map[string]string{}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range key.FindAllStringSubmatch(string(src), -1) {
			if other, taken := owner[m[2]]; taken {
				t.Errorf("%s and %s share the lock key %s", m[1], other, m[2])
			}
			owner[m[2]] = m[1]
		}
	}
	if len(owner) < 17 {
		t.Fatalf("found %d lock keys, want every job's: %v", len(owner), owner)
	}
}
