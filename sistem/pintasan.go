package sistem

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Pintasan adalah isi penting berkas .lnk.
type Pintasan struct {
	Tujuan  []string // kemungkinan jalur tujuan, yang paling dipercaya dahulu
	Relatif string   // jalur tujuan relatif terhadap letak pintasan
	Argumen string
}

var kepalaPintasan = []byte{0x4c, 0, 0, 0, 0x01, 0x14, 0x02, 0, 0, 0, 0, 0, 0xc0, 0, 0, 0, 0, 0, 0, 0x46}

func u32(b []byte, i int) int {
	if i < 0 || i+4 > len(b) {
		return 0
	}
	return int(binary.LittleEndian.Uint32(b[i:]))
}

// ansiNol & utf16Nol membaca teks berakhiran nol mulai posisi i.
func ansiNol(b []byte, i int) string {
	if i <= 0 || i >= len(b) {
		return ""
	}
	t, _, _ := bytes.Cut(b[i:], []byte{0})
	return teksANSI(t)
}

func utf16Nol(b []byte, i int) string {
	if i <= 0 || i >= len(b) {
		return ""
	}
	t, _, _ := strings.Cut(utf16Teks(b[i:]), "\x00")
	return t
}

// BacaPintasan mengurai berkas .lnk (format MS-SHLLINK). Berkas rusak menghasilkan ok=false atau
// isi sebagian; tidak pernah panik karena .lnk bisa dibuat penyerang.
func BacaPintasan(b []byte) (p Pintasan, ok bool) {
	if len(b) < 0x4c || !bytes.HasPrefix(b, kepalaPintasan) {
		return p, false
	}
	tanda := u32(b, 0x14)
	maju := func(n int) bool {
		if n < 0 || n > len(b) {
			return false
		}
		b = b[n:]
		return true
	}
	tambah := func(s string) {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(p.Tujuan, s) {
			p.Tujuan = append(p.Tujuan, s)
		}
	}
	maju(0x4c)
	if tanda&1 != 0 { // daftar ID shell: dilewati
		if len(b) < 2 || !maju(2+int(binary.LittleEndian.Uint16(b))) {
			return p, true
		}
	}
	if tanda&2 != 0 { // LinkInfo
		n := u32(b, 0)
		if n < 0x1c || n > len(b) {
			return p, true
		}
		i := b[:n]
		if u32(i, 8)&1 != 0 {
			if u32(i, 4) >= 0x24 {
				if d := utf16Nol(i, u32(i, 0x1c)); d != "" {
					tambah(d + utf16Nol(i, u32(i, 0x20)))
				}
			}
			if d := ansiNol(i, u32(i, 0x10)); d != "" {
				tambah(d + ansiNol(i, u32(i, 0x18)))
			}
		} else if j := u32(i, 0x14); u32(i, 8)&2 != 0 && j > 0 && j < len(i) { // folder jaringan
			if d := ansiNol(i[j:], u32(i[j:], 8)); d != "" {
				tambah(d + `\` + ansiNol(i, u32(i, 0x18)))
			}
		}
		maju(n)
	}
	for _, t := range []int{4, 8, 0x10, 0x20, 0x40} { // nama, jalur relatif, folder kerja, argumen, ikon
		if tanda&t == 0 {
			continue
		}
		if len(b) < 2 {
			return p, true
		}
		n := int(binary.LittleEndian.Uint16(b))
		if tanda&0x80 != 0 {
			n *= 2
		}
		if 2+n > len(b) {
			return p, true
		}
		isi := b[2 : 2+n]
		s := ""
		if tanda&0x80 != 0 {
			s = utf16Teks(isi)
		} else {
			s = teksANSI(isi)
		}
		switch t {
		case 8:
			p.Relatif = s
		case 0x20:
			p.Argumen = strings.TrimSpace(s)
		}
		maju(2 + n)
	}
	for len(b) >= 8 { // blok tambahan
		n := u32(b, 0)
		if n < 8 || n > len(b) {
			break
		}
		if uint32(u32(b, 4)) == 0xa0000001 && n >= 0x314 { // tujuan memakai %VARIABEL%
			s := utf16Nol(b[:n], 8+260)
			if s == "" {
				s = ansiNol(b[:n], 8)
			}
			tambah(s)
		}
		maju(n)
	}
	return p, true
}

// PerintahPintasan mengembalikan perintah yang dijalankan sebuah berkas .lnk, mis.
// `"C:\x\a.exe" -s`. Kosong bila bukan pintasan atau tujuannya bukan berkas.
func PerintahPintasan(jalur string) string {
	if !strings.EqualFold(filepath.Ext(jalur), ".lnk") {
		return ""
	}
	st, err := os.Stat(jalur)
	if err != nil || st.Size() > 1<<20 {
		return ""
	}
	b, err := os.ReadFile(jalur)
	if err != nil {
		return ""
	}
	p, ok := BacaPintasan(b)
	if !ok {
		return ""
	}
	if p.Relatif != "" {
		p.Tujuan = append(p.Tujuan, filepath.Join(filepath.Dir(jalur), p.Relatif))
	}
	if len(p.Tujuan) == 0 {
		return ""
	}
	pilih := p.Tujuan[0]
	for _, t := range p.Tujuan {
		if s, err := os.Stat(LuaskanEnv(t)); err == nil && !s.IsDir() {
			pilih = t
			break
		}
	}
	return strings.TrimSpace(`"` + pilih + `" ` + p.Argumen)
}

// TujuanStartup mengembalikan program yang dinyalakan pintasan di folder Startup; kosong untuk berkas lain.
func TujuanStartup(jalur string) string {
	for _, d := range folderStartup() {
		if strings.EqualFold(filepath.Clean(filepath.Dir(jalur)), filepath.Clean(d)) {
			if c := PerintahPintasan(jalur); c != "" {
				p, _ := ProgramDituju(c)
				return p
			}
		}
	}
	return ""
}

func folderStartup() []string { return FolderPenting()[4:] }
