package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

func layananUji(t *testing.T) *Layanan {
	t.Helper()
	d := filepath.Join(t.TempDir(), "data")
	os.Mkdir(d, 0o700)
	l, err := layananBaru(d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.virus.latar.Wait)
	return l
}

func tulis(t *testing.T, j, isi string) string {
	t.Helper()
	if err := os.WriteFile(j, []byte(isi), 0o600); err != nil {
		t.Fatal(err)
	}
	return j
}

func TestTandaSaya(t *testing.T) {
	l := layananUji(t)
	d := t.TempDir()
	f := tulis(t, filepath.Join(d, "a.bin"), "isi yang ditandai sendiri")
	h, err := mesin.HashBerkas(f)
	if err != nil {
		t.Fatal(err)
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.HashDiizinkan = []string{h} }) // pernah dipulihkan dari karantina
	exe, _ := mesin.HashBerkas(l.exe)
	khas := h[:20] // tidak tertanam di program uji; teks yang ada di program sendiri ditolak
	n, tolak, err := l.tambahTandaSaya([]string{
		"sha256|" + strings.ToUpper(h) + "|Trojan.Contoh", h, "", "# komentar",
		"pola|Script.Contoh|70|vbs|teks:Situs-" + khas,
		"pola|Pendek|100|*|teks:abc", "pola|Umum|100|*|hex:00000000000000", "pola|Aksen|70|*|teks:kafé-jahat",
		exe, "pola|Bobot|500|*|teks:panjang-sekali", "rule X { condition: true }", "sha256|123|X", "sha256|" + strings.Repeat("a", 64) + "|",
	})
	if err != nil || n != 2 || len(tolak) != 9 {
		t.Fatalf("masuk %d, tolak %d, %v\n%s", n, len(tolak), err, strings.Join(tolak, "\n"))
	}
	if x := l.pemindai.PindaiBerkas(f); x.Tingkat != mesin.Berbahaya || x.Ancaman != "Trojan.Contoh" {
		t.Errorf("hash: %+v", x)
	}
	v := tulis(t, filepath.Join(d, "b.vbs"), "buka SITUS-"+khas)
	if x := l.pemindai.PindaiBerkas(v); x.Tingkat != mesin.Mencurigakan {
		t.Errorf("pola: %+v", x)
	}
	l2, err := layananBaru(l.dir) // tetap ada setelah aplikasi dibuka lagi
	if err != nil || l2.pemindai.PindaiBerkas(f).Tingkat != mesin.Berbahaya {
		t.Errorf("setelah dimuat ulang: %v", err)
	}
	s, _ := l.tandaSaya()
	if l.hapusTandaSaya("tidak ada") == nil || l.hapusTandaSaya(s[0]) != nil {
		t.Error("hapus")
	}
	if x := l.pemindai.PindaiBerkas(f); x.Tingkat != mesin.Bersih {
		t.Errorf("setelah dihapus: %+v", x)
	}
}

func TestCatatProgram(t *testing.T) {
	l := layananUji(t)
	jalur, err := sistem.ProgramBerjalan()
	saya, _ := os.Executable()
	ada := false
	for _, j := range jalur {
		ada = ada || samaJalur(j, saya)
	}
	if err != nil || !ada {
		t.Fatalf("program uji %s tidak ada di daftar proses (%d program): %v", saya, len(jalur), err)
	}
	d := t.TempDir()
	a, b := tulis(t, filepath.Join(d, "a.exe"), "program a"), tulis(t, filepath.Join(d, "b.exe"), "program b")
	l.catatProgram(context.Background(), []string{a, b, filepath.Join(d, "tidak-ada.exe"), l.exe}, 0)
	p := l.daftarProgram()
	if len(p) != 2 || !p[0].Berjalan || p[0].Nama != "a.exe" || p[0].Terakhir == "" {
		t.Fatalf("%+v", p)
	}
	// ditandai sendiri saat sedang berjalan: terdeteksi pada putaran berikutnya; hanya dilaporkan bila penghentian virus dimatikan
	l.kfg.Ubah(func(k *Konfigurasi) { k.MatikanVirus = false })
	if n, tolak, _ := l.tambahTandaSaya([]string{p[0].SHA256}); n != 1 {
		t.Fatal(tolak)
	}
	l.catatProgram(context.Background(), []string{a}, 0)
	p = l.daftarProgram()
	if p[0].Tingkat != mesin.Berbahaya || p[1].Berjalan {
		t.Errorf("%+v", p)
	}
	if _, err := os.Stat(a); err != nil {
		t.Error("program berjalan ikut dikarantina")
	}
	l2, _ := layananBaru(l.dir)
	if q := l2.daftarProgram(); len(q) != 2 || q[0].Berjalan {
		t.Errorf("dimuat ulang: %+v", q)
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.CatatProgram = false })
	l.kosongkanProgram()
	l.catatProgram(context.Background(), []string{a}, 0)
	if len(l.daftarProgram()) != 0 {
		t.Error("tetap mencatat walau dimatikan")
	}
}

