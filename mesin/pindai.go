package mesin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"hanyajasa/antivirus/sistem"
)

// Tingkat hasil pemindaian.
const (
	Bersih       = "Bersih"
	Mencurigakan = "Mencurigakan"
	Berbahaya    = "Berbahaya"
	Dilewati     = "Dilewati"
)

// Ambang skor.
const (
	SkorBerbahaya    = 100
	SkorMencurigakan = 60
)

// Pengaruh tanda tangan digital pada skor program.
const (
	potonganSah = 30 // penerbit dipercaya Windows; hanya mengurangi tanda-tanda lemah
	skorRusak   = 35 // tidak cukup sendirian, atau bersama satu heuristik lemah
	skorTolak   = 50
)

// Hasil pemindaian satu berkas.
type Hasil struct {
	Jalur   string   `json:"jalur"`
	Tingkat string   `json:"tingkat"`
	Ancaman string   `json:"ancaman,omitempty"`
	Skor    int      `json:"skor"`
	Alasan  []string `json:"alasan,omitempty"`
	SHA256  string   `json:"sha256,omitempty"`
	Ukuran  int64    `json:"ukuran"`
	Galat   string   `json:"galat,omitempty"`

	TandaTangan string `json:"tanda_tangan,omitempty"` // sistem.TT*; kosong = belum diperiksa
	Penanda     string `json:"penanda,omitempty"`

	Unduhan *sistem.Unduhan `json:"unduhan,omitempty"` // hanya untuk ancaman

	pasti bool // hash atau pola yang berdiri sendiri: tidak ditawar tanda tangan
	samar bool // namanya menyamar: program sah pun tidak punya alasan untuk itu
}

// Ancam bernilai benar bila berkas mencurigakan atau berbahaya.
func (h Hasil) Ancam() bool { return h.Tingkat == Berbahaya || h.Tingkat == Mencurigakan }

// Pemindai memeriksa berkas terhadap basis tanda dan heuristik.
type Pemindai struct {
	mu           sync.RWMutex
	basis        *Basis
	MaksUkuran   int64 // berkas lebih besar dilewati
	MaksPola     int64 // byte awal yang diperiksa pola & heuristik
	MaksZip      int64 // ukuran maksimum isi satu entri ZIP
	Dikecualikan func(jalur string) bool
	HashAman     func(sha string) bool
	TandaTangan  func(f *os.File) (keadaan, penanda string)
}

// PemindaiBaru membuat pemindai dengan batas bawaan.
func PemindaiBaru(b *Basis) *Pemindai {
	return &Pemindai{basis: b, MaksUkuran: 200 << 20, MaksPola: 8 << 20, MaksZip: 20 << 20, TandaTangan: sistem.TandaTangan}
}

// GantiBasis menukar basis tanda (setelah pembaruan) tanpa menghentikan pemindaian.
func (p *Pemindai) GantiBasis(b *Basis) { p.mu.Lock(); p.basis = b; p.mu.Unlock() }

// Basis mengembalikan basis yang sedang dipakai.
func (p *Pemindai) Basis() *Basis { p.mu.RLock(); defer p.mu.RUnlock(); return p.basis }

