// HanyaJasa Antivirus — antivirus sederhana + Internet Security untuk Windows.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// Versi aplikasi (tag rilis harus v<Versi>).
// Variabel agar uji pembaruan bisa mengompilasi versi lain lewat -ldflags -X.
var Versi = "0.13.0"

var bantuan = `HanyaJasa Antivirus ` + Versi + `

Pemakaian:
  HanyaJasaAV.exe                 jalankan perlindungan + buka dasbor di peramban
  HanyaJasaAV.exe latar           jalankan perlindungan tanpa membuka dasbor (untuk autostart)
  hjav.exe pindai <jalur>...      pindai berkas/folder dari baris perintah (kode keluar 1 bila ada ancaman)
       --karantina                sekaligus karantina ancaman
  hjav.exe perbarui               unduh tanda virus, daftar domain & IP berbahaya terbaru
  hjav.exe karantina daftar|pulihkan <id>|hapus <id>
  hjav.exe sumber <program>       cari apa yang membuat program berjalan otomatis (Registry, Service, dll.)
  hjav.exe tandatangan <berkas>   periksa tanda tangan digital sebuah program
  hjav.exe startup                daftar semua program yang berjalan otomatis
  hjav.exe periksa                periksa pengaturan keamanan Windows (hanya membaca)
  hjav.exe lan                    perangkat di jaringan, layanan terbuka, dan folder berbagi (hanya membaca)
  hjav.exe autostart nyala|mati   jalankan otomatis saat login Windows
  hjav.exe pantau-saja nyala|mati ancaman hanya dilaporkan, tidak dimatikan atau dikarantina
  hjav.exe pusat daftar <kode>|lepas|status  laporkan keadaan komputer ini ke HanyaJasa Pusat di jaringan sendiri
  hjav.exe service [nyala|mati]   lindungi semua akun lewat Service Windows; pengaturan dikunci untuk akun biasa
  HanyaJasaAV.exe pasang          pasang ke C:\Program Files\HanyaJasa Antivirus (meminta hak admin)
       --service                  sekaligus sebagai Service Windows
       --pantau-saja              mulai dengan Mode Pantau Saja
       --lengkap                  nyalakan juga Perisai Ransomware, Perlindungan Web, dan Blokir IP
  HanyaJasaAV.exe copot           copot aplikasi terpasang
  hjav.exe versi

Hanya satu HanyaJasa Antivirus yang berjalan; membukanya lagi hanya menampilkan dasbor.

Fitur Perlindungan Web (hosts) dan Firewall memerlukan "Run as administrator".
`

func main() {
	arg := os.Args[1:]
	perintah := ""
	if len(arg) > 0 {
		perintah = strings.TrimLeft(strings.ToLower(arg[0]), "-/")
	}
	if perintah == "service-jalan" {
		jalankanSebagaiService()
		return
	}
	modeService = os.Getenv("HJAV_DATA") == "" && sistem.ServiceTerpasang()
	dir, err := folderData()
	if err != nil {
		gagal(err)
	}
	sistem.FolderPintasan = dir
	if modeService {
		sistem.FolderPintasan = os.TempDir() // folder data tidak terbaca Explorer milik pengguna
		if slices.Contains(butuhAdmin, perintah) && !sistem.Admin() {
			gagal(fmt.Errorf("pengaturan komputer ini dikunci; jalankan lagi sebagai Administrator"))
		}
	}
	switch perintah {
	case "", "latar":
		jalankan(dir, perintah == "")
	case "pusat":
		cliPusat(dir, arg[1:])
	case "service":
		cliService(arg[1:])
	case "baki": // dinyalakan service di setiap akun yang masuk
		jalankanBaki(dir)
	case "izinkan-sesi":
		if len(arg) != 2 || !modeService {
			gagal(fmt.Errorf("perintah ini dipakai ikon di dekat jam"))
		}
		if err := izinkanSesi(dir, arg[1]); err != nil {
			gagal(err)
		}
	case "ganti-service": // dipakai pembaruan aplikasi
		if len(arg) == 2 && modeService {
			if err := gantiService(dir, arg[1]); err != nil {
				gagal(err)
			}
		}
	case "lanjut": // dipakai pembaruan aplikasi
		lanjutkan(dir, arg[1:])
	case "pasang":
		perintahPasang(dir, arg[1:])
	case "copot":
		perintahCopot(dir, arg[1:])
	case "menu": // menu klik kanan Explorer
		perintahMenu(dir, arg[1:])
	case "pindai":
		os.Exit(cliPindai(dir, arg[1:]))
	case "perbarui":
		l := buatLayanan(dir)
		for _, b := range l.perbarui() {
			fmt.Println(b)
		}
	case "karantina":
		cliKarantina(dir, arg[1:])
	case "startup":
		daftar, galat := sistem.DaftarOtomatis()
		cetakTemuan(daftar)
		for _, g := range galat {
			fmt.Println("Galat:", g)
		}
	case "tandatangan":
		cliTandaTangan(strings.Join(arg[1:], " "))
	case "periksa":
		cliPeriksa()
	case "lan":
		cliLAN(dir)
	case "sumber":
		cliSumber(strings.Join(arg[1:], " "))
	case "autostart":
		nyala := len(arg) > 1 && arg[1] == "nyala"
		if err := sistem.Autostart(nyala); err != nil {
			gagal(err)
		}
		fmt.Println("Autostart:", map[bool]string{true: "nyala", false: "mati"}[nyala])
	case "pantau-saja":
		cliPantauSaja(dir, arg[1:])
	case "versi", "v", "version":
		fmt.Println("HanyaJasa Antivirus", Versi)
	default:
		fmt.Print(bantuan)
	}
}

