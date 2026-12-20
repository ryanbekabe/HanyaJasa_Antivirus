package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrasiURLTanda(t *testing.T) {
	d := t.TempDir()
	lama := `{"port":47110,"sumber":[{"nama":"tanda-hanyajasa","jenis":"tanda","url":"` + urlTandaLama + `","aktif":true},{"nama":"lain","jenis":"ip","url":"https://contoh.example/ip.txt","aktif":true}]}`
	os.WriteFile(filepath.Join(d, "konfigurasi.json"), []byte(lama), 0o600)
	p, err := bukaKonfigurasi(d)
	if err != nil {
		t.Fatal(err)
	}
	s := p.Ambil().Sumber
	if s[0].URL != URLTanda || s[1].URL != "https://contoh.example/ip.txt" {
		t.Fatalf("migrasi salah: %+v", s)
	}
	if konfigurasiBawaan().Sumber[0].URL != URLTanda {
		t.Fatal("bawaan belum memakai URL baru")
	}
}
