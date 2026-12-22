package sistem

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

// NilaiReg adalah satu nilai registri.
type NilaiReg struct{ Kunci, Nama, Tipe, Data string }

var tipeReg = map[uint32]string{0: "REG_NONE", 1: "REG_SZ", 2: "REG_EXPAND_SZ", 3: "REG_BINARY", 4: "REG_DWORD", 7: "REG_MULTI_SZ", 11: "REG_QWORD"}

// nilaiReg menyajikan data mentah registri seperti tampilan reg.exe, tetapi utuh dalam Unicode.
func nilaiReg(kunci, nama string, tipe uint32, b []byte) NilaiReg {
	v := NilaiReg{Kunci: kunci, Nama: nama, Tipe: tipeReg[tipe]}
	if nama == "" {
		v.Nama = "(Default)"
	}
	switch {
	case tipe == 1 || tipe == 2:
		v.Data, _, _ = strings.Cut(utf16Teks(b), "\x00")
		v.Data = strings.TrimSpace(v.Data)
	case tipe == 7:
		v.Data = strings.ReplaceAll(strings.TrimRight(utf16Teks(b), "\x00"), "\x00", `\0`)
	case tipe == 4 && len(b) >= 4:
		v.Data = fmt.Sprintf("0x%x", binary.LittleEndian.Uint32(b))
	case tipe == 11 && len(b) >= 8:
		v.Data = fmt.Sprintf("0x%x", binary.LittleEndian.Uint64(b))
	default:
		v.Data = fmt.Sprintf("%X", b)
	}
	return v
}

func utf16Teks(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

// teksPintasan mengambil semua teks yang mungkin ada di berkas .lnk: ANSI dan UTF-16 (awal genap/ganjil).
func teksPintasan(b []byte) string {
	t := strings.ReplaceAll(string(b), "\x00", "") + " " + utf16Teks(b)
	if len(b) > 1 {
		t += " " + utf16Teks(b[1:])
	}
	return t
}
