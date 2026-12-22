// HanyaJasa Antivirus — antivirus sederhana + Internet Security untuk Windows.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// Versi aplikasi (tag rilis harus v<Versi>).
const Versi = "0.1.2"

const bantuan = `HanyaJasa Antivirus ` + Versi + `

Pemakaian:
  HanyaJasaAV.exe                 jalankan perlindungan + buka dasbor di peramban
  HanyaJasaAV.exe latar           jalankan perlindungan tanpa membuka dasbor (untuk autostart)
  hjav.exe pindai <jalur>...      pindai berkas/folder dari baris perintah (kode keluar 1 bila ada ancaman)
       --karantina                sekaligus karantina ancaman
  hjav.exe perbarui               unduh tanda virus, daftar domain & IP berbahaya terbaru
  hjav.exe karantina daftar|pulihkan <id>|hapus <id>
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
	case "pindai":
		os.Exit(cliPindai(dir, arg[1:]))
	case "perbarui":
		l := buatLayanan(dir)
		for _, b := range l.perbarui() {
			fmt.Println(b)
		}
	case "karantina":
		cliKarantina(dir, arg[1:])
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
	l := buatLayanan(dir)
	k := l.kfg.Ambil()
	token := tokenDasbor(dir)
	url := "http://127.0.0.1:" + strconv.Itoa(k.Port) + "/#t=" + token
	ln, err := dengarkan(k.Port)
	if err != nil {
		// sudah berjalan: cukup buka dasbornya
		if buka {
			sistem.BukaURL(url)
		}
		return
	}
	l.catat("info", "HanyaJasa Antivirus %s mulai (admin: %v)", Versi, sistem.Admin())
	if k.PantauAktif {
		l.aturPantau(true)
	}
	go l.perbaruiBerkala(context.Background())
	if buka {
		go func() { time.Sleep(300 * time.Millisecond); sistem.BukaURL(url) }()
	}
	fmt.Println("Dasbor:", url)
	srv := &http.Server{Handler: penjaga(k.Port, token, l.rute()), ReadHeaderTimeout: 10 * time.Second}
	gagal(srv.Serve(ln))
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
