package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// TestPuraPuraVirus bukan uji: dijalankan sebagai proses lain, melahirkan satu anak, lalu menulis denyut.
func TestPuraPuraVirus(t *testing.T) {
	denyut := os.Getenv("HJ_VIRUS")
	if denyut == "" {
		t.Skip("hanya dipakai TestVirusWindows")
	}
	if os.Getenv("HJ_ANAK") != "" {
		c := exec.Command(os.Getenv("HJ_ANAK"), "-test.run=^TestPuraPuraVirus$")
		c.Env = append(os.Environ(), "HJ_VIRUS="+denyut+"-anak", "HJ_ANAK=")
		c.Start()
	}
	f, _ := os.Create(denyut)
	for i := 0; i < 1200; i++ {
		f.WriteString(".")
		time.Sleep(50 * time.Millisecond)
	}
}

// Proses sungguhan: Berbahaya dimatikan beserta anaknya dan dikarantina; Mencurigakan dibekukan, dilanjutkan, dimatikan.
func TestVirusWindows(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("menjalankan dan mematikan proses; hanya dijalankan di GitHub Actions")
	}
	l := layananUji(t)
	d := t.TempDir()
	virus, anak, denyut := filepath.Join(d, "virus ujiПуск.exe"), filepath.Join(d, "anak.exe"), filepath.Join(d, "denyut")
	salin(t, l.exe, anak)
	panjang := func(j string) int64 {
		if st, err := os.Stat(j); err == nil {
			return st.Size()
		}
		return 0
	}
	berdenyut := func(j string) bool { a := panjang(j); time.Sleep(700 * time.Millisecond); return panjang(j) > a }
	jalankan := func() {
		t.Helper()
		os.Remove(denyut)
		os.Remove(denyut + "-anak")
		c := exec.Command(virus, "-test.run=^TestPuraPuraVirus$")
		c.Env = append(os.Environ(), "HJ_VIRUS="+denyut, "HJ_ANAK="+anak)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		go c.Wait()
		t.Cleanup(func() { c.Process.Kill() })
		for i := 0; i < 200 && (panjang(denyut) == 0 || panjang(denyut+"-anak") == 0); i++ {
			time.Sleep(50 * time.Millisecond)
		}
		if !berdenyut(denyut) || !berdenyut(denyut+"-anak") {
			t.Fatal("proses uji tidak berjalan")
		}
	}
	putaran := func() {
		j, err := sistem.ProgramBerjalan()
		if err != nil {
			t.Fatal(err)
		}
		var ada []string // hanya program uji, agar program lain di mesin ini tidak ikut dipindai
		for _, x := range j {
			if filepath.Dir(x) == filepath.Dir(virus) || filepath.Base(x) == filepath.Base(virus) {
				ada = append(ada, x)
			}
		}
		l.catatProgram(context.Background(), ada, 0)
	}

	// Program Mencurigakan memakai tingkat yang disisipkan, karena isi berkasnya sama dengan program uji ini.
	salin(t, l.exe, virus)
	jalankan()
	sha, err := mesin.HashBerkas(virus)
	if err != nil {
		t.Fatal(err)
	}
	ragu := mesin.Hasil{Jalur: virus, SHA256: sha, Tingkat: mesin.Mencurigakan, Ancaman: "Uji.Ragu"}
	l.virusBerjalan(ragu, true)
	v := l.daftarVirus()
	if len(v) != 1 || v[0].Status != pelakuBeku || berdenyut(denyut) || !berdenyut(denyut+"-anak") {
		t.Fatalf("tidak beku: %+v", v)
	}
	if _, err := l.tindakVirus(v[0].ID, "lanjut"); err != nil || !berdenyut(denyut) {
		t.Fatal("tidak berjalan lagi:", err)
	}
	l.virusBerjalan(ragu, true)
	if _, err := l.tindakVirus(l.daftarVirus()[0].ID, "matikan"); err != nil {
		t.Fatal(err)
	}
	if berdenyut(denyut) || berdenyut(denyut+"-anak") {
		t.Fatalf("masih berjalan: %+v", l.daftarVirus()[0])
	}
	if _, err := os.Stat(virus); !os.IsNotExist(err) {
		t.Fatalf("berkas masih ada: %+v", l.daftarVirus()[0])
	}

	// Berbahaya: dari pencatatan program sampai karantina, tanpa bertanya. Isinya dibuat beda agar punya hash sendiri.
	salin(t, l.exe, virus)
	f, _ := os.OpenFile(virus, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("beda")
	f.Close()
	sha, _ = mesin.HashBerkas(virus)
	if n, tolak, err := l.tambahTandaSaya([]string{"sha256|" + sha + "|Uji.Virus"}); n != 1 {
		t.Fatal(tolak, err)
	}
	jalankan()
	mulai := time.Now()
	putaran()
	t.Logf("selesai dalam %v: %+v", time.Since(mulai), l.daftarVirus()[0])
	if v := l.daftarVirus()[0]; v.Status != pelakuMati || v.Karantina == "" || v.Ancaman != "Uji.Virus" {
		t.Fatalf("%+v", v)
	}
	if berdenyut(denyut) || berdenyut(denyut+"-anak") {
		t.Fatal("masih berjalan")
	}
	if _, err := os.Stat(anak); err != nil {
		t.Error("berkas program anak tidak terdeteksi, jadi tidak boleh ikut dikarantina:", err)
	}
}