func gagal(err error) {
	fmt.Fprintln(os.Stderr, "Galat:", err)
	sistem.Peringatan("HanyaJasa Antivirus", err.Error())
	os.Exit(2)
}

func buatLayanan(dir string) *Layanan {
	l, err := layananBaru(dir)
	if err != nil {
		gagal(err)
	}
	return l
}

// jalankan menyalakan perlindungan. Hanya satu proses yang boleh berjalan di komputer ini:
// proses kedua cukup membuka dasbor milik yang pertama lalu berakhir.
func jalankan(dir string, buka bool) {
	if buka && arahkan(dir) {
		return
	}
	if modeService {
		bukaService(dir, buka)
		return
	}
	c, err := klienDari(dir)
	if err != nil {
		gagal(err)
	}
	if !sistem.KunciTunggal(dir) {
		if !buka {
			return
		}
		if c.tunggu(15*time.Second, apaSaja) {
			sistem.BukaURL(alamatDasbor(c.port, c.token))
			return
		}
		gagalTampil(fmt.Errorf("HanyaJasa Antivirus sudah berjalan, mungkin di akun Windows lain; dasbornya tidak bisa dibuka dari akun ini"))
	}
	ln, err := dengarkan(c.port)
	if err != nil {
		if _, e := c.status(); e == nil { // v0.1.x berjalan (belum memakai kunci)
			if buka {
				sistem.BukaURL(alamatDasbor(c.port, c.token))
			}
			return
		}
		err = fmt.Errorf("port %d dipakai program lain; ubah \"port\" di %s", c.port, filepath.Join(dir, "konfigurasi.json"))
		if buka {
			gagalTampil(err)
		}
		gagal(err)
	}
	layani(dir, ln, buka)
}

func alamatDasbor(port int, token string) string {
	return "http://127.0.0.1:" + strconv.Itoa(port) + "/#t=" + token
}

func layani(dir string, ln net.Listener, buka bool) {
	l := buatLayanan(dir)
	l.pendengar = ln
	sistem.PrioritasRendah()
	if sistem.Terpasang(l.exe) {
		go func() {
			sistem.HapusAutostartLama()
			sistem.SelaraskanVersi(Versi)
		}()
	}
	k := l.kfg.Ambil()
	token := tokenDasbor(dir)
	port := ln.Addr().(*net.TCPAddr).Port
	url := alamatDasbor(port, token)
	jaga := penjaga(port, token, l.rute())
	if modeService {
		sistem.Kabarkan = l.kabarkan
		jaga = penjagaHak(port, hakToken(dir, token), l.rute())
	}
	l.catat("info", "HanyaJasa Antivirus %s mulai (admin: %v)", Versi, sistem.Admin())
	if k.PantauAktif {
		l.aturPantau(true)
	}
	go l.perbaruiBerkala(context.Background())
	go l.aplikasiBerkala(context.Background())
	go bersihkanLama(l.exe)
	go l.jagaProses(context.Background())
	go l.programBerkala(context.Background())
	if modeService {
		go l.jagaBaki(context.Background())
	} else {
		go l.jagaTray()
	}
	go l.jagaFolder(context.Background())
	go l.jagaUSB(context.Background())
	go l.jagaRansomware(context.Background())
	go l.jagaJadwal(context.Background())
	go l.jagaLAN(context.Background())
	go l.jagaLogin(context.Background())
	go l.jagaPerlindungan(context.Background())
	go l.jagaPusat(context.Background())
	go l.jagaLengkap(context.Background())
	if buka {
		go func() { time.Sleep(300 * time.Millisecond); sistem.BukaURL(url) }()
	}
	fmt.Println("Dasbor:", url)
	srv := &http.Server{Handler: jaga, ReadHeaderTimeout: 10 * time.Second}
	err := srv.Serve(ln)
	if l.beralih.Load() {
		select {} // port diserahkan ke versi baru; alihkan() yang mengakhiri proses ini
	}
	gagal(err)
}

