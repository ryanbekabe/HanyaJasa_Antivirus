package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hanyajasa/antivirus/internet"
	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
	"hanyajasa/antivirus/tanda"
)

// Peristiwa adalah catatan kejadian untuk dasbor dan log.
type Peristiwa struct {
	Waktu string `json:"waktu"`
	Jenis string `json:"jenis"` // ancaman | info | galat
	Pesan string `json:"pesan"`
}

// Tugas adalah pemindaian yang sedang/terakhir berjalan.
type Tugas struct {
	Jenis     string        `json:"jenis"`
	Target    []string      `json:"target"`
	Mulai     string        `json:"mulai"`
	Selesai   string        `json:"selesai,omitempty"`
	Berjalan  bool          `json:"berjalan"`
	Diperiksa int           `json:"diperiksa"`
	Dilewati  int           `json:"dilewati"`
	Sekarang  string        `json:"sekarang"`
	Ancaman   []mesin.Hasil `json:"ancaman"`
	batal     context.CancelFunc
}

type antrePindai struct {
	jenis  string
	target []string
	kabari bool
}

// Layanan menyatukan semua bagian antivirus.
type Layanan struct {
	dir       string
	kfg       *Penyimpan
	pemindai  *mesin.Pemindai
	karantina *mesin.Karantina
	exe       string

	mu            sync.Mutex
	peristiwa     []Peristiwa
	tugas         *Tugas
	pantauStop    context.CancelFunc
	aplikasi      KeadaanAplikasi
	antrean       []antrePindai
	jedaSampai    time.Time // nol = tidak dijeda
	jedaTimer     *time.Timer
	ancamanBaru   atomic.Bool                 // ada ancaman sejak dasbor terakhir dibuka
	temuan        map[[3]string]sistem.Temuan // sumber startup yang sudah ditampilkan (jenis, lokasi, nama)
	pendengar     net.Listener
	beralih       atomic.Bool // port sedang diserahkan ke versi baru
	ipBahaya      *internet.DaftarIP
	program       catatanProgram
	buronan       keadaanBuronan
	ransomware    perisaiRansomware
	virus         keadaanVirus
	awasi         keadaanAwasi
	lan           keadaanLAN
	winMati       map[string]bool // perlindungan Windows yang sedang mati (nama butir pemeriksaan)
	baki          keadaanBaki
	pusat         keadaanPusat
	pindaiPegawai atomic.Bool // pemindaian terakhir dimulai akun biasa
	kunciTanda    sync.Mutex  // satu perubahan tanda-saya.txt dalam satu waktu
	sibuk         sync.Mutex  // satu pembaruan/penerapan dalam satu waktu
}

func layananBaru(dir string) (*Layanan, error) {
	k, err := bukaKonfigurasi(dir)
	if err != nil {
		return nil, fmt.Errorf("konfigurasi rusak: %w", err)
	}
	exe, _ := os.Executable()
	l := &Layanan{dir: dir, kfg: k, exe: exe, karantina: &mesin.Karantina{Dir: filepath.Join(dir, "karantina")}}
	l.pemindai = mesin.PemindaiBaru(mesin.BasisBaru())
	l.pemindai.Dikecualikan = l.dikecualikan
	l.pemindai.HashAman = l.hashAman
	l.muatBasis()
	l.muatIP()
	l.muatAlarm()
	l.muatVirus()
	return l, nil
}

