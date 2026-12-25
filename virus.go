package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// Penghentian virus yang sedang berjalan. Berbahaya: semua prosesnya dan keturunannya dibekukan dulu (agar tidak saling
// menghidupkan), dimatikan, lalu berkasnya dikarantina. Mencurigakan: hanya dibekukan, pengguna yang memutuskan.

// basmiSistem membungkus bagian Windows agar alurnya bisa diuji di sistem lain. Membekukan dan mematikan memakai lacak.
var basmiSistem = struct {
	daftar     func() ([]sistem.Proses, error)
	hapusNanti func(string) error
	otomatis   func() ([]sistem.Temuan, []string)
}{sistem.DaftarProses, sistem.HapusSaatNyala, sistem.DaftarOtomatis}

const (
	virusGagal    = "gagal dimatikan"
	maksVirus     = 30
	maksProsesTin = 60
	jedaKabar     = 10 * time.Minute // virus yang terus muncul tidak dikabarkan tiap putaran
)

// ProsesVirus adalah satu proses yang ditindak.
type ProsesVirus struct {
	PID    int    `json:"pid"`
	Mulai  int64  `json:"mulai,string"`
	Nama   string `json:"nama"`
	Jalur  string `json:"jalur"`
	Anak   bool   `json:"anak"`
	Status string `json:"status"`
	Ket    string `json:"ket"`
}

// TindakanVirus adalah satu program yang terdeteksi saat berjalan.
type TindakanVirus struct {
	ID        int             `json:"id"`
	Waktu     string          `json:"waktu"`
	Nama      string          `json:"nama"`
	Jalur     string          `json:"jalur"`
	SHA256    string          `json:"sha256"`
	Tingkat   string          `json:"tingkat"`
	Ancaman   string          `json:"ancaman"`
	Status    string          `json:"status"`
	Ket       string          `json:"ket"`
	Karantina string          `json:"karantina,omitempty"`
	Kali      int             `json:"kali"`
	Proses    []ProsesVirus   `json:"proses"`
	Startup   []sistem.Temuan `json:"startup"`
	Perilaku  string          `json:"perilaku,omitempty"` // terisi bila yang terdeteksi perilakunya, bukan berkasnya
	Kunci     string          `json:"kunci,omitempty"`    // yang disimpan bila pengguna mengizinkan
	Rantai    []string        `json:"rantai,omitempty"`   // proses itu, induknya, dan seterusnya
	kabar     time.Time
}

type keadaanVirus struct {
	kerja   sync.Mutex // satu penindakan dalam satu waktu
	mu      sync.Mutex
	d       []*TindakanVirus // terbaru di depan
	latar   sync.WaitGroup   // pencarian startup yang masih berjalan
	ditutup map[string]bool  // proses yang catatannya ditutup pengguna selagi masih berjalan (Mode Pantau Saja)
}

func (l *Layanan) berkasVirus() string { return filepath.Join(l.dir, "virus-aktif.json") }

// muatVirus: proses yang dibekukan tetap beku walau aplikasi dimulai ulang, jadi catatannya harus bertahan.
func (l *Layanan) muatVirus() {
	b, err := os.ReadFile(l.berkasVirus())
	if err != nil {
		return
	}
	var d []*TindakanVirus
	if json.Unmarshal(b, &d) == nil {
		l.virus.d = slices.DeleteFunc(d, func(t *TindakanVirus) bool { return t == nil })
	}
}

// simpanVirus dipanggil dengan mu terkunci.
func (l *Layanan) simpanVirus() {
	d := &l.virus.d
	for i := len(*d) - 1; i >= 0 && len(*d) > maksVirus; i-- {
		if (*d)[i].Status != pelakuBeku { // yang menunggu keputusan tidak boleh hilang
			*d = slices.Delete(*d, i, i+1)
		}
	}
	b, _ := json.MarshalIndent(*d, "", " ")
	if os.WriteFile(l.berkasVirus()+".tmp", b, 0o600) == nil {
		os.Rename(l.berkasVirus()+".tmp", l.berkasVirus())
	}
}

func (t *TindakanVirus) salin() TindakanVirus {
	s := *t
	s.Proses = append([]ProsesVirus{}, t.Proses...)
	s.Startup = append([]sistem.Temuan{}, t.Startup...)
	return s
}

