//go:build windows

package sistem

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	procDrive      = kernel32.NewProc("GetLogicalDrives")
	procJenisDrive = kernel32.NewProc("GetDriveTypeW")
)

// DriveLepas mengembalikan flashdisk/kartu memori yang sedang terpasang dan siap dibaca.
func DriveLepas() []string {
	var o []string
	bit, _, _ := procDrive.Call()
	for i := 2; i < 26; i++ { // lewati A: dan B:
		if bit&(1<<uint(i)) == 0 {
			continue
		}
		a := string(rune('A'+i)) + `:\`
		p, _ := syscall.UTF16PtrFromString(a)
		if j, _, _ := procJenisDrive.Call(uintptr(unsafe.Pointer(p))); j != 2 { // DRIVE_REMOVABLE
			continue
		}
		if _, err := os.Stat(a); err == nil {
			o = append(o, a)
		}
	}
	return o
}

const atributSembunyi = syscall.FILE_ATTRIBUTE_HIDDEN | syscall.FILE_ATTRIBUTE_SYSTEM

// Sembunyikan memberi atribut tersembunyi pada berkas umpan agar tidak mengganggu pengguna.
func Sembunyikan(j string) {
	if p, err := syscall.UTF16PtrFromString(j); err == nil {
		if a, err := syscall.GetFileAttributes(p); err == nil {
			syscall.SetFileAttributes(p, a|syscall.FILE_ATTRIBUTE_HIDDEN)
		}
	}
}

// PulihkanTersembunyi menampilkan lagi data yang disembunyikan virus shortcut di folder akar.
func PulihkanTersembunyi(akar string) []string {
	d, err := os.ReadDir(akar)
	if err != nil {
		return nil
	}
	var e []EntriAkar
	atribut := map[string]uint32{}
	for _, x := range d {
		p, _ := syscall.UTF16PtrFromString(filepath.Join(akar, x.Name()))
		a, err := syscall.GetFileAttributes(p)
		if err != nil {
			continue
		}
		atribut[x.Name()] = a
		e = append(e, EntriAkar{x.Name(), a&syscall.FILE_ATTRIBUTE_HIDDEN != 0})
	}
	var o []string
	for _, n := range KorbanShortcut(e) {
		p, _ := syscall.UTF16PtrFromString(filepath.Join(akar, n))
		if syscall.SetFileAttributes(p, atribut[n]&^atributSembunyi) == nil {
			o = append(o, n)
		}
	}
	return o
}
