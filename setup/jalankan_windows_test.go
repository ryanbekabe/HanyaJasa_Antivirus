package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestEkstrak(t *testing.T) {
	buat := func(nama ...string) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for _, n := range nama {
			w, _ := z.Create(n)
			w.Write([]byte("isi " + n))
		}
		z.Close()
		return b.Bytes()
	}
	d := t.TempDir()
	if err := ekstrak(buat("HanyaJasaAV.exe", "hjav.exe", "../lain.exe"), d); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "hjav.exe")); string(b) != "isi hjav.exe" {
		t.Fatalf("isi salah: %q", b)
	}
	if e, _ := os.ReadDir(d); len(e) != 2 {
		t.Fatalf("%d berkas, mau 2", len(e))
	}
	if ekstrak(buat("hjav.exe"), t.TempDir()) == nil || ekstrak(nil, t.TempDir()) == nil {
		t.Fatal("isi tidak lengkap diterima")
	}
}

// Di GitHub Actions UAC menyetujui sendiri; di komputer biasa uji ini akan menampilkan izin Administrator.
func TestJalankanAdmin(t *testing.T) {
	if os.Getenv("HJAV_UJI_PASANG") != "1" {
		t.Skip("HJAV_UJI_PASANG tidak diatur")
	}
	k, err := jalankanAdmin(filepath.Join(os.Getenv("SystemRoot"), `System32\cmd.exe`), "/c", "exit", "7")
	if err != nil || k != 7 {
		t.Fatalf("kode %d, galat %v", k, err)
	}
	if _, err := jalankanAdmin(filepath.Join(t.TempDir(), "tidak ada.exe")); err == nil {
		t.Fatal("program yang tidak ada dianggap berhasil")
	}
}
