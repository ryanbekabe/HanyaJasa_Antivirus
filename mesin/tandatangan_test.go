package mesin

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"hanyajasa/antivirus/sistem"
)

func TestNilaiTandaTangan(t *testing.T) {
	p := pemindaiUji(t)
	d := folderUji(t)
	shadow := []byte("vssadmin delete shadows /all ")
	acak := make([]byte, 64<<10) // entropi tinggi = "terkemas"
	for i, x := 0, uint32(1); i < len(acak); i++ {
		x = x*1664525 + 1013904223
		acak[i] = byte(x >> 24)
	}
	pe := func(isi ...[]byte) []byte { return append([]byte("MZ"), bytes.Join(isi, nil)...) }
	p.Basis().Baca(strings.NewReader("pola|Saya.Contoh|60|*|teks:tandabuatansaya\npola|Uji.Lemah|60|*|teks:polalemahkedua"), "uji")

	kasus := []struct {
		nama, keadaan, tingkat string
		skor                   int
		periksa                bool
		isi                    []byte
	}{
		{"cadangan.exe", sistem.TTSah, Bersih, 30, true, pe(shadow)},
		{"cadangan2.exe", sistem.TTTanpa, Mencurigakan, 60, true, pe(shadow)},
		{"cadangan3.exe", sistem.TTAsing, Mencurigakan, 60, true, pe(shadow)},
		{"cadangan4.exe", sistem.TTTakTau, Mencurigakan, 60, true, pe(shadow)},
		{"kemas.exe", sistem.TTSah, Bersih, 20, true, pe(acak)},
		{"kemas2.exe", sistem.TTRusak, Bersih, 55, true, pe(acak)},
		{"kemas3.exe", sistem.TTTolak, Mencurigakan, 70, true, pe(acak)},
		{"dua.exe", sistem.TTSah, Mencurigakan, 99, true, pe(shadow, []byte("polalemahkedua"), acak)}, // 140-30, dibatasi 99
		{"dua2.exe", sistem.TTTanpa, Berbahaya, 140, true, pe(shadow, []byte("polalemahkedua"), acak)},
		{"rusak.exe", sistem.TTRusak, Mencurigakan, 95, true, pe(shadow)},
		// yang tidak boleh ditawar tanda tangan
		{"eicar.exe", sistem.TTSah, Berbahaya, 100, false, pe([]byte(eicar))},
		{"saya.exe", sistem.TTSah, Mencurigakan, 60, false, pe([]byte("tandabuatansaya"))},
		{"Invoice.pdf.exe", sistem.TTSah, Berbahaya, 120, true, pe(shadow)},
		// tidak perlu diperiksa
		{"biasa.exe", sistem.TTRusak, Bersih, 0, false, pe([]byte("halo"))},
		{"skrip.bat", sistem.TTSah, Mencurigakan, 90, false, shadow},
	}
	for _, k := range kasus {
		diperiksa := false
		p.TandaTangan = func(f *os.File) (string, string) { diperiksa = true; return k.keadaan, "PT Contoh" }
		h := p.PindaiBerkas(tulis(t, d, k.nama, k.isi))
		if h.Tingkat != k.tingkat || h.Skor != k.skor || diperiksa != k.periksa {
			t.Errorf("%s (%s): dapat %s skor %d diperiksa %v %v; mau %s skor %d diperiksa %v", k.nama, k.keadaan, h.Tingkat, h.Skor, diperiksa, h.Alasan, k.tingkat, k.skor, k.periksa)
		}
		if h.Tingkat == Bersih && h.Ancaman != "" {
			t.Errorf("%s: bersih tetapi masih bernama %q", k.nama, h.Ancaman)
		}
	}
	p.TandaTangan = nil
	if h := p.PindaiBerkas(tulis(t, d, "tanpafungsi.exe", pe(shadow))); h.Skor != 60 {
		t.Errorf("tanpa pemeriksa: skor %d", h.Skor)
	}
}
