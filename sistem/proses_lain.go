//go:build !windows

package sistem

import (
	"os"
	"path/filepath"
	"strings"
)

// ProgramBerjalan mengembalikan jalur program yang sedang berjalan, tanpa duplikat.
func ProgramBerjalan() ([]string, error) {
	m, err := filepath.Glob("/proc/[0-9]*/exe")
	var o []string
	sudah := map[string]bool{}
	for _, x := range m {
		if j, e := os.Readlink(x); e == nil && !sudah[j] && !strings.HasSuffix(j, " (deleted)") {
			sudah[j] = true
			o = append(o, j)
		}
	}
	return o, err
}
