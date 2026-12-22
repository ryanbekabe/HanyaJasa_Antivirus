package main

import (
	"bytes"
	"io"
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

// TestKirimSampel menjalankan server/…/sampel.php sungguhan dengan Telegram tiruan.
func TestKirimSampel(t *testing.T) {
	php, err := exec.LookPath("php7.4")
	if err != nil {
		if php, err = exec.LookPath("php"); err != nil {
			t.Skip("php tidak ada")
		}
	}
	modul, _ := exec.Command(php, "-m").Output()
	for _, m := range []string{"zip", "curl", "mbstring"} {
		if !strings.Contains("\n"+strings.ReplaceAll(string(modul), "\r", ""), "\n"+m+"\n") {
			t.Skipf("php tanpa ekstensi %s (server sebenarnya punya)", m)
		}
	}
	var zipMasuk []byte
	var caption, namaZip, chat string
	tolak := false
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, h, err := r.FormFile("document")
		if tolak || err != nil || r.URL.Path != "/botRAHASIA/sendDocument" {
			w.WriteHeader(400)
			io.WriteString(w, `{"ok":false,"error_code":400}`)
			return
		}
		zipMasuk, _ = io.ReadAll(f)
		caption, namaZip, chat = r.FormValue("caption"), h.Filename, r.FormValue("chat_id")
		io.WriteString(w, `{"ok":true}`)
	}))
	defer tg.Close()
	d := t.TempDir()
	simpan, konf := filepath.Join(d, "simpan"), filepath.Join(d, "tg.conf")
	os.Mkdir(simpan, 0o700)
	os.WriteFile(konf, []byte("TELEGRAM_BOT_TOKEN=RAHASIA\nTELEGRAM_CHAT_ID=-100999\n"), 0o600)
	konfGrup := filepath.Join(d, "sampel.conf") // grup khusus sampel, bukan grup notifikasi (-100999)
	os.WriteFile(konfGrup, []byte("SAMPEL_CHAT_ID=-100123\n"), 0o600)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	alamat := ln.Addr().String()
	ln.Close()
	c := exec.Command(php, "-d", "post_max_size=160M", "-S", alamat, "-t", "server/www.hanyajasa.com")
	c.Env = append(os.Environ(), "HJ_SAMPEL_DIR="+simpan, "HJ_SAMPEL_KONF="+konf, "HJ_SAMPEL_GRUP="+konfGrup, "HJ_SAMPEL_API="+tg.URL)
	berkasLog, _ := os.Create(filepath.Join(d, "php.log"))
	defer berkasLog.Close()
	c.Stderr = berkasLog
	logPHP := func() string { b, _ := os.ReadFile(berkasLog.Name()); return string(b) }
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	lama := urlSampel
	urlSampel = "http://" + alamat + "/api/sampel.php"
	defer func() { urlSampel = lama }()
	for i := 0; i < 50; i++ {
		if r, err := http.Get(urlSampel); err == nil {
			r.Body.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	bersih := func() {
		t.Helper()
		if s, _ := filepath.Glob(filepath.Join(simpan, "*.zip")); len(s) > 0 {
			t.Errorf("sampel tertinggal di server: %v", s)
		}
	}
	os.Mkdir(filepath.Join(d, "data"), 0o700)
	l, err := layananBaru(filepath.Join(d, "data"))
	if err != nil {
		t.Fatal(err)
	}

	// 1. dari karantina, nama Unicode
	isi := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$" + "EICAR-STANDARD-" + "ANTIVIRUS-TEST-FILE!$H+H*")
	f := filepath.Join(d, "Счёт 日本.exe")
	os.WriteFile(f, isi, 0o644)
	it, err := l.karantina.Masukkan(f, "EICAR-Test-File", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.kirimSampel(it.ID, "", "baris satu\nbaris\u202e dua"); err != nil {
		t.Fatalf("%v\n%s", err, logPHP())
	}
	bersih()
	for _, x := range []string{"Счёт 日本.exe", "EICAR-Test-File", "baris satu baris dua", "infected", Versi, "OS: " + versiOS(), "30 hari: "} {
		if !strings.Contains(caption, x) {
			t.Errorf("caption tanpa %q:\n%s", x, caption)
		}
	}
	if chat != "-100123" || !strings.HasPrefix(namaZip, "sampel-") || strings.Contains(caption, d) {
		t.Errorf("chat %q nama %q caption %s", chat, namaZip, caption)
	}
	if bytes.Contains(zipMasuk, []byte("EICAR-STANDARD")) {
		t.Error("isi sampel tidak tersandi")
	}
	if u, err := exec.LookPath("unzip"); err == nil {
		z := filepath.Join(d, "masuk.zip")
		os.WriteFile(z, zipMasuk, 0o600)
		if o, err := exec.Command(u, "-p", "-P", mesin.SandiSampel, z).Output(); err != nil || !bytes.Equal(o, isi) {
			t.Errorf("unzip: %v %q", err, o)
		}
		if exec.Command(u, "-t", "-P", "salah", z).Run() == nil {
			t.Error("kata sandi salah diterima")
		}
	}

	// 2. Telegram gagal: pengguna diberi tahu, berkas tetap dihapus, token tidak bocor
	tolak = true
	b := filepath.Join(d, "b.bin")
	os.WriteFile(b, bytes.Repeat([]byte{1, 2, 3}, 1000), 0o644)
	if _, err := l.kirimSampel("", b, ""); err == nil || !strings.Contains(err.Error(), "belum terkirim") {
		t.Errorf("galat Telegram: %v", err)
	}
	tolak = false
	bersih()

	// tanpa grup khusus: ditolak, tidak jatuh ke grup notifikasi
	os.Rename(konfGrup, konfGrup+".x")
	chat = ""
	if _, err := l.kirimSampel("", b, ""); err == nil || chat != "" {
		t.Errorf("tanpa grup khusus: galat %v, chat %q", err, chat)
	}
	os.Rename(konfGrup+".x", konfGrup)
	bersih()

	// 3. kiriman yang tidak sah
	kirim := func(tipe, sha string, isi []byte) int {
		r, _ := http.NewRequest("POST", urlSampel, bytes.NewReader(isi))
		r.Header.Set("Content-Type", tipe)
		r.Header.Set("X-Sha256", sha)
		r.Header.Set("X-Nama", "a")
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	sha := strings.Repeat("a", 64)
	for _, k := range []struct {
		tipe, sha string
		isi       []byte
		mau       int
	}{{"text/plain", sha, zipMasuk, 415}, {"application/zip", "x", zipMasuk, 400}, {"application/zip", sha, []byte("bukan zip"), 400},
		{"application/zip", sha, make([]byte, 21<<20), 413}} {
		if n := kirim(k.tipe, k.sha, k.isi); n != k.mau {
			t.Errorf("%s %d bita: HTTP %d, mau %d", k.tipe, len(k.isi), n, k.mau)
		}
	}
	bersih()

	// 4. batas per IP: 5 per jam (3 sudah terpakai: dua kiriman + satu bukan zip)
	kode := []int{kirim("application/zip", sha, zipMasuk), kirim("application/zip", sha, zipMasuk), kirim("application/zip", sha, zipMasuk)}
	if kode[0] != 200 || kode[1] != 200 || kode[2] != 429 {
		t.Errorf("batas kiriman: %v", kode)
	}
	bersih()
	if strings.Contains(logPHP(), "RAHASIA") {
		t.Error("token Telegram bocor ke log")
	}

	// 5. berkas terlalu besar ditolak sebelum dikirim
	os.WriteFile(b, make([]byte, maksSampel+1), 0o644)
	if _, err := l.kirimSampel("", b, ""); err == nil || !strings.Contains(err.Error(), "lebih besar") {
		t.Errorf("berkas besar: %v", err)
	}
}
