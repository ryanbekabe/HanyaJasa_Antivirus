package sistem

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// TestPuraPuraKritis bukan uji: dijalankan sebagai proses lain yang menandai dirinya kritis seperti sebagian malware.
func TestPuraPuraKritis(t *testing.T) {
	siap := os.Getenv("HJ_KRITIS")
	if siap == "" {
		t.Skip("hanya dipakai TestProsesKritisWindows")
	}
	if err := nyalakanHak("SeDebugPrivilege"); err != nil {
		os.Exit(3)
	}
	h, _ := syscall.GetCurrentProcess()
	nyala := uint32(1)
	procAturProses.Call(uintptr(h), 29, uintptr(unsafe.Pointer(&nyala)), 4)
	if !kritis(h) {
		os.Exit(4)
	}
	os.WriteFile(siap, nil, 0o600)
	time.Sleep(20 * time.Second)
	nyala = 0 // jangan sampai berakhir selagi kritis
	procAturProses.Call(uintptr(h), 29, uintptr(unsafe.Pointer(&nyala)), 4)
}

// Bila tandanya tidak dicabut lebih dulu, mesin uji akan bluescreen.
func TestProsesKritisWindows(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("bisa membuat Windows bluescreen bila gagal; hanya dijalankan di GitHub Actions")
	}
	exe, _ := os.Executable()
	siap := t.TempDir() + `\siap`
	c := exec.Command(exe, "-test.run=^TestPuraPuraKritis$")
	c.Env = append(os.Environ(), "HJ_KRITIS="+siap)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	selesai := make(chan error, 1)
	go func() { selesai <- c.Wait() }()
	for i := 0; ; i++ {
		if _, err := os.Stat(siap); err == nil {
			break
		}
		select {
		case err := <-selesai:
			t.Fatal("proses uji berakhir sebelum kritis:", err)
		case <-time.After(50 * time.Millisecond):
		}
		if i > 200 {
			t.Fatal("proses uji tidak siap")
		}
	}
	d, err := DaftarProses()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range d {
		if p.PID == c.Process.Pid {
			if err := MatikanProses(p.PID, p.Jalur, p.Mulai); err != nil {
				t.Fatal(err)
			}
			<-selesai
			return
		}
	}
	t.Fatal("proses uji tidak ada di daftar")
}
