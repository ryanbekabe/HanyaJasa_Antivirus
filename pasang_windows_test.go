package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/sistem"
)

// TestPasangCopot memasang aplikasi sungguhan ke Program Files lalu mencopotnya.
// Hanya dijalankan di GitHub Actions (HJAV_UJI_PASANG=1), bukan di komputer pengguna.
func TestPasangCopot(t *testing.T) {
	if os.Getenv("HJAV_UJI_PASANG") != "1" {
		t.Skip("HJAV_UJI_PASANG tidak diatur")
	}
	t.Setenv("HJAV_DIAM", "1") // tanpa kotak pesan
	d := t.TempDir()
	exe := filepath.Join(d, "HanyaJasaAV.exe")
	isi := kompilasi(t, exe, ".", "")
	os.WriteFile(filepath.Join(d, "hjav.exe"), isi, 0o755)
	dir, err := folderData()
	if err != nil {
		t.Fatal(err)
	}
	k, err := bukaKonfigurasi(dir)
	if err != nil {
		t.Fatal(err)
	}
	k.Ubah(func(k *Konfigurasi) { k.PerbaruiAplikasi, k.PerbaruiOtomatisJam = false, 0 })
	jalan := func(exe string, arg ...string) {
		t.Helper()
		o, err := exec.Command(exe, arg...).CombinedOutput()
		t.Logf("%s %v: %s", filepath.Base(exe), arg, o)
		if err != nil {
			t.Fatal(err)
		}
	}
	jumlah := func() int {
		o, _ := exec.Command("tasklist", "/fi", "imagename eq HanyaJasaAV.exe", "/fo", "csv", "/nh").Output()
		return strings.Count(string(o), "HanyaJasaAV.exe")
	}

	// Salinan portabel sedang berjalan: pemasangan harus menggantikannya.
	p := exec.Command(exe, "latar")
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	go p.Wait()
	c, _ := klienDari(dir)
	if !c.tunggu(30*time.Second, apaSaja) {
		t.Fatal("versi portabel tidak menyala")
	}
	jalan(exe, "pasang")
	dariPasangan := func(s statusKlien) bool { return samaJalur(s.Exe, exeTerpasang()) }
	if !c.tunggu(30*time.Second, dariPasangan) {
		s, err := c.status()
		t.Fatalf("yang berjalan bukan aplikasi terpasang: %+v %v", s, err)
	}
	if n := jumlah(); n != 1 {
		t.Fatalf("%d proses, mau 1", n)
	}
	if !sistem.TugasTerpasang() {
		t.Fatal("tugas autostart tidak ada")
	}
	x, _ := exec.Command("schtasks", "/query", "/tn", sistem.NamaTugas, "/xml").Output()
	if !strings.Contains(string(x), "HighestAvailable") || !strings.Contains(string(x), exeTerpasang()) {
		t.Fatalf("isi tugas salah:\n%s", x)
	}

	for i := 0; i < 3; i++ { // dibuka berulang dari dua folder
		jalan(exe, "latar")
		jalan(exeTerpasang(), "latar")
	}
	if n := jumlah(); n != 1 {
		t.Fatalf("%d proses setelah dibuka berulang, mau 1", n)
	}

	jalan(exe, "pasang") // pasang ulang menimpa yang berjalan
	if !c.tunggu(30*time.Second, dariPasangan) || jumlah() != 1 {
		t.Fatalf("pasang ulang gagal, %d proses", jumlah())
	}

	// Versi lama tidak menjawab (di sini: port konfigurasinya berubah) tetap harus dihentikan dan diganti.
	lama, _ := c.status()
	k.Ubah(func(k *Konfigurasi) { k.Port++ })
	jalan(exe, "pasang")
	c, _ = klienDari(dir)
	if !c.tunggu(30*time.Second, func(s statusKlien) bool { return dariPasangan(s) && s.PID != lama.PID }) || jumlah() != 1 {
		t.Fatalf("versi lama yang tidak menjawab tidak diganti, %d proses", jumlah())
	}

	// Settings → Apps harus mengikuti versi setelah aplikasi memperbarui diri.
	kunci := `HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall\HanyaJasaAV`
	jalan("reg", "add", kunci, "/v", "DisplayVersion", "/d", "0.0.1", "/f")
	sistem.SelaraskanVersi(Versi)
	if o, _ := exec.Command("reg", "query", kunci, "/v", "DisplayVersion").Output(); !strings.Contains(string(o), Versi) {
		t.Fatalf("versi di Settings tidak selaras: %s", o)
	}

	f := filepath.Join(d, "berkas uji.txt")
	os.WriteFile(f, []byte("aman"), 0o644)
	jalan(exeTerpasang(), "menu", f)
	time.Sleep(3 * time.Second)
	if b, _ := os.ReadFile(filepath.Join(dir, "log.txt")); !strings.Contains(string(b), "berkas uji.txt") {
		t.Fatalf("menu klik kanan tidak memindai:\n%s", b)
	}
	o, err := exec.Command("reg", "query", `HKLM\Software\Classes\*\shell\HanyaJasaAV\command`, "/ve").CombinedOutput()
	if err != nil || !strings.Contains(string(o), `HanyaJasaAV.exe" menu "%1"`) {
		t.Fatalf("menu Explorer: %v %s", err, o)
	}

	jalan(exeTerpasang(), "copot", dir, "--yakin")
	for i := 0; ; i++ {
		_, err := os.Stat(sistem.FolderPasang())
		if os.IsNotExist(err) && jumlah() == 0 && !sistem.TugasTerpasang() {
			break
		}
		if i > 60 {
			t.Fatalf("sisa setelah dicopot: folder %v, %d proses, tugas %v", err, jumlah(), sistem.TugasTerpasang())
		}
		time.Sleep(500 * time.Millisecond)
	}
}
