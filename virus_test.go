package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// komputerPalsu meniru daftar proses; beku menghitung kedalaman pembekuan seperti Windows.
type komputerPalsu struct {
	mu      sync.Mutex // melindungi p saat pengawasan berjalan di latar
	p       map[int]sistem.Proses
	beku    map[int]int
	jejak   []string
	kebal   map[int]bool
	saatBek func(pid int)
}

func pasangPalsu(t *testing.T) *komputerPalsu {
	k := &komputerPalsu{p: map[int]sistem.Proses{}, beku: map[int]int{}, kebal: map[int]bool{}}
	lamaS, lamaL := basmiSistem, lacak
	t.Cleanup(func() { basmiSistem, lacak = lamaS, lamaL })
	basmiSistem.daftar = func() (o []sistem.Proses, _ error) {
		k.mu.Lock()
		defer k.mu.Unlock()
		for _, p := range k.p {
			o = append(o, p)
		}
		return o, nil
	}
	basmiSistem.hapusNanti = func(string) error { return errors.New("tidak dipakai") }
	basmiSistem.otomatis = func() ([]sistem.Temuan, []string) { return nil, nil }
	ada := func(pid int, mulai int64) bool {
		k.mu.Lock()
		defer k.mu.Unlock()
		x, ok := k.p[pid]
		return ok && x.Mulai == mulai
	}
	lacak.bekukan = func(pid int, _ string, w time.Time) (int64, error) {
		if !ada(pid, w.UnixNano()) {
			return 0, sistem.ErrProsesBerakhir
		}
		k.beku[pid]++
		k.jejak = append(k.jejak, fmt.Sprint("beku ", pid))
		if k.saatBek != nil {
			k.saatBek(pid)
		}
		return w.UnixNano(), nil
	}
	lacak.lanjutkan = func(pid int, _ string, m int64) error {
		if !ada(pid, m) {
			return sistem.ErrProsesBerakhir
		}
		k.beku[pid]--
		return nil
	}
	lacak.matikan = func(pid int, _ string, m int64) error {
		if !ada(pid, m) {
			return sistem.ErrProsesBerakhir
		}
		if k.kebal[pid] {
			return errors.New("ditolak")
		}
		k.mu.Lock()
		delete(k.p, pid)
		k.mu.Unlock()
		k.jejak = append(k.jejak, fmt.Sprint("mati ", pid))
		return nil
	}
	return k
}

func virusUji(t *testing.T, l *Layanan, nama, bobot string) (string, mesin.Hasil) {
	t.Helper()
	khas := "penanda-" + strings.ReplaceAll(nama, ".", "-") + fmt.Sprint(time.Now().UnixNano())
	if n, tolak, err := l.tambahTandaSaya([]string{"pola|Uji." + nama + "|" + bobot + "|*|teks:" + khas}); n != 1 {
		t.Fatal(tolak, err)
	}
	j := tulis(t, filepath.Join(t.TempDir(), nama), khas)
	h := l.pemindai.PindaiBerkas(j)
	if !h.Ancam() {
		t.Fatalf("%+v", h)
	}
	return j, h
}

