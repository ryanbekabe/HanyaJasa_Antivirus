package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/pusat/protokol"
)

func TestPusatPelapor(t *testing.T) {
	l := layananUji(t)
	var isi []string
	var terakhir protokol.Laporan
	jawab := 200
	saatLapor := func() {}
	m := http.NewServeMux()
	m.HandleFunc("POST /agen/daftar", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(protokol.Terdaftar{ID: "id1", Token: "rahasia-token"})
	})
	m.HandleFunc("POST /agen/lapor", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		isi = append(isi, string(b))
		if r.Header.Get("Authorization") != "Bearer id1.rahasia-token" {
			t.Error("token tidak dikirim")
		}
		if jawab != 200 {
			http.Error(w, `{"galat":"tidak terdaftar"}`, jawab)
			return
		}
		terakhir = protokol.Laporan{}
		json.Unmarshal(b, &terakhir)
		saatLapor()
		o := protokol.Tanda{}
		for _, e := range terakhir.Kejadian {
			o.Diterima = append(o.Diterima, e.ID)
		}
		json.NewEncoder(w).Encode(o)
	})
	s := httptest.NewTLSServer(m)
	defer s.Close()
	kode := protokol.Kode{Alamat: strings.TrimPrefix(s.URL, "https://"), Sidik: protokol.Sidik(s.Certificate().Raw), Rahasia: strings.Repeat("0f", 16)}
	lapor := func() {
		t.Helper()
		if err := l.laporPusat(context.Background()); err != nil {
			t.Fatal(err)
		}
	}

	ancaman := func(nama string) {
		h := mesin.Hasil{Jalur: filepath.Join(t.TempDir(), "Data Budi.exe"), Tingkat: mesin.Berbahaya, Ancaman: "Uji.A (di dalam ZIP: Data Budi.exe)"}
		if nama != "" {
			h.Ancaman = nama
		}
		l.tangani(&h, "pindai", false)
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.PantauSaja = true })

	// belum terdaftar: tidak ada yang dikirim atau disimpan
	ancaman("")
	lapor()
	if len(isi) != 0 || len(l.pusat.antrean) != 0 || l.keadaanPusat() != nil {
		t.Fatal("melapor sebelum didaftarkan")
	}

	palsu := kode
	palsu.Sidik = strings.Repeat("0", 64)
	if _, err := daftarPusat(l.dir, palsu.String()); !errors.Is(err, protokol.ErrSidik) {
		t.Fatal("Pusat palsu diterima:", err)
	}
	if _, err := daftarPusat(l.dir, kode.String()); err != nil {
		t.Fatal(err)
	}

	ancaman("")
	ancaman("")
	ancaman("Saya.Budi")
	lapor()
	if len(terakhir.Kejadian) != 2 || terakhir.Kejadian[0].Nama != "Uji.A" || terakhir.Kejadian[0].Kali != 2 || terakhir.Kejadian[1].Nama != "Saya" || terakhir.Kejadian[0].Tindakan != tindakLapor {
		t.Fatalf("%+v", terakhir.Kejadian)
	}
	if strings.Contains(isi[0], "Budi") || strings.Contains(isi[0], l.dir) {
		t.Fatal("nama berkas atau jalur ikut terkirim:", isi[0])
	}
	if terakhir.Versi != Versi || !terakhir.PantauSaja || terakhir.UsiaTandaJam != -1 {
		t.Errorf("%+v", terakhir)
	}
	if len(l.pusat.antrean) != 0 {
		t.Error("yang sudah diterima masih diantrekan")
	}

	// terulang selama pengiriman: tidak boleh hilang
	ancaman("")
	saatLapor = func() { ancaman("") }
	lapor()
	saatLapor = func() {}
	if len(l.pusat.antrean) != 1 || l.pusat.antrean[0].Kali != 2 {
		t.Errorf("%+v", l.pusat.antrean)
	}

	// Pusat menolak: antrean bertahan, juga setelah aplikasi dijalankan ulang, dan log tidak dipenuhi
	jawab = 401
	for range 3 {
		if err := l.laporPusat(context.Background()); !errors.Is(err, errDitolakPusat) {
			t.Fatal(err)
		}
	}
	n := 0
	for _, p := range l.daftarPeristiwa() {
		if strings.Contains(p.Pesan, "HanyaJasa Pusat gagal") {
			n++
		}
	}
	if n != 1 || l.keadaanPusat().Galat == "" {
		t.Error("catatan galat:", n)
	}
	l.pusat.antrean = nil
	l.muatAntreanPusat()
	if len(l.pusat.antrean) != 1 {
		t.Error("antrean hilang setelah dijalankan ulang")
	}
	jawab = 200
	lapor()
	if len(terakhir.Kejadian) != 1 || l.keadaanPusat().Galat != "" {
		t.Errorf("%+v", terakhir.Kejadian)
	}

	// token tidak pernah keluar lewat dasbor
	r := httptest.NewRecorder()
	l.rute().ServeHTTP(r, httptest.NewRequest("GET", "/api/status", nil))
	k := httptest.NewRecorder()
	l.rute().ServeHTTP(k, httptest.NewRequest("GET", "/api/konfigurasi", nil))
	if !strings.Contains(r.Body.String(), kode.Alamat) || strings.Contains(r.Body.String()+k.Body.String(), "rahasia-token") {
		t.Error("status Pusat salah:", r.Body.String())
	}
}

func TestPusatAntreanDibatasi(t *testing.T) {
	l := layananUji(t)
	if err := (sambunganPusat{ID: "x"}).simpan(l.dir); err != nil {
		t.Fatal(err)
	}
	for i := range protokol.MaksKejadian + 5 {
		l.kabariPusat(sumberPindai, mesin.Berbahaya, "Uji."+strings.Repeat("a", i%70)+string(rune('A'+i/70)), tindakLapor)
	}
	if n := len(l.pusat.antrean); n != protokol.MaksKejadian {
		t.Error(n)
	}
	if os.Remove(jalurPusat(l.dir)) != nil {
		t.Error("tidak bisa dilepas")
	}
}

func TestUsiaTanda(t *testing.T) {
	kini := time.Date(2026, 1, 10, 12, 0, 0, 0, time.Local)
	for a, b := range map[string]int{"": -1, "2026-01-10 09:30:00": 2, "2026-01-07 12:00:00": 72, "2027-01-01 00:00:00": 0} {
		if h := usiaTandaJam(a, kini); h != b {
			t.Errorf("%q: %d", a, h)
		}
	}
}
