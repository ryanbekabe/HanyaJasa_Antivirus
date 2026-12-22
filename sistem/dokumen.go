package sistem

import (
	"os"
	"path/filepath"
	"strings"
)

// FolderDokumen mengembalikan folder dokumen pribadi yang diincar ransomware, termasuk yang dipindahkan
// ke OneDrive atau drive lain. Folder yang tidak ada tetap disebut.
func FolderDokumen() []string {
	var f []string
	if home, err := os.UserHomeDir(); err == nil {
		for _, n := range []string{"Desktop", "Documents", "Pictures", "Downloads"} {
			f = append(f, filepath.Join(home, n))
		}
	}
	v, _ := regBaca(`HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`)
	for _, x := range v {
		if x.Nama == "Desktop" || x.Nama == "Personal" || x.Nama == "My Pictures" {
			if j := filepath.Clean(LuaskanEnv(x.Data)); filepath.IsAbs(j) && !strings.HasPrefix(j, `\\`) { // folder jaringan dilewati
				f = append(f, j)
			}
		}
	}
	var o []string
	ada := map[string]bool{}
	for _, j := range f {
		if k := strings.ToLower(j); !ada[k] {
			ada[k] = true
			o = append(o, j)
		}
	}
	return o
}
