package main

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// windowsTiruan menggantikan audit dan pengendalian proses Windows.
type windowsTiruan struct {
	kebijakan uint32
	ditandai  map[string]bool
	jejak     []sistem.JejakTulis
	keadaan   map[int]string
}

func tiruWindows(t *testing.T) *windowsTiruan {
	t.Helper()
	w := &windowsTiruan{ditandai: map[string]bool{}, keadaan: map[int]string{}}
	lama, tunggu := lacak, tungguJejak
	t.Cleanup(func() { lacak, tungguJejak = lama, tunggu })
	tungguJejak = 0
	ubah := func(pid int, ke string) error {
		if w.keadaan[pid] == "" || w.keadaan[pid] == "mati" {
			return sistem.ErrProsesBerakhir
		}
		w.keadaan[pid] = ke
		return nil
	}
	lacak.audit = func() (uint32, error) { return w.kebijakan, nil }
	lacak.aturAudit = func(n uint32) error { w.kebijakan = n; return nil }
	lacak.tandai = func(j string) error { w.ditandai[j] = true; return nil }
	lacak.jejak = func([]string, time.Time) ([]sistem.JejakTulis, error) { return w.jejak, nil }
	lacak.bekukan = func(pid int, _ string, _ time.Time) (int64, error) { return int64(pid) * 1e15, ubah(pid, "beku") }
	lacak.lanjutkan = func(pid int, _ string, m int64) error {
		if m != int64(pid)*1e15 {
			return errors.New("penanda proses salah")
		}
		return ubah(pid, "jalan")
	}
	lacak.matikan = func(pid int, _ string, m int64) error {
		if m != int64(pid)*1e15 {
			return errors.New("penanda proses salah")
		}
		return ubah(pid, "mati")
	}
	lacak.rincikan = func(pid []int) (map[int]sistem.RincianProses, error) {
		o := map[int]sistem.RincianProses{}
		for _, p := range pid {
			o[p] = sistem.RincianProses{Perintah: `jahat.exe --folder C:\Users\Budi Santoso\Documents`, Induk: []string{"wscript.exe (PID 7) wscript C:\\Users\\Budi Santoso\\x.vbs"}}
		}
		return o, nil
	}
	return w
}