// PindaiBerkas memeriksa satu berkas.
func (p *Pemindai) PindaiBerkas(jalur string) Hasil {
	h := Hasil{Jalur: jalur, Tingkat: Dilewati}
	if p.Dikecualikan != nil && p.Dikecualikan(jalur) {
		h.Galat = "dikecualikan"
		return h
	}
	f, err := os.Open(JalurMentah(jalur))
	if err != nil {
		h.Galat = err.Error()
		return h
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		h.Galat = "bukan berkas biasa"
		return h
	}
	h.Ukuran = st.Size()
	if h.Ukuran > p.MaksUkuran {
		h.Galat = fmt.Sprintf("lebih besar dari %d MB", p.MaksUkuran>>20)
		return h
	}
	hs := sha256.New()
	kepala, err := io.ReadAll(io.LimitReader(io.TeeReader(f, hs), p.MaksPola))
	if err == nil {
		_, err = io.Copy(hs, f)
	}
	if err != nil {
		h.Galat = err.Error()
		return h
	}
	h.SHA256 = hex.EncodeToString(hs.Sum(nil))
	if p.HashAman != nil && p.HashAman(h.SHA256) {
		h.Tingkat = Bersih
		h.Alasan = []string{"diizinkan pengguna"}
		return h
	}
	p.analisis(&h, filepath.Base(jalur), jalur, kepala)
	p.nilaiTandaTangan(&h, f, kepala)

	// Periksa isi arsip ZIP (satu tingkat, dengan batas ukuran agar aman dari bom zip).
	// Juga bila ZIP-nya sendiri sudah terdeteksi: entri tanpa kompresi (stored) memperlihatkan isinya
	// apa adanya, sehingga pola cocok di ZIP-nya; nama entri tetap perlu ditunjukkan.
	if !p.Basis().Aman[h.SHA256] && int64(len(kepala)) == h.Ukuran && bytes.HasPrefix(kepala, []byte("PK\x03\x04")) {
		p.pindaiZip(&h, kepala)
	}
	if h.Ancam() {
		h.Unduhan = sistem.AsalUnduhan(JalurMentah(jalur))
	}
	return h
}

func (p *Pemindai) pindaiZip(h *Hasil, data []byte) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return
	}
	for i, ze := range zr.File {
		if i >= 1000 {
			break
		}
		if ze.FileInfo().IsDir() || ze.UncompressedSize64 > uint64(p.MaksZip) {
			continue
		}
		rc, err := ze.Open()
		if err != nil {
			continue // termasuk ZIP berkata sandi
		}
		isi, err := io.ReadAll(io.LimitReader(rc, p.MaksZip))
		rc.Close()
		if err != nil {
			continue
		}
		sum := sha256.Sum256(isi)
		d := Hasil{SHA256: hex.EncodeToString(sum[:])}
		p.analisis(&d, filepath.Base(ze.Name), ze.Name, isi)
		// Skor sama dengan ancaman yang sama: deteksi di ZIP berasal dari entri ini, tunjukkan entrinya.
		if d.Skor > h.Skor || (d.Skor == h.Skor && d.Ancaman != "" && d.Ancaman == h.Ancaman) {
			h.Tingkat, h.Skor = d.Tingkat, d.Skor
			h.Ancaman = d.Ancaman + " (di dalam ZIP: " + ze.Name + ")"
			h.Alasan = d.Alasan
		}
		if h.Tingkat == Berbahaya && strings.Contains(h.Ancaman, " (di dalam ZIP: ") {
			return
		}
	}
}

// nilaiTandaTangan mengubah skor program menurut tanda tangan digitalnya. Hanya diperiksa bila bisa mengubah hasil,
// karena seluruh berkas harus dihitung ulang. Program tanpa tanda tangan tidak dihukum: banyak program kecil yang sah
// (termasuk aplikasi ini) tidak memilikinya. Tanda tangan sah bukan jaminan, karena sertifikat bisa dicuri.
func (p *Pemindai) nilaiTandaTangan(h *Hasil, f *os.File, kepala []byte) {
	if p.TandaTangan == nil || h.pasti || !bytes.HasPrefix(kepala, []byte("MZ")) || h.Skor < SkorMencurigakan-skorTolak {
		return
	}
	h.TandaTangan, h.Penanda = p.TandaTangan(f)
	switch h.TandaTangan {
	case sistem.TTSah:
		if h.samar || !h.Ancam() {
			return
		}
		// tanda-tanda lemah yang bertumpuk tidak cukup untuk mengarantina program bertanda tangan sah secara otomatis
		h.Skor = min(h.Skor-potonganSah, SkorBerbahaya-1)
		h.Alasan = append(h.Alasan, "skor dikurangi: tanda tangan digital sah ("+h.Penanda+")")
	case sistem.TTRusak:
		h.tambah(skorRusak, "Heur.TandaTanganRusak", "isi program berubah setelah ditandatangani")
	case sistem.TTTolak:
		h.tambah(skorTolak, "Heur.SertifikatDitolak", "sertifikat penanda tangannya dicabut atau dilarang")
	default:
		return
	}
	h.tetapkan()
}