func samaJalur(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func diBawah(jalur, akar string) bool {
	jalur, akar = filepath.Clean(jalur), filepath.Clean(akar)
	if samaJalur(jalur, akar) {
		return true
	}
	return len(jalur) > len(akar) && samaJalur(jalur[:len(akar)], akar) &&
		(jalur[len(akar)] == filepath.Separator || strings.HasSuffix(akar, string(filepath.Separator)))
}

func (l *Layanan) dikecualikan(j string) bool {
	if diBawah(j, l.dir) || (l.exe != "" && samaJalur(j, l.exe)) {
		return true
	}
	for _, p := range l.kfg.Ambil().Pengecualian {
		if p != "" && diBawah(j, p) {
			return true
		}
	}
	return false
}

func (l *Layanan) hashAman(s string) bool {
	for _, h := range l.kfg.Ambil().HashDiizinkan {
		if strings.EqualFold(h, s) {
			return true
		}
	}
	return false
}

func (l *Layanan) catat(jenis, format string, a ...any) {
	p := Peristiwa{Waktu: time.Now().Format("2006-01-02 15:04:05"), Jenis: jenis, Pesan: fmt.Sprintf(format, a...)}
	l.mu.Lock()
	l.peristiwa = append(l.peristiwa, p)
	if len(l.peristiwa) > 500 {
		l.peristiwa = l.peristiwa[len(l.peristiwa)-500:]
	}
	l.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(l.dir, "log.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		fmt.Fprintf(f, "%s [%s] %s\r\n", p.Waktu, p.Jenis, p.Pesan)
		f.Close()
	}
}

func (l *Layanan) daftarPeristiwa() []Peristiwa {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Peristiwa, len(l.peristiwa))
	for i, p := range l.peristiwa {
		out[len(out)-1-i] = p
	}
	return out
}

func (l *Layanan) berkasUmpan(s Sumber) string {
	return filepath.Join(l.dir, "umpan", s.Jenis+"-"+internet.NamaAturan(s.Nama)[len(internet.AwalanAturan):]+".txt")
}

// muatBasis menggabungkan tanda bawaan dengan tanda hasil unduhan.
func (l *Layanan) muatBasis() int {
	b := mesin.BasisBaru()
	b.Baca(strings.NewReader(tanda.Bawaan()), "bawaan")
	b.BacaAman(tanda.Aman)
	for _, s := range l.kfg.Ambil().Sumber {
		if s.Jenis != "tanda" || !s.Aktif {
			continue
		}
		if f, err := os.Open(l.berkasUmpan(s)); err == nil {
			b.Baca(f, s.Nama)
			f.Close()
		}
	}
	if f, err := os.Open(l.berkasTandaSaya()); err == nil {
		b.Baca(f, "saya")
		f.Close()
	}
	l.pemindai.GantiBasis(b)
	l.pemindai.MaksUkuran = int64(l.kfg.Ambil().MaksUkuranMB) << 20
	return b.Jumlah()
}

func (l *Layanan) umpan(jenis string) ([]string, []netip.Prefix) {
	var dom []string
	var ip []netip.Prefix
	for _, s := range l.kfg.Ambil().Sumber {
		if s.Jenis != jenis || !s.Aktif {
			continue
		}
		f, err := os.Open(l.berkasUmpan(s))
		if err != nil {
			continue
		}
		if jenis == "domain" {
			dom = append(dom, internet.BacaDomain(f)...)
		} else {
			ip = append(ip, internet.BacaIP(f)...)
		}
		f.Close()
	}
	return dom, ip
}

func (l *Layanan) muatIP() {
	_, ip := l.umpan("ip")
	l.mu.Lock()
	l.ipBahaya = internet.DaftarIPBaru(ip)
	l.mu.Unlock()
}

