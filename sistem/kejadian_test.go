package sistem

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func rekamUji(versi, ptr int, sid bool, nama, perintah string) []byte {
	b := make([]byte, ptr)
	u32 := func(n uint32) { b = binary.LittleEndian.AppendUint32(b, n) }
	u32(4321)
	u32(1234)
	u32(1)
	u32(0)
	if versi >= 3 {
		b = append(b, make([]byte, ptr)...)
	}
	if versi >= 4 {
		u32(0)
	}
	if sid {
		tu := make([]byte, 2*ptr)
		tu[0] = 0x10
		b = append(b, tu...)
		b = append(b, 1, 5, 0, 0, 0, 0, 0, 5)
		b = append(b, make([]byte, 20)...)
	} else {
		u32(0)
	}
	b = append(append(b, nama...), 0)
	for _, c := range utf16.Encode([]rune(perintah)) {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return append(b, 0, 0, 'x', 0, 0, 0)
}

func TestBacaKejadian(t *testing.T) {
	for _, versi := range []int{2, 3, 4, 5} {
		for _, ptr := range []int{4, 8} {
			for _, sid := range []bool{true, false} {
				b := rekamUji(versi, ptr, sid, "cmd.exe", `cmd /c "Пуск"`)
				k, ok := bacaKejadian(ProsesMulai, versi, ptr, b)
				if !ok || k.PID != 4321 || k.Induk != 1234 || k.Nama != "cmd.exe" || k.Perintah != `cmd /c "Пуск"` {
					t.Errorf("v%d ptr %d sid %v: %+v %v", versi, ptr, sid, k, ok)
				}
				for n := range b { // rekaman terpotong tidak boleh membuat panik
					bacaKejadian(ProsesMulai, versi, ptr, b[:n])
				}
			}
		}
	}
	if _, ok := bacaKejadian(ProsesMulai, 1, 8, make([]byte, 100)); ok {
		t.Error("versi lama diterima")
	}
}