func TestVirusAktifDimatikan(t *testing.T) {
	l, k := layananUji(t), pasangPalsu(t)
	j, _ := virusUji(t, l, "jahat.exe", "100")
	anak := filepath.Join(t.TempDir(), "anak.exe")
	k.p[50001] = sistem.Proses{PID: 50001, Jalur: j, Mulai: 10}
	k.p[50002] = sistem.Proses{PID: 50002, Induk: 50001, Jalur: anak, Mulai: 11}
	k.p[50009] = sistem.Proses{PID: 50009, Jalur: anak, Mulai: 5} // program sama, tetapi bukan dijalankan virus
	k.saatBek = func(pid int) {                                   // sempat melahirkan proses lagi tepat saat dibekukan
		if pid == 50001 {
			k.p[50003] = sistem.Proses{PID: 50003, Induk: 50001, Jalur: j, Mulai: 12}
		}
	}
	startup := []sistem.Temuan{{Jenis: "Registry", Nama: "Jahat", Perintah: j, Aktif: true, Bisa: true}, {Nama: "Lain", Perintah: anak, Aktif: true, Bisa: true}}
	basmiSistem.otomatis = func() ([]sistem.Temuan, []string) { return startup, nil }
	l.catatProgram(context.Background(), []string{j}, 0)
	if len(k.p) != 1 || k.p[50009].PID == 0 {
		t.Fatalf("sisa proses: %+v", k.p)
	}
	if s := strings.Join(k.jejak, " "); strings.LastIndex(s, "beku") > strings.Index(s, "mati") {
		t.Errorf("harus dibekukan semua sebelum ada yang dimatikan: %s", s)
	}
	d := l.daftarVirus()
	if len(d) != 1 || d[0].Status != pelakuMati || d[0].Karantina == "" || len(d[0].Proses) != 3 {
		t.Fatalf("%+v", d)
	}
	if _, err := os.Stat(j); !os.IsNotExist(err) {
		t.Error("berkas virus masih ada")
	}
	l.virus.latar.Wait()
	if s := l.daftarVirus()[0].Startup; runtime.GOOS != "windows" && (len(s) != 1 || s[0].Nama != "Jahat") {
		t.Errorf("startup: %+v", s)
	}

	// muncul lagi dari peluncur lain: ditindak lagi, salinan karantina tidak menumpuk
	khas, _ := l.karantina.Isi(d[0].Karantina, 1<<20)
	tulis(t, j, string(khas))
	k.p[50010] = sistem.Proses{PID: 50010, Jalur: j, Mulai: 30}
	l.catatProgram(context.Background(), []string{j}, 0)
	d = l.daftarVirus()
	if len(d) != 1 || d[0].Kali != 2 || k.p[50010].PID != 0 || len(l.karantina.Daftar()) != 1 {
		t.Errorf("muncul lagi: %+v, karantina %d", d, len(l.karantina.Daftar()))
	}
	if _, err := os.Stat(j); !os.IsNotExist(err) {
		t.Error("berkas yang muncul lagi tidak dihapus")
	}
	if _, err := l.tindakVirus(d[0].ID, "tutup"); err != nil || len(l.daftarVirus()) != 0 {
		t.Error("tutup:", err)
	}
}

func TestVirusLewatPemindaian(t *testing.T) {
	l, k := layananUji(t), pasangPalsu(t)
	// tidak berjalan: jalur karantina biasa
	_, h := virusUji(t, l, "diam.exe", "100")
	l.tangani(&h, "uji", false)
	if len(l.daftarVirus()) != 0 || len(l.karantina.Daftar()) != 1 {
		t.Fatal("berkas biasa")
	}
	j, h := virusUji(t, l, "jalan.exe", "100")
	k.p[50001] = sistem.Proses{PID: 50001, Jalur: j, Mulai: 1}
	k.kebal[50001] = true
	l.tangani(&h, "uji", false)
	if d := l.daftarVirus(); len(d) != 1 || d[0].Status != virusGagal || k.beku[50001] != 1 {
		t.Fatalf("yang kebal harus tetap beku: %+v", d)
	}
	k.kebal[50001] = false
	l.virusBerjalan(h, false) // putaran berikutnya mencoba lagi
	if d := l.daftarVirus(); d[0].Status != pelakuMati || len(k.p) != 0 {
		t.Fatalf("%+v", d)
	}
}