// tangani memutuskan tindakan atas hasil pemindaian.
func (l *Layanan) tangani(h *mesin.Hasil, sumber string, munculkan bool) {
	if !h.Ancam() {
		return
	}
	asli := l.kfg.Ambil()
	k := asli.tindakan()
	tindakan, pusat := "dibiarkan (periksa di dasbor)", tindakLapor
	if asli.PantauSaja {
		tindakan = "hanya dilaporkan, Mode Pantau Saja (periksa di dasbor)"
	}
	switch {
	case !karantinaSendiri(k, h.Tingkat):
	case sistem.MilikWindows(h.Jalur): // salah deteksi di sini bisa membuat Windows tidak menyala
		tindakan = "hanya dilaporkan karena berada di folder Windows (periksa di dasbor)"
		h.Alasan = append(h.Alasan, "berada di folder Windows, jadi tidak dikarantina otomatis")
	default:
		if t := l.basmi(*h, sumber, true); t != nil { // sedang berjalan: hentikan dulu, baru berkasnya bisa dipindahkan
			tindakan, pusat = t.Ket, tindakanVirus(t)
			if t.Karantina != "" {
				h.Alasan = append(h.Alasan, "karantina:"+t.Karantina)
			}
		} else if it, err := l.karantina.Masukkan(h.Jalur, h.Ancaman, h.SHA256); os.IsNotExist(err) {
			// pengawas program sering lebih dulu mengarantina berkas yang sama, dan sudah mengabarkannya
			if id := l.baruDikarantina(h); id != "" {
				h.Alasan = append(h.Alasan, "karantina:"+id)
				return
			}
			tindakan = "berkasnya sudah tidak ada"
		} else if err != nil {
			tindakan, pusat = "GAGAL dikarantina: "+err.Error(), tindakGagal
		} else {
			tindakan, pusat = "dikarantina (ID "+it.ID+")", tindakKaran
			h.Alasan = append(h.Alasan, "karantina:"+it.ID)
		}
	}
	asal := ""
	if h.Unduhan != nil {
		asal = "\n" + h.Unduhan.Teks()
	}
	l.kabariPusat(sumberPindai, h.Tingkat, h.Ancaman, pusat)
	l.catat("ancaman", "[%s] %s %s: %s — %s%s", sumber, h.Tingkat, h.Ancaman, h.Jalur, tindakan, strings.Replace(asal, "\n", "; ", 1))
	l.ancamanBaru.Store(true)
	if munculkan {
		sistem.Notifikasi("Ancaman "+h.Tingkat+" ditemukan",
			fmt.Sprintf("%s\n%s\n%s%s", h.Ancaman, filepath.Base(h.Jalur), tindakan, asal), true)
	}
}

// baruDikarantina mencari karantina semenit terakhir untuk berkas yang sama; kosong bila tidak ada.
func (l *Layanan) baruDikarantina(h *mesin.Hasil) string {
	for _, it := range l.karantina.Daftar() {
		if it.SHA256 == h.SHA256 && samaJalur(it.Asal, h.Jalur) && time.Since(it.Waktu) < time.Minute {
			return it.ID
		}
	}
	return ""
}

// ---------- Perlindungan waktu-nyata ----------

func (l *Layanan) aturPantau(aktif bool) {
	l.mu.Lock()
	if l.pantauStop != nil {
		l.pantauStop()
		l.pantauStop = nil
	}
	l.jedaSampai = time.Time{}
	if l.jedaTimer != nil {
		l.jedaTimer.Stop()
		l.jedaTimer = nil
	}
	if !aktif {
		l.mu.Unlock()
		l.catat("info", "Perlindungan waktu-nyata DIMATIKAN")
		return
	}
	ctx, batal := context.WithCancel(context.Background())
	l.pantauStop = batal
	l.mu.Unlock()
	folder := l.folderDipantau()
	p := &mesin.Pemantau{Folder: folder, Kedalaman: 2, Interval: 3 * time.Second, Berkas: func(j string) {
		h := l.pemindai.PindaiBerkas(j)
		l.tangani(&h, "waktu-nyata", true)
		if t := sistem.TujuanStartup(j); t != "" { // pintasan baru di folder Startup
			ht := l.pemindai.PindaiBerkas(t)
			l.tangani(&ht, "tujuan pintasan Startup "+filepath.Base(j), true)
		}
	}}
	go p.Jalankan(ctx)
	l.catat("info", "Perlindungan waktu-nyata AKTIF memantau %d folder: %s", len(folder), strings.Join(folder, "; "))
}

var folderPindahan = sistem.FolderPindahan // diganti saat uji

