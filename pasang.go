package main

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"hanyajasa/antivirus/internet"
	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/pembaruan"
	"hanyajasa/antivirus/sistem"
)

const judul = "HanyaJasa Antivirus"

func exeTerpasang() string { return filepath.Join(sistem.FolderPasang(), "HanyaJasaAV.exe") }

// versiTerpasang menanyakan versi program di folder pemasangan; kosong bila belum terpasang.
func versiTerpasang() string {
	if _, err := os.Stat(exeTerpasang()); err != nil {
		return ""
	}
	o, err := sistem.Perintah(exeTerpasang(), "versi").Output()
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(o)), judul+" ")
}

// arahkan memastikan yang berjalan adalah aplikasi di folder pemasangan. True berarti
// proses ini sudah selesai tugasnya dan harus berakhir.
func arahkan(dir string) bool {
	if sistem.FolderPasang() == "" || os.Getenv("HJAV_DATA") != "" {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if sistem.Terpasang(exe) {
		if modeService {
			return false
		}
		c, err := klienDari(dir)
		if err != nil {
			return false
		}
		if _, err := c.status(); err != nil {
			// belum berjalan: nyalakan lewat tugas agar berhak admin tanpa UAC
			if sistem.Admin() || sistem.JalankanTugas() != nil || !c.tunggu(20*time.Second, apaSaja) {
				return false
			}
		}
		sistem.BukaURL(alamatDasbor(c.port, c.token))
		return true
	}
	ada := versiTerpasang()
	perbarui := perluPerbarui(ada, Versi, func() bool { return isiSama(exe, exeTerpasang()) })
	tanya := fmt.Sprintf("Pasang HanyaJasa Antivirus %s ke\n%s?\n\nAntivirus akan menyala otomatis saat login, dan salinan lama yang masih berjalan dihentikan."+
		"\n\nPilih Tidak untuk menjalankannya sekali ini saja tanpa dipasang.", Versi, sistem.FolderPasang())
	// Yang sudah terpasang langsung diperbarui; izin Administrator dari Windows sudah menjadi konfirmasinya.
	if perbarui || ada == "" && sistem.Tanya(judul, tanya) {
		pidLama := 0
		if c, err := klienDari(dir); err == nil {
			s, _ := c.status()
			pidLama = s.PID
		}
		if err := mintaPasang(dir); err != nil {
			sistem.PesanTunggu(judul, "Pemasangan dibatalkan: "+err.Error())
			return true
		}
		if c, err := klienDari(dir); err == nil && c.tunggu(90*time.Second, func(s statusKlien) bool {
			return s.Versi == Versi && s.PID != pidLama && samaJalur(s.Exe, exeTerpasang())
		}) {
			sistem.BukaURL(alamatDasbor(c.port, c.token))
		} else {
			sistem.PesanTunggu(judul, "Versi "+Versi+" belum menyala. Mulai ulang komputer, lalu jalankan lagi berkas ini.")
		}
		return true
	}
	if ada != "" {
		return sistem.Perintah(exeTerpasang()).Start() == nil
	}
	return false
}

// perluPerbarui: versi lebih baru, atau versi sama dengan hasil kompilasi berbeda (uji manual).
// Versi lebih lama tidak pernah menimpa yang terpasang.
func perluPerbarui(ada, ini string, sama func() bool) bool {
	return ada != "" && (pembaruan.LebihBaru(ini, ada) || ada == ini && !sama())
}

func isiSama(a, b string) bool {
	x, err1 := mesin.HashBerkas(a)
	y, err2 := mesin.HashBerkas(b)
	return err1 == nil && err2 == nil && x == y
}

// mintaPasang menjalankan pemasangan di proses berhak admin. Folder data & nama pengguna ikut
// dikirim karena UAC bisa memakai akun admin yang berbeda.
func mintaPasang(dir string, opsi ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	u, err := user.Current()
	if err != nil {
		return err
	}
	return sistem.JalankanAdmin(exe, append([]string{"pasang", dir, u.Username}, opsi...)...)
}

// hentikan mengakhiri antivirus yang sedang berjalan, juga aplikasi terpasang yang macet atau tidak menjawab.
func hentikan(dir string) error {
	if modeService {
		if err := sistem.HentikanService(); err != nil {
			return err
		}
	}
	galat := hentikanLewatAPI(dir)
	if sistem.FolderPasang() == "" { // bukan Windows
		return galat
	}
	for i := 0; ; i++ {
		d, err := sistem.DaftarProses()
		if err != nil {
			return errors.Join(galat, err)
		}
		sisa := 0
		for _, p := range d {
			// Hanya program di folder pemasangan. Proses ini dan pemanggilnya tidak ikut dimatikan.
			if p.PID == os.Getpid() || p.PID == os.Getppid() || p.Jalur == "" || !samaJalur(p.Jalur, exeTerpasang()) {
				continue
			}
			sisa++
			if err := sistem.MatikanProses(p.PID, p.Jalur, p.Mulai); err != nil && !errors.Is(err, sistem.ErrProsesBerakhir) {
				galat = err
			}
		}
		if sisa == 0 {
			break
		}
		if i >= 40 {
			return errors.Join(errors.New("versi lama tidak bisa dihentikan; mulai ulang komputer lalu coba lagi"), galat)
		}
		time.Sleep(250 * time.Millisecond)
	}
	bebas := false
	for i := 0; i < 20 && !bebas; i++ { // kunci dilepas Windows sesaat setelah prosesnya berakhir
		if bebas = sistem.KunciTunggal(dir); !bebas {
			time.Sleep(250 * time.Millisecond)
		}
	}
	if !bebas {
		return errors.Join(fmt.Errorf("masih ada HanyaJasa Antivirus lain yang berjalan di luar %s; tutup lewat ikon di dekat jam lalu coba lagi", filepath.Dir(exeTerpasang())), galat)
	}
	sistem.LepasKunci()
	return nil
}

func hentikanLewatAPI(dir string) error {
	if modeService { // sudah dihentikan lewat Windows; yang tersisa hanya ikonnya
		return nil
	}
	c, err := klienDari(dir)
	if err != nil {
		return err
	}
	s, err := c.status()
	if err != nil {
		return nil // tidak berjalan
	}
	mati := func(lama time.Duration) bool {
		for batas := time.Now().Add(lama); time.Now().Before(batas); time.Sleep(200 * time.Millisecond) {
			if _, err := c.status(); err != nil {
				return true
			}
		}
		return false
	}
	if c.panggil("POST", "/api/keluar", struct{}{}, nil) == nil && mati(10*time.Second) {
		return nil
	}
	// v0.1.x belum mengenal /api/keluar. PID didapat dari API bertoken, jadi pasti proses kita.
	p, err := os.FindProcess(s.PID)
	if err != nil || s.PID <= 0 || s.PID == os.Getpid() {
		return fmt.Errorf("versi yang berjalan tidak bisa dihentikan")
	}
	if err := p.Kill(); err != nil {
		return fmt.Errorf("versi yang berjalan tidak bisa dihentikan: %w", err)
	}
	if !mati(10 * time.Second) {
		return fmt.Errorf("versi yang berjalan tidak mau berhenti")
	}
	return nil
}

// salinProgram memasang satu .exe walau berkas lamanya masih terkunci (dipindah ke .lama).
func salinProgram(dari, ke string) error {
	b, err := os.ReadFile(dari)
	if err != nil {
		return err
	}
	if err := os.WriteFile(ke+".baru", b, 0o755); err != nil {
		return err
	}
	pembaruan.KosongkanLama(ke)
	if _, err := os.Stat(ke); err == nil {
		if err := os.Rename(ke, ke+".lama"); err != nil {
			return err
		}
	}
	for i := 0; ; i++ { // antivirus lain kadang mengunci .exe yang baru ditulis
		if err = os.Rename(ke+".baru", ke); err == nil || i >= 20 {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err != nil {
		os.Rename(ke+".lama", ke)
	}
	return err
}

var errMulaiUlang = errors.New("sudah disalin tetapi belum menyala; mulai ulang komputer")

// kodeMulaiUlang adalah kode keluar "pasang" untuk errMulaiUlang (ERROR_SUCCESS_REBOOT_REQUIRED); dibaca setup.exe.
const kodeMulaiUlang = 3010

// opsiPasang adalah pilihan saat memasang.
type opsiPasang struct{ service, pantauSaja, lengkap bool }

// terapkan menulis pilihan ke pengaturan sebelum aplikasi dinyalakan.
func (o opsiPasang) terapkan(dir string) error {
	if !o.pantauSaja && !o.lengkap {
		return nil
	}
	k, err := bukaKonfigurasi(dir)
	if err != nil {
		return err
	}
	return k.Ubah(func(k *Konfigurasi) {
		k.PantauSaja = k.PantauSaja || o.pantauSaja
		if o.lengkap {
			k.mintaLengkap()
		}
	})
}

// pasang menyalin aplikasi ke Program Files dan mendaftarkannya ke Windows (butuh admin).
func pasang(dir, pengguna string, o opsiPasang) (err error) {
	if sistem.FolderPasang() == "" {
		return fmt.Errorf("pemasangan hanya tersedia di Windows")
	}
	if !sistem.Admin() {
		return fmt.Errorf("pemasangan membutuhkan hak Administrator")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if modeService { // ikonnya dibiarkan: ia mengganti dirinya sendiri setelah versi baru menyala
		defer func() {
			if err != nil {
				err = errors.Join(err, sistem.MulaiService())
			}
		}()
		err = sistem.HentikanService()
	} else {
		err = hentikan(dir)
	}
	if err != nil {
		return err
	}
	if !sistem.Terpasang(exe) {
		if err := os.MkdirAll(sistem.FolderPasang(), 0o755); err != nil {
			return err
		}
		for _, j := range pembaruan.Berpasangan(exe) {
			n := "HanyaJasaAV.exe"
			if j != exe {
				n = "hjav.exe"
			}
			if err := salinProgram(j, filepath.Join(sistem.FolderPasang(), n)); err != nil {
				return err
			}
		}
	}
	if o.service || modeService {
		if err := sistem.PasangIntegrasi(exeTerpasang(), "", Versi); err != nil {
			return err
		}
		return nyalakanService(dir, pengguna, o)
	}
	if err := o.terapkan(dir); err != nil {
		return err
	}
	if err := sistem.PasangIntegrasi(exeTerpasang(), pengguna, Versi); err != nil {
		return err
	}
	c, err := klienDari(dir)
	if err != nil {
		return err
	}
	baru := func(s statusKlien) bool { return s.Versi == Versi && samaJalur(s.Exe, exeTerpasang()) }
	if sistem.JalankanTugas() == nil && c.tunggu(20*time.Second, baru) {
		return nil
	}
	if err := sistem.Perintah(exeTerpasang(), "latar").Start(); err != nil {
		return err
	}
	if !c.tunggu(30*time.Second, baru) {
		return fmt.Errorf("versi %s %w", Versi, errMulaiUlang)
	}
	return nil
}

// copot mengembalikan komputer seperti sebelum dipasang. Folder data (karantina, log) disimpan.
func copot(dir string) error {
	if err := hentikan(dir); err != nil {
		return err
	}
	l, err := layananBaru(dir)
	if err != nil {
		return err
	}
	var g []error
	if internet.HitungHosts(internet.JalurHosts()) > 0 {
		if p := l.terapkanWeb(false); l.kfg.Ambil().WebAktif {
			g = append(g, errors.New(p))
		}
	}
	l.terapkanIP(false)
	if _, err := l.matikanRansomware(); err != nil { // cabut berkas umpan, kembalikan kebijakan audit
		g = append(g, err)
	}
	l.lepasVirusBeku()
	sistem.HentikanSesiProses()
	if err := l.lepasLAN(); err != nil {
		g = append(g, err)
	}
	for _, a := range l.kfg.Ambil().AturanFirewall {
		if err := l.hapusAturan(a.Nama); err != nil {
			g = append(g, err)
		}
	}
	if modeService {
		g = append(g, sistem.HapusService())
	}
	g = append(g, sistem.LepasIntegrasi()...)
	pembaruan.Bersihkan(exeTerpasang()) // ikon di akun lain berakhir sesaat setelah service dicopot
	for _, n := range []string{"hjav.exe", "ikon.ico", "HanyaJasaAV.exe.lama", "hjav.exe.lama"} {
		if err := hapusSabar(filepath.Join(sistem.FolderPasang(), n), 5*time.Second); err != nil {
			g = append(g, err)
		}
	}
	err = errors.Join(append(g, sistem.HapusDiriNanti(exeTerpasang()))...)
	if err != nil {
		l.catat("galat", "Sebagian gagal dicopot: %v", err)
	}
	return err
}

func perintahPasang(dir string, arg []string) {
	var o opsiPasang
	var sisa, opsi []string
	for _, a := range arg {
		switch a {
		case "--service":
			o.service = true
		case "--pantau-saja":
			o.pantauSaja = true
		case "--lengkap":
			o.lengkap = true
		default:
			sisa = append(sisa, a)
			continue
		}
		opsi = append(opsi, a)
	}
	arg = sisa
	u, err := user.Current()
	if err != nil {
		gagalTampil(err)
	}
	pengguna := u.Username
	if len(arg) == 2 {
		dir, pengguna = arg[0], arg[1]
	} else if !sistem.Admin() {
		if err := mintaPasang(dir, opsi...); err != nil {
			gagalTampil(err)
		}
		return
	}
	if err := pasang(dir, pengguna, o); err != nil {
		err = fmt.Errorf("pemasangan gagal: %w", err)
		if errors.Is(err, errMulaiUlang) {
			gagalTampilKode(err, kodeMulaiUlang)
		}
		gagalTampil(err)
	}
	fmt.Println("Terpasang di", sistem.FolderPasang())
}

// hapusSabar menghapus berkas yang mungkin masih dibuka sebentar oleh program yang baru berakhir atau antivirus lain.
func hapusSabar(j string, lama time.Duration) error {
	for batas := time.Now().Add(lama); ; time.Sleep(200 * time.Millisecond) {
		if err := os.Remove(j); err == nil || os.IsNotExist(err) {
			return nil
		} else if time.Now().After(batas) {
			return err
		}
	}
}

// perintahCopot: copot [folder data] [--yakin [--tampil]]
// --yakin tidak bertanya dan tidak menampilkan apa pun, karena bisa dijalankan tanpa orang di depan layar.
// --tampil dipakai aplikasi ini sendiri setelah pengguna menjawab pertanyaannya, supaya galatnya tetap terlihat.
func perintahCopot(dir string, arg []string) {
	yakin, tampil := false, false
	for _, a := range arg {
		switch a {
		case "--yakin":
			yakin = true
		case "--tampil":
			tampil = true
		default:
			dir = a
		}
	}
	tanpaPesan = yakin && !tampil
	exe, _ := os.Executable()
	if !sistem.Terpasang(exe) {
		gagalTampil(fmt.Errorf("jalankan copot dari %s", exeTerpasang()))
	}
	if !yakin && !sistem.Tanya(judul, "Copot HanyaJasa Antivirus dari komputer ini?\n\nBlokir domain, IP, dan program yang dipasangnya ikut dilepas. Isi karantina tetap disimpan.") {
		return
	}
	if !sistem.Admin() {
		lanjut := []string{"copot", dir, "--yakin"}
		if !tanpaPesan {
			lanjut = append(lanjut, "--tampil")
		}
		if err := sistem.JalankanAdmin(exe, lanjut...); err != nil {
			gagalTampil(err)
		}
		return
	}
	if err := copot(dir); err != nil {
		gagalTampil(fmt.Errorf("sebagian gagal dicopot: %w", err))
	}
	fmt.Println("HanyaJasa Antivirus sudah dicopot.")
}

// perintahMenu dipanggil menu klik kanan Explorer: titipkan pemindaian ke proses yang sudah berjalan.
func perintahMenu(dir string, arg []string) {
	j := strings.Trim(strings.Join(arg, " "), `"`)
	if strings.HasSuffix(j, ":") {
		j += `\` // Explorer mengirim "D:\" yang terbaca sebagai D:"
	}
	if j == "" {
		return
	}
	c, err := klienDari(dir)
	if err != nil {
		gagalTampil(err)
	}
	if _, err := c.status(); err != nil && !modeService {
		exe, _ := os.Executable()
		if sistem.JalankanTugas() != nil || !c.tunggu(20*time.Second, apaSaja) {
			sistem.Perintah(exe, "latar").Start()
			c.tunggu(20*time.Second, apaSaja)
		}
	}
	if err := c.panggil("POST", "/api/pindai", map[string]any{"jenis": "jalur", "jalur": []string{j}, "kabari": true}, nil); err != nil {
		gagalTampil(fmt.Errorf("pemindaian gagal dimulai: %w", err))
	}
}

// tanpaPesan: galat hanya ditulis dan menjadi kode keluar, tanpa kotak pesan yang menunggu diklik.
var tanpaPesan = os.Getenv("HJAV_DIAM") != ""

func gagalTampil(err error) { gagalTampilKode(err, 2) }

func gagalTampilKode(err error, kode int) {
	fmt.Fprintln(os.Stderr, "Galat:", err)
	if !tanpaPesan {
		sistem.PesanTunggu(judul, err.Error())
	}
	os.Exit(kode)
}
