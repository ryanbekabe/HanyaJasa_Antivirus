package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// Deteksi program baru seketika: Windows mengabarkan setiap proses yang lahir (ETW), programnya langsung dipindai dan
// perilakunya dinilai. Putaran tiap jedaProgram tetap berjalan sebagai cadangan.

// kabarProses membungkus bagian Windows agar alurnya bisa diuji di sistem lain.
var kabarProses = struct {
	awasi func(context.Context, func(), func(sistem.KejadianProses)) error
	baca  func(int) (sistem.Proses, bool)
	tanda func(string) (string, string)
}{sistem.AwasiProses, sistem.BacaProses, sistem.TandaTanganBerkas}

const (
	maksRantai   = 12 // induk yang diingat; rantai program yang terus melahirkan penerusnya tidak boleh menumpuk
	maksPerintah = 500
	maksNyala    = 5    // penyalaan terakhir yang diingat per program
	maksNama     = 1000 // nama program yang diingat
)

type simpul struct {
	sistem.Proses
	nama, perintah string
	induk          *simpul
}

type keadaanAwasi struct {
	mu    sync.Mutex
	aktif bool
	galat string
	nyala map[string][]sistem.ProsesJalan // nama program -> penyalaan, terbaru di depan; memuat baris perintah, jadi hanya di memori
}

// ingatNyala mencatat siapa yang menyalakan program, karena induknya sering sudah tertutup saat pengguna bertanya.
func (l *Layanan) ingatNyala(s *simpul) {
	var r []sistem.LangkahAsal
	for x := s; x != nil; x = x.induk {
		r = append(r, sistem.LangkahAsal{PID: x.PID, Nama: x.nama, Jalur: x.Jalur, Perintah: x.perintah})
	}
	kapan := time.Now()
	if s.Mulai != 0 {
		kapan = time.Unix(0, s.Mulai)
	}
	p, n := sistem.AsalProses(r, kapan.Format(formatWaktu)), strings.ToLower(s.nama)
	l.awasi.mu.Lock()
	defer l.awasi.mu.Unlock()
	if l.awasi.nyala == nil {
		l.awasi.nyala = map[string][]sistem.ProsesJalan{}
	}
	d, ada := l.awasi.nyala[n]
	if !ada && len(l.awasi.nyala) >= maksNama { // buang yang paling lama tidak menyala
		tua := ""
		for k, x := range l.awasi.nyala {
			if tua == "" || x[0].Mulai < l.awasi.nyala[tua][0].Mulai {
				tua = k
			}
		}
		delete(l.awasi.nyala, tua)
	}
	d = append([]sistem.ProsesJalan{p}, d...)
	l.awasi.nyala[n] = d[:min(len(d), maksNyala)]
}

func (l *Layanan) riwayatNyala(program string) []sistem.ProsesJalan {
	s, err := sistem.BuatSasaran(program)
	if err != nil {
		return nil
	}
	l.awasi.mu.Lock()
	defer l.awasi.mu.Unlock()
	return slices.Clone(l.awasi.nyala[s.Berkas])
}

func (l *Layanan) keadaanSeketika() (bool, string) {
	l.awasi.mu.Lock()
	defer l.awasi.mu.Unlock()
	return l.awasi.aktif, l.awasi.galat
}

func (l *Layanan) aturSeketika(aktif bool, galat error) {
	l.awasi.mu.Lock()
	defer l.awasi.mu.Unlock()
	l.awasi.aktif, l.awasi.galat = aktif, ""
	if galat != nil {
		l.awasi.galat = galat.Error()
	}
}

// jagaProses menjaga pengawasan tetap hidup selama aplikasi berjalan.
func (l *Layanan) jagaProses(ctx context.Context) {
	tercatat := ""
	for ctx.Err() == nil {
		err := l.awasiSekali(ctx)
		if ctx.Err() != nil {
			return
		}
		l.aturSeketika(false, err)
		if s := fmt.Sprint(err); s != tercatat {
			tercatat = s
			l.catat("info", "Deteksi program seketika tidak aktif, kembali ke tiap 15 detik: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(30 * time.Second):
		}
	}
}

func (l *Layanan) awasiSekali(ctx context.Context) error {
	ctx, batal := context.WithCancel(ctx)
	defer batal()
	kabar := make(chan sistem.KejadianProses, 8192)
	pindai := make(chan string, 1024)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer batal()
	wg.Add(2)
	go func() {
		defer wg.Done()
		l.olahKejadian(ctx, kabar, pindai)
	}()
	go func() { // terpisah: memindai program besar tidak boleh menunda penilaian perilaku
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case j := <-pindai:
				if l.kfg.Ambil().CatatProgram {
					l.siapkanCatatan()
					l.catatSatu(j)
				}
			}
		}
	}()
	return kabarProses.awasi(ctx, func() {
		l.aturSeketika(true, nil)
		l.catat("info", "Deteksi program seketika AKTIF")
	}, func(k sistem.KejadianProses) {
		select {
		case kabar <- k:
		default: // penuh: programnya tetap ditemukan putaran berkala
		}
	})
}

