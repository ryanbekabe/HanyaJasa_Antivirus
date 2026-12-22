//go:build windows

package sistem

import (
	"crypto/sha256"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutex   = kernel32.NewProc("CreateMutexW")
	procPrioritas     = kernel32.NewProc("SetPriorityClass")
	procProsesIni     = kernel32.NewProc("GetCurrentProcess")
	kunciTunggal      syscall.Handle
	errSudahAda       = syscall.Errno(183) // ERROR_ALREADY_EXISTS
	kelasDiBawahBiasa = uintptr(0x4000)    // BELOW_NORMAL_PRIORITY_CLASS
)

// KunciTunggal memastikan hanya satu perlindungan berjalan di komputer ini, dari folder
// mana pun dan akun mana pun. False berarti sudah ada yang berjalan.
func KunciTunggal(dir string) bool {
	nama := `Global\HanyaJasaAntivirus`
	if os.Getenv("HJAV_DATA") != "" { // pengujian/data terpisah
		nama += fmt.Sprintf("-%x", sha256.Sum256([]byte(dir)))[:17]
	}
	n, _ := syscall.UTF16PtrFromString(nama)
	h, _, err := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(n)))
	if h == 0 {
		return false // milik proses Administrator/akun lain: ditolak berarti sudah ada
	}
	if err == errSudahAda {
		syscall.CloseHandle(syscall.Handle(h))
		return false
	}
	kunciTunggal = syscall.Handle(h)
	return true
}

// LepasKunci menyerahkan kunci (saat digantikan versi baru).
func LepasKunci() {
	if kunciTunggal != 0 {
		syscall.CloseHandle(kunciTunggal)
		kunciTunggal = 0
	}
}

// PrioritasRendah membuat program lain didahulukan saat komputer sibuk.
func PrioritasRendah() {
	h, _, _ := procProsesIni.Call()
	procPrioritas.Call(h, kelasDiBawahBiasa)
}
