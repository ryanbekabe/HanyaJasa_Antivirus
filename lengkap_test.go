package main

import (
	"slices"
	"testing"
)

func TestLengkap(t *testing.T) {
	k := Konfigurasi{WebAktif: true}
	k.mintaLengkap()
	if !slices.Equal(k.LengkapTunda, []string{"ip", "ransomware"}) {
		t.Error(k.LengkapTunda)
	}
	l := layananUji(t)
	l.kfg.Ubah(func(k *Konfigurasi) { k.LengkapTunda = []string{"ip", "lain", "web"} })
	// daftarnya belum diunduh: tetap tertunda, dan bertahan di berkas
	if g := l.cobaLengkap(); len(g) != 2 || g["web"] == "" || g["ip"] == "" {
		t.Error(g)
	}
	p, err := bukaKonfigurasi(l.dir)
	if err != nil || !slices.Equal(p.Ambil().LengkapTunda, []string{"ip", "web"}) {
		t.Error(p.Ambil().LengkapTunda, err)
	}
	l.batalLengkap("web")
	if s := l.kfg.Ambil().LengkapTunda; !slices.Equal(s, []string{"ip"}) {
		t.Error("pilihan pengguna harus menang:", s)
	}
}