func (l *Layanan) olahKejadian(ctx context.Context, kabar <-chan sistem.KejadianProses, pindai chan<- string) {
	proses := map[int]*simpul{}
	for {
		var k sistem.KejadianProses
		select {
		case <-ctx.Done():
			return
		case k = <-kabar:
		}
		if k.Jenis == sistem.ProsesUsai {
			delete(proses, k.PID) // keturunannya tetap menyimpan penunjuk ke catatan ini
			continue
		}
		s := &simpul{nama: k.Nama, perintah: k.Perintah, induk: proses[k.Induk]}
		s.PID, s.Induk = k.PID, k.Induk
		if p, ok := kabarProses.baca(k.PID); ok && samaNama(p.Jalur, k.Nama) {
			s.Jalur, s.Mulai = p.Jalur, p.Mulai
		}
		for n, x := 1, s; x != nil; n, x = n+1, x.induk {
			if n >= maksRantai {
				x.induk = nil
			}
		}
		proses[k.PID] = s
		if k.Jenis != sistem.ProsesMulai || l.milikSendiri(s) {
			continue
		}
		l.ingatNyala(s)
		if l.kfg.Ambil().Perilaku {
			l.nilaiProses(s)
		}
		if s.Jalur != "" {
			select {
			case pindai <- s.Jalur:
			default:
			}
		}
	}
}

