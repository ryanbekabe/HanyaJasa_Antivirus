package mesin

import (
	"path/filepath"
	"runtime"
	"strings"
)

const awalanMentah = `\\?\`

// JalurMentah memakai bentuk \\?\ agar Windows tidak membuang titik/spasi di akhir nama. Nama seperti
// itu dipakai malware agar berkasnya tidak bisa dibuka atau dihapus dengan cara biasa.
func JalurMentah(j string) string {
	if runtime.GOOS != "windows" || len(j) < 3 || j[1] != ':' || (j[2] != '\\' && j[2] != '/') {
		return j
	}
	return awalanMentah + filepath.Clean(j)
}

func jalurBiasa(j string) string { return strings.TrimPrefix(j, awalanMentah) }

// tanpaSpasiSamar menyeragamkan spasi Unicode dan membuang karakter tak terlihat, agar
// "Faktur.pdf<spasi khusus>.exe" tetap dikenali sebagai ekstensi ganda.
func tanpaSpasiSamar(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == 0x200b || r == 0x200c || r == 0x200d || r == 0x2060 || r == 0xfeff || r == 0x200e || r == 0x200f || r == 0x00ad:
			return -1
		case r == 0x00a0 || r == 0x1680 || r >= 0x2000 && r <= 0x200a || r == 0x202f || r == 0x205f || r == 0x3000 || r == 0x2800 || r == 0x3164:
			return ' '
		}
		return r
	}, s)
}
