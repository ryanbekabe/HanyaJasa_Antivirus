package sistem

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Dari daftar tempat yang BISA menyalakan sebuah program, bagian ini memilih yang BENAR-BENAR menyalakannya:
// baris perintah prosesnya sama dengan milik pemicu itu, dan induknya memang pelaksana jenis pemicu tersebut.

// LangkahAsal adalah satu proses dalam rantai asal-usul: dirinya, induknya, dan seterusnya.
type LangkahAsal struct {
	PID                   int
	Nama, Jalur, Perintah string
}

// AsalProses menyusun asal-usul satu proses dari rantai yang dicatat saat proses itu lahir.
func AsalProses(r []LangkahAsal, mulai string) ProsesJalan {
	h := ProsesJalan{Mulai: mulai, Rantai: []string{}}
	for i, x := range r {
		b := barisProses{I: x.PID, N: x.Nama, J: x.Jalur, C: x.Perintah}
		h.langkah = append(h.langkah, b)
		if i == 0 {
			h.PID, h.Nama, h.Jalur = x.PID, x.Nama, x.Jalur
			continue
		}
		h.Rantai = append(h.Rantai, fmt.Sprintf("%s (PID %d)", x.Nama, x.PID))
		if h.Petunjuk == "" && !strings.EqualFold(x.Nama, h.Nama) {
			h.Petunjuk = petunjukInduk(b)
		}
	}
	if len(r) < 2 {
		h.Petunjuk = "Program yang menyalakannya tidak diketahui."
	}
	return h
}

// Lengkapi menambahkan catatan penyalaan yang prosesnya sudah tidak ada, lalu mengisi pemicu setiap proses.
func (h *HasilSumber) Lengkapi(riwayat []ProsesJalan) {
	h.Riwayat = []ProsesJalan{}
	for _, p := range riwayat {
		if !slices.ContainsFunc(h.Proses, func(x ProsesJalan) bool { return x.PID == p.PID }) {
			h.Riwayat = append(h.Riwayat, p)
		}
	}
	for _, d := range [][]ProsesJalan{h.Proses, h.Riwayat} {
		for i := range d {
			d[i].Pemicu, d[i].Yakin = pemicuNyala(d[i].langkah, h.Temuan)
		}
	}
}

func rapikanPerintah(s string) string {
	s = strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(LuaskanEnv(s), `"`, ""))), " ")
	return strings.TrimSuffix(s, " -embedding") // ditambahkan Windows saat menyalakan lewat COM
}

// jenisInduk: pemicu apa saja yang dilaksanakan oleh proses induk itu. Kosong = induknya program biasa.
func jenisInduk(q barisProses) []string {
	c := strings.ToLower(q.C)
	switch strings.ToLower(q.N) {
	case "services.exe":
		return []string{JenisService}
	case "taskeng.exe":
		return []string{JenisTugas}
	case "svchost.exe":
		switch {
		case strings.Contains(c, "schedule"):
			return []string{JenisTugas}
		case strings.Contains(c, "dcomlaunch"):
			return []string{JenisCOM}
		}
		return []string{JenisTugas, JenisCOM}
	case "explorer.exe", "userinit.exe", "winlogon.exe", "runonce.exe":
		return []string{JenisRegistri, JenisFolder}
	case "wmiprvse.exe", "scrcons.exe":
		return []string{JenisWMI}
	}
	return nil
}

// pemicuNyala mencari pemicu dari proses itu sendiri, lalu dari induk-induknya. Yakin hanya bila satu-satunya yang
// cocok dan pelaksananya jelas; program yang diklik di Explorer tampak sama dengan yang dinyalakan Registry Run.
func pemicuNyala(r []barisProses, d []Temuan) (string, bool) {
	for i, x := range r {
		c := rapikanPerintah(x.C)
		if c == "" {
			continue
		}
		var jenis []string
		if i+1 < len(r) {
			if jenis = jenisInduk(r[i+1]); jenis == nil {
				continue // dinyalakan program biasa: pemicunya ada di atasnya
			}
		}
		var cocok []string
		for _, t := range d {
			if jenis != nil && !slices.Contains(jenis, t.Jenis) {
				continue
			}
			for _, p := range strings.Split(t.Perintah, " ; ") { // satu tugas bisa menjalankan beberapa program
				if n := t.Jenis + ": " + t.Nama; rapikanPerintah(p) == c && !slices.Contains(cocok, n) {
					cocok = append(cocok, n)
				}
			}
		}
		if len(cocok) > 0 {
			yakin := len(cocok) == 1 && jenis != nil && !slices.Contains(jenis, JenisRegistri)
			if len(cocok) > 3 {
				cocok = append(cocok[:3], "…")
			}
			return strings.Join(cocok, " atau "), yakin
		}
	}
	return "", false
}

// saranTemuan menjelaskan cara mengatasi satu pemicu, termasuk langkah manualnya di Windows.
func saranTemuan(t Temuan) string {
	if !t.Aktif {
		return "Sudah nonaktif, tidak perlu ditindak."
	}
	switch t.Jenis {
	case JenisTugas:
		if t.Bisa {
			return "Klik Nonaktifkan. Cara manual: tekan Win+R, ketik taskschd.msc, cari " + t.Nama + ", klik kanan, pilih Disable."
		}
		return "Bagian dari Windows, sebaiknya dibiarkan."
	case JenisService:
		if t.Bisa {
			return "Klik Nonaktifkan. Cara manual: tekan Win+R, ketik services.msc, buka " + t.Nama + ", ubah Startup type menjadi Disabled."
		}
		return "Bagian dari Windows, sebaiknya dibiarkan."
	case JenisFolder:
		return "Klik Hapus. Cara manual: buka Task Manager, tab Startup apps, lalu Disable."
	case JenisRegistri:
		if t.Bisa {
			return "Klik Hapus. Cara manual: buka Task Manager, tab Startup apps, lalu Disable."
		}
		return "Tidak bisa diubah dari sini. Bila Anda tidak mengenalnya, minta bantuan teknisi: salah mengubah bagian Registry ini bisa mengganggu Windows."
	case JenisCOM:
		return "Tidak menyala sendiri, hanya bila dipanggil program lain. Biasanya tidak perlu ditindak."
	case JenisWMI:
		return "Jarang dipakai program biasa. Pindai komputer dan minta bantuan teknisi bila Anda tidak mengenalnya."
	}
	return ""
}

var reJangka = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// jangkaWaktu mengubah PT1H30M menjadi "1 jam 30 menit".
func jangkaWaktu(s string) string {
	m := reJangka.FindStringSubmatch(s)
	var o []string
	for i, n := range []string{"hari", "jam", "menit", "detik"} {
		if m != nil && m[i+1] != "" && m[i+1] != "0" {
			o = append(o, m[i+1]+" "+n)
		}
	}
	if len(o) == 0 {
		return s
	}
	return strings.Join(o, " ")
}
