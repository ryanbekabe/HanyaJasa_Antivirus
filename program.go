package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// urlProgram menerima statistik hash program. Variabel agar uji bisa menggantinya.
var urlProgram = "https://www.hanyajasa.com/api/program.php"

const (
	maksProgram  = 5000 // catatan terlama dibuang
	maksKirim    = 500  // hash per kiriman
	jedaProgram  = 15 * time.Second
	formatWaktu  = "2006-01-02 15:04:05"
	statistikYa  = "ya"
	statistikTak = "tidak"
)

// CatatanProgram adalah satu program (menurut isi berkasnya) yang pernah terlihat berjalan.
type CatatanProgram struct {
	SHA256   string `json:"sha256"`
	Nama     string `json:"nama"`
	Jalur    string `json:"jalur"` // tidak pernah dikirim
	Ukuran   int64  `json:"ukuran"`
	Tingkat  string `json:"tingkat"`
	Ancaman  string `json:"ancaman,omitempty"`
	Pertama  string `json:"pertama"`
	Terakhir string `json:"terakhir"`
	Dikirim  bool   `json:"dikirim"`
	Berjalan bool   `json:"berjalan"`

	TandaTangan string `json:"tanda_tangan,omitempty"` // seperti jalur, tidak pernah dikirim
	Penanda     string `json:"penanda,omitempty"`
}

type ciriBerkas struct {
	ukuran, ubah int64
	sha          string
}

// catatanProgram menyimpan daftar program di <folder data>/program.json.
type catatanProgram struct {
	mu     sync.Mutex
	dimuat bool
	d      map[string]*CatatanProgram // menurut SHA-256
	ciri   map[string]ciriBerkas      // jalur -> hash; hanya dihitung ulang bila berkas atau basis berubah
	basis  *mesin.Basis
	simpan time.Time
	galat  string // galat pengiriman terakhir
	kirim  sync.Mutex
}

func (l *Layanan) berkasProgram() string { return filepath.Join(l.dir, "program.json") }

// muatProgram dipanggil dengan mu terkunci.
func (l *Layanan) muatProgram() {
	p := &l.program
	if p.dimuat {
		return
	}
	p.dimuat, p.d, p.ciri = true, map[string]*CatatanProgram{}, map[string]ciriBerkas{}
	b, err := os.ReadFile(l.berkasProgram())
	if err != nil {
		return
	}
	var d []*CatatanProgram
	if json.Unmarshal(b, &d) == nil {
		for _, c := range d {
			if c != nil && len(c.SHA256) == 64 {
				c.Berjalan = false
				p.d[c.SHA256] = c
			}
		}
	}
}

// simpanProgram dipanggil dengan mu terkunci.
func (l *Layanan) simpanProgram() error {
	d := l.urutProgram()
	for _, c := range d[min(len(d), maksProgram):] {
		delete(l.program.d, c.SHA256)
	}
	d = d[:min(len(d), maksProgram)]
	b, _ := json.Marshal(d)
	j := l.berkasProgram()
	if err := os.WriteFile(j+".tmp", b, 0o600); err != nil {
		return err
	}
	l.program.simpan = time.Now()
	return os.Rename(j+".tmp", j)
}

// urutProgram: yang terakhir terlihat lebih dulu.
func (l *Layanan) urutProgram() []*CatatanProgram {
	d := make([]*CatatanProgram, 0, len(l.program.d))
	for _, c := range l.program.d {
		d = append(d, c)
	}
	sort.Slice(d, func(i, j int) bool {
		if d[i].Terakhir != d[j].Terakhir {
			return d[i].Terakhir > d[j].Terakhir
		}
		return d[i].Nama+d[i].SHA256 < d[j].Nama+d[j].SHA256
	})
	return d
}

