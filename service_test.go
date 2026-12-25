package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// peminta meniru peramban yang memanggil dasbor service dengan sebuah token.
func peminta(t *testing.T, l *Layanan, tokenPegawai string) func(token, metode, u, isi string) (int, string) {
	h := penjagaHak(47110, hakToken(l.dir, tokenPegawai), l.rute())
	return func(token, metode, u, isi string) (int, string) {
		r := httptest.NewRequest(metode, "http://127.0.0.1:47110"+u, strings.NewReader(isi))
		r.Header.Set("X-Token", token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(kepalaHak, string(hakAdmin)) // tidak boleh dipercaya
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
}

func modeServiceUji(t *testing.T) {
	modeService = true
	t.Cleanup(func() { modeService = false })
}

// Akun biasa hanya boleh melihat keadaan dan memindai; semua rute lain, termasuk yang ditambahkan kelak, ditolak.
func TestServiceHakPegawai(t *testing.T) {
	l := layananUji(t)
	modeServiceUji(t)
	peg := strings.Repeat("a", 32)
	minta := peminta(t, l, peg)
	l.kfg.Ubah(func(k *Konfigurasi) { k.Kontak = "0812-rahasia" })

	if k, _ := minta("", "GET", "/api/status", ""); k != 401 {
		t.Error("tanpa token:", k)
	}
	if k, _ := minta(strings.Repeat("b", 32), "GET", "/api/status", ""); k != 401 {
		t.Error("token salah:", k)
	}
	k, isi := minta(peg, "GET", "/api/status", "")
	if k != 200 || !strings.Contains(isi, `"hak":"pegawai"`) || strings.Contains(isi, "rahasia") || strings.Contains(isi, `"data"`) {
		t.Error(k, isi)
	}
	for _, x := range []string{"POST /api/atur", "POST /api/konfigurasi", "GET /api/konfigurasi", "POST /api/keluar", "POST /api/karantina/pulihkan",
		"POST /api/karantina/masukkan", "GET /api/karantina", "POST /api/tanda-saya/tambah", "POST /api/virus", "POST /api/program/akhiri", "GET /api/peristiwa",
		"POST /api/perbarui", "POST /api/aplikasi/pasang", "POST /api/firewall/blokir", "POST /api/lan/izinkan", "POST /api/startup/matikan", "POST /api/sampel",
		"POST /api/ransomware/pelaku", "POST /api/sesi/tutup", "POST /api/pindai/", "POST /api/belum-ada"} {
		m, u, _ := strings.Cut(x, " ")
		if k, isi := minta(peg, m, u, `{"fitur":"pantau","aktif":false}`); k != 403 || !strings.Contains(isi, "administrator") {
			t.Errorf("%s: %d %s", x, k, isi)
		}
	}
	if !l.kfg.Ambil().PantauAktif {
		t.Error("pegawai mengubah pengaturan")
	}
}

func TestServiceSesiAdmin(t *testing.T) {
	l := layananUji(t)
	modeServiceUji(t)
	minta := peminta(t, l, strings.Repeat("a", 32))
	s := acakHeks()
	status := func() int { k, _ := minta(s, "GET", "/api/konfigurasi", ""); return k }
	if k := status(); k != 401 {
		t.Fatal("sesi yang belum disahkan diterima:", k)
	}
	if izinkanSesi(l.dir, "../../jahat") == nil || izinkanSesi(l.dir, s) == nil {
		t.Error("yang disahkan harus sidik, bukan token atau jalur")
	}
	if err := izinkanSesi(l.dir, sidik(s)); err != nil {
		t.Fatal(err)
	}
	if k := status(); k != 200 {
		t.Fatal("sesi sah ditolak:", k)
	}
	if k, isi := minta(s, "POST", "/api/atur", `{"fitur":"pantau_saja","aktif":true}`); k != 200 || !l.kfg.Ambil().PantauSaja {
		t.Error(k, isi)
	}
	for _, x := range []string{"/api/keluar", "/api/atur"} { // tidak boleh mematikan service dari dasbor
		if k, _ := minta(s, "POST", x, `{"fitur":"autostart","aktif":false}`); k != 409 {
			t.Error(x, k)
		}
	}
	lama := time.Now().Add(-umurSesi - time.Second)
	os.Chtimes(filepath.Join(folderSesi(l.dir), sidik(s)), lama, lama)
	if k := status(); k != 401 {
		t.Error("sesi kedaluwarsa diterima:", k)
	}
	izinkanSesi(l.dir, sidik(s))
	minta(s, "POST", "/api/sesi/tutup", "{}")
	if k := status(); k != 401 {
		t.Error("sesi yang dikunci masih diterima:", k)
	}
}

func TestServicePindaiPegawai(t *testing.T) {
	l := layananUji(t)
	modeServiceUji(t)
	peg := strings.Repeat("a", 32)
	minta := peminta(t, l, peg)
	pindai := func(jenis, jalur string) int {
		b, _ := json.Marshal(map[string]any{"jenis": jenis, "jalur": []string{jalur}})
		k, _ := minta(peg, "POST", "/api/pindai", string(b))
		return k
	}
	for _, j := range []string{`\\server\berbagi`, `//server/berbagi`[1:] + "/../", "relatif.txt"} {
		if filepath.IsAbs(j) && !strings.HasPrefix(j, `\\`) {
			continue
		}
		if k := pindai("jalur", j); k != 400 {
			t.Errorf("%s: %d", j, k)
		}
	}
	d := t.TempDir()
	if k := pindai("flashdisk", d); k != 400 {
		t.Error("jenis flashdisk mengubah atribut berkas:", k)
	}
	batal := func() int { k, _ := minta(peg, "POST", "/api/pindai/batal", "{}"); return k }
	if err := l.mulaiPindai("jalur", []string{d}, false); err != nil {
		t.Fatal(err)
	}
	if k := batal(); k != 403 {
		t.Error("pemindaian milik administrator dibatalkan pegawai:", k)
	}
	for i := 0; i < 100 && l.salinTugas().Berjalan; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if k := pindai("jalur", d); k != 200 {
		t.Error("pindai:", k)
	}
	if k := batal(); k != 200 {
		t.Error("pemindaian sendiri tidak bisa dibatalkan:", k)
	}
	for i := 0; i < 100 && l.salinTugas().Berjalan; i++ {
		time.Sleep(20 * time.Millisecond)
	}
}

func TestServiceKabar(t *testing.T) {
	l := layananUji(t)
	sistem.Kabarkan = l.kabarkan
	defer func() { sistem.Kabarkan = nil }()
	sistem.Notifikasi("lama", "x", false)
	no, d := l.kabarSejak(0)
	if len(d) != 0 || no == 0 {
		t.Fatal("ikon baru menerima kabar lama:", d)
	}
	sistem.Notifikasi("satu", "a", true)
	sistem.Peringatan("dua", "b")
	no2, d := l.kabarSejak(no)
	if len(d) != 2 || d[0].Judul != "satu" || d[0].Kotak || !d[1].Kotak || no2 <= no {
		t.Fatalf("%+v", d)
	}
	if _, d = l.kabarSejak(no2); len(d) != 0 {
		t.Error("kabar diulang:", d)
	}
	for i := 0; i < 3*maksKabar; i++ {
		sistem.Notifikasi("n", "", false)
	}
	if _, d = l.kabarSejak(no); len(d) != maksKabar {
		t.Error("kabar menumpuk:", len(d))
	}

	kini := time.Now()
	b := &keadaanBaki{dilihat: map[uint32]time.Time{1: kini}}
	if s := b.perluIkon([]uint32{1, 2}, kini); len(s) != 1 || s[0] != 2 {
		t.Error("sesi yang perlu ikon:", s)
	}
	if s := b.perluIkon([]uint32{1, 2}, kini.Add(20*time.Second)); len(s) != 1 || s[0] != 1 {
		t.Error("ikon yang ditutup paksa harus dinyalakan lagi, yang baru dicoba ditunggu:", s)
	}
}

func TestSalinData(t *testing.T) {
	a, b := t.TempDir(), filepath.Join(t.TempDir(), "baru")
	for _, x := range []string{"konfigurasi.json", "token.txt", "dasbor.url", "karantina/1.bin", "umum/akses.json", "sesi/x"} {
		os.MkdirAll(filepath.Dir(filepath.Join(a, x)), 0o700)
		os.WriteFile(filepath.Join(a, x), []byte(x), 0o600)
	}
	if err := salinData(a, b); err != nil {
		t.Fatal(err)
	}
	for x, mau := range map[string]bool{"konfigurasi.json": true, "karantina/1.bin": true, "token.txt": false, "dasbor.url": false, "umum": false, "sesi": false} {
		if _, err := os.Stat(filepath.Join(b, x)); (err == nil) != mau {
			t.Error(x, err)
		}
	}
	if err := salinData(filepath.Join(a, "tidak-ada"), b); err != nil {
		t.Error("komputer baru belum punya data:", err)
	}
}

// Berkas yang ditukar setelah diperiksa tidak boleh ikut terhapus oleh service.
func TestKarantinaKetat(t *testing.T) {
	mesin.Ketat = true
	defer func() { mesin.Ketat = false }()
	d := t.TempDir()
	k := &mesin.Karantina{Dir: filepath.Join(d, "karantina")}
	j := filepath.Join(d, "a.exe")
	os.WriteFile(j, []byte("jahat"), 0o600)
	sha, _ := mesin.HashBerkas(j)
	os.WriteFile(j, []byte("berkas penting"), 0o600)
	if _, err := k.Masukkan(j, "Uji", sha); err == nil {
		t.Error("berkas yang berubah dikarantina")
	}
	if err := mesin.HapusTerperiksa(j, sha); err == nil {
		t.Error("berkas yang berubah dihapus")
	}
	if b, _ := os.ReadFile(j); string(b) != "berkas penting" || len(k.Daftar()) != 0 {
		t.Fatal("berkas yang ditukar tersentuh")
	}
	os.WriteFile(j, []byte("jahat"), 0o600)
	os.Chmod(j, 0o400) // hanya-baca di Windows
	it, err := k.Masukkan(j, "Uji", sha)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(j); !os.IsNotExist(err) {
		t.Error("berkas asli tidak terhapus:", err)
	}
	if p, err := k.Pulihkan(it.ID); err != nil || p != j {
		t.Error(p, err)
	}
	if err := mesin.HapusTerperiksa(j, sha); err != nil {
		t.Error(err)
	}
}

func TestIkonUsang(t *testing.T) {
	for _, x := range []struct {
		jalan, dikenal, mulai int64
		mau                   bool
	}{
		{10, 0, 20, false},  // dinyalakan service yang masih berjalan
		{30, 0, 20, true},   // service berganti sebelum ikon sempat bertanya
		{10, 10, 20, false}, // tidak ada yang berubah
		{30, 10, 20, true},
		{30, 30, 20, false}, // ikon pengganti tidak mengganti dirinya lagi walau jam komputer mundur
	} {
		if ikonUsang(x.jalan, x.dikenal, x.mulai) != x.mau {
			t.Errorf("%+v", x)
		}
	}
}