// folderDipantau adalah folder pilihan pengguna; service menambahkan folder setiap akun di komputer ini.
// Folder yang dipindahkan ke OneDrive atau drive lain dipantau di tempat barunya juga.
func (l *Layanan) folderDipantau() []string {
	f := l.kfg.Ambil().FolderPantau
	ada := func(x string) bool {
		return slices.ContainsFunc(f, func(y string) bool { return samaJalur(filepath.Clean(x), filepath.Clean(y)) })
	}
	if modeService {
		for _, x := range sistem.FolderPenting() {
			if !ada(x) {
				f = append(f, x)
			}
		}
	}
	for _, p := range folderPindahan() {
		if ada(p.Asal) && !ada(p.Kini) {
			f = append(f, p.Kini)
		}
	}
	return mesin.FolderAda(f)
}

// jagaFolder mulai melindungi folder yang baru muncul: akun baru, atau Desktop yang baru dipindahkan ke OneDrive.
func (l *Layanan) jagaFolder(ctx context.Context) {
	lama := l.folderDipantau()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
		kini := l.folderDipantau()
		if slices.Equal(lama, kini) {
			continue
		}
		lama = kini
		if l.pantauJalan() {
			l.aturPantau(true)
		}
		if l.kfg.Ambil().Ransomware && l.alarmRansomware() == nil {
			if p, err := l.aturRansomware(true); err != nil {
				l.catat("galat", "Umpan untuk folder baru: %v", err)
			} else {
				l.catat("info", "%s", p)
			}
		}
	}
}

func (l *Layanan) pantauJalan() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pantauStop != nil
}

// ---------- Pemindaian sesuai permintaan ----------

// mulaiPindai memulai pemindaian; kabari = tampilkan notifikasi hasil walau tidak ada ancaman.
// Berkas/folder dan flashdisk mengantre bila pemindaian lain masih berjalan.
func (l *Layanan) mulaiPindai(jenis string, jalur []string, kabari bool) error {
	var target []string
	switch jenis {
	case "cepat":
		target = sistem.FolderCepat()
	case "penuh":
		target = sistem.SemuaDrive()
	case "jalur", "flashdisk":
		for _, j := range jalur {
			if j = strings.Trim(strings.TrimSpace(j), `"`); j != "" {
				target = append(target, j)
			}
		}
		if len(target) == 0 {
			return fmt.Errorf("jalur kosong")
		}
	default:
		return fmt.Errorf("jenis pemindaian tidak dikenal")
	}
	ctx, batal := context.WithCancel(context.Background())
	t := &Tugas{Jenis: jenis, Target: target, Mulai: time.Now().Format("2006-01-02 15:04:05"), Berjalan: true, batal: batal, Ancaman: []mesin.Hasil{}}
	l.mu.Lock()
	if l.tugas != nil && l.tugas.Berjalan {
		antre := jenis != "cepat" && jenis != "penuh" && len(l.antrean) < 100
		if antre {
			l.antrean = append(l.antrean, antrePindai{jenis, target, kabari})
		}
		l.mu.Unlock()
		batal()
		if antre {
			return nil
		}
		return fmt.Errorf("masih ada pemindaian berjalan")
	}
	l.tugas = t
	l.pindaiPegawai.Store(false)
	l.mu.Unlock()
	l.catat("info", "Pemindaian %s dimulai: %s", jenis, strings.Join(target, "; "))
	go func() {
		sudah := map[string]bool{}
		target := append([]string{}, target...)
		if jenis == "cepat" {
			otomatis, _ := sistem.DaftarOtomatis()
			for _, x := range otomatis {
				if p, _ := sistem.ProgramDituju(x.Perintah); p != "" {
					target = append(target, p)
				}
				if x.Pintasan != "" {
					target = append(target, x.Pintasan)
				}
			}
		}
		for _, akar := range target {
			if sudah[akar] {
				continue
			}
			if _, err := os.Stat(mesin.JalurMentah(akar)); err != nil {
				if jenis == "jalur" {
					l.catat("galat", "Tidak bisa dipindai: %v", err)
				}
				continue
			}
			sudah[akar] = true
			l.pemindai.PindaiJalur(ctx, akar, func(h mesin.Hasil) {
				l.tangani(&h, "pindai "+jenis, false)
				l.mu.Lock()
				t.Sekarang = h.Jalur
				if h.Tingkat == mesin.Dilewati {
					t.Dilewati++
				} else {
					t.Diperiksa++
				}
				if h.Ancam() {
					t.Ancaman = append(t.Ancaman, h)
				}
				l.mu.Unlock()
			})
		}
		l.mu.Lock()
		t.Berjalan, t.Sekarang, t.Selesai = false, "", time.Now().Format("2006-01-02 15:04:05")
		dibatal := ctx.Err() != nil
		n, a := t.Diperiksa, len(t.Ancaman)
		var berikut *antrePindai
		if len(l.antrean) > 0 {
			berikut = &l.antrean[0]
			l.antrean = l.antrean[1:]
		}
		l.mu.Unlock()
		batal()
		status := "selesai"
		if dibatal {
			status = "dibatalkan"
		}
		l.catat("info", "Pemindaian %s %s: %d berkas diperiksa, %d ancaman", jenis, status, n, a)
		pulih := ""
		if jenis == "flashdisk" && !dibatal {
			pulih = l.pulihkanFlashdisk(target[0])
		}
		nama := "Pemindaian " + jenis
		if jenis != "cepat" && jenis != "penuh" {
			nama = target[0]
		}
		if a > 0 {
			sistem.Notifikasi("Ancaman ditemukan", fmt.Sprintf("%s: %d ancaman dari %d berkas. Klik untuk melihat rinciannya.%s", nama, a, n, pulih), true)
		} else if n == 0 && kabari && !dibatal {
			sistem.Notifikasi(judul, nama+": tidak ada berkas yang bisa dipindai."+pulih, false)
		} else if kabari && !dibatal || pulih != "" {
			sistem.Notifikasi(judul, fmt.Sprintf("%s: %d berkas diperiksa, tidak ada ancaman.%s", nama, n, pulih), pulih != "")
		}
		debug.FreeOSMemory() // kembalikan memori bekas pemindaian ke Windows
		if berikut != nil {
			l.mulaiPindai(berikut.jenis, berikut.target, berikut.kabari)
		}
	}()
	return nil
}

