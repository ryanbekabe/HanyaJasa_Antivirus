// HanyaJasa Antivirus — antivirus sederhana + Internet Security untuk Windows.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/pembaruan"
	"hanyajasa/antivirus/sistem"
)

// Versi aplikasi (tag rilis harus v<Versi>).
// Variabel agar uji pembaruan bisa mengompilasi versi lain lewat -ldflags -X.
var Versi = "0.1.4"

var bantuan = `HanyaJasa Antivirus ` + Versi + `

Pemakaian:
  HanyaJasaAV.exe                 jalankan perlindungan + buka dasbor di peramban
  HanyaJasaAV.exe latar           jalankan perlindungan tanpa membuka dasbor (untuk autostart)
  hjav.exe pindai <jalur>...      pindai berkas/folder dari baris perintah (kode keluar 1 bila ada ancaman)
       --karantina                sekaligus karantina ancaman
  hjav.exe perbarui               unduh tanda virus, daftar domain & IP berbahaya terbaru
  hjav.exe karantina daftar|pulihkan <id>|hapus <id>
  hjav.exe sumber <program>       cari apa yang membuat program berjalan otomatis (Registry, Service, dll.)
  hjav.exe startup                daftar semua program yang berjalan otomatis
  hjav.exe autostart nyala|mati   jalankan otomatis saat login Windows
  hjav.exe versi

Fitur Perlindungan Web (hosts) dan Firewall memerlukan "Run as administrator".
`

func main() {
	dir, err := folderData()
	if err != nil {
		gagal(err)
	}
	arg := os.Args[1:]
	perintah := ""
	if len(arg) > 0 {
		perintah = strings.TrimLeft(strings.ToLower(arg[0]), "-/")
	}
	switch perintah {
	case "", "latar":
		jalankan(dir, perintah == "")
	case "lanjut": // dipakai pembaruan aplikasi
		lanjutkan(dir, arg[1:])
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
	case "sumber":
		cliSumber(strings.Join(arg[1:], " "))
	case "autostart":
		nyala := len(arg) > 1 && arg[1] == "nyala"
		if err := sistem.Autostart(nyala); err != nil {
			gagal(err)
		}
		fmt.Println("Autostart:", map[bool]string{true: "nyala", false: "mati"}[nyala])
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

func jalankan(dir string, buka bool) {
	k, err := bukaKonfigurasi(dir)
	if err != nil {
		gagal(fmt.Errorf("konfigurasi rusak: %w", err))
	}
	port := k.Ambil().Port
	ln, err := dengarkan(port)
	if err != nil {
		// sudah berjalan: cukup buka dasbornya
		if buka {
			sistem.BukaURL(alamatDasbor(port, tokenDasbor(dir)))
		}
		return
	}
	layani(dir, ln, buka)
}

func alamatDasbor(port int, token string) string {
	return "http://127.0.0.1:" + strconv.Itoa(port) + "/#t=" + token
}

func layani(dir string, ln net.Listener, buka bool) {
	l := buatLayanan(dir)
	l.pendengar = ln
	k := l.kfg.Ambil()
	token := tokenDasbor(dir)
	url := alamatDasbor(k.Port, token)
	l.catat("info", "HanyaJasa Antivirus %s mulai (admin: %v)", Versi, sistem.Admin())
	if k.PantauAktif {
		l.aturPantau(true)
	}
	go l.perbaruiBerkala(context.Background())
	go l.aplikasiBerkala(context.Background())
	go pembaruan.Bersihkan(l.exe)
	if buka {
		go func() { time.Sleep(300 * time.Millisecond); sistem.BukaURL(url) }()
	}
	fmt.Println("Dasbor:", url)
	srv := &http.Server{Handler: penjaga(k.Port, token, l.rute()), ReadHeaderTimeout: 10 * time.Second}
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
	if !karantina {
		l.kfg.k.KarantinaOtomatis = false // hanya untuk proses ini, tidak disimpan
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
	}
	cetakTemuan(h.Temuan)
}

func cetakTemuan(d []sistem.Temuan) {
	for _, t := range d {
		fmt.Printf("[%s] %s (%s)\n    %s\n    %s\n", t.Jenis, t.Nama, t.Status, t.Lokasi, t.Perintah)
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
