//go:build windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestPuraPuraPemeras berjalan di proses terpisah: "menghapus cadangan" (hanya echo) lalu terus menulis denyut.
func TestPuraPuraPemeras(t *testing.T) {
	denyut := os.Getenv("HJ_PEMERAS")
	if denyut == "" {
		t.Skip("hanya dijalankan oleh TestPerilakuWindows")
	}
	time.Sleep(300 * time.Millisecond)
	exec.Command("cmd.exe", "/c", "echo vssadmin delete shadows /all /quiet").Run()
	f, _ := os.Create(denyut)
	for i := 0; i < 1200; i++ {
		f.WriteString("x")
		time.Sleep(50 * time.Millisecond)
	}
}

func TestPerilakuWindows(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("membekukan dan mematikan proses; hanya dijalankan di GitHub Actions")
	}
	l := layananUji(t)
	l.kfg.Ubah(func(k *Konfigurasi) { k.PerilakuBekukan, k.CatatProgram = true, false })
	uji := l.exe
	l.exe = `C:\tidak-ada\HanyaJasaAV.exe`
	d := t.TempDir()
	pemeras := filepath.Join(d, "pemeras.exe")
	salin(t, uji, pemeras)
	ctx, batal := context.WithCancel(context.Background())
	usai := make(chan struct{})
	go func() { l.jagaProses(ctx); close(usai) }()
	t.Cleanup(func() { batal(); <-usai })
	for i := 0; ; i++ {
		ok, g := l.keadaanSeketika()
		if ok {
			break
		}
		if i > 200 || g != "" {
			t.Fatal("pengawasan tidak menyala:", g)
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)

	ukuran := func(j string) int64 {
		if st, err := os.Stat(j); err == nil {
			return st.Size()
		}
		return 0
	}
	berdenyut := func(j string) bool { a := ukuran(j); time.Sleep(700 * time.Millisecond); return ukuran(j) > a }
	jalankan := func(nama string) string {
		t.Helper()
		j := filepath.Join(d, nama)
		c := exec.Command(pemeras, "-test.run=^TestPuraPuraPemeras$")
		c.Env = append(os.Environ(), "HJ_PEMERAS="+j)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		go c.Wait()
		t.Cleanup(func() { c.Process.Kill() })
		return j
	}
	tungguBeku := func(n int) TindakanVirus {
		t.Helper()
		mulai := time.Now()
		for time.Since(mulai) < 15*time.Second {
			if v := l.daftarVirus(); len(v) == n && v[0].Status == pelakuBeku {
				t.Logf("dibekukan dalam %v sejak dijalankan: %+v", time.Since(mulai), v[0])
				return v[0]
			}
			time.Sleep(20 * time.Millisecond)
		}
		ok, g := l.keadaanSeketika()
		t.Fatalf("tidak dibekukan (pengawasan %v %q): %+v", ok, g, l.daftarVirus())
		return TindakanVirus{}
	}

	a := jalankan("a")
	v := tungguBeku(1)
	if v.Ancaman != "Perilaku.HapusCadangan" || v.Nama != "pemeras.exe" {
		t.Errorf("%+v", v)
	}
	if berdenyut(a) {
		t.Fatal("masih berjalan walau dibekukan")
	}
	if _, err := l.tindakVirus(v.ID, "matikan"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pemeras); err != nil {
		t.Error("berkasnya tidak boleh dikarantina:", err)
	}

	b := jalankan("b")
	v = tungguBeku(2)
	if _, err := l.tindakVirus(v.ID, "lanjut"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if !berdenyut(b) {
		t.Fatal("tidak berjalan lagi")
	}
	c := jalankan("c") // sudah diizinkan
	time.Sleep(3 * time.Second)
	if len(l.daftarVirus()) != 2 || !berdenyut(c) {
		t.Errorf("yang diizinkan tetap ditindak: %+v", l.daftarVirus()[0])
	}
}