// periksaOtomatis memindai program sebuah entri startup. Untuk pintasan, .lnk dan program tujuannya
// sama-sama dipindai; yang dilaporkan adalah hasil terburuk.
func (l *Layanan) periksaOtomatis(t sistem.Temuan) (program string, skrip bool, h mesin.Hasil) {
	program, skrip = sistem.ProgramDituju(t.Perintah)
	h = l.pemindai.PindaiBerkas(program)
	if t.Pintasan != "" {
		if p := l.pemindai.PindaiBerkas(t.Pintasan); p.Skor > h.Skor {
			h = p
		}
	}
	return program, skrip, h
}

func (l *Layanan) ingatTemuan(d []sistem.Temuan) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.temuan == nil {
		l.temuan = map[[3]string]sistem.Temuan{}
	}
	for _, t := range d {
		l.temuan[[3]string{t.Jenis, t.Lokasi, t.Nama}] = t
	}
}

func (l *Layanan) batalPindai() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.antrean = nil
	if l.tugas != nil && l.tugas.batal != nil {
		l.tugas.batal()
	}
}

func (l *Layanan) salinTugas() *Tugas {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tugas == nil {
		return nil
	}
	t := *l.tugas
	t.Ancaman = append([]mesin.Hasil{}, l.tugas.Ancaman...)
	return &t
}

// ---------- Pembaruan ----------

