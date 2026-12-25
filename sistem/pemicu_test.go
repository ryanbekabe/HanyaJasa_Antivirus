package sistem

import (
	"strings"
	"testing"
)

const jadwalUji = `C:\Windows\system32\svchost.exe -k netsvcs -p -s Schedule`

func TestPemicuNyala(t *testing.T) {
	d := []Temuan{
		{Jenis: JenisTugas, Nama: `\Wps_interval`, Perintah: jalurWPS + ` /launchtask /start_from=interval`, Aktif: true, Bisa: true},
		{Jenis: JenisTugas, Nama: `\Wps_startup`, Perintah: `"` + jalurWPS + `"  /launchtask /start_from=startup`, Aktif: true, Bisa: true},
		{Jenis: JenisRegistri, Nama: "Wps", Perintah: `"` + jalurWPS + `"`, Aktif: true, Bisa: true},
		{Jenis: JenisTugas, Nama: `\Ganda`, Perintah: `a.exe ; ` + jalurWPS + ` /dua`, Aktif: true},
		{Jenis: JenisCOM, Nama: "A", Perintah: jalurWPS + ` /com`, Aktif: true},
		{Jenis: JenisCOM, Nama: "B", Perintah: jalurWPS + ` /com`, Aktif: true},
	}
	wps := func(arg string) LangkahAsal {
		return LangkahAsal{PID: 9, Nama: "wpscloudsvr.exe", Jalur: jalurWPS, Perintah: `"` + jalurWPS + `"` + arg}
	}
	jadwal := LangkahAsal{PID: 5, Nama: "svchost.exe", Perintah: jadwalUji}
	jelajah := LangkahAsal{PID: 6, Nama: "explorer.exe", Perintah: "explorer.exe"}
	for nama, k := range map[string]struct {
		r      []LangkahAsal
		pemicu string
		yakin  bool
	}{
		"tugas yang tepat":    {[]LangkahAsal{wps(" /launchtask /start_from=startup"), jadwal}, `Task Scheduler: \Wps_startup`, true},
		"lewat induk":         {[]LangkahAsal{wps(" /anak"), wps(" /launchtask /start_from=interval"), jadwal}, `Task Scheduler: \Wps_interval`, true},
		"perintah kedua":      {[]LangkahAsal{wps(" /dua"), jadwal}, `Task Scheduler: \Ganda`, true},
		"mungkin diklik":      {[]LangkahAsal{wps(""), jelajah}, "Registry: Wps", false},
		"induk tidak dikenal": {[]LangkahAsal{wps(" /launchtask /start_from=startup")}, `Task Scheduler: \Wps_startup`, false},
		"COM":                 {[]LangkahAsal{wps(" /com -Embedding"), {Nama: "svchost.exe", Perintah: "svchost.exe -k DcomLaunch -p"}}, "Ekstensi/COM: A atau Ekstensi/COM: B", false},
		"jenis tidak sesuai":  {[]LangkahAsal{wps(""), jadwal}, "", false},
		"program biasa":       {[]LangkahAsal{wps(" /launchtask /start_from=startup"), {Nama: "cmd.exe", Perintah: "cmd"}, jelajah}, "", false},
	} {
		h := HasilSumber{Temuan: d}
		h.Lengkapi([]ProsesJalan{AsalProses(k.r, "x")})
		if p := h.Riwayat[0]; p.Pemicu != k.pemicu || p.Yakin != k.yakin || p.Petunjuk == "" {
			t.Errorf("%s: %q %v %q", nama, p.Pemicu, p.Yakin, p.Petunjuk)
		}
	}
	h := HasilSumber{Temuan: d, Proses: []ProsesJalan{{PID: 9}}}
	if h.Lengkapi([]ProsesJalan{AsalProses([]LangkahAsal{wps("")}, "x")}); len(h.Riwayat) != 0 {
		t.Error("proses yang masih berjalan tampil dua kali")
	}
}

func TestSaranDanJangka(t *testing.T) {
	if s := saranTemuan(Temuan{Jenis: JenisTugas, Nama: `\X`, Aktif: true, Bisa: true}); !strings.Contains(s, "taskschd.msc") || !strings.Contains(s, `\X`) {
		t.Error(s)
	}
	if s := saranTemuan(Temuan{Jenis: JenisService, Aktif: true}); !strings.Contains(s, "dibiarkan") {
		t.Error(s)
	}
	for a, b := range map[string]string{"PT30M": "30 menit", "PT1H30M": "1 jam 30 menit", "P1D": "1 hari", "P1DT0H": "1 hari", "aneh": "aneh", "PT0S": "PT0S"} {
		if s := jangkaWaktu(a); s != b {
			t.Errorf("%s: %q", a, s)
		}
	}
}