// siapkanCatatan memuat daftar dan melupakan hasil yang dihitung dengan basis tanda lama.
func (l *Layanan) siapkanCatatan() {
	p := &l.program
	basis := l.pemindai.Basis()
	p.mu.Lock()
	defer p.mu.Unlock()
	l.muatProgram()
	if p.basis != basis {
		p.basis, p.ciri = basis, map[string]ciriBerkas{}
	}
}

// catatSatu mencatat dan memindai satu program berjalan, lalu menyerahkannya ke virusBerjalan bila terdeteksi, juga bila
// sudah pernah dipindai: program itu bisa dijalankan lagi. sha kosong = dilewati; baru = berkasnya baru dipindai.
func (l *Layanan) catatSatu(j string) (sha string, baru bool) {
	p := &l.program
	st, err := os.Stat(mesin.JalurMentah(j))
	if err != nil || l.dikecualikan(j) {
		return "", false
	}
	p.mu.Lock()
	c, ada := p.ciri[j]
	p.mu.Unlock()
	if ada && c.ukuran == st.Size() && c.ubah == st.ModTime().UnixNano() {
		p.mu.Lock()
		h := mesin.Hasil{Jalur: j, SHA256: c.sha}
		if x := p.d[c.sha]; x != nil {
			h.Tingkat, h.Ancaman = x.Tingkat, x.Ancaman
		}
		p.mu.Unlock()
		if h.Ancam() {
			l.virusBerjalan(h, false)
		}
		return c.sha, false
	}
	h := l.pemindai.PindaiBerkas(j)
	if h.SHA256 == "" { // mis. lebih besar dari batas pindai
		if h.SHA256, err = mesin.HashBerkas(j); err != nil {
			return "", false
		}
	}
	if h.TandaTangan == "" {
		h.TandaTangan, h.Penanda = sistem.TandaTanganBerkas(mesin.JalurMentah(j))
	}
	c = ciriBerkas{st.Size(), st.ModTime().UnixNano(), h.SHA256}
	p.mu.Lock()
	p.ciri[j] = c
	x := p.d[c.sha]
	if x == nil {
		x = &CatatanProgram{SHA256: c.sha, Ukuran: c.ukuran, Pertama: time.Now().Format(formatWaktu)}
		x.Terakhir = x.Pertama
		p.d[c.sha] = x
	}
	lapor := h.Ancam() && x.Tingkat != h.Tingkat
	x.Nama, x.Jalur, x.Tingkat, x.Ancaman = filepath.Base(j), j, h.Tingkat, h.Ancaman
	x.TandaTangan, x.Penanda = h.TandaTangan, h.Penanda
	p.mu.Unlock()
	if h.Ancam() {
		l.virusBerjalan(h, lapor)
	}
	return c.sha, true
}