func TestPelakuRansomware(t *testing.T) {
	w := tiruWindows(t)
	w.kebijakan = 2 // hanya mencatat kegagalan
	l, f := perisaiUji(t)
	if w.kebijakan != 3 || len(w.ditandai) != 4 || *l.kfg.Ambil().AuditSemula != 2 {
		t.Fatalf("pelacak: kebijakan %d, %d ditandai", w.kebijakan, len(w.ditandai))
	}
	jahat := tulis(t, filepath.Join(filepath.Dir(f[0]), "jahat.exe"), "MZ program jahat")
	u := l.kfg.Ambil().Umpan
	serang := func(pid int, jalur string) bool {
		t.Helper()
		w.keadaan[pid] = "jalan"
		w.jejak = []sistem.JejakTulis{
			{Waktu: time.Now().Add(-time.Hour), PID: 99, Jalur: "/lama.exe", Berkas: u[1]}, // kejadian lama
			{Waktu: time.Now().Add(time.Second), PID: pid, Jalur: jalur, Akun: `PC\Budi`, Berkas: u[1]},
			{Waktu: time.Now().Add(time.Second), PID: pid, Jalur: jalur, Akun: `PC\Budi`, Berkas: u[0]},
			{Waktu: time.Now().Add(time.Second), PID: 50, Jalur: l.exe, Berkas: u[1]}, // aplikasi ini sendiri
		}
		tulis(t, u[1], "terenkripsi")
		return l.periksaUmpan(time.Now())
	}

	// 1. dibekukan, bertahan setelah aplikasi dimulai ulang, lalu dilanjutkan
	if !serang(10, jahat) {
		t.Fatal("tidak ada alarm")
	}
	a := l.alarmRansomware()
	if len(a.Pelaku) != 1 || a.Pelaku[0].PID != 10 || a.Pelaku[0].Status != pelakuBeku || w.keadaan[10] != "beku" || len(a.Pelaku[0].Berkas) != 2 ||
		a.Pelaku[0].Perintah == "" || len(a.Pelaku[0].Induk) != 1 || a.Pelaku[0].SHA256 == "" {
		t.Fatalf("pelaku: %+v", a.Pelaku)
	}
	if _, err := l.selesaiRansomware(); err == nil {
		t.Fatal("alarm ditutup selagi ada program beku")
	}
	if _, err := l.aturRansomware(false); err == nil {
		t.Fatal("perisai dimatikan selagi ada program beku")
	}
	l2, err := layananBaru(l.dir)
	if err != nil || l2.alarmRansomware() == nil || l2.alarmRansomware().Pelaku[0].Mulai != 10*1e15 {
		t.Fatal("alarm hilang setelah dimulai ulang", err)
	}
	if _, err := l.tindakPelaku(1, "lanjut"); err != nil || w.keadaan[10] != "jalan" {
		t.Fatal("lanjut:", err, w.keadaan)
	}
	if _, err := l.selesaiRansomware(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(l.berkasAlarm()); !os.IsNotExist(err) {
		t.Fatal("berkas alarm tertinggal")
	}

	// 2. program yang diizinkan tidak menimbulkan alarm lagi, sampai izinnya dicabut
	if serang(11, jahat) || l.alarmRansomware() != nil || w.keadaan[11] != "jalan" || mesin.PeriksaUmpan(u[1]) != mesin.UmpanUtuh {
		t.Fatal("program yang diizinkan tetap ditindak", w.keadaan)
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.RansomDiizinkan = nil })

	// 3. pelaku susulan, matikan & karantina
	if !serang(12, jahat) {
		t.Fatal("tidak ada alarm")
	}
	w.keadaan[13] = "jalan"
	w.jejak = append(w.jejak, sistem.JejakTulis{Waktu: time.Now().Add(time.Second), PID: 13, Jalur: "/lain/pembantu.exe", Berkas: u[0]})
	l.susulan(time.Now(), 3)
	if a = l.alarmRansomware(); len(a.Pelaku) != 2 || w.keadaan[13] != "beku" {
		t.Fatalf("susulan: %+v", a.Pelaku)
	}
	if _, err := l.tindakPelaku(1, "matikan"); err != nil || w.keadaan[12] != "mati" {
		t.Fatal("matikan:", err)
	}
	if _, err := os.Stat(jahat); !os.IsNotExist(err) || len(l.karantina.Daftar()) != 1 || l.alarmRansomware().Pelaku[0].Karantina == "" {
		t.Fatal("tidak dikarantina")
	}
	if l.tindakPelakuGalat(t, 99, "matikan"); w.keadaan[13] != "beku" {
		t.Fatal("pelaku lain ikut berubah")
	}
	l.tindakPelaku(2, "matikan")

	// 4. laporan: nama pengguna disamarkan
	b, _ := json.Marshal(l.susunLaporan(l.alarmRansomware()))
	if strings.Contains(string(b), "Budi") || strings.Contains(string(b), "Santoso") || !strings.Contains(string(b), `Documents`) {
		t.Fatalf("laporan: %s", b)
	}
	if _, err := l.selesaiRansomware(); err != nil {
		t.Fatal(err)
	}
	if _, err := l.aturRansomware(false); err != nil || w.kebijakan != 2 || l.kfg.Ambil().AuditSemula != nil {
		t.Fatal("kebijakan audit tidak dikembalikan", err, w.kebijakan)
	}
}

func (l *Layanan) tindakPelakuGalat(t *testing.T, id int, aksi string) {
	t.Helper()
	if _, err := l.tindakPelaku(id, aksi); err == nil {
		t.Fatal("pelaku tak dikenal diterima")
	}
}