func unduh(s Sumber, tujuan string) (int64, error) {
	if !strings.HasPrefix(s.URL, "https://") {
		return 0, fmt.Errorf("URL harus https://")
	}
	req, _ := http.NewRequest("GET", s.URL, nil)
	req.Header.Set("User-Agent", "HanyaJasa-Antivirus/"+Versi)
	if s.HeaderNama != "" && s.HeaderNilai != "" {
		req.Header.Set(s.HeaderNama, s.HeaderNilai)
	}
	cl := &http.Client{Timeout: 90 * time.Second}
	res, err := cl.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return 0, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	os.MkdirAll(filepath.Dir(tujuan), 0o700)
	f, err := os.Create(tujuan + ".tmp")
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, io.LimitReader(res.Body, 64<<20))
	f.Close()
	if err != nil || n == 0 {
		os.Remove(tujuan + ".tmp")
		if err == nil {
			err = fmt.Errorf("berkas kosong")
		}
		return 0, err
	}
	return n, os.Rename(tujuan+".tmp", tujuan)
}

// perbarui mengunduh semua sumber aktif lalu memuat ulang tanda dan daftar.
func (l *Layanan) perbarui() []string {
	l.sibuk.Lock()
	defer l.sibuk.Unlock()
	var lap []string
	for _, s := range l.kfg.Ambil().Sumber {
		if !s.Aktif || s.URL == "" {
			continue
		}
		n, err := unduh(s, l.berkasUmpan(s))
		if err != nil {
			lap = append(lap, fmt.Sprintf("✗ %s: %v", s.Nama, err))
		} else {
			lap = append(lap, fmt.Sprintf("✓ %s: %d KB", s.Nama, n/1024))
		}
	}
	jt := l.muatBasis()
	l.muatIP()
	l.kfg.Ubah(func(k *Konfigurasi) { k.PembaruanTerakhir = time.Now().Format("2006-01-02 15:04:05") })
	lap = append(lap, fmt.Sprintf("Basis tanda: %d tanda", jt))
	k := l.kfg.Ambil()
	if k.WebAktif {
		lap = append(lap, l.terapkanWebKunci(true))
	}
	if k.IPAktif {
		lap = append(lap, l.terapkanIPKunci(true))
	}
	l.catat("info", "Pembaruan: %s", strings.Join(lap, " | "))
	return lap
}

// perbaruiTanda mengambil tanda HanyaJasa saja (berkas kecil), agar virus yang baru ditemukan cepat dikenali
// tanpa mengunduh ulang semua daftar. Pesan hanya dicatat bila isinya berubah.
func (l *Layanan) perbaruiTanda() bool {
	l.sibuk.Lock()
	defer l.sibuk.Unlock()
	berubah := false
	for _, s := range l.kfg.Ambil().Sumber {
		if !s.Aktif || s.Jenis != "tanda" || s.URL != URLTanda {
			continue
		}
		f := l.berkasUmpan(s)
		lama, _ := os.ReadFile(f)
		if _, err := unduh(s, f); err != nil {
			continue // dicoba lagi pada putaran berikutnya
		}
		baru, err := os.ReadFile(f)
		berubah = berubah || err == nil && !bytes.Equal(lama, baru)
	}
	if berubah {
		l.catat("info", "Tanda virus diperbarui: %d tanda", l.muatBasis())
	}
	return berubah
}

func (l *Layanan) perbaruiBerkala(ctx context.Context) {
	for {
		jam := l.kfg.Ambil().PerbaruiOtomatisJam
		if jam > 0 {
			t, _ := time.Parse("2006-01-02 15:04:05", l.kfg.Ambil().PembaruanTerakhir)
			if time.Since(t) >= time.Duration(jam)*time.Hour {
				l.perbarui()
			} else {
				l.perbaruiTanda()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Minute):
		}
	}
}

// ---------- Internet Security ----------

func (l *Layanan) terapkanWeb(aktif bool) string {
	l.sibuk.Lock()
	defer l.sibuk.Unlock()
	return l.terapkanWebKunci(aktif)
}

