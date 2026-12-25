// Pemasang satu berkas (setup.exe) HanyaJasa Antivirus. Kedua .exe tertanam di dalamnya, jadi tidak mengunduh apa pun.
// Pemasangannya sendiri dikerjakan perintah "pasang" milik aplikasi. Dibuat oleh setup/buat.sh.
//
//	setup.exe        bertanya dulu, lalu membuka dasbor
//	setup.exe /S     tanpa tampilan (Windows tetap boleh menampilkan izin Administrator)
//	/SERVICE         lindungi semua akun lewat Service Windows dan kunci pengaturannya
//	/PANTAU-SAJA     mulai dengan Mode Pantau Saja
//	/LENGKAP         nyalakan juga Perisai Ransomware, Perlindungan Web, dan Blokir IP
package main

import (
	"os"
	"strings"
)

// Versi diisi saat dibangun: -ldflags "-X main.Versi=X.Y.Z".
var Versi = "0.0.0"

const judul = "HanyaJasa Antivirus"

// Kode keluar mengikuti kode Windows Installer. Didaftarkan di Partner Center, jadi jangan diubah.
const (
	kodeSukses       = 0
	kodeDiskPenuh    = 112
	kodeDibatalkan   = 1602
	kodeGagal        = 1603
	kodeSedangPasang = 1618
	kodeLebihBaruAda = 1638
	kodeParameter    = 1639
	kodeMulaiUlang   = 3010
)

type pilihan struct {
	senyap        bool
	service       bool // jalankan sebagai Service Windows untuk semua akun
	pantauSaja    bool
	lengkap       bool
	kerja         bool   // proses berhak admin yang dipanggil pemasang ini sendiri
	dir, pengguna string // milik pengguna yang membuka pemasang; UAC bisa memakai akun admin lain
}

func bacaPilihan(arg []string) (p pilihan, ok bool) {
	for i := 0; i < len(arg); i++ {
		switch strings.ToLower(strings.TrimLeft(arg[i], "/-")) {
		case "s", "silent", "quiet", "q":
			p.senyap = true
		case "service":
			p.service = true
		case "pantau-saja":
			p.pantauSaja = true
		case "lengkap":
			p.lengkap = true
		case "kerja":
			if i+2 >= len(arg) {
				return p, false
			}
			p.kerja, p.dir, p.pengguna = true, arg[i+1], arg[i+2]
			i += 2
		default:
			return p, false
		}
	}
	return p, true
}

// kodeDari menerjemahkan kode keluar perintah "pasang".
func kodeDari(k int) int {
	if k == kodeSukses || k == kodeMulaiUlang {
		return k
	}
	return kodeGagal
}

func main() {
	p, ok := bacaPilihan(os.Args[1:])
	if !ok {
		os.Exit(kodeParameter)
	}
	os.Exit(jalankan(p))
}