func TestMencurigakanDibekukan(t *testing.T) {
	l, k := layananUji(t), pasangPalsu(t)
	j, _ := virusUji(t, l, "ragu.exe", "70")
	k.p[50001] = sistem.Proses{PID: 50001, Jalur: j, Mulai: 10}
	k.p[50002] = sistem.Proses{PID: 50002, Induk: 50001, Jalur: "/x/anak", Mulai: 11}
	for i := 0; i < 3; i++ {
		l.catatProgram(context.Background(), []string{j}, 0)
	}
	d := l.daftarVirus()
	if len(d) != 1 || d[0].Status != pelakuBeku || d[0].Kali != 1 || k.beku[50001] != 1 || k.beku[50002] != 0 {
		t.Fatalf("%+v %v", d, k.beku)
	}
	if _, err := l.tindakVirus(d[0].ID, "tutup"); err == nil {
		t.Error("proses beku bisa terlupakan")
	}
	// aplikasi dimulai ulang: keputusan masih bisa diambil
	l, err := layananBaru(l.dir)
	if err != nil {
		t.Fatal(err)
	}
	l.catatProgram(context.Background(), []string{j}, 0)
	if k.beku[50001] != 1 {
		t.Fatal("dibekukan dua kali setelah dimulai ulang")
	}
	if _, err := l.tindakVirus(d[0].ID, "lanjut"); err != nil || k.beku[50001] != 0 {
		t.Fatal("lanjut:", err, k.beku)
	}
	l.catatProgram(context.Background(), []string{j}, 0)
	if k.beku[50001] != 0 || l.daftarProgram()[0].Tingkat != mesin.Bersih {
		t.Error("yang sudah diizinkan dibekukan lagi")
	}

	// dimatikan pengguna, beserta anaknya
	j, _ = virusUji(t, l, "ragu2.exe", "70")
	k.p = map[int]sistem.Proses{50003: {PID: 50003, Jalur: j, Mulai: 20}, 50004: {PID: 50004, Induk: 50003, Jalur: "/x/anak", Mulai: 21}}
	l.catatProgram(context.Background(), []string{j}, 0)
	id := l.daftarVirus()[0].ID
	if _, err := l.tindakVirus(id, "matikan"); err != nil || len(k.p) != 0 || len(l.karantina.Daftar()) != 1 {
		t.Fatal("matikan:", err, k.p)
	}

	// berkas diganti program lain sebelum pengguna menjawab: jangan ikut dikarantina
	j, _ = virusUji(t, l, "ragu3.exe", "70")
	k.p[50005] = sistem.Proses{PID: 50005, Jalur: j, Mulai: 30}
	l.catatProgram(context.Background(), []string{j}, 0)
	tulis(t, j, "program lain")
	if _, err := l.tindakVirus(l.daftarVirus()[0].ID, "matikan"); err == nil {
		t.Error("berkas yang sudah berganti ikut ditindak")
	}
	// proses beku diakhiri dari luar
	delete(k.p, 50005)
	l.segarkanVirus()
	if s := l.daftarVirus()[0].Status; s != pelakuBerakhir {
		t.Error("status:", s)
	}
}

func TestVirusTidakDitindak(t *testing.T) {
	l, k := layananUji(t), pasangPalsu(t)
	j, h := virusUji(t, l, "x.exe", "100")
	k.p[50001] = sistem.Proses{PID: 50001, Jalur: j, Mulai: 1}
	// karantina otomatis dimatikan pengguna: Berbahaya pun ditanyakan dulu
	l.kfg.Ubah(func(c *Konfigurasi) { c.KarantinaOtomatis = false })
	l.virusBerjalan(h, true)
	if len(k.p) != 1 || k.beku[50001] != 1 {
		t.Error("harus dibekukan saja")
	}
	l.lepasVirusBeku()
	if k.beku[50001] != 0 {
		t.Error("tetap beku setelah aplikasi dicopot")
	}
	l.kfg.Ubah(func(c *Konfigurasi) { c.KarantinaOtomatis, c.MatikanVirus = true, false })
	k.jejak = nil
	l.virusBerjalan(h, true)
	t.Setenv("SystemRoot", `C:\Windows`)
	l.kfg.Ubah(func(c *Konfigurasi) { c.MatikanVirus = true })
	w := `C:\Windows\System32\notepad.exe`
	k.p[50002] = sistem.Proses{PID: 50002, Jalur: w, Mulai: 1}
	l.virusBerjalan(mesin.Hasil{Jalur: w, SHA256: strings.Repeat("a", 64), Tingkat: mesin.Berbahaya, Ancaman: "X"}, true)
	if len(k.jejak) != 0 || len(k.p) != 2 {
		t.Errorf("ditindak padahal tidak boleh: %v", k.jejak)
	}
}

// Berkas di folder Windows hanya dilaporkan; Windows\Temp tetap dibersihkan.
func TestFolderWindowsTidakDikarantina(t *testing.T) {
	l := layananUji(t)
	pasangPalsu(t)
	j, _ := virusUji(t, l, "x.exe", "100")
	isi, _ := os.ReadFile(j)
	akar := t.TempDir()
	os.Mkdir(filepath.Join(akar, "System32"), 0o700)
	os.Mkdir(filepath.Join(akar, "Temp"), 0o700)
	t.Setenv("SystemRoot", akar)
	for _, x := range []struct {
		folder string
		tetap  bool
	}{{"System32", true}, {"Temp", false}} {
		f := tulis(t, filepath.Join(akar, x.folder, "x.exe"), string(isi))
		h := l.pemindai.PindaiBerkas(f)
		n := len(l.karantina.Daftar())
		l.tangani(&h, "uji", false)
		if _, err := os.Stat(f); (err == nil) != x.tetap || (len(l.karantina.Daftar()) == n) != x.tetap {
			t.Errorf("%s: %v, karantina %d -> %d", x.folder, err, n, len(l.karantina.Daftar()))
		}
	}
}