func (h *Hasil) tambah(skor int, ancaman, alasan string) {
	h.Skor += skor
	h.Alasan = append(h.Alasan, alasan)
	if ancaman != "" && (h.Ancaman == "" || skor >= SkorBerbahaya) {
		h.Ancaman = ancaman
	}
}

// tetapkan menurunkan tingkat dari skor.
func (h *Hasil) tetapkan() {
	switch {
	case h.Skor >= SkorBerbahaya:
		h.Tingkat = Berbahaya
	case h.Skor >= SkorMencurigakan:
		h.Tingkat = Mencurigakan
	default:
		h.Tingkat = Bersih
		h.Ancaman = ""
	}
}

func huruKecilASCII(b []byte) []byte {
	o := make([]byte, len(b))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			c += 32
		}
		o[i] = c
	}
	return o
}

var (
	extProgram = map[string]bool{"exe": true, "scr": true, "com": true, "pif": true, "bat": true, "cmd": true,
		"vbs": true, "vbe": true, "js": true, "jse": true, "wsf": true, "hta": true, "ps1": true, "lnk": true, "msi": true, "dll": true, "cpl": true}
	extDokumen = map[string]bool{"pdf": true, "doc": true, "docx": true, "xls": true, "xlsx": true, "ppt": true, "pptx": true,
		"jpg": true, "jpeg": true, "png": true, "gif": true, "bmp": true, "txt": true, "mp3": true, "mp4": true, "rtf": true}
	reGanda = regexp.MustCompile(`(?i)\.(pdf|docx?|xlsx?|pptx?|jpe?g|png|gif|bmp|txt|mp3|mp4|avi|zip|rar|rtf)[\s_]*\.(exe|scr|com|pif|bat|cmd|vbs|vbe|js|jse|wsf|hta|lnk|cpl)$`)
)

func ekstensi(nama string) string {
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(nama)), ".")
}

func (pl *Pola) cocok(data, kecil []byte) bool {
	for _, s := range pl.Syarat {
		if s.Teks {
			if !bytes.Contains(kecil, s.Byte) && !bytes.Contains(kecil, s.u16) {
				return false
			}
		} else if !bytes.Contains(data, s.Byte) {
			return false
		}
	}
	return true
}

// CocokTanda mengembalikan kunci tanda (hash, atau baris pola huruf kecil) yang mengenai sebuah berkas,
// tanpa melihat ekstensinya. Dipakai menguji tanda baru terhadap berkas sehat.
func (p *Pemindai) CocokTanda(jalur string) (o []string) {
	b := p.Basis()
	if h, err := HashBerkas(jalur); err != nil {
		return nil
	} else if b.Hash[h] != "" {
		o = append(o, h)
	}
	f, err := os.Open(JalurMentah(jalur))
	if err != nil {
		return o
	}
	defer f.Close()
	data, _ := io.ReadAll(io.LimitReader(f, p.MaksPola))
	kecil := huruKecilASCII(data)
	for i := range b.Pola {
		if b.Pola[i].cocok(data, kecil) {
			o = append(o, "pola|"+b.Pola[i].kunci)
		}
	}
	return o
}

