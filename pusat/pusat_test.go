package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/pusat/protokol"
)

func TestPBKDF2(t *testing.T) { // vektor RFC 7914 bagian 11, 32 byte pertama
	if h := hex.EncodeToString(pbkdf2([]byte("passwd"), []byte("salt"), 1)); h != "55ac046e56e3089fec1691c22544b605f94185216dde0465e68b9d57c20dacbc" {
		t.Error(h)
	}
	if h := hex.EncodeToString(pbkdf2([]byte("Password"), []byte("NaCl"), 80000)); h != "4ddcd8f60b98be21830cee5ef22701f9641a4418d04c0414aeff08876b34ab56" {
		t.Error(h)
	}
}

type uji struct {
	*testing.T
	s    *server
	h    *httptest.Server
	kuki *http.Cookie
}

func ujiBaru(t *testing.T) *uji {
	lama := putaranSandi
	putaranSandi = 10
	t.Cleanup(func() { putaranSandi = lama })
	s, err := serverBaru(t.TempDir(), "192.168.1.10:47120", strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewTLSServer(s.rute())
	t.Cleanup(h.Close)
	return &uji{T: t, s: s, h: h}
}

func (u *uji) panggil(metode, jalur, sahkan string, isi, hasil any) int {
	u.Helper()
	b, _ := json.Marshal(isi)
	r, _ := http.NewRequest(metode, u.h.URL+jalur, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	if sahkan != "" {
		r.Header.Set("Authorization", "Bearer "+sahkan)
	}
	if u.kuki != nil {
		r.AddCookie(u.kuki)
	}
	res, err := u.h.Client().Do(r)
	if err != nil {
		u.Fatal(err)
	}
	defer res.Body.Close()
	for _, c := range res.Cookies() {
		u.kuki = c
	}
	j, _ := io.ReadAll(res.Body)
	if hasil != nil && res.StatusCode == 200 {
		if err := json.Unmarshal(j, hasil); err != nil {
			u.Fatalf("%s: %v", j, err)
		}
	}
	return res.StatusCode
}

func (u *uji) masuk() {
	u.Helper()
	sandi, err := buatSandi(u.s.dir)
	if err != nil || len(sandi) != 23 {
		u.Fatal(sandi, err)
	}
	if k := u.panggil("POST", "/api/masuk", "", map[string]string{"sandi": sandi}, nil); k != 200 {
		u.Fatal("masuk:", k)
	}
	if c := u.kuki; c == nil || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		u.Fatalf("kuki: %+v", c)
	}
}

func (u *uji) kode(jumlah int) string {
	u.Helper()
	var o struct{ Kode string }
	if k := u.panggil("POST", "/api/kode", "", map[string]int{"jumlah": jumlah, "jam": 1}, &o); k != 200 {
		u.Fatal("kode:", k)
	}
	b, err := protokol.BacaKode(o.Kode)
	if err != nil || b.Alamat != u.s.alamat || b.Sidik != u.s.sidik {
		u.Fatal(b, err)
	}
	return b.Rahasia
}

func (u *uji) daftar(rahasia, nama string) (string, int) {
	var t protokol.Terdaftar
	k := u.panggil("POST", "/agen/daftar", "", protokol.Daftar{Rahasia: rahasia, Nama: nama}, &t)
	return t.ID + "." + t.Token, k
}

func TestAlur(t *testing.T) {
	u := ujiBaru(t)
	for _, x := range [][2]string{{"GET", "/api/data"}, {"POST", "/api/kode"}, {"POST", "/api/kode/batal"}, {"POST", "/api/komputer/hapus"}, {"POST", "/api/kejadian/selesai"}, {"POST", "/api/keluar"}, {"POST", "/agen/lapor"}, {"POST", "/agen/lepas"}} {
		if k := u.panggil(x[0], x[1], "", struct{}{}, nil); k != 401 {
			t.Errorf("%s tanpa masuk: %d", x[1], k)
		}
	}
	u.masuk()
	r := u.kode(2)
	a, k := u.daftar(r, "LOKET-1")
	b, k2 := u.daftar(r, "LOKET-2")
	if k != 200 || k2 != 200 || a == b {
		t.Fatal(k, k2)
	}
	if _, k := u.daftar(r, "LOKET-3"); k != 403 {
		t.Error("kode dipakai melebihi jumlahnya:", k)
	}
	if _, k := u.daftar(strings.Repeat("0", 32), "X"); k != 403 {
		t.Error("kode karangan:", k)
	}
	idA, _, _ := strings.Cut(a, ".")
	_, tokenB, _ := strings.Cut(b, ".")
	if k := u.panggil("POST", "/agen/lapor", idA+"."+tokenB, protokol.Laporan{}, nil); k != 401 {
		t.Error("token komputer lain diterima:", k)
	}

	l := protokol.Laporan{Nama: "LOKET-1", Versi: "0.14.0", Pantau: true, Ransomware: true, UsiaTandaJam: 2, Kejadian: []protokol.Kejadian{{ID: "x1", Waktu: time.Now(), Sumber: "Pemindaian", Tingkat: "Berbahaya", Nama: "Uji.A (di dalam ZIP: Budi.exe)", Tindakan: "Dikarantina", Kali: 1}}}
	var tanda protokol.Tanda
	for range 2 { // tanda terima yang hilang membuat komputer mengirim ulang
		if k := u.panggil("POST", "/agen/lapor", a, l, &tanda); k != 200 || len(tanda.Diterima) != 1 {
			t.Fatal(k, tanda)
		}
	}
	var d tampilan
	data := func() {
		t.Helper()
		d = tampilan{}
		if k := u.panggil("GET", "/api/data", "", nil, &d); k != 200 {
			t.Fatal(k)
		}
	}
	data()
	if len(d.Komputer) != 2 || len(d.Kejadian) != 1 || d.Kejadian[0].Nama != "Uji.A" || !d.Komputer[0].Gawat || !d.Komputer[0].Daring || d.Komputer[1].Daring {
		t.Fatalf("%+v", d)
	}
	b2, _ := json.Marshal(d)
	for _, rahasia := range []string{hash(tokenB), hash(r)} {
		if strings.Contains(string(b2), rahasia) {
			t.Error("hash rahasia ikut terkirim ke dasbor")
		}
	}
	selesai := map[string]string{"komputer": idA, "id": "x1"}
	if k := u.panggil("POST", "/api/kejadian/selesai", "", selesai, nil); k != 200 {
		t.Fatal(k)
	}
	if data(); !d.Kejadian[0].Selesai || d.Komputer[0].Gawat {
		t.Errorf("setelah diperiksa: %+v", d)
	}
	l.Kejadian[0].Kali = 2
	u.panggil("POST", "/agen/lapor", a, l, nil)
	if data(); len(d.Kejadian) != 1 || d.Kejadian[0].Selesai || d.Kejadian[0].Kali != 2 {
		t.Errorf("yang terulang harus diperiksa lagi: %+v", d.Kejadian[0])
	}

	// data dan sesi komputer bertahan setelah server dijalankan ulang
	if err := u.s.g.simpanBilaPerlu(); err != nil {
		t.Fatal(err)
	}
	g, err := bukaGudang(u.s.dir)
	if err != nil || len(g.isi.Komputer) != 2 || len(g.isi.Kejadian) != 1 {
		t.Fatal(err)
	}
	isi, _ := os.ReadFile(g.jalur)
	for _, x := range []string{tokenB, r} {
		if strings.Contains(string(isi), x) {
			t.Error("rahasia tersimpan apa adanya")
		}
	}

	if k := u.panggil("POST", "/api/komputer/hapus", "", map[string]string{"id": idA}, nil); k != 200 {
		t.Fatal(k)
	}
	if k := u.panggil("POST", "/agen/lapor", a, l, nil); k != 401 {
		t.Error("komputer yang dihapus masih diterima:", k)
	}
	if k := u.panggil("POST", "/agen/lepas", b, struct{}{}, nil); k != 200 {
		t.Error(k)
	}
	if data(); len(d.Komputer) != 0 || len(d.Catatan) < 7 {
		t.Errorf("%+v", d)
	}
	lama := *u.kuki
	u.panggil("POST", "/api/keluar", "", struct{}{}, nil)
	u.kuki = &lama
	if k := u.panggil("GET", "/api/data", "", nil, nil); k != 401 {
		t.Error("sesi masih berlaku setelah keluar:", k)
	}
}

func TestSandiDitahan(t *testing.T) {
	u := ujiBaru(t)
	sandi, _ := buatSandi(u.s.dir)
	for i := range maksGagal {
		if k := u.panggil("POST", "/api/masuk", "", map[string]string{"sandi": "salah"}, nil); k != 403 {
			t.Fatal(i, k)
		}
	}
	if k := u.panggil("POST", "/api/masuk", "", map[string]string{"sandi": sandi}, nil); k != 429 {
		t.Error("tidak ditahan:", k)
	}
	if !u.s.masuk.izinkan("127.0.0.1", time.Now().Add(lamaDitahan+time.Second)) {
		t.Error("masih ditahan setelah waktunya habis")
	}
}

func TestKodeBerakhirDanDibatalkan(t *testing.T) {
	u := ujiBaru(t)
	u.masuk()
	r := u.kode(5)
	u.s.g.isi.Kode[0].Berakhir = time.Now().Add(-time.Second)
	if _, k := u.daftar(r, "A"); k != 403 {
		t.Error("kode yang sudah berakhir:", k)
	}
	r = u.kode(5)
	if k := u.panggil("POST", "/api/kode/batal", "", map[string]string{"id": u.s.g.isi.Kode[0].ID}, nil); k != 200 {
		t.Fatal(k)
	}
	if _, k := u.daftar(r, "A"); k != 403 {
		t.Error("kode yang dibatalkan:", k)
	}
}

func TestLaporanJahat(t *testing.T) {
	u := ujiBaru(t)
	u.masuk()
	a, _ := u.daftar(u.kode(1), "A\x00\n"+strings.Repeat("é", 500))
	l := protokol.Laporan{Nama: "\x1b[31m\u202e", OS: strings.Repeat("x", 9999), Tanda: -5, UsiaTandaJam: -99, WindowsMati: make([]string, 100)}
	for i := range 300 {
		l.Kejadian = append(l.Kejadian, protokol.Kejadian{ID: fmt.Sprint(i), Waktu: time.Now().AddDate(50, 0, 0), Nama: "<script>", Kali: -1})
	}
	if k := u.panggil("POST", "/agen/lapor", a, l, nil); k != 200 {
		t.Fatal(k)
	}
	d := u.s.g.tampilkan(time.Now())
	x := d.Komputer[0].Lapor
	if x.Nama != "[31m" || len(x.OS) != 80 || x.Tanda != 0 || x.UsiaTandaJam != -1 || len(x.WindowsMati) != 8 || len(u.s.g.isi.Kejadian) != protokol.MaksKejadian {
		t.Errorf("%+v", x)
	}
	if e := d.Kejadian[0]; e.Nama != "Lainnya" || e.Kali != 1 || e.Waktu.After(time.Now()) {
		t.Errorf("%+v", e)
	}
	if k := u.panggil("POST", "/agen/lapor", a, protokol.Laporan{OS: strings.Repeat("x", protokol.MaksIsi)}, nil); k != 400 {
		t.Error("laporan terlalu besar:", k)
	}
}

func TestSatuKomputerRibut(t *testing.T) {
	g := &gudang{}
	kini := time.Now()
	tambah := func(k string, n int, selesai bool) {
		for i := range n {
			g.isi.Kejadian = append(g.isi.Kejadian, &KejadianPusat{Kejadian: protokol.Kejadian{ID: fmt.Sprint(i)}, Komputer: k, Diterima: kini, Selesai: selesai})
		}
	}
	tambah("sepi", 3, false)
	tambah("lama", 10, true)
	tambah("ribut", maksKejadian+20, false)
	g.rapikanKejadian(kini)
	n := map[string]int{}
	for _, e := range g.isi.Kejadian {
		n[e.Komputer]++
	}
	if len(g.isi.Kejadian) != maksKejadian || n["sepi"] != 3 || n["lama"] != 0 {
		t.Error(len(g.isi.Kejadian), n)
	}
}

func TestSertifikat(t *testing.T) {
	d := t.TempDir()
	a, err := sertifikat(d)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := sertifikat(d); err != nil || protokol.Sidik(a.Certificate[0]) != protokol.Sidik(b.Certificate[0]) {
		t.Error("sertifikat berganti", err)
	}
	os.Remove(filepath.Join(d, "kunci.pem"))
	if _, err := sertifikat(d); err == nil {
		t.Error("kunci yang hilang diganti diam-diam; semua komputer akan menolak Pusat")
	}
}

func TestDataRusakTidakDitimpa(t *testing.T) {
	d := t.TempDir()
	j := filepath.Join(d, "data.json")
	os.WriteFile(j, []byte("{rusak"), 0o600)
	if _, err := bukaGudang(d); err == nil {
		t.Error("data rusak diterima")
	}
	if b, _ := os.ReadFile(j); string(b) != "{rusak" {
		t.Error("data rusak ditimpa")
	}
}

func TestPengaturan(t *testing.T) {
	d := t.TempDir()
	if p, err := bacaPengaturan(d, "", pengaturan{Alamat: "10.0.0.2"}); err != nil || p != (pengaturan{Alamat: "10.0.0.2", Port: 47120}) {
		t.Error("tanpa berkas:", p, err)
	}
	j := filepath.Join(d, "pengaturan.json")
	os.WriteFile(j, []byte("\xef\xbb\xbf{\"alamat\": \"192.168.1.10\", \"port\": 5000}\r\n"), 0o600)
	if p, err := bacaPengaturan(d, "", pengaturan{}); err != nil || p != (pengaturan{Alamat: "192.168.1.10", Port: 5000}) {
		t.Error("dari berkas:", p, err)
	}
	if p, err := bacaPengaturan(t.TempDir(), j, pengaturan{Port: 6000}); err != nil || p != (pengaturan{Alamat: "192.168.1.10", Port: 6000}) {
		t.Error("parameter harus mengalahkan berkas:", p, err)
	}
	if _, err := bacaPengaturan(d, filepath.Join(d, "tidak-ada.json"), pengaturan{}); err == nil {
		t.Error("berkas --konfig yang tidak ada diabaikan")
	}
	for _, isi := range []string{`{"almat": "x"}`, `{"port": 70000}`, `{`} {
		os.WriteFile(j, []byte(isi), 0o600)
		if _, err := bacaPengaturan(d, "", pengaturan{}); err == nil {
			t.Error("diterima:", isi)
		}
	}
}

func TestJaringanFirewall(t *testing.T) {
	for a, b := range map[string]string{"": "LocalSubnet", "192.168.1.0/24, 10.0.0.0/8": "192.168.1.0/24,10.0.0.0/8"} {
		if h, err := (pengaturan{Jaringan: a}).jaringanFirewall(); err != nil || h != b {
			t.Error(a, h, err)
		}
	}
	for _, a := range []string{"any", "0.0.0.0/0", "192.168.1.0", "192.168.1.0/24,", "x y"} {
		if _, err := (pengaturan{Jaringan: a}).jaringanFirewall(); err == nil {
			t.Error("diterima:", a)
		}
	}
}

func TestSalinData(t *testing.T) {
	dari, ke := t.TempDir(), t.TempDir()
	if ok, err := salinDataPusat(dari, ke); ok || err != nil {
		t.Error("tanpa data lama:", ok, err)
	}
	a, err := sertifikat(dari)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := salinDataPusat(dari, ke); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if b, err := sertifikat(ke); err != nil || protokol.Sidik(a.Certificate[0]) != protokol.Sidik(b.Certificate[0]) {
		t.Error("sidik berubah; komputer yang terdaftar akan menolak Pusat", err)
	}
	if ok, _ := salinDataPusat(dari, ke); ok {
		t.Error("data layanan yang sudah ada ditimpa")
	}
}

// Perlindungan Web dan Blokir IP bawaannya mati: tampil di dasbor, tetapi tidak dikabarkan lewat Telegram.
func TestWebDanIPMati(t *testing.T) {
	kini := time.Now()
	k := &Komputer{Terakhir: kini, Lapor: protokol.Laporan{Pantau: true, Ransomware: true}}
	alasan, gawat := nilai(k, 0, kini)
	if strings.Join(alasan, "; ") != "Perlindungan Web mati; Blokir IP mati" || gawat {
		t.Fatalf("alasan %q, gawat %v", alasan, gawat)
	}
	if o := kondisiKomputer(k, kini); len(o) != 0 {
		t.Fatalf("ikut dikabarkan: %v", o)
	}
	k.Lapor.Web, k.Lapor.IP = true, true
	if alasan, _ := nilai(k, 0, kini); len(alasan) != 0 {
		t.Fatalf("semua menyala: %q", alasan)
	}
}
