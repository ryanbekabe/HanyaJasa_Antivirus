package sistem

import (
	"os"
	"path/filepath"
	"strings"
)

// Pindahan adalah folder pribadi yang tidak lagi berada di tempat bawaannya, misalnya Desktop yang dicadangkan OneDrive.
type Pindahan struct{ Asal, Kini string }

// FolderPindahan membaca letak sebenarnya folder pribadi. Akun lain hanya terbaca selama sedang masuk.
func FolderPindahan() []Pindahan {
	var o []Pindahan
	for _, k := range kunciPengguna(`HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`) {
		n, _ := regBaca(k)
		for i := range n {
			n[i].Data = denganRumah(n[i].Data, k)
		}
		rumah := denganRumah("%USERPROFILE%", k)
		if rumah == "%USERPROFILE%" {
			if SemuaPengguna {
				continue // akunnya tidak dikenal
			}
			rumah, _ = os.UserHomeDir()
		}
		o = append(o, susunPindahan(rumah, n)...)
	}
	return o
}

var bawaanShell = map[string]string{"Desktop": "Desktop", "Personal": "Documents", "My Pictures": "Pictures",
	"{374DE290-123F-4565-9164-39C4925E467B}": "Downloads"}

func susunPindahan(rumah string, nilai []NilaiReg) []Pindahan {
	var o []Pindahan
	for _, x := range nilai {
		b, ok := bawaanShell[x.Nama]
		if !ok {
			continue
		}
		asal, kini := filepath.Join(rumah, b), filepath.Clean(LuaskanEnv(x.Data))
		if filepath.IsAbs(kini) && !strings.HasPrefix(kini, `\\`) && !strings.EqualFold(asal, kini) { // folder jaringan dilewati
			o = append(o, Pindahan{asal, kini})
		}
	}
	return o
}

// FolderDokumen mengembalikan folder dokumen pribadi yang diincar ransomware, termasuk yang dipindahkan
// ke OneDrive atau drive lain. Folder yang tidak ada tetap disebut.
func FolderDokumen() []string {
	var f []string
	for _, home := range rumah() {
		for _, n := range []string{"Desktop", "Documents", "Pictures", "Downloads"} {
			f = append(f, filepath.Join(home, n))
		}
	}
	for _, p := range FolderPindahan() {
		f = append(f, p.Kini)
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

// denganRumah mengganti %USERPROFILE% dengan folder pemilik kunci HKU; variabel milik proses ini adalah milik SYSTEM.
func denganRumah(s, kunci string) string {
	b := strings.SplitN(kunci, `\`, 3)
	if len(b) < 3 || b[0] != "HKU" {
		return s
	}
	for _, p := range DaftarProfil() {
		if p.SID == b[1] && len(s) >= 13 && strings.EqualFold(s[:13], "%USERPROFILE%") {
			return p.Folder + s[13:]
		}
	}
	return s
}