func (l *Layanan) daftarVirus() []TindakanVirus {
	l.virus.mu.Lock()
	defer l.virus.mu.Unlock()
	o := []TindakanVirus{}
	for _, t := range l.virus.d {
		o = append(o, t.salin())
	}
	return o
}

// ambilVirus menyalin catatan yang cocok; nil bila tidak ada.
func (l *Layanan) ambilVirus(cocok func(*TindakanVirus) bool) *TindakanVirus {
	l.virus.mu.Lock()
	defer l.virus.mu.Unlock()
	for _, t := range l.virus.d {
		if cocok(t) {
			s := t.salin()
			return &s
		}
	}
	return nil
}

// taruhVirus menyimpan catatan baru (ID 0) atau yang diubah.
func (l *Layanan) taruhVirus(t *TindakanVirus) {
	l.virus.mu.Lock()
	defer l.virus.mu.Unlock()
	s := t.salin()
	if t.ID == 0 {
		for _, x := range l.virus.d {
			t.ID = max(t.ID, x.ID)
		}
		t.ID++
		s.ID = t.ID
		l.virus.d = append([]*TindakanVirus{&s}, l.virus.d...)
	} else if i := slices.IndexFunc(l.virus.d, func(x *TindakanVirus) bool { return x.ID == t.ID }); i >= 0 {
		l.virus.d[i] = &s
	}
	l.simpanVirus()
}

// karantinaSendiri: pengaturan pengguna mengizinkan tindakan tanpa bertanya untuk tingkat ini.
func karantinaSendiri(k Konfigurasi, tingkat string) bool {
	return tingkat == mesin.Berbahaya && k.KarantinaOtomatis || tingkat == mesin.Mencurigakan && k.KarantinaMencurigakan
}

// virusBerjalan dipanggil tiap putaran untuk setiap program berjalan yang terdeteksi. baru = pertama kali terdeteksi.
func (l *Layanan) virusBerjalan(h mesin.Hasil, baru bool) {
	asli := l.kfg.Ambil()
	if asli.PantauSaja && !sistem.MilikWindows(h.Jalur) && l.laporVirus(h) {
		return
	}
	k := asli.tindakan()
	if k.MatikanVirus && !sistem.MilikWindows(h.Jalur) {
		if karantinaSendiri(k, h.Tingkat) {
			if l.basmi(h, "program berjalan", false) != nil {
				return
			}
		} else if l.bekukanTanya(h) {
			return
		}
	}
	if !baru {
		return
	}
	l.kabariPusat(sumberProgram, h.Tingkat, h.Ancaman, tindakLapor)
	l.catat("ancaman", "[program berjalan] %s %s: %s — belum ditindak (periksa di dasbor)", h.Tingkat, h.Ancaman, h.Jalur)
	l.ancamanBaru.Store(true)
	sistem.Notifikasi("Program "+h.Tingkat+" sedang berjalan", fmt.Sprintf("%s\n%s\nPeriksa di menu Program Berjalan.", h.Ancaman, filepath.Base(h.Jalur)), true)
}

func (l *Layanan) catatanVirus(h mesin.Hasil) *TindakanVirus {
	t := l.ambilVirus(func(t *TindakanVirus) bool {
		return t.SHA256 == h.SHA256 && samaJalur(t.Jalur, h.Jalur) && t.Status != pelakuLanjut
	})
	if t == nil {
		t = &TindakanVirus{Nama: filepath.Base(h.Jalur), Jalur: h.Jalur, SHA256: h.SHA256}
	}
	t.Tingkat, t.Ancaman = h.Tingkat, h.Ancaman
	return t
}