func samaNama(jalur, nama string) bool {
	return strings.EqualFold(filepath.Base(strings.ReplaceAll(jalur, `\`, "/")), nama)
}

// milikSendiri: aplikasi ini memakai netsh, wevtutil, dan PowerShell untuk bekerja. Rantainya harus seluruhnya alat
// Windows: peramban yang dibuka aplikasi ini untuk dasbor tidak boleh membuat semua turunannya lolos.
func (l *Layanan) milikSendiri(s *simpul) bool {
	for x := s; x != nil; x = x.induk {
		if x.PID == os.Getpid() || x.Induk == os.Getpid() && (x.Jalur == "" || sistem.MilikWindows(x.Jalur)) ||
			l.exe != "" && x.Jalur != "" && samaJalur(x.Jalur, l.exe) {
			return true
		}
		if x.Jalur != "" && !sistem.MilikWindows(x.Jalur) {
			return false
		}
	}
	return false
}

func (l *Layanan) nilaiProses(s *simpul) {
	var r []mesin.Langkah
	var simpulNya []*simpul
	for x := s; x != nil; x = x.induk {
		r = append(r, mesin.Langkah{PID: x.PID, Nama: x.nama, Jalur: x.Jalur, Perintah: x.perintah, Windows: sistem.MilikWindows(x.Jalur)})
		simpulNya = append(simpulNya, x)
	}
	n := mesin.NilaiPerilaku(r)
	if n == nil {
		return
	}
	pelaku := simpulNya[n.Pelaku]
	k := l.kfg.Ambil()
	kunci := kunciPerilaku(n.Kode, r, n.Pelaku)
	if slices.Contains(k.PerilakuDiizinkan, kunci) || pelaku.Jalur != "" && l.dikecualikan(pelaku.Jalur) {
		return
	}

	l.virus.kerja.Lock()
	defer l.virus.kerja.Unlock()
	t := l.ambilVirus(func(t *TindakanVirus) bool {
		return t.Kunci == kunci && t.Status != pelakuLanjut && t.Status != pelakuMati
	})
	if t == nil {
		t = &TindakanVirus{Nama: pelaku.nama, Jalur: pelaku.Jalur, Tingkat: mesin.Mencurigakan, Ancaman: n.Kode, Perilaku: n.Ket, Kunci: kunci}
		if t.Jalur == "" {
			t.Jalur = pelaku.nama
		}
	}
	semula := t.Status
	t.Rantai = nil
	for _, x := range r {
		b := x.Nama
		if x.Perintah != "" {
			b = x.Perintah
		}
		t.Rantai = append(t.Rantai, potong(strings.ToValidUTF8(b, "?"), maksPerintah))
	}
	bekukan := n.Kuat && k.tindakan().PerilakuBekukan
	if bekukan && n.Pelaku > 0 {
		// program cadangan yang sah juga menghapus shadow copy; menghentikannya di tengah kerja bisa merusak cadangan
		if tt, _ := kabarProses.tanda(mesin.JalurMentah(pelaku.Jalur)); tt == sistem.TTSah {
			bekukan = false
		}
	}
	// pelaku lebih dulu, agar tidak sempat melahirkan perintah berikutnya
	sasaran := []*simpul{pelaku}
	if pelaku != s {
		sasaran = append(sasaran, s)
	}
	for _, x := range sasaran {
		if x.Jalur == "" || slices.ContainsFunc(t.Proses, func(p ProsesVirus) bool { return p.PID == x.PID && p.Mulai == x.Mulai }) {
			continue
		}
		p := ProsesVirus{PID: x.PID, Mulai: x.Mulai, Nama: x.nama, Jalur: x.Jalur, Anak: x != pelaku, Status: pelakuJalan}
		if bekukan {
			switch _, err := lacak.bekukan(x.PID, x.Jalur, time.Unix(0, x.Mulai)); {
			case errors.Is(err, sistem.ErrProsesBerakhir):
				p.Status = pelakuBerakhir
			case err != nil:
				p.Ket = "gagal dibekukan: " + err.Error()
			default:
				p.Status = pelakuBeku
			}
		}
		t.Proses = append(t.Proses, p)
	}
	if x := len(t.Proses) - maksProsesTin; x > 0 { // yang beku tidak boleh hilang dari catatan
		t.Proses = slices.DeleteFunc(t.Proses, func(p ProsesVirus) bool {
			if x > 0 && p.Status != pelakuBeku {
				x--
				return true
			}
			return false
		})
	}
	switch {
	case t.hitung(pelakuBeku) > 0:
		t.Status, t.Ket = pelakuBeku, "Menunggu keputusan Anda. Selama dibekukan, proses ini tidak bisa melakukan apa pun."
	case t.hitung(pelakuJalan) > 0:
		t.Status, t.Ket = pelakuJalan, "Hanya diperingatkan. Matikan prosesnya bila Anda tidak mengenal kegiatan ini."
	default:
		t.Status, t.Ket = pelakuBerakhir, "Prosesnya langsung berakhir. Pindai komputer bila Anda tidak mengenal kegiatan ini."
	}
	if semula != "" && t.Status != pelakuBeku {
		t.Kali++
	}
	l.kabarkanVirus(t, "perilaku", semula == "" || semula != t.Status && t.Status == pelakuBeku)
}

// kunciPerilaku menentukan seberapa luas izin pengguna: untuk program biasa cukup programnya, untuk program Windows
// (PowerShell, cmd) hanya baris perintah yang sama, agar izin itu tidak membuka jalan bagi virus.
func kunciPerilaku(kode string, r []mesin.Langkah, pelaku int) string {
	p := r[pelaku]
	if p.Jalur != "" && !p.Windows {
		return kode + "|" + strings.ToLower(p.Jalur)
	}
	h := sha256.Sum256([]byte(strings.ToLower(r[0].Nama + "\x00" + r[0].Perintah)))
	return kode + "|" + strings.ToLower(p.Nama) + "|" + hex.EncodeToString(h[:16])
}

// tindakPerilaku menjalankan pilihan pengguna; dipanggil dengan virus.kerja terkunci. Berkasnya tidak dikarantina: yang
// terdeteksi perilakunya, dan programnya sering kali milik Windows sendiri.
func (l *Layanan) tindakPerilaku(t *TindakanVirus, aksi string) (string, error) {
	switch aksi {
	case "matikan":
		var g []error
		for i := range t.Proses {
			p := &t.Proses[i]
			if p.Status != pelakuBeku && p.Status != pelakuJalan {
				continue
			}
			switch err := lacak.matikan(p.PID, p.Jalur, p.Mulai); {
			case err == nil:
				p.Status, p.Ket = pelakuMati, ""
			case errors.Is(err, sistem.ErrProsesBerakhir):
				p.Status, p.Ket = pelakuBerakhir, ""
			default:
				p.Ket = "gagal dimatikan: " + err.Error()
				g = append(g, fmt.Errorf("%s (PID %d): %w", p.Nama, p.PID, err))
			}
		}
		if len(g) == 0 {
			t.Status, t.Ket = pelakuMati, fmt.Sprintf("%d proses dimatikan. Berkasnya tidak dikarantina; pindai komputer untuk mencari sumbernya.", t.hitung(pelakuMati))
			if t.hitung(pelakuMati) == 0 {
				t.Status, t.Ket = pelakuBerakhir, "Prosesnya sudah berakhir sendiri."
			}
		}
		l.taruhVirus(t)
		l.catat("info", "Perilaku %s: %s", t.Ancaman, t.Ket)
		return t.Nama + ": " + t.Ket, errors.Join(g...)
	case "lanjut", "izinkan":
		if err := l.kfg.Ubah(func(k *Konfigurasi) {
			if !slices.Contains(k.PerilakuDiizinkan, t.Kunci) {
				k.PerilakuDiizinkan = append(k.PerilakuDiizinkan, t.Kunci)
			}
		}); err != nil {
			return "", err
		}
		err := lanjutkanBeku(t)
		if err == nil {
			t.Status, t.Ket = pelakuLanjut, "Diizinkan pengguna; kegiatan yang sama tidak diperingatkan lagi."
		}
		l.taruhVirus(t)
		l.catat("info", "Perilaku %s diizinkan pengguna: %s", t.Ancaman, t.Nama)
		if err != nil {
			return "", fmt.Errorf("sebagian gagal dilanjutkan: %w", err)
		}
		return "Kegiatan " + t.Nama + " diizinkan.", nil
	}
	return "", errors.New("aksi tidak dikenal")
}
