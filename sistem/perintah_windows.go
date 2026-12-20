//go:build windows

package sistem

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

// Perintah membuat proses anak tanpa memunculkan jendela konsol.
func Perintah(nama string, arg ...string) *exec.Cmd {
	c := exec.Command(nama, arg...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return c
}

// Admin mengembalikan true bila program berjalan dengan hak Administrator.
func Admin() bool {
	f, err := os.Open(`\\.\PHYSICALDRIVE0`)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// BukaURL membuka alamat di peramban bawaan.
func BukaURL(u string) error {
	return Perintah("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

var kotakPesan = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")

// Peringatan menampilkan kotak pesan Windows di depan semua jendela (tidak memblokir).
func Peringatan(judul, pesan string) {
	go func() {
		j, _ := syscall.UTF16PtrFromString(judul)
		p, _ := syscall.UTF16PtrFromString(pesan)
		// MB_ICONWARNING | MB_SYSTEMMODAL | MB_SETFOREGROUND
		kotakPesan.Call(0, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(j)), 0x30|0x1000|0x10000)
	}()
}
