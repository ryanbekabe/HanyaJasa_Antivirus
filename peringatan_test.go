package main

import (
	"strings"
	"testing"

	"hanyajasa/antivirus/sistem"
)

func TestPeringatanPerlindungan(t *testing.T) {
	l, err := layananBaru(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.FolderPantau = nil; k.WebAktif, k.IPAktif = true, true })
	l.aturPantau(true)
	defer l.aturPantau(false)
	catat := func(av, fw string) int {
		return len(l.catatPerlindungan([]sistem.ButirAman{{Nama: "Antivirus utama", Status: av}, {Nama: "Windows Firewall", Status: fw}}))
	}
	cek := func(apa string, baru, mauBaru int, warna sistem.Warna, isi string) {
		t.Helper()
		if w, ket := l.keadaan(); baru != mauBaru || w != warna || !strings.Contains(ket, isi) {
			t.Errorf("%s: baru %d (mau %d), warna %d (%s)", apa, baru, mauBaru, w, ket)
		}
	}
	cek("aman", catat(sistem.AmanBaik, sistem.AmanBaik), 0, sistem.Hijau, "terlindungi")
	cek("mati", catat(sistem.AmanBahaya, sistem.AmanBahaya), 2, sistem.Kuning, "Antivirus & Firewall MATI")
	cek("masih mati", catat(sistem.AmanBahaya, sistem.AmanBahaya), 0, sistem.Kuning, "MATI")
	cek("tidak terbaca", catat(sistem.AmanTakTahu, sistem.AmanTakTahu), 0, sistem.Kuning, "MATI")
	cek("pulih", catat(sistem.AmanBaik, sistem.AmanBaik), 0, sistem.Hijau, "terlindungi")
	cek("mati lagi", catat(sistem.AmanBaik, sistem.AmanBahaya), 1, sistem.Kuning, "Windows: Firewall MATI")
}
