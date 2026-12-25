package sistem

import (
	"path/filepath"
	"strings"
)

// FolderDokumen mengembalikan folder dokumen pribadi yang diincar ransomware, termasuk yang dipindahkan
// ke OneDrive atau drive lain. Folder yang tidak ada tetap disebut.
func FolderDokumen() []string {
	var f []string
	for _, home := range rumah() {
		for _, n := range []string{"Desktop", "Documents", "Pictures", "Downloads"} {
			f = append(f, filepath.Join(home, n))
		}
	}
	const shell = `HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`
	var v []NilaiReg
	for _, k := range kunciPengguna(shell) {
		n, _ := regBaca(k)
		for i := range n {
			n[i].Data = denganRumah(n[i].Data, k)
		}
		v = append(v, n...)
	}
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