// Tanpa persetujuan tidak boleh ada satu pun permintaan keluar.
func TestStatistikTanpaSetuju(t *testing.T) {
	kena := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { kena++ }))
	defer s.Close()
	lama := urlProgram
	urlProgram = s.URL
	defer func() { urlProgram = lama }()
	l := layananUji(t)
	l.catatProgram(context.Background(), []string{tulis(t, filepath.Join(t.TempDir(), "a.exe"), "a")}, 0)
	l.urusStatistik()
	l.aturStatistik(false, false)
	l.urusStatistik()
	l.aturStatistik(false, true)
	l.urusStatistik()
	if kena != 0 {
		t.Fatalf("%d permintaan tanpa persetujuan", kena)
	}
}

func phpUji(t *testing.T) string {
	t.Helper()
	php, err := exec.LookPath("php7.4")
	if err != nil {
		if php, err = exec.LookPath("php"); err != nil {
			t.Skip("php tidak ada")
		}
	}
	modul, _ := exec.Command(php, "-m").Output()
	for _, m := range []string{"pdo_sqlite", "curl", "mbstring"} {
		if runtime.GOOS == "windows" || !strings.Contains("\n"+string(modul), "\n"+m+"\n") {
			t.Skipf("php tanpa ekstensi %s", m)
		}
	}
	return php
}

