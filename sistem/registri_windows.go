//go:build windows

package sistem

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	advapi32      = syscall.NewLazyDLL("advapi32.dll")
	procEnumNilai = advapi32.NewProc("RegEnumValueW")
	procHapusReg  = advapi32.NewProc("RegDeleteValueW")
)

const reg64 = 0x100 // KEY_WOW64_64KEY: aplikasi 32-bit pun melihat registri yang sebenarnya

func bukaReg(kunci string, hak uint32) (h syscall.Handle, penuh string, err error) {
	akar, sub, _ := strings.Cut(kunci, `\`)
	var a syscall.Handle
	switch strings.ToUpper(akar) {
	case "HKCU", "HKEY_CURRENT_USER":
		a, akar = syscall.HKEY_CURRENT_USER, "HKEY_CURRENT_USER"
		if SemuaPengguna { // HKCU milik SYSTEM tidak ada gunanya: pakai akun yang sedang masuk
			if s := sidMasuk(); len(s) > 0 {
				a, akar, sub = syscall.HKEY_USERS, "HKEY_USERS", s[0]+`\`+sub
			}
		}
	case "HKU", "HKEY_USERS":
		a, akar = syscall.HKEY_USERS, "HKEY_USERS"
	case "HKLM", "HKEY_LOCAL_MACHINE":
		a, akar = syscall.HKEY_LOCAL_MACHINE, "HKEY_LOCAL_MACHINE"
	default:
		return 0, "", fmt.Errorf("akar registri tidak dikenal: %s", kunci)
	}
	p, err := syscall.UTF16PtrFromString(sub)
	if err != nil {
		return 0, "", err
	}
	err = syscall.RegOpenKeyEx(a, p, 0, hak|reg64, &h)
	return h, akar + `\` + sub, err
}

func nilaiKunci(h syscall.Handle, kunci string, f func(NilaiReg)) {
	nama := make([]uint16, 16384)
	data := make([]byte, 4096)
	for i := uintptr(0); ; {
		n, d, tipe := uint32(len(nama)), uint32(len(data)), uint32(0)
		r, _, _ := procEnumNilai.Call(uintptr(h), i, uintptr(unsafe.Pointer(&nama[0])), uintptr(unsafe.Pointer(&n)), 0,
			uintptr(unsafe.Pointer(&tipe)), uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&d)))
		if syscall.Errno(r) == syscall.ERROR_MORE_DATA && len(data) < 16<<20 {
			data = make([]byte, max(int(d), 2*len(data)))
			continue
		}
		if r == 0 {
			f(nilaiReg(kunci, syscall.UTF16ToString(nama[:n]), tipe, data[:d]))
		} else if syscall.Errno(r) != syscall.ERROR_MORE_DATA {
			return
		}
		i++
	}
}

// regBaca membaca semua nilai sebuah kunci registri tanpa menjalankan reg.exe, yang merusak huruf non-Latin.
func regBaca(kunci string) ([]NilaiReg, error) {
	h, penuh, err := bukaReg(kunci, syscall.KEY_READ)
	if err != nil {
		return nil, err
	}
	defer syscall.RegCloseKey(h)
	var o []NilaiReg
	nilaiKunci(h, penuh, func(v NilaiReg) { o = append(o, v) })
	return o, nil
}

// regTelusuri membaca kunci beserta semua subkuncinya. Subkunci yang terlarang dilewati.
func regTelusuri(kunci string, f func(NilaiReg)) error {
	h, penuh, err := bukaReg(kunci, syscall.KEY_READ)
	if err != nil {
		return err
	}
	telusuri(h, penuh, 0, f)
	return nil
}

func telusuri(h syscall.Handle, kunci string, dalam int, f func(NilaiReg)) {
	defer syscall.RegCloseKey(h)
	nilaiKunci(h, kunci, f)
	if dalam >= 32 {
		return
	}
	var nama [256]uint16
	for i := uint32(0); ; i++ {
		n := uint32(len(nama))
		if syscall.RegEnumKeyEx(h, i, &nama[0], &n, nil, nil, nil, nil) != nil {
			return
		}
		var s syscall.Handle
		if syscall.RegOpenKeyEx(h, &nama[0], 0, syscall.KEY_READ|reg64, &s) == nil {
			telusuri(s, kunci+`\`+syscall.UTF16ToString(nama[:n]), dalam+1, f)
		}
	}
}

func regAda(kunci string) bool {
	h, _, err := bukaReg(kunci, syscall.KEY_READ)
	if err == nil {
		syscall.RegCloseKey(h)
	}
	return err == nil
}

func regHapusNilai(kunci, nama string) error {
	h, _, err := bukaReg(kunci, syscall.KEY_SET_VALUE)
	if err == nil {
		defer syscall.RegCloseKey(h)
		var n *uint16
		if nama != "(Default)" {
			if n, err = syscall.UTF16PtrFromString(nama); err != nil {
				return err
			}
		}
		if r, _, _ := procHapusReg.Call(uintptr(h), uintptr(unsafe.Pointer(n))); r != 0 {
			err = syscall.Errno(r)
		}
	}
	if errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("perlu Run as administrator (%w)", err)
	}
	return err
}

var procANSI = kernel32.NewProc("MultiByteToWideChar")

// teksANSI mengubah teks berkode halaman sistem (mis. Windows-1251) menjadi UTF-8.
func teksANSI(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	u := make([]uint16, len(b)) // kode halaman ANSI tidak pernah menghasilkan lebih banyak satuan UTF-16
	n, _, _ := procANSI.Call(0, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)))
	return syscall.UTF16ToString(u[:n])
}
