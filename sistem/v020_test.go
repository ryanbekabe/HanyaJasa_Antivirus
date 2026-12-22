package sistem

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
)

func TestKorbanShortcut(t *testing.T) {
	d := KorbanShortcut([]EntriAkar{
		{"System Volume Information", true}, {"$RECYCLE.BIN", true}, {"Foto", true}, {"foto.LNK", false},
		{"Laporan.docx", true}, {"Laporan.lnk", false}, {"\u00a0", true}, {"Rahasia", true},
		{"Musik", false}, {"Musik.lnk", false}, {"desktop.ini", true},
	})
	if !slices.Equal(d, []string{"Foto", "Laporan.docx", "\u00a0"}) {
		t.Fatalf("%q", d)
	}
}

func TestXMLTugas(t *testing.T) {
	for _, nyala := range []bool{true, false} {
		x := XMLTugas(`C:\Program Files\HanyaJasa & Co\a.exe`, `PC\Budi`, nyala)
		d := BacaTugas("<!-- \\HanyaJasa Antivirus -->\r\n" + x)
		if len(d) != 1 || !strings.Contains(d[0].Perintah, `C:\Program Files\HanyaJasa & Co\a.exe`) || !strings.HasSuffix(d[0].Perintah, " latar") {
			t.Fatalf("%+v", d)
		}
	}
}

func TestIkon(t *testing.T) {
	for w := Hijau; w <= Merah; w++ {
		g := GambarIkon(w, 32)
		if g[3] != 0 || g[(8*32+16)*4+3] != 255 {
			t.Errorf("ikon %d: sudut harus tembus pandang, tengah harus terisi", w)
		}
	}
	b := BerkasICO()
	akhir := 6 + 2*16
	if n := binary.LittleEndian.Uint32(b[akhir+8:]) + binary.LittleEndian.Uint32(b[akhir+12:]); int(n) != len(b) {
		t.Errorf("ukuran ico %d, mau %d", len(b), n)
	}
}
