package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"hanyajasa/antivirus/sistem"
)

// Service tidak punya layar. Ikon di dekat jam dijalankan sebagai program kecil di setiap akun yang masuk, tanpa hak
// admin, dan menanyakan keadaan serta pemberitahuan baru ke service.

// Kabar adalah satu pemberitahuan untuk ditampilkan ikon.
type Kabar struct {
	No      int64  `json:"no"`
	Judul   string `json:"judul"`
	Pesan   string `json:"pesan"`
	Penting bool   `json:"penting"`
	Kotak   bool   `json:"kotak"` // kotak pesan di depan semua jendela
}

type jawabBaki struct {
	Jalan    int64        `json:"jalan"` // pengenal penyalaan service ini
	Warna    sistem.Warna `json:"warna"`
	Ket      string       `json:"ket"`
	Memindai bool         `json:"memindai"`
	No       int64        `json:"no"` // kabar terakhir
	Kabar    []Kabar      `json:"kabar"`
}

const (
	maksKabar  = 50
	jedaBaki   = 2 * time.Second
	bakiHilang = 15 * time.Second // ikon yang tidak bertanya selama ini dianggap tidak ada
	bakiUlang  = time.Minute
)

var serviceJalan = time.Now().UnixNano()

type keadaanBaki struct {
	mu      sync.Mutex
	no      int64
	kabar   []Kabar
	dilihat map[uint32]time.Time // sesi -> terakhir bertanya
	dicoba  map[uint32]time.Time // sesi -> terakhir dinyalakan
}

// kabarkan menampung pemberitahuan sampai diambil ikon.
func (l *Layanan) kabarkan(judul, pesan string, penting, kotak bool) {
	b := &l.baki
	b.mu.Lock()
	defer b.mu.Unlock()
	b.no = max(b.no+1, time.Now().UnixMilli()) // tetap naik walau service dimulai ulang
	b.kabar = append(b.kabar, Kabar{b.no, judul, pesan, penting, kotak})
	if len(b.kabar) > maksKabar {
		b.kabar = b.kabar[len(b.kabar)-maksKabar:]
	}
}

// kabarSejak mengembalikan kabar yang lebih baru dari no. Ikon yang baru menyala (no 0) tidak menerima kabar lama.
func (l *Layanan) kabarSejak(no int64) (int64, []Kabar) {
	b := &l.baki
	b.mu.Lock()
	defer b.mu.Unlock()
	o := []Kabar{}
	for _, k := range b.kabar {
		if no > 0 && k.No > no {
			o = append(o, k)
		}
	}
	return max(b.no, 1), o
}

func (l *Layanan) apiBaki(w http.ResponseWriter, r *http.Request) {
	no, _ := strconv.ParseInt(r.URL.Query().Get("sejak"), 10, 64)
	if s, err := strconv.ParseUint(r.URL.Query().Get("sesi"), 10, 32); err == nil {
		l.baki.mu.Lock()
		if l.baki.dilihat == nil {
			l.baki.dilihat = map[uint32]time.Time{}
		}
		if len(l.baki.dilihat) < 1000 {
			l.baki.dilihat[uint32(s)] = time.Now()
		}
		l.baki.mu.Unlock()
	}
	j := jawabBaki{Jalan: serviceJalan}
	j.Warna, j.Ket = l.keadaan()
	j.No, j.Kabar = l.kabarSejak(no)
	t := l.salinTugas()
	j.Memindai = t != nil && t.Berjalan
	kirimJSON(w, j)
}

// perluIkon menentukan sesi mana yang belum punya ikon. Yang gagal dicoba lagi semenit kemudian.
func (b *keadaanBaki) perluIkon(sesi []uint32, kini time.Time) []uint32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.dicoba == nil {
		b.dicoba = map[uint32]time.Time{}
	}
	var o []uint32
	for _, s := range sesi {
		if kini.Sub(b.dilihat[s]) < bakiHilang || kini.Sub(b.dicoba[s]) < bakiUlang {
			continue
		}
		b.dicoba[s] = kini
		o = append(o, s)
	}
	return o
}

// jagaBaki menyalakan ikon di setiap akun yang sedang masuk, juga bila ditutup paksa.
func (l *Layanan) jagaBaki(ctx context.Context) {
	galat := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second): // ikon yang masih hidup sempat melapor dulu
		}
		for _, s := range l.baki.perluIkon(sistem.SesiPengguna(), time.Now()) {
			if err := sistem.JalankanDiSesi(s, l.exe, "baki"); err != nil && err.Error() != galat {
				galat = err.Error()
				l.catat("galat", "Ikon di dekat jam tidak bisa dinyalakan: %v", err)
			}
		}
	}
}

// ---------- Program ikon ----------

const menuAdmin = 50

type baki struct {
	c  *klien
	mu sync.Mutex
	j  jawabBaki
}

func (b *baki) keadaan() jawabBaki {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.j
}

func (b *baki) menu() []sistem.MenuTray {
	j := b.keadaan()
	pindai := "Pindai cepat"
	if j.Memindai {
		pindai = "Hentikan pemindaian"
	}
	return []sistem.MenuTray{
		{ID: menuDasbor, Teks: "Buka dasbor"},
		{ID: 99, Teks: barisKedua(j.Ket), Mati: true},
		{},
		{ID: menuPindai, Teks: pindai},
		{},
		{ID: menuAdmin, Teks: "Buka sebagai Administrator…"},
		{},
		{ID: menuTentang, Teks: "Tentang…"},
	}
}

