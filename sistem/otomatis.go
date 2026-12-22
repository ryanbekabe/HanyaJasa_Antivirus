package sistem

import (
	"regexp"
	"runtime"
	"strings"
)

// Penjalan skrip: berkas milik Windows (atau Python/Java) yang menjalankan program lain dari argumennya.
var rePenjalan = regexp.MustCompile(`(?i)^(powershell|pwsh|cmd|wscript|cscript|mshta|rundll32|regsvr32|conhost|pythonw?|py|pyw|javaw?|node)(\.exe)?$`)
var reDituju = regexp.MustCompile(`(?i)[a-z]:\\[^"'<>|*?;]+?\.(exe|com|bat|cmd|ps1|vbs|vbe|js|jse|wsf|hta|scr|dll|py|pyw|jar)\b`)

func namaBerkas(j string) string { return j[strings.LastIndexAny(j, `\/`)+1:] }

// ProgramDituju mengambil program yang sebenarnya dijalankan. Untuk "powershell.exe C:\x\a.bat"
// hasilnya C:\x\a.bat, bukan powershell.exe.
func ProgramDituju(cmd string) (program string, skrip bool) {
	p := JalurProgram(cmd)
	if !rePenjalan.MatchString(namaBerkas(p)) {
		return p, false
	}
	luas := LuaskanEnv(cmd)
	if i := strings.Index(luas, p); i >= 0 {
		luas = luas[i+len(p):]
	}
	if m := reDituju.FindString(luas); m != "" {
		return m, true
	}
	return p, true
}

// milikWindows: program berada di folder inti Windows. Folder seperti C:\Windows\Temp tidak dihitung.
func milikWindows(perintah string) bool {
	p := strings.ToLower(LuaskanEnv(strings.TrimLeft(perintah, `"\? `)))
	for _, a := range []string{`%systemroot%\`, `%windir%\`, `systemroot\`, `c:\windows\`, strings.ToLower(LuaskanEnv("%SystemRoot%")) + `\`} {
		p = strings.TrimPrefix(p, a)
	}
	for _, d := range []string{`system32\`, `syswow64\`, `microsoft.net\`, `servicing\`, `winsxs\`, `systemapps\`, `immersivecontrolpanel\`} {
		if strings.HasPrefix(p, d) {
			return true
		}
	}
	return false
}

func lewatSkrip(perintah string) bool {
	n := strings.ToLower(strings.TrimSuffix(strings.ToLower(namaBerkas(JalurProgram(perintah))), ".exe"))
	return n == "powershell" || n == "pwsh" || n == "cmd" || n == "wscript" || n == "cscript" || n == "mshta"
}

// tugasWindows: tugas bawaan Windows. Nama folder saja tidak cukup, karena malware
// bisa menaruh tugasnya di \Microsoft\Windows\.
func tugasWindows(j TugasJadwal) bool {
	if !strings.HasPrefix(strings.ToLower(j.Nama), `\microsoft\windows\`) || lewatSkrip(j.Perintah) {
		return false
	}
	return milikWindows(j.Perintah) || !strings.Contains(j.Perintah, `\`)
}

func serviceWindows(perintah string) bool { return milikWindows(perintah) && !lewatSkrip(perintah) }

// Pertahanan bawaan tidak boleh dimatikan dari dasbor.
func pertahanan(perintah string) bool {
	return strings.Contains(strings.ToLower(perintah), `\windows defender`)
}

func temuanTugas(j TugasJadwal) Temuan {
	t := Temuan{Jenis: JenisTugas, Lokasi: "Task Scheduler", Nama: j.Nama, Perintah: j.Perintah, Aktif: j.Aktif, Status: strings.Join(j.Pemicu, ", ")}
	if t.Status == "" {
		t.Status = "hanya bila dipanggil program lain"
	}
	if !j.Aktif {
		t.Status = "nonaktif"
	}
	t.Bisa = j.Aktif && !tugasWindows(j) && !pertahanan(j.Perintah)
	return t
}

func temuanService(nama, perintah string) Temuan {
	t := Temuan{Jenis: JenisService, Lokasi: kunciS + `\` + nama, Nama: nama, Perintah: perintah, ButuhHak: true}
	t.Status, t.Aktif = statusService(t.Lokasi)
	t.Bisa = t.Aktif && !serviceWindows(perintah) && !pertahanan(perintah)
	return t
}

func namaService(kunci string) (nama, sisa string) {
	i := strings.Index(strings.ToLower(kunci), `\services\`)
	if i < 0 {
		return "", ""
	}
	nama, sisa, _ = strings.Cut(kunci[i+len(`\services\`):], `\`)
	return nama, sisa
}

// DaftarOtomatis mengumpulkan semua program yang berjalan otomatis: registri Run, folder Startup,
// serta tugas terjadwal & service yang bukan bawaan Windows.
func DaftarOtomatis() (semua []Temuan, galat []string) {
	if runtime.GOOS != "windows" {
		return nil, nil
	}
	for _, e := range DaftarStartup() {
		t := Temuan{Jenis: JenisFolder, Lokasi: e.Sumber, Nama: e.Nama, Perintah: e.Perintah, Pintasan: e.Pintasan, Status: "saat login", Aktif: true, Bisa: true, Menghapus: true}
		if strings.HasPrefix(e.Sumber, "HK") {
			t.Jenis, t.ButuhHak = JenisRegistri, strings.HasPrefix(e.Sumber, "HKLM")
		}
		if dimatikan(e.Sumber, e.Nama) {
			t.Aktif, t.Status = false, "dimatikan lewat Task Manager"
		}
		semua = append(semua, t)
	}

	if out, err := xmlTugas(); err != nil {
		galat = append(galat, "Task Scheduler tidak bisa dibaca: "+err.Error())
	} else {
		for _, j := range BacaTugas(out) {
			// tanpa pemicu = tidak pernah berjalan sendiri
			if j.Perintah != "" && len(j.Pemicu) > 0 && !tugasWindows(j) {
				semua = append(semua, temuanTugas(j))
			}
		}
	}

	driver := map[string]bool{}
	jalur := map[string][]NilaiReg{}
	if err := regTelusuri(kunciS, func(v NilaiReg) {
		n, sisa := namaService(v.Kunci)
		switch l := strings.ToLower(v.Nama); {
		case l == "type" && sisa == "" && (v.Data == "0x1" || v.Data == "0x2" || v.Data == "0x8"):
			driver[n] = true
		case l == "imagepath" || l == "servicedll":
			jalur[l] = append(jalur[l], v)
		}
	}); err != nil {
		galat = append(galat, "Daftar service tidak bisa dibaca: "+err.Error())
	}
	sudah := map[string]bool{}
	for _, nilai := range []string{"imagepath", "servicedll"} {
		for _, v := range jalur[nilai] {
			n, _ := namaService(v.Kunci)
			if n == "" || driver[n] || sudah[n] || v.Data == "" || serviceWindows(v.Data) {
				continue
			}
			sudah[n] = true
			if t := temuanService(n, v.Data); t.Status != statusManual {
				semua = append(semua, t)
			}
		}
	}
	return semua, galat
}
