//go:build windows

package lan

import (
	"fmt"
	"syscall"
	"unsafe"

	"hanyajasa/antivirus/sistem"
)

var (
	iphlpapi = syscall.NewLazyDLL("iphlpapi.dll")
	procARP  = iphlpapi.NewProc("GetIpNetTable")
	procRute = iphlpapi.NewProc("GetIpForwardTable")
	procTCP  = iphlpapi.NewProc("GetExtendedTcpTable")
)

// tabel memanggil fungsi iphlpapi dengan penyangga yang diperbesar sampai cukup.
func tabel(p *syscall.LazyProc, lain ...uintptr) ([]byte, error) {
	n := uint32(16 << 10)
	for i := 0; i < 8; i++ {
		b := make([]byte, n)
		r, _, _ := p.Call(append([]uintptr{uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))}, lain...)...)
		switch syscall.Errno(r) {
		case 0:
			return b, nil
		case 232: // ERROR_NO_DATA: tabel kosong
			return nil, nil
		case syscall.ERROR_INSUFFICIENT_BUFFER:
			n += 4 << 10 // tabel bisa bertambah di antara dua panggilan
		default:
			return nil, fmt.Errorf("%s: %w", p.Name, syscall.Errno(r))
		}
	}
	return nil, fmt.Errorf("%s: tabel terus berubah", p.Name)
}

// Baca memotret jaringan tanpa menjalankan program lain, jadi ringan untuk diulang tiap beberapa detik.
func Baca() (*Keadaan, error) {
	k := &Keadaan{Antarmuka: antarmuka()}
	b, err := tabel(procARP, 0)
	if err != nil {
		return nil, err
	}
	k.Tetangga = uraiARP(b)
	if b, err = tabel(procRute, 0); err != nil {
		return nil, err
	}
	k.Gerbang = uraiRute(b)
	if b, err = tabel(procTCP, 0, syscall.AF_INET, 5, 0); err != nil { // TCP_TABLE_OWNER_PID_ALL
		return nil, err
	}
	k.Sambungan = uraiTCP4(b)
	if b, err = tabel(procTCP, 0, syscall.AF_INET6, 5, 0); err == nil { // IPv6 boleh tidak terpasang
		k.Sambungan = append(k.Sambungan, uraiTCP6(b)...)
	}
	return k, nil
}

func netshTetangga(arg ...string) error {
	out, err := sistem.Perintah("netsh", append([]string{"interface", "ipv4"}, arg...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("netsh gagal (perlu Administrator?): %s", ringkas(out, err))
	}
	return nil
}