// analisis menilai isi berkas: tanda hash, pola, lalu heuristik.
func (p *Pemindai) analisis(h *Hasil, nama, jalur string, data []byte) {
	b := p.Basis()
	if b.Aman[h.SHA256] {
		h.Tingkat = Bersih
		h.Alasan = []string{"rilis resmi HanyaJasa Antivirus"}
		return
	}
	tambah := h.tambah
	if n, ok := b.Hash[h.SHA256]; ok {
		h.pasti = true
		tambah(SkorBerbahaya, n, "cocok dengan tanda SHA-256 "+n)
	}
	ext := ekstensi(nama)
	kecil := huruKecilASCII(data)
	sudah := map[string]bool{}
	for _, pl := range b.Pola {
		if sudah[pl.Nama] || (pl.Ekstensi != nil && !pl.Ekstensi[ext]) {
			continue
		}
		if pl.cocok(data, kecil) {
			sudah[pl.Nama] = true
			h.pasti = h.pasti || pl.Bobot >= SkorBerbahaya || strings.HasPrefix(pl.Nama, "Saya.")
			tambah(pl.Bobot, pl.Nama, "pola "+pl.Nama)
		}
	}

	// Heuristik nama & isi
	pe := len(data) >= 2 && data[0] == 'M' && data[1] == 'Z'
	if strings.ContainsAny(nama, "\u202d\u202e\u2066\u2067\u2068") {
		h.samar = true
		tambah(60, "Heur.NamaTerbalik", "nama memakai karakter pembalik arah (RLO dan sejenisnya) untuk menyamarkan ekstensi")
	}
	if reGanda.MatchString(tanpaSpasiSamar(nama)) {
		h.samar = true
		tambah(nilaiGanda(ext, jalur), "Heur.EkstensiGanda", "ekstensi ganda menyamar sebagai dokumen ("+nama+")")
	}
	if pe && extDokumen[ext] {
		h.samar = true
		tambah(50, "Heur.ProgramMenyamar", "isi berupa program Windows tetapi berekstensi ."+ext)
	}
	if pe && entropi(data) > 7.4 {
		tambah(20, "Heur.ProgramTerkemas", "program terkompresi/terenkripsi (entropi tinggi)")
	}
	if (pe || extProgram[ext]) && lokasiRawan(jalur) {
		tambah(10, "", "program berada di folder Temp/Startup")
	}

	h.tetapkan()
}

// nilaiGanda: nama seperti Faktur.pdf.exe saja sudah mencurigakan. Dua yang lazim pada berkas sah tetap butuh tanda
// lain: pintasan dokumen (Windows membuat "laporan.pdf.lnk" di Recent) dan pustaka JavaScript.
func nilaiGanda(ext, jalur string) int {
	if ext == "lnk" || ext == "js" && strings.Contains(strings.ToLower(strings.ReplaceAll(jalur, `\`, "/")), "/node_modules/") {
		return 45
	}
	return SkorMencurigakan
}

func lokasiRawan(jalur string) bool {
	j := strings.ToLower(strings.ReplaceAll(jalur, `\`, "/"))
	return strings.Contains(j, "/appdata/local/temp/") || strings.Contains(j, "/start menu/programs/startup/") ||
		strings.Contains(j, "/windows/temp/")
}

func entropi(data []byte) float64 {
	if len(data) < 4096 {
		return 0
	}
	var n [256]float64
	for _, c := range data {
		n[c]++
	}
	t := float64(len(data))
	e := 0.0
	for _, x := range n {
		if x > 0 {
			q := x / t
			e -= q * math.Log2(q)
		}
	}
	return e
}

// Kemajuan dilaporkan selama pemindaian folder.
type Kemajuan func(h Hasil)

// PindaiJalur memindai berkas atau folder (rekursif). Berhenti bila ctx dibatalkan.
func (p *Pemindai) PindaiJalur(ctx context.Context, akar string, lapor Kemajuan) error {
	st, err := os.Stat(JalurMentah(akar))
	if err != nil {
		return err
	}
	if !st.IsDir() {
		lapor(p.PindaiBerkas(akar))
		return nil
	}
	return filepath.WalkDir(JalurMentah(akar), func(j string, d fs.DirEntry, err error) error {
		j = jalurBiasa(j)
		if e := ctx.Err(); e != nil {
			return e
		}
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if j != akar && p.Dikecualikan != nil && p.Dikecualikan(j) {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			if i, err := d.Info(); err == nil && hanyaDiAwan(i) { // jangan mengunduh seluruh OneDrive
				lapor(Hasil{Jalur: j, Ukuran: i.Size(), Tingkat: Dilewati, Galat: "isinya hanya ada di awan"})
				return nil
			}
			lapor(p.PindaiBerkas(j))
		}
		return nil
	})
}

// UrutkanAncaman mengurutkan hasil dari yang paling berbahaya.
func UrutkanAncaman(h []Hasil) {
	sort.SliceStable(h, func(i, j int) bool { return h[i].Skor > h[j].Skor })
}
