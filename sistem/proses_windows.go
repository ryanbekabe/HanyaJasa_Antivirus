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

// DaftarProses mengembalikan semua proses beserta induk dan waktu lahirnya.
func DaftarProses() ([]Proses, error) {
	nyalakanHak("SeDebugPrivilege") // proses milik akun lain; tanpa hak ini jalurnya kosong
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(h)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var o []Proses
	b := make([]uint16, 32768)
	for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
		p := Proses{PID: int(e.ProcessID), Induk: int(e.ParentProcessID)}
		if x, err := syscall.OpenProcess(0x1000, false, e.ProcessID); err == nil { // PROCESS_QUERY_LIMITED_INFORMATION
			n := uint32(len(b))
			if r, _, _ := procNamaProses.Call(uintptr(x), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r != 0 && n > 0 {
				p.Jalur = jalurAsli(syscall.UTF16ToString(b[:n]))
			}
			var c, k, t, u syscall.Filetime
			if syscall.GetProcessTimes(x, &c, &k, &t, &u) == nil {
				p.Mulai = c.Nanoseconds()
			}
			syscall.CloseHandle(x)
		}
		o = append(o, p)
	}
	return o, nil
}

// ProgramBerjalan mengembalikan jalur program yang sedang berjalan, tanpa duplikat. Proses yang
// dilindungi Windows dilewati.
func ProgramBerjalan() ([]string, error) {
	d, err := DaftarProses()
	var o []string
	sudah := map[string]bool{}
	for _, p := range d {
		if k := strings.ToLower(p.Jalur); k != "" && !sudah[k] {
			sudah[k] = true
			o = append(o, p.Jalur)
		}
	}
	return o, err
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
