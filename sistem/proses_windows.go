//go:build windows

package sistem

import (
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var procNamaProses = kernel32.NewProc("QueryFullProcessImageNameW")

// ProgramBerjalan mengembalikan jalur program yang sedang berjalan, tanpa duplikat. Proses yang
// dilindungi Windows dilewati.
func ProgramBerjalan() ([]string, error) {
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(h)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var o []string
	sudah := map[string]bool{}
	for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
		p, err := syscall.OpenProcess(0x1000, false, e.ProcessID) // PROCESS_QUERY_LIMITED_INFORMATION
		if err != nil {
			continue
		}
		b := make([]uint16, 32768)
		n := uint32(len(b))
		r, _, _ := procNamaProses.Call(uintptr(p), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
		syscall.CloseHandle(p)
		if r == 0 || n == 0 {
			continue
		}
		j := jalurAsli(syscall.UTF16ToString(b[:n]))
		if k := strings.ToLower(j); !sudah[k] {
			sudah[k] = true
			o = append(o, j)
		}
	}
	return o, nil
}

// jalurAsli: aplikasi 32-bit di Windows 64-bit dialihkan diam-diam dari System32 ke SysWOW64, sehingga
// berkas yang terbaca bukan program yang berjalan. Sysnative menghindari pengalihan itu.
func jalurAsli(j string) string {
	const s = `\system32\`
	if i := strings.Index(strings.ToLower(j), s); runtime.GOARCH == "386" && i > 0 {
		n := j[:i] + `\Sysnative\` + j[i+len(s):]
		if _, err := os.Stat(n); err == nil {
			return n
		}
	}
	return j
}
