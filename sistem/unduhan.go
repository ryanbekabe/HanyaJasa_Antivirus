package sistem

import (
	"io"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"
)

// Unduhan adalah asal berkas menurut catatan peramban (aliran NTFS Zone.Identifier). Hanya dipakai di komputer ini.
type Unduhan struct {
	Situs   string `json:"situs,omitempty"`   // alamat berkas, tanpa parameter
	Halaman string `json:"halaman,omitempty"` // halaman tempat tautannya diklik, tanpa parameter
}

// AsalUnduhan mengembalikan nil bila berkas tidak ditandai berasal dari internet. Catatan ini bisa dihapus atau
// dipalsukan program lain, jadi hanya keterangan bagi pengguna dan tidak memengaruhi skor.
func AsalUnduhan(jalur string) *Unduhan {
	f, err := os.Open(jalur + ":Zone.Identifier")
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16<<10))
	if err != nil {
		return nil
	}
	return bacaZona(string(b))
}

func bacaZona(s string) *Unduhan {
	var u Unduhan
	internet := false
	for _, b := range strings.Split(s, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(b), "=")
		switch strings.ToLower(k) {
		case "zoneid":
			internet = v == "3" || v == "4" // Internet, Restricted Sites
		case "hosturl":
			u.Situs = alamatRingkas(v)
		case "referrerurl":
			u.Halaman = alamatRingkas(v)
		}
	}
	if !internet {
		return nil
	}
	return &u
}

// alamatRingkas membuang sandi, parameter, dan fragmen: sering berisi token pribadi.
func alamatRingkas(s string) string {
	p, err := url.Parse(s)
	if err != nil || p.Host == "" || p.Scheme != "http" && p.Scheme != "https" || !utf8.ValidString(s) {
		return ""
	}
	r := []rune(p.Scheme + "://" + p.Host + p.EscapedPath())
	if len(r) > 200 {
		r = append(r[:199], '…')
	}
	return string(r)
}

// Teks untuk notifikasi dan riwayat; kosong bila bukan unduhan.
func (u *Unduhan) Teks() string {
	switch {
	case u == nil:
		return ""
	case u.Situs != "" && u.Halaman != "":
		return "diunduh dari " + u.Situs + " (lewat " + u.Halaman + ")"
	case u.Situs+u.Halaman != "":
		return "diunduh dari " + u.Situs + u.Halaman
	}
	return "berasal dari internet"
}