func (l *Layanan) terapkanWebKunci(aktif bool) string {
	h := internet.JalurHosts()
	var pesan string
	if aktif {
		dom, _ := l.umpan("domain")
		if len(dom) == 0 {
			return "Perlindungan web: daftar domain belum ada, jalankan Perbarui dulu"
		}
		izin := map[string]bool{}
		for _, d := range l.kfg.Ambil().DomainDiizinkan {
			izin[strings.ToLower(strings.TrimSpace(d))] = true
		}
		n, err := internet.TerapkanHosts(h, dom, izin)
		if err != nil {
			return "Perlindungan web: " + err.Error()
		}
		pesan = fmt.Sprintf("Perlindungan web AKTIF: %d domain berbahaya diblokir", n)
	} else {
		if err := internet.LepasHosts(h); err != nil {
			return "Perlindungan web: " + err.Error()
		}
		pesan = "Perlindungan web DIMATIKAN"
	}
	sistem.Perintah("ipconfig", "/flushdns").Run()
	l.kfg.Ubah(func(k *Konfigurasi) { k.WebAktif = aktif })
	return pesan
}

func (l *Layanan) terapkanIP(aktif bool) string {
	l.sibuk.Lock()
	defer l.sibuk.Unlock()
	return l.terapkanIPKunci(aktif)
}

func (l *Layanan) hapusAturanIP() {
	var sisa []AturanFW
	for _, a := range l.kfg.Ambil().AturanFirewall {
		if a.Jenis == "ip" {
			internet.HapusAturan(a.Nama)
		} else {
			sisa = append(sisa, a)
		}
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.AturanFirewall = sisa })
}

func (l *Layanan) terapkanIPKunci(aktif bool) string {
	l.hapusAturanIP()
	if !aktif {
		l.kfg.Ubah(func(k *Konfigurasi) { k.IPAktif = false })
		return "Blokir IP berbahaya DIMATIKAN"
	}
	_, ip := l.umpan("ip")
	if len(ip) == 0 {
		return "Blokir IP: daftar IP belum ada, jalankan Perbarui dulu"
	}
	nama, err := internet.BlokirIP(internet.AwalanAturan+"IPJahat", ip)
	w := time.Now().Format("2006-01-02 15:04:05")
	l.kfg.Ubah(func(k *Konfigurasi) {
		for _, n := range nama {
			k.AturanFirewall = append(k.AturanFirewall, AturanFW{Nama: n, Jenis: "ip", Target: "daftar IP berbahaya", Waktu: w})
		}
		k.IPAktif = err == nil
	})
	if err != nil {
		return "Blokir IP: " + err.Error()
	}
	if l.firewallWindowsMati() {
		return fmt.Sprintf("Blokir IP terpasang (%d alamat/jaringan) tetapi TIDAK EFEKTIF: Windows Firewall mati", len(ip))
	}
	return fmt.Sprintf("Blokir IP AKTIF: %d alamat/jaringan dalam %d aturan firewall", len(ip), len(nama))
}

func (l *Layanan) blokirProgram(program string) error {
	program = strings.Trim(strings.TrimSpace(program), `"`)
	if st, err := os.Stat(program); err != nil || st.IsDir() {
		return fmt.Errorf("program tidak ditemukan: %s", program)
	}
	nama, err := internet.BlokirProgram(internet.NamaAturan("Prog_"+filepath.Base(program)), program)
	w := time.Now().Format("2006-01-02 15:04:05")
	l.kfg.Ubah(func(k *Konfigurasi) {
		for _, n := range nama {
			k.AturanFirewall = append(k.AturanFirewall, AturanFW{Nama: n, Jenis: "program", Target: program, Waktu: w})
		}
	})
	if err == nil {
		l.catat("info", "Firewall: akses internet %s diblokir", program)
	}
	return err
}

func (l *Layanan) hapusAturan(nama string) error {
	if err := internet.HapusAturan(nama); err != nil && !strings.Contains(err.Error(), "No rules") {
		l.catat("galat", "Hapus aturan %s: %v", nama, err)
	}
	return l.kfg.Ubah(func(k *Konfigurasi) {
		var sisa []AturanFW
		for _, a := range k.AturanFirewall {
			if a.Nama != nama {
				sisa = append(sisa, a)
			}
		}
		k.AturanFirewall = sisa
	})
}

func (l *Layanan) daftarIP() *internet.DaftarIP {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ipBahaya
}
