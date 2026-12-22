package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
)

type alih func(*http.Request) (*http.Response, error)

func (f alih) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestDatabaseVirus: ditambah di server → disajikan api/tanda.php → aplikasi mengambilnya → berkas terdeteksi.
func TestDatabaseVirus(t *testing.T) {
	php := phpUji(t)
	d := t.TempDir()
	f := tulis(t, filepath.Join(d, "jahat.exe"), "program yang ternyata jahat")
	jahat, _ := mesin.HashBerkas(f)
	sah, mati := strings.Repeat("a", 64), strings.Repeat("b", 64)
	circl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path[1:] {
		case sah:
			w.Write([]byte(`{"FileName":"notepad.exe"}`))
		case mati:
			w.WriteHeader(500)
		default:
			w.WriteHeader(404)
		}
	}))
	defer circl.Close()
	dasar, _ := filepath.Abs("tanda/tanda.txt")
	env := append(os.Environ(), "HJ_PROGRAM_DIR="+d, "HJ_PROGRAM_KONF=/tidak-ada", "HJ_CIRCL="+circl.URL+"/", "HJ_TANDA_DASAR="+dasar)
	jalankan := func(kode string, arg ...string) string {
		c := exec.Command(php, append([]string{"-r", `require "server/buronan_inti.php"; require "server/tanda_inti.php"; try { ` + kode + ` } catch (DomainException $e) { echo "TOLAK ", $e->getMessage(); }`}, arg...)...)
		c.Env = env
		sql, _ := os.ReadFile("server/program.sql")
		c.Stdin = bytes.NewReader(sql)
		o, _ := c.CombinedOutput()
		return string(o)
	}
	tulis(t, filepath.Join(d, "program.db"), "")
	if o := jalankan(`buronan_db()->exec(stream_get_contents(STDIN));`); o != "" {
		t.Fatal(o)
	}
	tambah := func(sha, nama string) string {
		return jalankan(`echo tanda_tambah(buronan_db(), $argv[1], $argv[2]);`, sha, nama)
	}

	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	alamat := ln.Addr().String()
	ln.Close()
	c := exec.Command(php, "-S", alamat, "-t", "server/www.hanyajasa.com")
	c.Env = env
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	asli := http.DefaultTransport
	defer func() { http.DefaultTransport = asli }()
	http.DefaultTransport = alih(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != URLTanda {
			t.Errorf("mengunduh %s", r.URL)
		}
		q, _ := http.NewRequest("GET", "http://"+alamat+"/api/tanda.php", nil)
		return asli.RoundTrip(q)
	})
	l := layananUji(t)
	for i := 0; i < 50 && !l.perbaruiTanda(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	bawaan := l.pemindai.Basis().Jumlah()
	if l.perbaruiTanda() {
		t.Error("isi sama dianggap berubah")
	}

	if o := tambah(jahat, "Trojan|Contoh\nsha256"); strings.HasPrefix(o, "TOLAK") {
		t.Fatal(o)
	}
	for sha, mau := range map[string]string{sah: "berkas sah", mati: "tidak bisa dihubungi", jahat: "sudah ada", "x": "64 karakter"} {
		if o := tambah(sha, "Trojan.X"); !strings.HasPrefix(o, "TOLAK") || !strings.Contains(o, mau) {
			t.Errorf("%.8s: %s", sha, o)
		}
	}
	if !l.perbaruiTanda() || l.pemindai.Basis().Jumlah() != bawaan+1 {
		t.Fatalf("tanda baru tidak masuk: %d → %d", bawaan, l.pemindai.Basis().Jumlah())
	}
	if h := l.pemindai.PindaiBerkas(f); h.Tingkat != mesin.Berbahaya || h.Ancaman != "Trojan.Contoh.sha256" {
		t.Errorf("%+v", h)
	}

	// Server bermasalah: database terakhir tetap dipakai
	os.Rename(filepath.Join(d, "program.db"), filepath.Join(d, "x.db"))
	if l.perbaruiTanda() || l.pemindai.PindaiBerkas(f).Tingkat != mesin.Berbahaya {
		t.Error("tanda hilang saat server bermasalah")
	}
	os.Rename(filepath.Join(d, "x.db"), filepath.Join(d, "program.db"))
	jalankan(`tanda_hapus(buronan_db(), $argv[1]);`, jahat)
	if !l.perbaruiTanda() || l.pemindai.PindaiBerkas(f).Tingkat != mesin.Bersih {
		t.Error("tetap terdeteksi setelah dihapus dari database")
	}
}
