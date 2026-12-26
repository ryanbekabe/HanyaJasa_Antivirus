package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync/atomic"

	"hanyajasa/antivirus/sistem"
)

const (
	penyedia = "HanyaJasa.Com"
	situsWeb = "https://www.hanyajasa.com/"
)

// teksTentang berisi yang biasanya ditanyakan saat meminta bantuan. ket = keterangan ikon; tanda < 0 = tidak diketahui.
func teksTentang(ket string, tanda int, diperbarui string, service bool) string {
	n := "tidak diketahui"
	if tanda >= 0 {
		if diperbarui == "" {
			diperbarui = "belum pernah"
		}
		n = fmt.Sprintf("%d (diperbarui: %s)", tanda, diperbarui)
	}
	untuk := "akun ini saja"
	if service {
		untuk = "semua akun (Service Windows)"
	}
	komputer, _ := os.Hostname()
	return strings.Join([]string{
		judul,
		"Versi " + Versi + " (" + runtime.GOOS + "/" + runtime.GOARCH + ")",
		"",
		"Keadaan: " + barisKedua(ket),
		"Tanda virus: " + n,
		"Melindungi: " + untuk,
		"Nama komputer: " + komputer,
		"",
		"Penyedia: " + penyedia,
		"Situs: " + situsWeb,
		"",
		"Buka situsnya sekarang?",
	}, "\n")
}

var tentangTampil atomic.Bool

// tampilkanTentang menunggu dijawab; diklik lagi selama kotaknya terbuka tidak menambah kotak.
func tampilkanTentang(teks string) {
	if !tentangTampil.CompareAndSwap(false, true) {
		return
	}
	defer tentangTampil.Store(false)
	if sistem.Tanya("Tentang "+judul, teks) {
		if err := sistem.BukaURL(situsWeb); err != nil {
			sistem.Notifikasi(judul, "Situs tidak bisa dibuka: "+err.Error(), false)
		}
	}
}