func TestProsesIntiTidakDibekukan(t *testing.T) {
	w := tiruWindows(t)
	l, _ := perisaiUji(t)
	u := l.kfg.Ambil().Umpan
	w.keadaan[20], w.keadaan[21] = "jalan", "jalan"
	d := time.Now().Add(time.Second)
	w.jejak = []sistem.JejakTulis{{Waktu: d, PID: 20, Jalur: `C:\Windows\explorer.exe`, Berkas: u[1]}, {Waktu: d, PID: 4, Berkas: u[1]},
		{Waktu: d, PID: 21, Jalur: `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, Berkas: u[1]}}
	os.WriteFile(u[1], []byte("x"), 0o600)
	l.periksaUmpan(time.Now())
	a := l.alarmRansomware()
	if len(a.Pelaku) != 3 || w.keadaan[20] != "jalan" || !a.Pelaku[0].Inti || !a.Pelaku[1].Inti || w.keadaan[21] != "beku" || !a.Pelaku[2].Windows {
		t.Fatalf("%+v %v", a.Pelaku, w.keadaan)
	}
	l.tindakPelakuGalat(t, 1, "matikan")
	if _, err := l.tindakPelaku(3, "lanjut"); err != nil || len(l.kfg.Ambil().RansomDiizinkan) != 0 {
		t.Fatal("program bawaan Windows dipercaya selamanya", err)
	}
}

func TestSamarkan(t *testing.T) {
	for a, b := range map[string]string{
		`"C:\Users\Budi Santoso\AppData\x.exe" -k C:\Users\BUDI~1\y`: `"C:\Users\<pengguna>\AppData\x.exe" -k C:\Users\<pengguna>\y`,
		`c:/users/siti/a.py`:         `c:/users/<pengguna>/a.py`,
		`C:\Program Files\App\a.exe`: `C:\Program Files\App\a.exe`,
	} {
		if x := samarkan(a, 500); x != b {
			t.Errorf("%s -> %s", a, x)
		}
	}
	if x := samarkan(strings.Repeat("é", 50), 10); len([]rune(x)) != 11 {
		t.Error("potong:", x)
	}
}

// TestLaporanDarurat mengirim laporan ke server/…/darurat.php sungguhan dengan Telegram tiruan.
func TestLaporanDarurat(t *testing.T) {
	php, err := exec.LookPath("php7.4")
	if err != nil {
		if php, err = exec.LookPath("php"); err != nil {
			t.Skip("php tidak ada")
		}
	}
	modul, _ := exec.Command(php, "-m").Output()
	for _, m := range []string{"curl", "mbstring", "zip"} {
		if !slices.Contains(strings.Fields(string(modul)), m) {
			t.Skipf("php tanpa ekstensi %s (server sebenarnya punya)", m)
		}
	}
	var caption, isi, chat, tipe []string
	tolak := false
	tg := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		f, h, err := r.FormFile("document")
		if tolak || err != nil || r.URL.Path != "/botRAHASIA/sendDocument" {
			rw.WriteHeader(400)
			io.WriteString(rw, `{"ok":false,"error_code":400}`)
			return
		}
		b, _ := io.ReadAll(f)
		caption, isi, chat, tipe = append(caption, r.FormValue("caption")), append(isi, string(b)), append(chat, r.FormValue("chat_id")), append(tipe, h.Filename)
		io.WriteString(rw, `{"ok":true}`)
	}))
	defer tg.Close()
	d := t.TempDir()
	simpan := filepath.Join(d, "simpan")
	os.Mkdir(simpan, 0o700)
	konf := tulis(t, filepath.Join(d, "tg.conf"), "TELEGRAM_BOT_TOKEN=RAHASIA\nTELEGRAM_CHAT_ID=-100999\n")
	grup := tulis(t, filepath.Join(d, "sampel.conf"), "SAMPEL_CHAT_ID=-100123\n")
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	alamat := ln.Addr().String()
	ln.Close()
	c := exec.Command(php, "-d", "post_max_size=160M", "-S", alamat, "-t", "server/www.hanyajasa.com")
	c.Env = append(os.Environ(), "HJ_SAMPEL_DIR="+simpan, "HJ_SAMPEL_KONF="+konf, "HJ_SAMPEL_GRUP="+grup, "HJ_SAMPEL_API="+tg.URL, "HJ_PROGRAM_DIR="+d)
	log, _ := os.Create(filepath.Join(d, "php.log"))
	defer log.Close()
	c.Stderr = log
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	a, b := urlDarurat, urlSampel
	defer func() { urlDarurat, urlSampel = a, b }()
	urlDarurat, urlSampel = "http://"+alamat+"/api/darurat.php", "http://"+alamat+"/api/sampel.php"
	for i := 0; i < 50; i++ {
		if r, err := http.Get(urlDarurat); err == nil {
			r.Body.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	w := tiruWindows(t)
	l, f := perisaiUji(t)
	if l.aturDarurat("mungkin", "") == nil || l.aturDarurat(daruratYa, strings.Repeat("x", 200)) == nil {
		t.Fatal("pilihan ngawur diterima")
	}
	if err := l.aturDarurat(daruratTidak, " Budi\u202e  0812-3456 "); err != nil {
		t.Fatal(err)
	}
	jahat := tulis(t, filepath.Join(filepath.Dir(f[0]), "jahat.exe"), "MZ program jahat")
	u := l.kfg.Ambil().Umpan
	w.keadaan[10] = "jalan"
	w.jejak = []sistem.JejakTulis{{Waktu: time.Now().Add(time.Second), PID: 10, Jalur: jahat, Berkas: u[1]}}
	tulis(t, u[1], "terenkripsi")
	os.Rename(u[3], u[3]+".kunci")
	for _, x := range f {
		tulis(t, filepath.Join(x, "CARA-MEMULIHKAN.txt"), "Bayar 1 BTC\r\nke alamat ini")
	}
	tulis(t, filepath.Join(f[0], "catatan pribadi.txt"), "PIN ATM 1234")
	if !l.periksaUmpan(time.Now()) {
		t.Fatal("tidak ada alarm")
	}
	time.Sleep(300 * time.Millisecond)
	if len(caption) != 0 {
		t.Fatal("laporan terkirim tanpa izin")
	}

	// Telegram gagal: tercatat, lalu berhasil pada percobaan berikutnya
	tolak = true
	if _, err := l.kirimDarurat(); err == nil || l.alarmRansomware().LaporanGalat == "" {
		t.Fatal("kegagalan tidak dicatat", err)
	}
	tolak = false
	p, err := l.kirimDarurat()
	if err != nil || len(caption) != 2 {
		t.Fatalf("%v %s; %d kiriman", err, p, len(caption))
	}
	al := l.alarmRansomware()
	if chat[0] != "-100123" || tipe[0] != "darurat-"+al.ID+".txt" || !strings.HasPrefix(tipe[1], "sampel-") || !strings.Contains(caption[1], al.ID) || al.Laporan == "" || len(al.Sampel) != 1 {
		t.Fatalf("%v %v %+v", chat, tipe, al)
	}
	for _, x := range []string{al.ID, "Budi 0812-3456", "jahat.exe", pelakuBeku, ".kunci", "CARA-MEMULIHKAN.txt", al.Pelaku[0].SHA256} {
		if !strings.Contains(caption[0], x) {
			t.Errorf("ringkasan tanpa %q:\n%s", x, caption[0])
		}
	}
	for _, x := range []string{"Bayar 1 BTC\r\nke alamat ini", "wscript.exe", `--folder C:\Users\<pengguna>\Documents`, "== PELAKU 1 =="} {
		if !strings.Contains(isi[0], x) {
			t.Errorf("laporan tanpa %q:\n%s", x, isi[0])
		}
	}
	if strings.Contains(isi[0], "PIN ATM") || strings.Contains(isi[0], "Santoso") {
		t.Error("data pribadi ikut terkirim")
	}
	if p, err := l.kirimDarurat(); err != nil || len(caption) != 2 {
		t.Errorf("laporan dikirim dua kali: %s %v", p, err)
	}

	kirim := func(tipe, isi string) int {
		r, err := http.Post(urlDarurat, tipe, strings.NewReader(isi))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	for _, x := range []struct {
		tipe, isi string
		mau       int
	}{{"text/plain", "{}", 415}, {"application/json", "bukan json", 400}, {"application/json", `{"id":["RW-00000000"]}`, 400},
		{"application/json", strings.Repeat("x", 140000), 413},
		{"application/json", `{"id":"RW-00000000","pelaku":["x",{"nama":["y"],"induk":"z"}],"umpan":5,"catatan_tebusan":[1,{"nama":{},"isi":[]}]}`, 200}} {
		if n := kirim(x.tipe, x.isi); n != x.mau {
			t.Errorf("%.60s: HTTP %d, mau %d", x.isi, n, x.mau)
		}
	}
	// rekap OS: dihitung per versi, laporan uji RW-00000000 tidak dihitung
	caption = nil
	for _, o := range []string{"Windows 11 Pro 24H2 (build 26100.1, 64-bit)", "Windows 10 Home 22H2 (build 19045.1, 64-bit)", "Windows 11 Home 24H2 (build 26100.9, 64-bit)"} {
		if x := kirim("application/json", `{"id":"RW-0000000A","windows":"`+o+`"}`); x != 200 {
			t.Fatal("HTTP", x)
		}
	}
	if len(caption) != 3 || !strings.Contains(caption[2], "Home 24H2 (build 26100.9, 64-bit) #Windows11\n") ||
		!strings.Contains(caption[2], "Serangan 30 hari: Windows 11 24H2 ×2, Tidak diketahui ×1, Windows 10 22H2 ×1") {
		t.Errorf("rekap OS: %q", caption)
	}
	n := 0
	for i := 0; i < 8; i++ {
		if kirim("application/json", `{"id":"RW-00000000"}`) == 429 {
			n++
		}
	}
	if n != 8 { // 6 per jam sudah terpakai (gagal, berhasil, uji isi aneh, tiga rekap)
		t.Errorf("batas kiriman: %d ditolak", n)
	}
	x, _ := os.ReadFile(log.Name())
	if strings.Contains(string(x), "RAHASIA") || strings.Contains(string(x), "Warning") || strings.Contains(string(x), "Fatal") {
		t.Errorf("log PHP: %s", x)
	}
}
