package main

import (
	"bytes"
	"context"
	"errors"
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

	"hanyajasa/antivirus/dasbor"
	"hanyajasa/antivirus/mesin"
)

// TestBuronan: daftar → cocok lokal → persetujuan → sampel.php sungguhan → Telegram tiruan → hilang dari daftar.
func TestBuronan(t *testing.T) {
	php := phpUji(t)
	if m, _ := exec.Command(php, "-m").Output(); !strings.Contains(string(m), "\nzip\n") {
		t.Skip("php tanpa ekstensi zip")
	}
	d := t.TempDir()
	var caption []string
	basis := filepath.Join(d, "program.db")
	sqlUji := func(q string) {
		if o, err := exec.Command(php, "-r", `$d=new PDO("sqlite:".$argv[1]);$d->setAttribute(3,2);$d->exec($argv[2]);`, basis, q).CombinedOutput(); err != nil {
			t.Errorf("%v %s", err, o)
		}
	}
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caption = append(caption, r.FormValue("caption"))
		// Komputer lain mengirim statistik selagi sampel diteruskan: penandaan buronan tidak boleh ikut gagal
		sqlUji("INSERT INTO batas (ip, waktu) VALUES ('uji', 1)")
		io.WriteString(w, `{"ok":true}`)
	}))
	defer tg.Close()
	simpan := filepath.Join(d, "simpan")
	os.Mkdir(simpan, 0o700)
	env := append(os.Environ(), "HJ_PROGRAM_DIR="+d, "HJ_SAMPEL_DIR="+simpan, "HJ_SAMPEL_API="+tg.URL,
		"HJ_SAMPEL_KONF="+tulis(t, filepath.Join(d, "tg.conf"), "TELEGRAM_BOT_TOKEN=RHS\n"),
		"HJ_SAMPEL_GRUP="+tulis(t, filepath.Join(d, "grup.conf"), "SAMPEL_CHAT_ID=-1\n"))
	sql, _ := os.ReadFile("server/program.sql")
	b := exec.Command(php, "-r", `$d=new PDO("sqlite:".$argv[1]);$d->setAttribute(3,2);$d->exec(stream_get_contents(STDIN));`, basis)
	b.Stdin = bytes.NewReader(sql)
	if o, err := b.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, o)
	}
	atur := func(arg ...string) string {
		c := exec.Command(php, append([]string{"server/buronan.php"}, arg...)...)
		c.Env = env
		o, _ := c.CombinedOutput()
		return string(o)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	alamat := ln.Addr().String()
	ln.Close()
	c := exec.Command(php, "-d", "post_max_size=160M", "-S", alamat, "-t", "server/www.hanyajasa.com")
	c.Env = env
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	lamaB, lamaS := urlBuronan, urlSampel
	urlBuronan, urlSampel = "http://"+alamat+"/api/buronan.php", "http://"+alamat+"/api/sampel.php"
	defer func() { urlBuronan, urlSampel = lamaB, lamaS }()
	for i := 0; i < 50; i++ {
		if _, err := unduhBuronan(); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	dicari := func() int {
		t.Helper()
		m, err := unduhBuronan()
		if err != nil {
			t.Fatal(err)
		}
		return len(m)
	}
	jatahBaru := func() { os.Remove(filepath.Join(simpan, "batas.json")) } // semua "komputer" uji ber-IP sama

	isi := "MZ" + strings.Repeat("program yang dicurigai ", 5000)
	komputer := func(isi string) (*Layanan, string) {
		l := layananUji(t)
		f := tulis(t, filepath.Join(t.TempDir(), "aneh.exe"), isi)
		l.catatProgram(context.Background(), []string{f}, 0)
		return l, f
	}
	menunggu := func(l *Layanan) int { x, _ := l.buronanMenunggu(); return len(x) }
	var k []*Layanan
	for i := 0; i < 5; i++ {
		l, _ := komputer(isi)
		k = append(k, l)
	}
	sha := k[0].daftarProgram()[0].SHA256
	k[0].periksaBuronan()
	if menunggu(k[0]) != 0 {
		t.Fatal("meminta berkas yang tidak dicari")
	}
	if o := atur("tambah", strings.ToUpper(sha), "uji"); !strings.Contains(o, "Ditambahkan") || !strings.Contains(atur("daftar"), sha) {
		t.Fatal(o)
	}
	if o := atur("tambah", sha); !strings.Contains(o, "sudah dicari") {
		t.Error(o)
	}

	// Lebih dari 20 MB: ditolak bila ukurannya sudah diketahui, diberi keterangan bila baru diketahui belakangan
	besar, telat := strings.Repeat("a", 64), strings.Repeat("b", 64)
	atur("tambah", telat)
	sqlUji("INSERT INTO program (sha, nama, ukuran, tingkat, pertama) VALUES ('" + besar + "', 'b.exe', 205723296, 'Bersih', 1), ('" + telat + "', 't.exe', 205723296, 'Bersih', 1)")
	if o := atur("tambah", besar); !strings.Contains(o, "Tidak bisa diminta: berkasnya 196 MB") || strings.Contains(atur("daftar"), besar) {
		t.Error(o)
	}
	if o := atur("daftar"); !strings.Contains(o, "TIDAK BISA DIKIRIM") {
		t.Error(o)
	}
	atur("hapus", telat)

	// Berkas yang hanya ada di disk (tidak pernah berjalan, tidak dikarantina) tidak dicari
	lain := layananUji(t)
	tulis(t, filepath.Join(d, "di-disk.exe"), isi)
	lain.periksaBuronan()
	if menunggu(lain) != 0 {
		t.Error("mencari di luar catatan program dan karantina")
	}

	// Bawaan: bertanya dulu, tidak ada yang terkirim
	for _, l := range k[:4] {
		l.periksaBuronan()
		if menunggu(l) != 1 {
			t.Fatalf("permintaan: %+v", l.buronan.tunggu)
		}
	}
	if len(caption) != 0 {
		t.Fatal("terkirim tanpa persetujuan")
	}

	// Isi palsu dengan SHA-256 yang dicari tidak boleh menghabiskan buronan
	z, _ := mesin.ZipSandi("x.exe", []byte("palsu"), mesin.SandiSampel)
	r, _ := http.NewRequest("POST", urlSampel, bytes.NewReader(z))
	for a, b := range map[string]string{"Content-Type": "application/zip", "X-Sha256": sha, "X-Nama": "x", "X-Buronan": "1"} {
		r.Header.Set(a, b)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 400 || dicari() != 1 || len(caption) != 0 {
		t.Errorf("isi palsu: HTTP %d, dicari %d", res.StatusCode, dicari())
	}
	jatahBaru()

	// Kirim otomatis: satu sampel masuk, langsung hilang dari daftar
	k[4].aturBuronan(buronanYa)
	k[4].periksaBuronan()
	if len(caption) != 1 || dicari() != 0 || !strings.Contains(caption[0], "BURONAN ke-1 (maks. 3)") || !strings.Contains(caption[0], sha) || strings.Contains(caption[0], k[4].dir) {
		t.Fatalf("dicari %d, caption %q, galat %q", dicari(), caption, k[4].buronan.galat)
	}
	k[4].periksaBuronan()

	// Permintaan yang telanjur tampil di komputer lain: diterima sampai 3, yang keempat ditolak
	for i, mau := range []string{"terkirim", "terkirim", "sudah menerima cukup"} {
		p, err := k[i].jawabBuronan(sha, true)
		if err != nil || !strings.Contains(p, mau) || menunggu(k[i]) != 0 {
			t.Errorf("komputer %d: %q %v", i, p, err)
		}
	}
	if len(caption) != 3 || !strings.Contains(atur("daftar"), "SELESAI (3 sampel") {
		t.Errorf("%d sampel; %s", len(caption), atur("daftar"))
	}
	k[3].periksaBuronan()
	if menunggu(k[3]) != 0 {
		t.Error("buronan selesai masih ditanyakan")
	}
	if s, _ := filepath.Glob(filepath.Join(simpan, "*.zip")); len(s) > 0 {
		t.Errorf("sampel tertinggal di server: %v", s)
	}
	jatahBaru()

	// Ditolak: tidak ditanyakan lagi, juga setelah aplikasi dibuka ulang
	atur("hapus", sha)
	atur("tambah", sha)
	k[3].periksaBuronan()
	if _, err := k[3].jawabBuronan(sha, false); err != nil {
		t.Fatal(err)
	}
	ulang, _ := layananBaru(k[3].dir)
	ulang.periksaBuronan()
	if menunggu(ulang) != 0 || len(caption) != 3 || dicari() != 1 {
		t.Error("penolakan tidak diingat")
	}

	// Bukan program (tanpa MZ): tetap ditanyakan walau kirim otomatis; berubah sebelum disetujui: tidak dikirim
	l, f := komputer("skrip biasa")
	x := l.daftarProgram()[0].SHA256
	atur("tambah", x)
	l.aturBuronan(buronanYa)
	l.periksaBuronan()
	if menunggu(l) != 1 || len(caption) != 3 {
		t.Error("bukan program tetapi terkirim otomatis")
	}
	tulis(t, f, "skrip lain!")
	if _, err := l.jawabBuronan(x, true); !errors.Is(err, errBerubah) || len(caption) != 3 {
		t.Errorf("berkas berubah: %v", err)
	}

	// Dari karantina
	tulis(t, f, "skrip biasa")
	if _, err := l.karantina.Masukkan(f, "Uji", x); err != nil {
		t.Fatal(err)
	}
	l.periksaBuronan()
	if p, err := l.jawabBuronan(x, true); err != nil || len(caption) != 4 {
		t.Errorf("karantina: %q %v", p, err)
	}

	// Jangan pernah: daftar pun tidak diunduh
	kena := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { kena++ }))
	defer s.Close()
	urlBuronan = s.URL
	k[1].aturBuronan(buronanTidak)
	k[1].periksaBuronan()
	if kena != 0 || k[1].aturBuronan("x") == nil {
		t.Error("pilihan jangan pernah / tidak dikenal")
	}
}

// Jalur internal tim tidak ditampilkan kepada pengguna. README ikut masuk ZIP unduhan sebagai BACA-SAYA.md.
func TestTeksPengguna(t *testing.T) {
	baca, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	promo, _ := os.ReadFile("promosi/layanan-hanyajasa-com.json")
	for n, s := range map[string]string{"dasbor": string(dasbor.HTML), "README": string(baca), "promosi": string(promo)} {
		if strings.Contains(strings.ToLower(s), "telegram") {
			t.Errorf("%s menyebut Telegram", n)
		}
	}
}
