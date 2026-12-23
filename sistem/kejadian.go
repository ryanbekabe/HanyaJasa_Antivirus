package sistem

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// KejadianProses adalah kabar seketika dari Windows tentang satu proses. Baris perintah bisa memuat kata sandi: jangan dikirim.
type KejadianProses struct {
	PID, Induk int
	Nama       string // nama berkas tanpa folder
	Perintah   string
	Jenis      int
}

const (
	ProsesMulai  = 1
	ProsesUsai   = 2
	ProsesSemula = 3 // sudah berjalan sebelum pengawasan dimulai
)

// bacaKejadian mengurai Process_TypeGroup1 dari pencatat kernel (versi 2 ke atas); ptr = ukuran penunjuk kernel.
func bacaKejadian(jenis, versi, ptr int, b []byte) (KejadianProses, bool) {
	k := KejadianProses{Jenis: jenis}
	i := ptr
	u32 := func() (n uint32) {
		if i+4 <= len(b) {
			n = binary.LittleEndian.Uint32(b[i:])
		}
		i += 4
		return
	}
	k.PID, k.Induk = int(u32()), int(u32())
	i += 8 // SessionId, ExitStatus
	if versi >= 3 {
		i += ptr // DirectoryTableBase
	}
	if versi >= 4 {
		i += 4 // Flags
	}
	if versi < 2 || i+4 > len(b) {
		return k, false
	}
	if binary.LittleEndian.Uint32(b[i:]) == 0 { // tanpa SID
		i += 4
	} else {
		i += 2 * ptr // TOKEN_USER
		if i+8 > len(b) {
			return k, false
		}
		i += 8 + 4*int(b[i+1])
	}
	if i > len(b) {
		return k, false
	}
	n := strings.IndexByte(string(b[i:]), 0)
	if n < 0 {
		return k, false
	}
	k.Nama = string(b[i : i+n])
	i += n + 1
	var u []uint16
	for ; i+2 <= len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	k.Perintah = string(utf16.Decode(u))
	return k, k.PID > 0
}
