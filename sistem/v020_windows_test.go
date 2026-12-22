package sistem

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestTrayWindows(t *testing.T) {
	mau := uintptr(976)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		mau = 956
	}
	if n := unsafe.Sizeof(dataIkon{}); n != mau {
		t.Fatalf("NOTIFYICONDATAW %d byte, mau %d", n, mau)
	}
	buka := make(chan bool, 1)
	if err := MulaiTray(Tray{Menu: func() []MenuTray { return nil }, Pilih: func(int) {}, Buka: func() { buka <- true }}); err != nil {
		t.Fatal(err)
	}
	AturTray(Merah, "uji")
	tray.Lock()
	h, ada := tray.h, tray.ada
	tray.Unlock()
	t.Logf("ikon terpasang di taskbar: %v (false wajar bila tidak ada Explorer)", ada)
	procPost.Call(h, pesanTray, 1, 0x203)
	select {
	case <-buka:
	case <-time.After(5 * time.Second):
		t.Fatal("klik ganda tidak sampai")
	}
	TutupTray()
}

func TestKunciWindows(t *testing.T) {
	t.Setenv("HJAV_DATA", "uji")
	if !KunciTunggal("uji-kunci") {
		t.Fatal("kunci pertama gagal")
	}
	h := kunciTunggal
	if KunciTunggal("uji-kunci") {
		t.Fatal("kunci kedua seharusnya ditolak")
	}
	kunciTunggal = h
	LepasKunci()
	if !KunciTunggal("uji-kunci") {
		t.Fatal("kunci tidak lepas")
	}
	LepasKunci()
}

func TestPulihkanTersembunyi(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "Foto"), 0o755)
	os.WriteFile(filepath.Join(d, "Foto.lnk"), nil, 0o644)
	p, _ := syscall.UTF16PtrFromString(filepath.Join(d, "Foto"))
	if err := syscall.SetFileAttributes(p, atributSembunyi); err != nil {
		t.Fatal(err)
	}
	if o := PulihkanTersembunyi(d); len(o) != 1 {
		t.Fatalf("%v", o)
	}
	if a, _ := syscall.GetFileAttributes(p); a&atributSembunyi != 0 {
		t.Fatalf("masih tersembunyi: %x", a)
	}
}
