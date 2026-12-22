package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSatuProses: membuka aplikasi berkali-kali, dari folder mana pun, hanya menyisakan satu proses.
func TestSatuProses(t *testing.T) {
	if testing.Short() {
		t.Skip("mengompilasi aplikasi")
	}
	d := t.TempDir()
	data := filepath.Join(d, "data")
	os.MkdirAll(data, 0o700)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	atur := func(port int) {
		os.WriteFile(filepath.Join(data, "konfigurasi.json"),
			[]byte(fmt.Sprintf(`{"port":%d,"pantau_aktif":false,"perbarui_otomatis_jam":0,"perbarui_aplikasi":false}`, port)), 0o600)
	}
	atur(port)
	a, b := filepath.Join(d, "a.exe"), filepath.Join(d, "b.exe")
	isi := kompilasi(t, a, ".", "")
	os.WriteFile(b, isi, 0o755)
	t.Setenv("HJAV_DATA", data)

	mulai := func(exe string) (*exec.Cmd, chan struct{}) {
		c := exec.Command(exe, "latar")
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		k := make(chan struct{})
		go func() { c.Wait(); close(k) }()
		return c, k
	}
	berakhir := func(k chan struct{}) bool {
		select {
		case <-k:
			return true
		case <-time.After(15 * time.Second):
			return false
		}
	}
	k, err := klienDari(data) // sebelum aplikasi menyala: keduanya menulis konfigurasi.json
	if err != nil {
		t.Fatal(err)
	}
	utama, selesai := mulai(a)
	defer utama.Process.Kill()
	if !k.tunggu(30*time.Second, apaSaja) {
		t.Fatal("tidak menyala")
	}
	for _, exe := range []string{a, b, b} {
		c, x := mulai(exe)
		if !berakhir(x) {
			c.Process.Kill()
			t.Fatalf("proses kedua (%s) tetap berjalan", filepath.Base(exe))
		}
	}
	// Port lain tidak boleh melahirkan proses kedua (penjagaan port saja tidak cukup).
	atur(port + 1)
	c, x := mulai(b)
	if !berakhir(x) {
		c.Process.Kill()
		t.Fatal("proses kedua dengan port lain tetap berjalan")
	}
	if s, err := k.status(); err != nil || s.PID != utama.Process.Pid {
		t.Fatalf("proses utama berubah: %+v %v", s, err)
	}

	// Pemindaian berkas mengantre, tidak ditolak.
	for _, n := range []string{"x", "y", "z"} {
		f := filepath.Join(d, n+".txt")
		os.WriteFile(f, []byte("aman"), 0o644)
		if err := k.panggil("POST", "/api/pindai", map[string]any{"jenis": "jalur", "jalur": []string{f}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	var log []byte
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		if log, _ = os.ReadFile(filepath.Join(data, "log.txt")); strings.Count(string(log), "1 berkas diperiksa") == 3 {
			break
		}
	}
	if n := strings.Count(string(log), "1 berkas diperiksa"); n != 3 {
		t.Fatalf("%d dari 3 pemindaian selesai:\n%s", n, log)
	}

	atur(port)
	if err := hentikan(data); err != nil {
		t.Fatal(err)
	}
	if !berakhir(selesai) {
		t.Fatal("tidak keluar setelah diminta")
	}
}

func TestJedaDanKeadaan(t *testing.T) {
	l, err := layananBaru(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.FolderPantau = nil; k.WebAktif, k.IPAktif = true, true })
	cek := func(apa string, mau int) {
		t.Helper()
		if w, ket := l.keadaan(); int(w) != mau {
			t.Errorf("%s: warna %d (%s), mau %d", apa, w, ket, mau)
		}
	}
	cek("mati", 1)
	l.aturPantau(true)
	cek("aktif", 0)
	l.jeda(300 * time.Millisecond)
	if l.pantauJalan() {
		t.Error("jeda tidak menghentikan pemantau")
	}
	cek("jeda", 1)
	time.Sleep(700 * time.Millisecond)
	cek("jeda selesai", 0)
	l.jeda(200 * time.Millisecond)
	l.aturPantau(false) // dimatikan pengguna selama jeda: tidak boleh menyala sendiri
	time.Sleep(500 * time.Millisecond)
	if l.pantauJalan() {
		t.Error("jeda menyalakan pemantau yang sudah dimatikan")
	}
	l.aturPantau(true)
	l.ancamanBaru.Store(true)
	cek("ancaman", 2)
	l.aturPantau(false)
	if !konfigurasiBawaan().PindaiUSB {
		t.Error("pindai flashdisk harus aktif sejak awal")
	}
}