func (b *baki) buka() { bukaService(sistem.FolderService(), true) }

func (b *baki) pilih(id int) {
	switch id {
	case menuDasbor:
		b.buka()
	case menuPindai:
		var err error
		if b.keadaan().Memindai {
			err = b.c.panggil("POST", "/api/pindai/batal", struct{}{}, nil)
		} else if err = b.c.panggil("POST", "/api/pindai", map[string]any{"jenis": "cepat", "kabari": true}, nil); err == nil {
			sistem.Notifikasi(judul, "Pemindaian cepat dimulai.", false)
		}
		if err != nil {
			sistem.Notifikasi(judul, err.Error(), false)
		}
	case menuTentang:
		tanda, diperbarui := -1, ""
		if s, err := b.c.status(); err == nil {
			tanda, diperbarui = s.Tanda, s.Pembaruan
		}
		tampilkanTentang(teksTentang(b.keadaan().Ket, tanda, diperbarui, true))
	case menuAdmin:
		if err := bukaAdmin(b.c); err != nil {
			sistem.Notifikasi(judul, err.Error(), false)
		}
	}
}

// bukaAdmin membuka dasbor dengan hak penuh. Tokennya dibuat di sini; proses berhak admin (UAC) hanya mengesahkan
// sidiknya, sehingga peramban tetap berjalan di akun pengguna walau yang memberi izin akun lain.
func bukaAdmin(c *klien) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	t := acakHeks()
	if err := sistem.JalankanAdmin(exe, "izinkan-sesi", sidik(t)); err != nil {
		return err
	}
	x := &klien{port: c.port, token: t}
	if !x.tunggu(20*time.Second, apaSaja) {
		return fmt.Errorf("izin Administrator belum diterima; coba lagi")
	}
	return sistem.BukaURL(alamatDasbor(c.port, t))
}

// envJalan memberi tahu ikon pengganti penyalaan service mana yang membuatnya dinyalakan.
const envJalan = "HJAV_JALAN"

// ikonUsang menentukan apakah service dinyalakan ulang setelah ikon ini, mungkin karena programnya diganti. dikenal =
// penyalaan yang sudah diketahui ikon ini; 0 = belum ada, maka service yang lebih muda dari ikonnya berarti ikonnya usang.
func ikonUsang(jalan, dikenal, mulai int64) bool {
	if dikenal != 0 {
		return jalan != dikenal
	}
	return jalan > mulai
}

// jalankanBaki menampilkan ikon sampai service dicopot.
func jalankanBaki(dir string) {
	if !modeService {
		return
	}
	for i := 0; !sistem.KunciIkon(); i++ { // yang lama sedang digantikan setelah pembaruan
		if i >= 20 {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	c, err := klienDari(dir)
	if err != nil {
		return
	}
	b := &baki{c: c, j: jawabBaki{Warna: sistem.Kuning, Ket: judul + "\nMenghubungi perlindungan…"}}
	if sistem.MulaiTray(sistem.Tray{Menu: b.menu, Pilih: b.pilih, Buka: b.buka}) != nil {
		return
	}
	var no int64
	dikenal, _ := strconv.ParseInt(os.Getenv(envJalan), 10, 64)
	putus := time.Time{}
	for ; ; time.Sleep(jedaBaki) {
		var j jawabBaki
		if err := c.panggil("GET", fmt.Sprintf("/api/baki?sejak=%d&sesi=%d", no, sistem.SesiIni()), nil, &j); err != nil {
			if !sistem.ServiceTerpasang() {
				sistem.TutupTray()
				return
			}
			if putus.IsZero() {
				putus = time.Now()
			}
			if time.Since(putus) > 20*time.Second { // penyalaan ulang dan pembaruan biasanya lebih singkat
				b.mu.Lock()
				b.j = jawabBaki{Warna: sistem.Merah, Ket: judul + "\nPerlindungan TIDAK berjalan. Hubungi administrator"}
				b.mu.Unlock()
				sistem.AturTray(b.j.Warna, b.j.Ket)
			}
			continue
		}
		putus, no = time.Time{}, j.No
		b.mu.Lock()
		b.j = j
		b.mu.Unlock()
		sistem.AturTray(j.Warna, j.Ket)
		for _, k := range j.Kabar {
			if k.Kotak {
				sistem.Peringatan(k.Judul, k.Pesan)
			} else {
				sistem.Notifikasi(k.Judul, k.Pesan, k.Penting)
			}
		}
		if ikonUsang(j.Jalan, dikenal, serviceJalan) { // di proses ikon, serviceJalan adalah saat ikonnya menyala
			sistem.TutupTray()
			sistem.LepasKunciIkon()
			if exe, err := os.Executable(); err == nil {
				p := sistem.Perintah(exe, "baki")
				p.Env = append(os.Environ(), fmt.Sprintf("%s=%d", envJalan, j.Jalan)) // yang terakhir berlaku
				p.Start()
			}
			return
		}
		dikenal = j.Jalan
	}
}
