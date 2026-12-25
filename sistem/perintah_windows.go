//go:build windows

package sistem

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

// Perintah membuat proses anak tanpa memunculkan jendela konsol.
func Perintah(nama string, arg ...string) *exec.Cmd {
	c := exec.Command(nama, arg...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return c
}

// JalurPanjang mengubah nama pendek (RUNNER~1) menjadi nama asli; Windows Firewall menolak nama pendek.
func JalurPanjang(j string) string {
	p, err := syscall.UTF16PtrFromString(j)
	if err != nil {
		return j
	}
	b := make([]uint16, 32768)
	if n, err := syscall.GetLongPathName(p, &b[0], uint32(len(b))); err != nil || n == 0 || int(n) > len(b) {
		return j
	}
	return syscall.UTF16ToString(b)
}

// Admin mengembalikan true bila program berjalan dengan hak Administrator.
func Admin() bool { return admin() }

var admin = sync.OnceValue(func() bool {
	f, err := os.Open(`\\.\PHYSICALDRIVE0`)
	if err != nil {
		return false
	}
	f.Close()
	return true
})

// FolderPintasan adalah folder data tempat BukaURL menaruh pintasan sementara.
var FolderPintasan string

// BukaURL membuka alamat di peramban bawaan.
func BukaURL(u string) error {
	// Dari proses berhak admin, titipkan ke Explorer agar peramban tidak ikut berjalan sebagai admin.
	if Admin() && FolderPintasan != "" {
		j := filepath.Join(FolderPintasan, "dasbor.url")
		if os.WriteFile(j, []byte("[InternetShortcut]\r\nURL="+u+"\r\n"), 0o600) == nil {
			return exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), j).Start()
		}
	}
	return Perintah("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

var kotakPesan = user32.NewProc("MessageBoxW")

// Peringatan menampilkan kotak pesan Windows di depan semua jendela (tidak memblokir).
func Peringatan(judul, pesan string) {
	if Kabarkan != nil {
		Kabarkan(judul, pesan, true, true)
		return
	}
	go func() {
		j, _ := syscall.UTF16PtrFromString(judul)
		p, _ := syscall.UTF16PtrFromString(pesan)
		// MB_ICONWARNING | MB_SYSTEMMODAL | MB_SETFOREGROUND
		kotakPesan.Call(0, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(j)), 0x30|0x1000|0x10000)
	}()
}