func TestStatistikServer(t *testing.T) {
	php := phpUji(t)
	d := t.TempDir()
	db := filepath.Join(d, "program.db")
	osUji := []string{"Windows 11 24H2 (build 26100) x64", "Windows 10 22H2 (build 19045) x86"}
	osAsli, osKini := versiOS, ""
	versiOS = func() string { return osKini }
	defer func() { versiOS = osAsli }()
	sql, _ := os.ReadFile("server/program.sql")
	kueri := func(q string) string {
		t.Helper()
		c := exec.Command(php, "-r", `$d=new PDO("sqlite:".$argv[1]);$d->setAttribute(3,2);if($argv[2]!=="")foreach($d->query($argv[2],PDO::FETCH_NUM) as $r)echo implode("|",$r),"\n";else $d->exec(stream_get_contents(STDIN));`, db, q)
		c.Stdin = strings.NewReader(string(sql))
		o, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, o)
		}
		return strings.TrimSpace(string(o))
	}
	kueri("")
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	alamat := ln.Addr().String()
	ln.Close()
	c := exec.Command(php, "-S", alamat, "-t", "server/www.hanyajasa.com")
	c.Env = append(os.Environ(), "HJ_PROGRAM_DIR="+d)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	lama := urlProgram
	urlProgram = "http://" + alamat + "/api/program.php"
	defer func() { urlProgram = lama }()
	for i := 0; i < 50; i++ {
		if r, err := http.Get(urlProgram); err == nil {
			r.Body.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	var p []*Layanan
	bersama := tulis(t, filepath.Join(d, "bersama.exe"), "sama")
	for i, n := range []string{"satu", "dua"} {
		osKini = osUji[i]
		l := layananUji(t)
		milik := tulis(t, filepath.Join(d, "Счёт "+n+".exe"), n)
		l.catatProgram(context.Background(), []string{bersama, milik}, 0)
		if err := l.aturStatistik(true, false); err != nil {
			t.Fatal(err)
		}
		isi, _ := json.Marshal(l.calonStatistik())
		// Nama folder induk (TestStatistikServer…), bukan "001" yang bisa muncul kebetulan di pengenal acak.
		if strings.Contains(string(isi), filepath.Base(filepath.Dir(d))) || strings.Contains(string(isi), "jalur") {
			t.Fatalf("lokasi folder ikut terkirim: %s", isi)
		}
		if err := l.urusStatistik(); err != nil {
			t.Fatal(err)
		}
		if len(l.calonStatistik().Program) != 0 {
			t.Error("hash yang sudah dikirim akan dikirim lagi")
		}
		p = append(p, l)
	}
	if s := kueri("SELECT nama,(SELECT COUNT(*) FROM terlihat t WHERE t.sha=program.sha) FROM program ORDER BY nama"); s != "bersama.exe|2\nСчёт dua.exe|1\nСчёт satu.exe|1" {
		t.Errorf("isi server:\n%s", s)
	}

	if s := kueri("SELECT DISTINCT os FROM terlihat ORDER BY os"); s != osUji[1]+"\n"+osUji[0] {
		t.Errorf("OS: %s", s)
	}
	if s := kueri("SELECT DISTINCT ip, versi FROM komputer"); s != "127.0.0.1|"+Versi {
		t.Errorf("IP pengirim: %q", s)
	}
	// Persetujuan dari sebelum v0.6.1 belum mencakup IP: server tidak menyimpannya sampai disetujui lagi
	for _, l := range p {
		l.kfg.Ubah(func(k *Konfigurasi) { k.StatistikIP = false })
		l.belumDikirim()
		if err := l.urusStatistik(); err != nil {
			t.Fatal(err)
		}
	}
	if s := kueri("SELECT COUNT(*), SUM(ip <> '') FROM komputer"); s != "2|0" {
		t.Errorf("IP tersimpan tanpa persetujuan: %s", s)
	}
	for i, l := range p {
		osKini = osUji[i]
		l.aturStatistik(true, false)
		if err := l.urusStatistik(); err != nil {
			t.Fatal(err)
		}
	}
	if s := kueri("SELECT COUNT(*), SUM(ip = '127.0.0.1') FROM komputer"); s != "2|2" {
		t.Errorf("IP tidak dilengkapi setelah setuju: %s", s)
	}
	// Persetujuan dari sebelum v0.5.1 belum mencakup OS: tidak dikirim sampai disetujui lagi, lalu dilengkapi
	kueri("DELETE FROM terlihat")
	for _, l := range p {
		l.kfg.Ubah(func(k *Konfigurasi) { k.StatistikOS = false })
		l.belumDikirim()
		if err := l.urusStatistik(); err != nil {
			t.Fatal(err)
		}
	}
	if s := kueri("SELECT COUNT(*), SUM(os <> '') FROM terlihat"); s != "4|0" {
		t.Errorf("OS terkirim tanpa persetujuan: %s", s)
	}
	for i, l := range p {
		osKini = osUji[i]
		l.aturStatistik(true, false)
		if err := l.urusStatistik(); err != nil {
			t.Fatal(err)
		}
	}
	if s := kueri("SELECT COUNT(*), SUM(os <> '') FROM terlihat"); s != "4|4" {
		t.Errorf("OS tidak dilengkapi: %s", s)
	}

	// Pencocokan dengan layanan tiruan
	jahat, sah, diduga := p[0].daftarProgram(), "", ""
	for _, x := range jahat {
		if x.Nama == "bersama.exe" {
			sah = x.SHA256
		} else {
			diduga = x.SHA256
		}
	}
	var pesan []string
	tiruan := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:]
		switch {
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			pesan = append(pesan, r.URL.Path+" "+r.FormValue("chat_id")+" "+r.FormValue("text"))
			w.Write([]byte(`{"ok":true}`))
		case r.URL.Path == "/bazaar/":
			if r.Header.Get("Auth-Key") != "KA" {
				w.WriteHeader(401)
			} else if r.FormValue("hash") == sah {
				w.Write([]byte(`{"query_status":"ok","data":[{"signature":"Agent Tesla|x"}]}`))
			} else {
				w.Write([]byte(`{"query_status":"hash_not_found"}`))
			}
		case strings.HasPrefix(r.URL.Path, "/circl/") && h == diduga:
			w.Write([]byte(`{"FileName":"x","KnownMalicious":"contoh"}`))
		case strings.HasPrefix(r.URL.Path, "/vt/") && r.Header.Get("x-apikey") == "KV" && h != diduga:
			w.Write([]byte(`{"data":{"attributes":{"last_analysis_stats":{"malicious":0}}}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer tiruan.Close()
	konf := tulis(t, filepath.Join(d, "p.conf"), "; komentar (uji)\nABUSECH_KEY=KA\nVIRUSTOTAL_KEY=KV\n")
	cocok := func(arg ...string) string {
		c := exec.Command(php, append([]string{"server/cocokkan.php"}, arg...)...)
		c.Env = append(os.Environ(), "HJ_PROGRAM_DIR="+d, "HJ_PROGRAM_KONF="+konf, "HJ_VT_JEDA=0",
			"HJ_BAZAAR="+tiruan.URL+"/bazaar/", "HJ_CIRCL="+tiruan.URL+"/circl/", "HJ_VT="+tiruan.URL+"/vt/",
			"HJ_TG="+tiruan.URL, "HJ_TG_KONF="+tulis(t, filepath.Join(d, "tg.conf"), "TELEGRAM_BOT_TOKEN=RHS\nTELEGRAM_CHAT_ID=-999\n"),
			"HJ_TG_GRUP="+tulis(t, filepath.Join(d, "grup.conf"), "SAMPEL_CHAT_ID=-123\n"))
		o, _ := c.CombinedOutput()
		return string(o)
	}
	o := cocok()
	if s := kueri("SELECT hasil FROM program ORDER BY nama"); s != "berbahaya\nbersih\nmencurigakan" {
		t.Errorf("hasil pencocokan:\n%s\n%s", s, o)
	}
	if len(pesan) != 0 {
		t.Errorf("mengabari tanpa --kabari: %v", pesan)
	}
	kueri("UPDATE program SET dicek = 0")
	cocok("--kabari")
	if len(pesan) != 1 || !strings.HasPrefix(pesan[0], "/botRHS/sendMessage -123 ") || !strings.Contains(pesan[0], "2 temuan baru") ||
		!strings.Contains(pesan[0], "Terlihat di 2 komputer (Windows 1") || !strings.Contains(pesan[0], sah) {
		t.Errorf("pemberitahuan: %q", pesan)
	}
	cocok("--kabari") // tidak ada yang baru: diam
	konf = tulis(t, filepath.Join(d, "salah2.conf"), "ABUSECH_KEY=salah\n")
	kueri("UPDATE program SET dicek = 0")
	if cocok("--kabari"); len(pesan) != 2 || !strings.Contains(pesan[1], "Jadwal gagal: MalwareBazaar menolak") {
		t.Errorf("kabar kegagalan: %q", pesan)
	}
	// layanan luar menolak: jadwal harian harus tercatat gagal, bukan sukses
	kueri("UPDATE program SET dicek = 0")
	g := exec.Command(php, "server/cocokkan.php")
	g.Env = append(os.Environ(), "HJ_PROGRAM_DIR="+d, "HJ_PROGRAM_KONF="+tulis(t, filepath.Join(d, "salah.conf"), "ABUSECH_KEY=salah\n"), "HJ_BAZAAR="+tiruan.URL+"/bazaar/")
	if o, err := g.CombinedOutput(); err == nil || !strings.Contains(string(o), "MalwareBazaar menolak") {
		t.Errorf("kunci salah: %v %s", err, o)
	}
	lap := cocok("laporan")
	siap := ""
	for _, b := range strings.Split(lap, "\n") {
		if strings.HasPrefix(b, "sha256|") {
			siap = b
		}
	}
	if x, err := mesin.PeriksaTanda(siap); err != nil || x != "sha256|"+sah+"|Agent.Tesla.x" {
		t.Errorf("laporan tidak siap tempel: %q %v\n%s", siap, err, lap)
	}

	// Dimatikan tanpa menghapus: tidak ada yang hilang sampai 90 hari, dan menyalakannya lagi membatalkan penghapusan
	urus := func(setuju, hapus bool) {
		t.Helper()
		if err := p[0].aturStatistik(setuju, hapus); err != nil {
			t.Fatal(err)
		}
		if err := p[0].urusStatistik(); err != nil {
			t.Fatal(err)
		}
	}
	jumlah := func(mau string) {
		t.Helper()
		if s := kueri("SELECT (SELECT COUNT(*) FROM program), (SELECT COUNT(*) FROM terlihat), (SELECT COUNT(*) FROM komputer), (SELECT COUNT(*) FROM komputer WHERE berhenti > 0), (SELECT COUNT(*) FROM program WHERE tanpa_pc > 0)"); s != mau {
			t.Errorf("program|terlihat|komputer|berhenti|tanpa_pc = %s, mau %s", s, mau)
		}
	}
	urus(false, false)
	if k := p[0].kfg.Ambil(); k.StatistikID == "" || k.StatistikTunda != tundaSudah {
		t.Errorf("dimatikan: %q %q", k.StatistikID, k.StatistikTunda)
	}
	jumlah("3|4|2|1|0")
	kueri("UPDATE komputer SET berhenti = berhenti - 89*86400 WHERE berhenti > 0")
	cocok()
	jumlah("3|4|2|1|0")
	urus(true, false)
	jumlah("3|4|2|0|0")
	urus(false, false)
	kueri("UPDATE komputer SET berhenti = berhenti - 91*86400 WHERE berhenti > 0")
	cocok()
	jumlah("2|2|1|0|0")
	urus(true, false)
	jumlah("3|4|2|0|0")

	// Diminta dihapus: data komputernya langsung hilang; catatan programnya tinggal 90 hari tanpa hubungan ke komputer.
	// Mematikan lagi tidak membatalkan permintaan yang belum terkirim.
	p[0].aturStatistik(false, true)
	urus(false, false)
	if p[0].kfg.Ambil().StatistikID != "" {
		t.Error("permintaan hapus tidak terkirim")
	}
	jumlah("3|2|1|0|1")
	kueri("UPDATE program SET tanpa_pc = tanpa_pc - 91*86400 WHERE tanpa_pc > 0")
	cocok()
	jumlah("2|2|1|0|0")

	if s := kueri("SELECT COUNT(*) FROM komputer"); s != "1" {
		t.Errorf("baris komputer tidak ikut terhapus: %s", s)
	}
	// IP dihapus 90 hari setelah kiriman terakhir
	kueri("UPDATE komputer SET terakhir = terakhir - 89*86400")
	cocok()
	if s := kueri("SELECT ip FROM komputer"); s != "127.0.0.1" {
		t.Errorf("IP terhapus terlalu cepat: %q", s)
	}
	kueri("UPDATE komputer SET terakhir = terakhir - 2*86400")
	cocok()
	if s := kueri("SELECT COUNT(*), SUM(ip <> '') FROM komputer"); s != "1|0" {
		t.Errorf("IP lama tidak dihapus: %s", s)
	}

	// Kiriman tidak sah
	kirim := func(tipe, isi string) int {
		r, err := http.Post(urlProgram, tipe, strings.NewReader(isi))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	id := strings.Repeat("a", 32)
	for _, k := range []struct {
		tipe, isi string
		mau       int
	}{{"text/plain", "{}", 415}, {"application/json", "bukan", 400}, {"application/json", `{"aksi":"kirim","id":"x"}`, 400},
		{"application/json", `{"aksi":"kirim","id":"` + id + `","program":"x"}`, 400}, {"application/json", strings.Repeat(" ", 300000), 413},
		{"application/json", `{"aksi":"kirim","id":"` + id + `","program":[1,{"sha256":"x'--"},{"sha256":["a"]},{"sha256":"` + strings.Repeat("b", 64) + `","nama":"C:\\Users\\Budi\\x.exe","ukuran":"9","tingkat":[]}]}`, 200}} {
		if n := kirim(k.tipe, k.isi); n != k.mau {
			t.Errorf("%.80s: HTTP %d, mau %d", k.isi, n, k.mau)
		}
	}
	if s := kueri("SELECT nama,ukuran,tingkat FROM program WHERE sha LIKE 'bbb%'"); s != "x.exe|0|Dilewati" {
		t.Errorf("penyaringan: %q", s)
	}
	n := 0
	for i := 0; i < 40; i++ {
		n = kirim("application/json", `{"aksi":"kirim","id":"`+id+`","program":[]}`)
	}
	if n != 429 {
		t.Errorf("batas per IP: HTTP %d", n)
	}
}

func TestBatalTanda(t *testing.T) {
	l, k := layananUji(t), pasangPalsu(t)
	j := tulis(t, filepath.Join(t.TempDir(), "winbox.exe"), "program sah yang salah ditandai")
	k.p[50001] = sistem.Proses{PID: 50001, Jalur: j, Mulai: 10}
	ctx := context.Background()
	l.catatProgram(ctx, []string{j}, 0)
	sha := l.daftarProgram()[0].SHA256
	tandai := func() {
		t.Helper()
		if n, tolak, err := l.tambahTandaSaya([]string{"sha256|" + sha + "|Saya.winbox.exe"}); n != 1 {
			t.Fatal(tolak, err)
		}
	}
	hasil := func(tingkat, ancaman string) {
		t.Helper()
		if p := l.daftarProgram()[0]; p.Tingkat != tingkat || p.Ancaman != ancaman {
			t.Errorf("hasil pindai: %+v", p)
		}
	}
	if _, err := l.batalTanda(sha); err == nil {
		t.Error("program yang tidak ditandai harus ditolak")
	}

	// ditandai saat berjalan: dimatikan dan dikarantina, lalu semuanya kembali
	tandai()
	l.catatProgram(ctx, []string{j}, 0)
	hasil(mesin.Berbahaya, "Saya.winbox.exe")
	if _, err := os.Stat(j); !os.IsNotExist(err) || !l.hashSaya()[sha] {
		t.Fatal("belum dikarantina atau tidak tercatat di Tanda Saya")
	}
	if _, err := l.batalTanda(strings.ToUpper(sha)); err != nil {
		t.Fatal(err)
	}
	hasil(mesin.Bersih, "")
	if h, err := mesin.HashBerkas(j); err != nil || h != sha || len(l.karantina.Daftar()) != 0 || len(l.hashSaya()) != 0 {
		t.Errorf("tidak kembali seperti semula: %v", err)
	}
	if l.hashAman(sha) {
		t.Error("membatalkan tanda tidak boleh mengizinkan hash selamanya")
	}

	// karantina otomatis mati: dibekukan, lalu dilanjutkan
	l.kfg.Ubah(func(k *Konfigurasi) { k.KarantinaOtomatis = false })
	k.p[50002] = sistem.Proses{PID: 50002, Jalur: j, Mulai: 20}
	tandai()
	l.catatProgram(ctx, []string{j}, 0)
	if k.beku[50002] != 1 {
		t.Fatalf("belum dibekukan: %+v", l.daftarVirus())
	}
	w := httptest.NewRecorder()
	l.rute().ServeHTTP(w, httptest.NewRequest("POST", "/api/tanda-saya/batal", strings.NewReader(`{"baris":["`+sha+`"]}`)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "dilanjutkan") || k.beku[50002] != 0 {
		t.Errorf("belum dilanjutkan: %d %s", w.Code, w.Body)
	}
	l.catatProgram(ctx, []string{j}, 0)
	if k.beku[50002] != 0 {
		t.Error("dibekukan lagi setelah dibatalkan")
	}
	hasil(mesin.Bersih, "")

	// dihapus lewat menu Tanda Saya: hasil pindai ikut diperbarui
	k.p = map[int]sistem.Proses{}
	tandai()
	l.catatProgram(ctx, []string{j}, 0)
	hasil(mesin.Berbahaya, "Saya.winbox.exe")
	if err := l.hapusTandaSaya("sha256|" + sha + "|Saya.winbox.exe"); err != nil {
		t.Fatal(err)
	}
	hasil(mesin.Bersih, "")

	// catatan lama dari versi sebelumnya: tandanya sudah tidak ada, hasilnya masih Berbahaya, berkasnya hilang
	l.program.d[sha].Tingkat, l.program.d[sha].Ancaman = mesin.Berbahaya, "Saya.winbox.exe"
	os.Remove(j)
	if _, err := l.batalTanda(sha); err != nil {
		t.Error(err)
	}
	hasil(mesin.Dilewati, "")

	// hash yang juga dikenal basis tanda tidak dipulihkan
	tulis(t, j, "program sah yang salah ditandai")
	l.kfg.Ubah(func(k *Konfigurasi) { k.KarantinaOtomatis = true })
	tandai()
	l.catatProgram(ctx, []string{j}, 0)
	if len(l.karantina.Daftar()) != 1 {
		t.Fatal("belum dikarantina")
	}
	for _, x := range l.kfg.Ambil().Sumber {
		if x.Jenis == "tanda" && x.Aktif {
			os.MkdirAll(filepath.Dir(l.berkasUmpan(x)), 0o700)
			tulis(t, l.berkasUmpan(x), "sha256|"+sha+"|Trojan.Basis\n")
			break
		}
	}
	pesan, err := l.batalTanda(sha)
	if err != nil || !strings.Contains(pesan, "Trojan.Basis") || len(l.hashSaya()) != 0 || len(l.karantina.Daftar()) != 1 {
		t.Errorf("%q %v", pesan, err)
	}
	hasil(mesin.Berbahaya, "Trojan.Basis")
}

func TestPohonProgram(t *testing.T) {
	l := layananUji(t)
	j := tulis(t, filepath.Join(t.TempDir(), "a.exe"), "program di pohon")
	l.catatProgram(context.Background(), []string{j}, 0)
	lama := daftarRinci
	t.Cleanup(func() { daftarRinci = lama })
	daftarRinci = func() ([]sistem.ProsesRinci, error) {
		return []sistem.ProsesRinci{{PID: 1, Nama: "induk.exe"}, {PID: 2, Induk: 1, Nama: "a.exe", Jalur: j, Perintah: "a.exe --rahasia", Dalam: 1, Mulai: 1 << 60}}, nil
	}
	w := httptest.NewRecorder()
	l.rute().ServeHTTP(w, httptest.NewRequest("GET", "/api/program/pohon", nil))
	if b := w.Body.String(); w.Code != 200 || !strings.Contains(b, `"dalam":1,"tingkat":"Bersih"`) || !strings.Contains(b, `"mulai":"1152921504606846976"`) || !strings.Contains(b, `"inti":`) {
		t.Error(w.Code, b)
	}
	m, _ := filepath.Glob(filepath.Join(l.dir, "*"))
	for _, f := range m { // baris perintah bisa memuat kata sandi
		if b, _ := os.ReadFile(f); strings.Contains(string(b), "--rahasia") {
			t.Error("baris perintah tersimpan di", f)
		}
	}
}

func TestSaklarCatatProgram(t *testing.T) {
	l := layananUji(t)
	for _, aktif := range []string{"false", "true", "true"} { // meminta nyala dua kali tetap nyala
		w := httptest.NewRecorder()
		l.rute().ServeHTTP(w, httptest.NewRequest("POST", "/api/atur", strings.NewReader(`{"fitur":"catat_program","aktif":`+aktif+`}`)))
		l2, err := layananBaru(l.dir) // bertahan setelah aplikasi dimulai ulang
		if w.Code != 200 || err != nil || l2.kfg.Ambil().CatatProgram != (aktif == "true") {
			t.Fatal(aktif, w.Code, err)
		}
	}
}
