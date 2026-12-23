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
	tambah := func(sha, nama string, lain ...string) string { // lain: hasil VirusTotal, ketikan penegasan
		return jalankan(`echo tanda_tambah(buronan_db(), $argv[1], $argv[2], $argv[3] ?? "", $argv[4] ?? "");`, append([]string{sha, nama}, lain...)...)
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

	// pengaman: berkas yang belum tercatat sebagai malware
	for _, x := range [][]string{{"", "", "Buka VirusTotal"}, {"ngawur", "", "Buka VirusTotal"}, {"nol", "", "Tidak satu pun mesin"},
		{"sedikit", "ya", "Hanya 1 sampai 4"}, {"tidak-ada", "", "belum pernah melihat"}} {
		if o := tambah(jahat, "Trojan.X", x[0], x[1]); !strings.HasPrefix(o, "TOLAK") || !strings.Contains(o, x[2]) {
			t.Errorf("%q: %s", x, o)
		}
	}
	jalankan(`$d = buronan_db(); $d->exec("INSERT INTO program (sha, nama, ukuran, tingkat, pertama, hasil, rincian) VALUES ('$argv[1]', 'x.exe', 1, 'Bersih', 1, 'bersih', 'VirusTotal: 0 mesin')");
		foreach ([1, 2, 3] as $i) $d->exec("INSERT INTO terlihat (sha, pemasang, waktu) VALUES ('$argv[1]', 'p$i', 1)");`, jahat)
	if o := tambah(jahat, "Trojan.X", "banyak"); !strings.Contains(o, "Terlihat di 3 dari 3 komputer") || !strings.Contains(o, "menilai berkas ini sah") {
		t.Errorf("banyak dipakai: %s", o)
	}
	if o := jalankan(`echo count(tanda_peringatan(buronan_db(), $argv[1], "berbahaya", null)), count(tanda_peringatan(buronan_db(), str_repeat("c", 64), "berbahaya", null));`, jahat); o != "10" {
		t.Errorf("sudah tercatat malware: %s", o)
	}
	jalankan(`buronan_db()->exec("INSERT INTO program (sha, nama, ukuran, tingkat, pertama) VALUES ('" . str_repeat("d", 64) . "', 'LSASS.exe', 1, 'Bersih', 1)");`)
	if o := tambah(strings.Repeat("d", 64), "Trojan.X", "banyak"); !strings.Contains(o, "bawaan Windows") {
		t.Errorf("nama Windows: %s", o)
	}
	if o := jalankan(`echo count(tanda_daftar(buronan_db()));`); o != "0" {
		t.Fatalf("ada yang lolos: %s", o)
	}

	if o := tambah(jahat, "Trojan|Contoh\nsha256", "nol", "TETAP MASUKKAN"); strings.HasPrefix(o, "TOLAK") {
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