func cliPindai(dir string, arg []string) int {
	l := buatLayanan(dir)
	karantina := false
	var jalur []string
	for _, a := range arg {
		if a == "--karantina" {
			karantina = true
		} else {
			jalur = append(jalur, a)
		}
	}
	if len(jalur) == 0 {
		fmt.Print(bantuan)
		return 2
	}
	// hanya untuk proses ini, tidak disimpan; --karantina adalah permintaan pengguna, jadi mengalahkan Mode Pantau Saja
	if karantina {
		l.kfg.k.PantauSaja = false
	} else {
		l.kfg.k.KarantinaOtomatis = false
	}
	fmt.Printf("Basis tanda: %d\n", l.pemindai.Basis().Jumlah())
	n, ancam := 0, 0
	for _, j := range jalur {
		err := l.pemindai.PindaiJalur(context.Background(), j, func(h mesin.Hasil) {
			n++
			if h.Ancam() {
				ancam++
				l.tangani(&h, "cli", false)
				fmt.Printf("[%s] %s\n    %s (skor %d)\n    %s\n", h.Tingkat, h.Jalur, h.Ancaman, h.Skor, strings.Join(h.Alasan, "; "))
			}
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "Galat:", j, err)
		}
	}
	fmt.Printf("Selesai: %d berkas diperiksa, %d ancaman.\n", n, ancam)
	if ancam > 0 {
		return 1
	}
	return 0
}

func cliTandaTangan(jalur string) {
	if st, err := os.Stat(jalur); err != nil {
		gagal(err)
	} else if st.IsDir() {
		gagal(fmt.Errorf("%s adalah folder", jalur))
	}
	k, p := sistem.TandaTanganBerkas(jalur)
	if k == sistem.TTTakTau {
		k = "tidak bisa diperiksa"
	}
	fmt.Println("Tanda tangan:", k)
	if p != "" {
		fmt.Println("Penanda     :", p)
	}
}

func cliPeriksa() {
	d, err := sistem.PeriksaKeamanan()
	if err != nil {
		gagal(err)
	}
	cetakButir(d)
}

func cetakButir(d []sistem.ButirAman) {
	for _, b := range d {
		fmt.Printf("[%s] %s: %s\n", b.Status, b.Nama, b.Ket)
		if b.Saran != "" {
			fmt.Println("    Saran:", b.Saran)
		}
	}
}

func cliSumber(program string) {
	h, err := sistem.CariSumber(program)
	if err != nil {
		gagal(err)
	}
	if !h.Admin {
		fmt.Println("Catatan: tanpa Administrator sebagian tugas terjadwal tidak terlihat.")
	}
	for _, g := range h.Galat {
		fmt.Println("Galat:", g)
	}
	for _, p := range h.Proses {
		fmt.Printf("Berjalan: %s PID %d sejak %s\n    %s\n    induk: %s\n    %s\n", p.Nama, p.PID, p.Mulai, p.Jalur, strings.Join(p.Rantai, " <- "), p.Petunjuk)
		if p.Pemicu != "" {
			fmt.Printf("    pemicu%s: %s\n", map[bool]string{false: " (kemungkinan)"}[p.Yakin], p.Pemicu)
		}
	}
	cetakTemuan(h.Temuan)
}

func cetakTemuan(d []sistem.Temuan) {
	for _, t := range d {
		fmt.Printf("[%s] %s (%s)\n    %s\n    %s\n", t.Jenis, t.Nama, t.Status, t.Lokasi, t.Perintah)
		if t.Saran != "" {
			fmt.Println("    Saran:", t.Saran)
		}
	}
	fmt.Printf("%d sumber ditemukan.\n", len(d))
}

func cliKarantina(dir string, arg []string) {
	l := buatLayanan(dir)
	if len(arg) == 0 || arg[0] == "daftar" {
		for _, it := range l.karantina.Daftar() {
			fmt.Printf("%s  %s  %s\n    %s\n", it.ID, it.Waktu.Format("2006-01-02 15:04"), it.Ancaman, it.Asal)
		}
		return
	}
	if len(arg) < 2 {
		gagal(fmt.Errorf("ID karantina belum diisi"))
	}
	switch arg[0] {
	case "pulihkan":
		it, err := l.karantina.Cari(arg[1])
		if err != nil {
			gagal(err)
		}
		j, err := l.karantina.Pulihkan(arg[1])
		if err != nil {
			gagal(err)
		}
		l.kfg.Ubah(func(k *Konfigurasi) { k.HashDiizinkan = append(k.HashDiizinkan, it.SHA256) })
		fmt.Println("Dipulihkan ke", j)
	case "hapus":
		if err := l.karantina.Hapus(arg[1]); err != nil {
			gagal(err)
		}
		fmt.Println("Dihapus.")
	default:
		fmt.Print(bantuan)
	}
}
