package sistem

import "testing"

func TestSusunProfil(t *testing.T) {
	const k = `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\`
	d := susunProfil([]NilaiReg{
		{Kunci: k + "S-1-5-18", Nama: "ProfileImagePath", Data: `C:\WINDOWS\system32\config\systemprofile`},
		{Kunci: k + "S-1-5-21-1-2-3-1001", Nama: "ProfileImagePath", Data: "/home/ani"},
		{Kunci: k + "S-1-5-21-1-2-3-1001", Nama: "Flags", Data: "0"},
		{Kunci: k + "S-1-5-21-1-2-3-1002.bak", Nama: "ProfileImagePath", Data: "/home/rusak"},
		{Kunci: k + "S-1-12-1-7-8", Nama: "ProfileImagePath", Data: "/home/budi"},
	})
	if len(d) != 2 || d[0].SID != "S-1-5-21-1-2-3-1001" || d[1].SID != "S-1-12-1-7-8" {
		t.Errorf("%+v", d)
	}
}