// catatProgram mencatat hash semua program yang sedang berjalan dan memindainya.
func (l *Layanan) catatProgram(ctx context.Context, jalur []string, jeda time.Duration) {
	p := &l.program
	l.siapkanCatatan()
	baru := false
	jalan := map[string]bool{}
	for _, j := range jalur {
		if ctx.Err() != nil || !l.kfg.Ambil().CatatProgram {
			return
		}
		sha, b := l.catatSatu(j)
		if sha == "" {
			continue
		}
		jalan[sha] = true
		if b {
			baru = true
			time.Sleep(jeda)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !l.kfg.Ambil().CatatProgram {
		return
	}
	kini := time.Now().Format(formatWaktu)
	for s, c := range p.d {
		if c.Berjalan = jalan[s]; c.Berjalan {
			c.Terakhir = kini
		}
	}
	if len(p.ciri) > 4*maksProgram {
		p.ciri = map[string]ciriBerkas{}
	}
	if baru || time.Since(p.simpan) > 15*time.Minute {
		if err := l.simpanProgram(); err != nil {
			fmt.Fprintln(os.Stderr, "catatan program:", err)
		}
	}
}

func (l *Layanan) daftarProgram() []CatatanProgram {
	l.program.mu.Lock()
	defer l.program.mu.Unlock()
	l.muatProgram()
	o := []CatatanProgram{}
	for _, c := range l.urutProgram() {
		o = append(o, *c)
	}
	return o
}

// nilaiUlangProgram memperbarui hasil pindai yang berasal dari tanda bernama ancaman setelah tanda itu dicabut.
// Program yang tidak sedang berjalan tidak dipindai berkala, jadi hasil lamanya akan menetap tanpa ini.
func (l *Layanan) nilaiUlangProgram(sha, ancaman string) {
	p := &l.program
	p.mu.Lock()
	l.muatProgram()
	c, jalur := p.d[sha], ""
	if c != nil && c.Ancaman == ancaman {
		jalur = c.Jalur
	}
	p.mu.Unlock()
	if jalur == "" {
		return
	}
	h := l.pemindai.PindaiBerkas(jalur)
	if h.SHA256 != sha { // berkasnya sudah tidak ada, berganti isi, atau terlalu besar: hanya hash yang bisa dinilai
		h = mesin.Hasil{Tingkat: mesin.Dilewati}
		if n := l.pemindai.Basis().Hash[sha]; n != "" {
			h.Tingkat, h.Ancaman = mesin.Berbahaya, n
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if c = p.d[sha]; c == nil {
		return
	}
	c.Tingkat, c.Ancaman = h.Tingkat, h.Ancaman
	if err := l.simpanProgram(); err != nil {
		fmt.Fprintln(os.Stderr, "catatan program:", err)
	}
}

// daftarRinci diganti saat uji.
var daftarRinci = sistem.DaftarRinci

// BarisPohon adalah satu proses di pohon proses beserta hasil pindai berkasnya, bila sudah pernah dicatat.
type BarisPohon struct {
	sistem.ProsesRinci
	Tingkat string `json:"tingkat"`
	Ancaman string `json:"ancaman"`
	Lindung bool   `json:"lindung"` // tidak bisa diakhiri dari dasbor
	Windows bool   `json:"windows"` // program bawaan Windows
}

// pohonProgram hanya dibaca saat diminta dasbor; tidak ada yang disimpan atau dikirim.
func (l *Layanan) pohonProgram() ([]BarisPohon, error) {
	d, err := daftarRinci()
	if err != nil {
		return nil, err
	}
	p := &l.program
	p.mu.Lock()
	defer p.mu.Unlock()
	l.muatProgram()
	o := make([]BarisPohon, len(d))
	for i, x := range d {
		o[i].ProsesRinci, o[i].Lindung, o[i].Windows = x, l.lindungiProses(x), sistem.MilikWindows(x.Jalur)
		if c := p.d[p.ciri[x.Jalur].sha]; c != nil {
			o[i].Tingkat, o[i].Ancaman = c.Tingkat, c.Ancaman
		}
	}
	return o, nil
}

func (l *Layanan) kosongkanProgram() error {
	l.program.mu.Lock()
	defer l.program.mu.Unlock()
	l.muatProgram()
	l.program.d, l.program.ciri = map[string]*CatatanProgram{}, map[string]ciriBerkas{}
	return l.simpanProgram()
}

// programBerkala mencatat tiap jedaProgram dan sekali sejam mengirim statistik (bila disetujui) dan memeriksa buronan.
func (l *Layanan) programBerkala(ctx context.Context) {
	tunggu := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	if !tunggu(20 * time.Second) { // biarkan Windows selesai menyala
		return
	}
	var kirim time.Time
	for {
		if l.kfg.Ambil().CatatProgram {
			if j, err := sistem.ProgramBerjalan(); err == nil {
				l.catatProgram(ctx, j, 200*time.Millisecond)
			}
		}
		l.segarkanVirus()
		if time.Since(kirim) >= time.Hour {
			kirim = time.Now()
			l.urusStatistik()
			l.periksaBuronan()
		}
		if !tunggu(jedaProgram) {
			return
		}
	}
}

// ---------- Statistik (hanya dengan persetujuan) ----------

// ItemStatistik adalah semua yang dikirim tentang sebuah program: tanpa folder, nama pengguna, atau isi berkas.
type ItemStatistik struct {
	SHA256  string `json:"sha256"`
	Nama    string `json:"nama"`
	Ukuran  int64  `json:"ukuran"`
	Tingkat string `json:"tingkat"`
}

// Nilai Konfigurasi.StatistikTunda.
const (
	tundaPerlu = "perlu"
	tundaSudah = "sudah"
)

// KirimanStatistik adalah badan kiriman ke server.
type KirimanStatistik struct {
	Aksi  string `json:"aksi"` // kirim | hapus | berhenti (data di server dihapus 90 hari lagi)
	ID    string `json:"id"`   // acak, dibuat saat setuju, tidak terkait dengan pengguna
	Versi string `json:"versi"`
	OS    string `json:"os,omitempty"` // mis. "Windows 11 24H2 (build 26100) x64"
	// SimpanIP menyatakan pengguna setuju server menyimpan alamat IP asal kiriman; tanpa ini server tidak menyimpannya.
	SimpanIP bool            `json:"simpan_ip,omitempty"`
	Program  []ItemStatistik `json:"program,omitempty"`
	// SimpanKatalog, pada aksi hapus: catatan program tanpa hubungan ke komputer ini boleh disimpan 90 hari, seperti
	// yang tertulis di dasbor. Data komputernya sendiri tetap langsung dihapus. Jangan dikirim bila teksnya berubah.
	SimpanKatalog bool `json:"simpan_katalog,omitempty"`
}

// calonStatistik menyusun kiriman berikutnya: program yang belum pernah dikirim.
func (l *Layanan) calonStatistik() KirimanStatistik {
	kfg := l.kfg.Ambil()
	k := KirimanStatistik{Aksi: "kirim", ID: kfg.StatistikID, Versi: Versi, Program: []ItemStatistik{}}
	if kfg.StatistikOS || kfg.Statistik != statistikYa { // belum setuju: pratinjau menampilkan yang akan dikirim
		k.OS = versiOS()
	}
	k.SimpanIP = kfg.StatistikIP || kfg.Statistik != statistikYa
	for _, c := range l.daftarProgram() {
		if !c.Dikirim && len(k.Program) < maksKirim {
			k.Program = append(k.Program, ItemStatistik{c.SHA256, potong(strings.ToValidUTF8(c.Nama, "?"), 150), c.Ukuran, c.Tingkat})
		}
	}
	return k
}

// belumDikirim menandai semua catatan agar dikirim (lagi) pada kiriman berikutnya.
func (l *Layanan) belumDikirim() error {
	l.program.mu.Lock()
	defer l.program.mu.Unlock()
	l.muatProgram()
	for _, c := range l.program.d {
		c.Dikirim = false
	}
	return l.simpanProgram()
}

// aturStatistik menyimpan jawaban pengguna. Saat dimatikan, pengiriman selalu langsung berhenti; hapus = data di server
// dihapus sekarang, selain itu server menghapusnya sendiri 90 hari kemudian.
func (l *Layanan) aturStatistik(setuju, hapus bool) error {
	l.program.kirim.Lock()
	defer l.program.kirim.Unlock()
	if setuju {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		if k := l.kfg.Ambil(); !k.StatistikOS || !k.StatistikIP || k.StatistikTunda != "" { // yang terkirim tanpa data baru itu, atau mungkin sudah dihapus server, dikirim ulang
			if err := l.belumDikirim(); err != nil {
				return err
			}
		}
		err := l.kfg.Ubah(func(k *Konfigurasi) {
			k.Statistik, k.StatistikOS, k.StatistikIP, k.StatistikTunda = statistikYa, true, true, ""
			if k.StatistikID == "" {
				k.StatistikID = hex.EncodeToString(b)
			}
		})
		if err == nil {
			l.catat("info", "Statistik program: disetujui pengguna")
		}
		return err
	}
	if err := l.kfg.Ubah(func(k *Konfigurasi) {
		menungguHapus := k.Statistik == statistikTak && k.StatistikTunda == "" // permintaan hapus tidak dibatalkan
		switch {
		case hapus || k.StatistikID == "":
			k.StatistikTunda = ""
		case k.StatistikTunda == "" && !menungguHapus:
			k.StatistikTunda = tundaPerlu
		}
		k.Statistik, k.StatistikOS, k.StatistikIP = statistikTak, false, false
	}); err != nil {
		return err
	}
	l.catat("info", "Statistik program: tidak disetujui; tidak ada yang dikirim")
	return nil
}

// urusStatistik mengirim program baru bila disetujui, atau meminta penghapusan bila persetujuan dicabut.
func (l *Layanan) urusStatistik() error {
	l.program.kirim.Lock()
	defer l.program.kirim.Unlock()
	err := l.urusStatistikKunci()
	l.program.mu.Lock()
	l.program.galat = ""
	if err != nil {
		l.program.galat = err.Error()
	}
	l.program.mu.Unlock()
	return err
}

func (l *Layanan) urusStatistikKunci() error {
	k := l.kfg.Ambil()
	switch {
	case k.StatistikID == "":
		return nil
	case k.Statistik == statistikTak && k.StatistikTunda == tundaSudah:
		return nil
	case k.Statistik == statistikTak && k.StatistikTunda != "":
		if err := postStatistik(KirimanStatistik{Aksi: "berhenti", ID: k.StatistikID, Versi: Versi}); err != nil {
			return fmt.Errorf("server belum diberi tahu bahwa statistik dimatikan, dicoba lagi nanti: %w", err)
		}
		l.catat("info", "Statistik program: dimatikan; data di server dihapus paling lama 90 hari lagi")
		return l.kfg.Ubah(func(k *Konfigurasi) { k.StatistikTunda = tundaSudah })
	case k.Statistik == statistikTak:
		if err := postStatistik(KirimanStatistik{Aksi: "hapus", ID: k.StatistikID, Versi: Versi, SimpanKatalog: true}); err != nil {
			return fmt.Errorf("penghapusan data di server belum berhasil, dicoba lagi nanti: %w", err)
		}
		if err := l.belumDikirim(); err != nil {
			return err
		}
		l.catat("info", "Statistik program: data komputer ini di server sudah dihapus")
		return l.kfg.Ubah(func(k *Konfigurasi) { k.StatistikID = "" })
	case k.Statistik != statistikYa:
		return nil
	}
	c := l.calonStatistik()
	if len(c.Program) == 0 {
		return nil
	}
	if err := postStatistik(c); err != nil {
		return err
	}
	l.program.mu.Lock()
	for _, x := range c.Program {
		if y := l.program.d[x.SHA256]; y != nil {
			y.Dikirim = true
		}
	}
	err := l.simpanProgram()
	l.program.mu.Unlock()
	l.catat("info", "Statistik program: %d hash dikirim", len(c.Program))
	return err
}

func postStatistik(k KirimanStatistik) error {
	b, _ := json.Marshal(k)
	r, err := http.NewRequest("POST", urlProgram, bytes.NewReader(b))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", agen())
	res, err := (&http.Client{Timeout: time.Minute}).Do(r)
	if err != nil {
		return errors.New("server statistik tidak bisa dihubungi")
	}
	defer res.Body.Close()
	var j struct {
		OK    bool
		Galat string
	}
	json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&j)
	if res.StatusCode != 200 || !j.OK {
		if j.Galat == "" {
			j.Galat = fmt.Sprintf("server statistik menjawab HTTP %d", res.StatusCode)
		}
		return errors.New(j.Galat)
	}
	return nil
}
