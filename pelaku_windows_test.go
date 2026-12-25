//go:build windows

package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// TestPenyerang bukan uji: dijalankan sebagai proses lain untuk menimpa umpan, lalu terus menulis denyut.
func TestPenyerang(t *testing.T) {
	u, denyut := os.Getenv("HJ_SERANG"), os.Getenv("HJ_DENYUT")
	if u == "" {
		t.Skip("hanya dipakai TestPelacakWindows")
	}
	if os.WriteFile(u, []byte("terenkripsi"), 0o644) != nil {
		os.Exit(3)
	}
	f, _ := os.Create(denyut)
	for {
		f.WriteString(".")
		time.Sleep(50 * time.Millisecond)
	}
}

// Audit, pembekuan, dan penghentian proses sungguhan.
func TestPelacakWindows(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("mengubah kebijakan audit Windows; hanya dijalankan di GitHub Actions")
	}
	semula, err := sistem.AuditBerkas()
	if err != nil {
		t.Fatal(err)
	}
	sistem.AturAudit(0) // pastikan pelacak yang menyalakannya
	defer sistem.AturAudit(semula)
	l, f := perisaiUji(t)
	if aktif, galat := l.keadaanPelacak(); !aktif || galat != "" {
		t.Fatal("pelacak tidak aktif:", galat)
	}
	d := filepath.Dir(f[0])
	jahat, denyut := filepath.Join(d, "penyerang ujiПуск.exe"), filepath.Join(d, "denyut")
	salin(t, l.exe, jahat)
	u := l.kfg.Ambil().Umpan
	panjang := func() int64 {
		st, err := os.Stat(denyut)
		if err != nil {
			return 0
		}
		return st.Size()
	}
	berdenyut := func() bool { a := panjang(); time.Sleep(700 * time.Millisecond); return panjang() > a }
	serang := func() *exec.Cmd {
		t.Helper()
		os.Remove(denyut)
		c := exec.Command(jahat, "-test.run=^TestPenyerang$")
		c.Env = append(os.Environ(), "HJ_SERANG="+u[1], "HJ_DENYUT="+denyut)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Process.Kill(); c.Wait() })
		for i := 0; i < 100 && panjang() == 0; i++ {
			time.Sleep(50 * time.Millisecond)
		}
		return c
	}

	c := serang()
	mulai := time.Now()
	if !l.periksaUmpan(time.Now()) {
		t.Fatal("tidak ada alarm")
	}
	a := l.alarmRansomware()
	t.Logf("alarm selesai dalam %v: %+v", time.Since(mulai), a)
	if len(a.Pelaku) != 1 || a.Pelaku[0].PID != c.Process.Pid || a.Pelaku[0].Status != pelakuBeku || !strings.EqualFold(filepath.Base(a.Pelaku[0].Jalur), filepath.Base(jahat)) {
		t.Fatalf("pelaku: %+v galat %s", a.Pelaku, a.Galat)
	}
	if !strings.Contains(a.Pelaku[0].Perintah, "TestPenyerang") || len(a.Pelaku[0].Induk) == 0 {
		t.Errorf("rincian: %q %v", a.Pelaku[0].Perintah, a.Pelaku[0].Induk)
	}
	if berdenyut() {
		t.Fatal("proses tidak benar-benar beku")
	}
	if _, err := l.tindakPelaku(1, "lanjut"); err != nil || !berdenyut() {
		t.Fatal("proses tidak berjalan lagi:", err)
	}
	c.Process.Kill()
	c.Wait()
	if _, err := l.selesaiRansomware(); err != nil {
		t.Fatal(err)
	}
	if aktif, galat := l.keadaanPelacak(); !aktif {
		t.Fatal("pelacak mati setelah umpan dipasang lagi:", galat)
	}

	// program yang diizinkan
	time.Sleep(1100 * time.Millisecond)
	c = serang()
	if l.periksaUmpan(time.Now()) || !berdenyut() {
		t.Fatalf("program yang diizinkan tetap ditindak: %+v", l.alarmRansomware())
	}
	c.Process.Kill()
	c.Wait()
	l.kfg.Ubah(func(k *Konfigurasi) { k.RansomDiizinkan = nil })

	// matikan & karantina
	time.Sleep(1100 * time.Millisecond)
	c = serang()
	if !l.periksaUmpan(time.Now()) {
		t.Fatal("tidak ada alarm")
	}
	// jejak serangan sebelumnya kadang masih terbaca, jadi pelaku pertama belum tentu proses yang ini
	// dan proses yang ini bisa baru tertangkap oleh pencarian susulan, seperti di aplikasi yang berjalan
	id := 0
	for batas := time.Now().Add(15 * time.Second); id == 0 && time.Now().Before(batas); time.Sleep(200 * time.Millisecond) {
		for _, p := range l.alarmRansomware().Pelaku {
			if p.PID == c.Process.Pid {
				id = p.ID
			}
		}
		if id == 0 {
			l.susulan(time.Now(), 3)
		}
	}
	if id == 0 {
		t.Fatalf("proses %d tidak tertangkap: %+v", c.Process.Pid, l.alarmRansomware())
	}
	p, err := l.tindakPelaku(id, "matikan")
	if err != nil {
		t.Fatal(err)
	}
	c.Wait()
	if _, err := os.Stat(jahat); !os.IsNotExist(err) || len(l.karantina.Daftar()) != 1 {
		t.Fatal("tidak dikarantina:", p)
	}
	if _, err := l.selesaiRansomware(); err != nil {
		t.Fatal(err)
	}

	// PowerShell mengganti nama umpan lalu tetap berjalan
	time.Sleep(1100 * time.Millisecond)
	ps := exec.Command("powershell", "-NoProfile", "-Command", "Rename-Item -LiteralPath $env:HJ_U -NewName ((Split-Path -Leaf $env:HJ_U)+'.locked'); Start-Sleep 60")
	ps.Env = append(os.Environ(), "HJ_U="+u[3])
	if err := ps.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { ps.Process.Kill(); ps.Wait() }()
	for i := 0; i < 300 && mesin.PeriksaUmpan(u[3]) == mesin.UmpanUtuh; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if !l.periksaUmpan(time.Now()) {
		t.Fatal("ganti nama tidak terdeteksi")
	}
	a = l.alarmRansomware()
	if len(a.Pelaku) != 1 || a.Pelaku[0].PID != ps.Process.Pid || !a.Pelaku[0].Windows || a.Pelaku[0].Status != pelakuBeku || !strings.Contains(a.Pelaku[0].Perintah, "Rename-Item") {
		t.Fatalf("PowerShell: %+v galat %s", a.Pelaku, a.Galat)
	}
	t.Log(versiOS())
	if b := l.susunLaporan(a); len(b.Ekstensi) != 1 || b.Ekstensi[0] != ".locked" || !strings.Contains(b.Windows, "(build ") {
		t.Errorf("bukti: %+v %s", b.BuktiSerangan, b.Windows)
	}
	if _, err := l.tindakPelaku(1, "matikan"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.Pelaku[0].Jalur); err != nil {
		t.Fatal("powershell.exe ikut dikarantina!", err)
	}
	if _, err := l.selesaiRansomware(); err != nil {
		t.Fatal(err)
	}
	if _, err := l.aturRansomware(false); err != nil {
		t.Fatal(err)
	}
	if n, err := sistem.AuditBerkas(); err != nil || n&sistem.AuditSukses != 0 {
		t.Fatal("kebijakan audit tidak dikembalikan", n, err)
	}
}

func salin(t *testing.T, dari, ke string) {
	t.Helper()
	a, err := os.Open(dari)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := os.Create(ke)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := io.Copy(b, a); err != nil {
		t.Fatal(err)
	}
}