// bekukanPohon membekukan proses yang belum tercatat, berulang sampai tidak ada proses baru yang sempat dilahirkan.
// Hasil keduanya: jumlah proses yang baru ditemukan.
func (l *Layanan) bekukanPohon(t *TindakanVirus, keturunan bool) (int, error) {
	baru := 0
	for putaran := 0; putaran < 5; putaran++ {
		semua, err := basmiSistem.daftar()
		if err != nil {
			return baru, err
		}
		beku := false
		for _, p := range sistem.PohonProses(semua, t.Jalur, keturunan, l.exe) {
			// membekukan dua kali membuat proses butuh dilanjutkan dua kali
			if slices.ContainsFunc(t.Proses, func(x ProsesVirus) bool { return x.PID == p.PID && x.Mulai == p.Mulai }) {
				continue
			}
			x := ProsesVirus{PID: p.PID, Mulai: p.Mulai, Jalur: p.Jalur, Nama: filepath.Base(strings.ReplaceAll(p.Jalur, `\`, "/")), Anak: p.Anak, Status: pelakuBeku}
			switch _, err := lacak.bekukan(p.PID, p.Jalur, time.Unix(0, p.Mulai)); {
			case errors.Is(err, sistem.ErrProsesBerakhir):
				continue
			case err != nil:
				x.Status, x.Ket = pelakuJalan, "gagal dibekukan: "+err.Error()
			default:
				beku = true
			}
			t.Proses = append(t.Proses, x)
			baru++
		}
		if !beku {
			break
		}
	}
	return baru, nil
}

func (t *TindakanVirus) hitung(status ...string) (n int) {
	for _, p := range t.Proses {
		if slices.Contains(status, p.Status) {
			n++
		}
	}
	return n
}

// buangSelesai membuang proses yang sudah tidak ada dan yang gagal ditindak (agar dicoba lagi).
func (t *TindakanVirus) buangSelesai() {
	t.Proses = slices.DeleteFunc(t.Proses, func(p ProsesVirus) bool { return p.Status != pelakuBeku })
}

// basmi mematikan semua proses dari berkas itu dan mengarantina berkasnya. Hasilnya nil bila tidak ditangani di sini:
// fitur mati, berkas milik Windows, atau (hanyaBilaAktif) tidak ada proses yang memakainya.
func (l *Layanan) basmi(h mesin.Hasil, sumber string, hanyaBilaAktif bool) *TindakanVirus {
	if !l.kfg.Ambil().tindakan().MatikanVirus || sistem.MilikWindows(h.Jalur) {
		return nil
	}
	l.virus.kerja.Lock()
	defer l.virus.kerja.Unlock()
	semua, err := basmiSistem.daftar()
	if err != nil || hanyaBilaAktif && len(sistem.PohonProses(semua, h.Jalur, false, l.exe)) == 0 {
		return nil
	}
	return l.basmiKunci(l.catatanVirus(h), sumber)
}

func (l *Layanan) basmiKunci(t *TindakanVirus, sumber string) *TindakanVirus {
	semula := t.Status
	t.buangSelesai()
	for putaran := 0; putaran < 3; putaran++ {
		n, err := l.bekukanPohon(t, true)
		if err != nil || putaran > 0 && n == 0 {
			break
		}
		for i := range t.Proses {
			p := &t.Proses[i]
			if p.Status == pelakuMati || p.Status == pelakuBerakhir {
				continue
			}
			switch err := lacak.matikan(p.PID, p.Jalur, p.Mulai); {
			case err == nil:
				p.Status, p.Ket = pelakuMati, ""
			case errors.Is(err, sistem.ErrProsesBerakhir):
				p.Status, p.Ket = pelakuBerakhir, ""
			default:
				p.Ket = "gagal dimatikan: " + err.Error()
			}
		}
		if len(t.Proses) > maksProsesTin { // virus yang terus beranak
			break
		}
	}
	sisa := t.hitung(pelakuBeku, pelakuJalan)
	var nanti bool
	var it mesin.ItemKarantina
	var err error
	berkas := ""
	if x, e := l.karantina.Cari(t.Karantina); e == nil && x.SHA256 == t.SHA256 { // salinannya sudah ada: jangan menumpuk tiap putaran
		it = x
		if err = mesin.HapusTerperiksa(t.Jalur, t.SHA256); err != nil && !os.IsNotExist(err) {
			time.Sleep(400 * time.Millisecond)
			if err = mesin.HapusTerperiksa(t.Jalur, t.SHA256); err != nil && !os.IsNotExist(err) && !mesin.Ketat {
				nanti, err = true, basmiSistem.hapusNanti(mesin.JalurMentah(t.Jalur))
			}
		}
	} else {
		it, nanti, err = l.karantinaSetelahMati(t.Jalur, t.Ancaman, t.SHA256)
	}
	switch {
	case err == nil && nanti:
		t.Karantina, berkas = it.ID, "berkasnya disalin ke karantina dan dihapus saat komputer dinyalakan ulang"
	case err == nil:
		t.Karantina, berkas = it.ID, "berkasnya dikarantina"
	case os.IsNotExist(err):
		berkas = "berkasnya sudah tidak ada"
	default:
		berkas = "berkasnya GAGAL dikarantina: " + err.Error()
	}
	t.Status, t.Ket = pelakuMati, fmt.Sprintf("%d proses dimatikan, %s", t.hitung(pelakuMati), berkas)
	if sisa > 0 {
		t.Status = virusGagal
		t.Ket = fmt.Sprintf("%d proses belum bisa dimatikan (%d di antaranya dibekukan), %s. Nyalakan ulang komputer lalu pindai lagi", sisa, t.hitung(pelakuBeku), berkas)
	}
	l.kabarkanVirus(t, sumber, semula != t.Status)
	if semula != t.Status || t.hitung(pelakuMati) > 0 {
		l.cariStartupVirus(t.ID, t.Jalur)
	}
	return t
}

// karantinaSetelahMati menunggu Windows melepas berkas program yang prosesnya baru berhenti. nanti = berkas asli baru
// terhapus saat komputer dinyalakan ulang.
func (l *Layanan) karantinaSetelahMati(jalur, ancaman, sha string) (it mesin.ItemKarantina, nanti bool, err error) {
	for n := 0; n < 5; n++ {
		if it, err = l.karantina.Masukkan(jalur, ancaman, sha); err == nil || os.IsNotExist(err) {
			return it, false, err
		}
		time.Sleep(400 * time.Millisecond)
	}
	if mesin.Ketat { // Windows menghapus menurut nama saat menyala, tanpa memeriksa isinya; dicoba lagi di putaran berikutnya
		return it, false, err
	}
	it, err = l.karantina.MasukkanLalu(jalur, ancaman, sha, func(j string) error { nanti = true; return basmiSistem.hapusNanti(j) })
	return it, nanti && err == nil, err
}

// bekukanTanya membekukan program Mencurigakan sampai pengguna memutuskan. false = tidak bisa ditangani di sini.
func (l *Layanan) bekukanTanya(h mesin.Hasil) bool {
	l.virus.kerja.Lock()
	defer l.virus.kerja.Unlock()
	t := l.catatanVirus(h)
	semula, lama := t.Status, len(t.Proses)
	t.buangSelesai()
	n, err := l.bekukanPohon(t, false)
	if err != nil {
		return false
	}
	if n == 0 && len(t.Proses) == lama {
		return true // sudah menunggu keputusan, atau prosesnya baru saja selesai
	}
	switch {
	case t.hitung(pelakuBeku) > 0:
		t.Status, t.Ket = pelakuBeku, "Menunggu keputusan Anda. Selama dibekukan, program ini tidak bisa melakukan apa pun."
	case t.hitung(pelakuJalan) > 0:
		t.Status, t.Ket = pelakuJalan, "Tidak bisa dibekukan. Pilih Matikan & karantina bila Anda tidak mengenalnya."
	default:
		return true
	}
	l.kabarkanVirus(t, "program berjalan", semula != t.Status)
	return true
}

// kabarkanVirus menyimpan, mencatat, dan memberi tahu pengguna; yang berulang dikabarkan paling sering tiap jedaKabar.
func (l *Layanan) kabarkanVirus(t *TindakanVirus, sumber string, berubah bool) {
	if t.Kali == 0 || t.Status == pelakuBeku || t.hitung(pelakuMati) > 0 {
		t.Kali++
	}
	t.Waktu = time.Now().Format(formatWaktu)
	kabari := berubah || time.Since(t.kabar) > jedaKabar
	if kabari {
		t.kabar = time.Now()
	}
	l.taruhVirus(t)
	if !kabari {
		return
	}
	l.kabariPusat(sumberProgram, t.Tingkat, t.Ancaman, tindakanVirus(t))
	l.catat("ancaman", "[%s] %s %s: %s — %s. %s", sumber, t.Tingkat, t.Ancaman, t.Jalur, t.Status, t.Ket)
	l.ancamanBaru.Store(true)
	judulNya := "Virus aktif dihentikan"
	switch {
	case t.Perilaku != "" && t.Status == pelakuBeku:
		judulNya = "Perilaku berbahaya dibekukan"
	case t.Perilaku != "":
		judulNya = "Perilaku mencurigakan terdeteksi"
	case t.Status == pelakuJalan && l.kfg.Ambil().PantauSaja:
		judulNya = "Ancaman sedang berjalan"
	case t.Status == pelakuBeku:
		judulNya = "Program mencurigakan dibekukan"
	case t.Status == virusGagal || t.Status == pelakuJalan:
		judulNya = "Virus aktif belum bisa dihentikan"
	}
	sistem.Notifikasi(judulNya, fmt.Sprintf("%s\n%s\n%s", t.Ancaman, t.Nama, t.Ket), true)
}

// cariStartupVirus mencari, di latar, entri yang akan menjalankan virus itu lagi; pengguna yang memutuskan mematikannya.
func (l *Layanan) cariStartupVirus(id int, jalur string) {
	cari := basmiSistem.otomatis
	l.virus.latar.Add(1)
	go func() {
		defer l.virus.latar.Done()
		semua, _ := cari()
		l.pasangStartupVirus(id, jalur, semua)
	}()
}

func (l *Layanan) pasangStartupVirus(id int, jalur string, semua []sistem.Temuan) {
	d := []sistem.Temuan{}
	for _, x := range semua {
		if p, _ := sistem.ProgramDituju(x.Perintah); x.Aktif && x.Bisa && p != "" && samaJalur(p, jalur) {
			d = append(d, x)
		}
	}
	l.ingatTemuan(d)
	l.virus.mu.Lock()
	defer l.virus.mu.Unlock()
	for _, t := range l.virus.d {
		if t.ID == id {
			t.Startup = d
			l.simpanVirus()
		}
	}
}

// segarkanVirus menandai proses beku yang sudah tidak ada (komputer dinyalakan ulang, atau diakhiri lewat Task Manager).
func (l *Layanan) segarkanVirus() {
	l.virus.kerja.Lock()
	defer l.virus.kerja.Unlock()
	menunggu := func(t *TindakanVirus) bool {
		return t.hitung(pelakuBeku) > 0 || (t.Perilaku != "" || t.Status == pelakuJalan) && t.hitung(pelakuJalan) > 0
	}
	if l.ambilVirus(menunggu) == nil {
		return
	}
	semua, err := basmiSistem.daftar()
	if err != nil {
		return
	}
	for _, s := range l.daftarVirus() {
		if !menunggu(&s) {
			continue
		}
		berubah := false
		for i := range s.Proses {
			p := &s.Proses[i]
			if (p.Status == pelakuBeku || p.Status == pelakuJalan) && !slices.ContainsFunc(semua, func(x sistem.Proses) bool { return x.PID == p.PID && x.Mulai == p.Mulai }) {
				p.Status, berubah = pelakuBerakhir, true
			}
		}
		if s.hitung(pelakuBeku, pelakuJalan) == 0 {
			s.Status, s.Ket = pelakuBerakhir, "Prosesnya sudah tidak berjalan, tetapi berkasnya mungkin masih ada."
			if s.Perilaku != "" {
				s.Ket = "Prosesnya sudah tidak berjalan. Pindai komputer bila Anda tidak mengenal kegiatannya."
			}
		}
		if berubah {
			l.taruhVirus(&s)
		}
	}
}

// lanjutkanBeku menjalankan lagi semua proses beku pada catatan itu.
func lanjutkanBeku(t *TindakanVirus) error {
	var g []error
	for i := range t.Proses {
		p := &t.Proses[i]
		if p.Status != pelakuBeku {
			continue
		}
		switch err := lacak.lanjutkan(p.PID, p.Jalur, p.Mulai); {
		case err == nil:
			p.Status = pelakuLanjut
		case errors.Is(err, sistem.ErrProsesBerakhir):
			p.Status = pelakuBerakhir
		default:
			g = append(g, fmt.Errorf("%s (PID %d): %w", p.Nama, p.PID, err))
		}
	}
	return errors.Join(g...)
}

// lepasVirusBeku dipakai saat aplikasi dicopot: tidak ada lagi yang bisa melanjutkan proses yang masih menunggu keputusan.
func (l *Layanan) lepasVirusBeku() {
	l.virus.kerja.Lock()
	defer l.virus.kerja.Unlock()
	for _, t := range l.daftarVirus() {
		if t.Status == pelakuBeku {
			lanjutkanBeku(&t)
			t.Status, t.Ket = pelakuLanjut, "Dilanjutkan karena HanyaJasa Antivirus dicopot."
			l.taruhVirus(&t)
		}
	}
}

// tindakVirus menjalankan pilihan pengguna di dasbor.
func (l *Layanan) tindakVirus(id int, aksi string) (string, error) {
	l.virus.kerja.Lock()
	defer l.virus.kerja.Unlock()
	t := l.ambilVirus(func(t *TindakanVirus) bool { return t.ID == id })
	if t == nil {
		return "", errors.New("catatan itu sudah tidak ada; muat ulang halaman")
	}
	if t.Perilaku != "" && aksi != "tutup" {
		return l.tindakPerilaku(t, aksi)
	}
	switch aksi {
	case "matikan":
		if t.Status == pelakuMati {
			return "", errors.New("program itu sudah dimatikan")
		}
		if sistem.MilikWindows(t.Jalur) {
			return "", errors.New("program milik Windows tidak bisa dihentikan dari sini")
		}
		// berkas di jalur itu bisa saja sudah diganti program lain sejak terdeteksi
		if s, err := mesin.HashBerkas(t.Jalur); err == nil && !strings.EqualFold(s, t.SHA256) {
			return "", errors.New("berkasnya sudah berubah sejak terdeteksi; pindai lagi")
		}
		l.basmiKunci(t, "pilihan pengguna")
		return t.Nama + ": " + t.Ket, nil
	case "lanjut":
		if t.Status != pelakuBeku && t.Status != pelakuJalan {
			return "", errors.New("program itu tidak sedang berjalan atau dibekukan")
		}
		// diizinkan lebih dulu, agar putaran berikutnya tidak membekukannya lagi
		if err := l.kfg.Ubah(func(k *Konfigurasi) {
			if !slices.Contains(k.HashDiizinkan, t.SHA256) {
				k.HashDiizinkan = append(k.HashDiizinkan, t.SHA256)
			}
		}); err != nil {
			return "", err
		}
		l.program.mu.Lock()
		l.muatProgram()
		l.program.ciri = map[string]ciriBerkas{} // dipindai ulang dengan izin yang baru
		if c := l.program.d[t.SHA256]; c != nil {
			c.Tingkat, c.Ancaman = mesin.Bersih, ""
		}
		l.program.mu.Unlock()
		err := lanjutkanBeku(t)
		if err == nil {
			for i := range t.Proses {
				if t.Proses[i].Status == pelakuJalan {
					t.Proses[i].Status = pelakuDiizinkan
				}
			}
			t.Status, t.Ket = pelakuLanjut, "Diizinkan pengguna; berkas dengan isi yang sama tidak dianggap ancaman lagi."
		}
		l.taruhVirus(t)
		l.catat("info", "Program yang terdeteksi diizinkan pengguna: %s", t.Jalur)
		if err != nil {
			return "", fmt.Errorf("sebagian gagal dilanjutkan: %w", err)
		}
		return t.Nama + " dilanjutkan.", nil
	case "startup":
		l.cariStartupVirus(t.ID, t.Jalur)
		return "", nil
	case "tutup":
		if t.hitung(pelakuBeku) > 0 {
			return "", errors.New("masih ada proses yang dibekukan; pilih dulu Matikan atau Lanjutkan")
		}
		l.virus.mu.Lock()
		defer l.virus.mu.Unlock()
		if l.virus.ditutup == nil {
			l.virus.ditutup = map[string]bool{}
		}
		for _, p := range t.Proses {
			if p.Status == pelakuJalan {
				l.virus.ditutup[kunciProses(p)] = true
			}
		}
		l.virus.d = slices.DeleteFunc(l.virus.d, func(x *TindakanVirus) bool { return x.ID == id })
		l.simpanVirus()
		return "Catatan ditutup.", nil
	}
	return "", errors.New("aksi tidak dikenal")
}
