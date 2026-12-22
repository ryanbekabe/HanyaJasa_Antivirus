package sistem

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

type lnkUji struct{ ansi, unikode, env, relatif, arg string }

func buatLnk(l lnkUji) []byte {
	le := binary.LittleEndian
	tanda := uint32(1 | 0x80)
	isi := []byte{4, 0, 9, 9, 0, 0} // daftar ID
	if l.ansi+l.unikode != "" {
		tanda |= 2
		i := make([]byte, 0x24)
		le.PutUint32(i[4:], 0x24)
		le.PutUint32(i[8:], 1)
		le.PutUint32(i[0x10:], uint32(len(i)))
		i = append(append(i, l.ansi...), 0)
		le.PutUint32(i[0x18:], uint32(len(i)-1))
		if l.unikode != "" {
			le.PutUint32(i[0x1c:], uint32(len(i)))
			i = append(append(i, u16(l.unikode)...), 0, 0)
			le.PutUint32(i[0x20:], uint32(len(i)-2))
		}
		le.PutUint32(i, uint32(len(i)))
		isi = append(isi, i...)
	}
	for _, x := range []struct {
		t uint32
		s string
	}{{8, l.relatif}, {0x20, l.arg}} {
		if x.s != "" {
			tanda |= x.t
			u := u16(x.s)
			isi = append(le.AppendUint16(isi, uint16(len(u)/2)), u...)
		}
	}
	if l.env != "" {
		e := make([]byte, 0x314)
		le.PutUint32(e, 0x314)
		le.PutUint32(e[4:], 0xa0000001)
		copy(e[8+260:], u16(l.env))
		isi = append(isi, e...)
	}
	k := make([]byte, 0x4c)
	copy(k, kepalaPintasan)
	le.PutUint32(k[0x14:], tanda)
	return append(append(k, isi...), 0, 0, 0, 0)
}

func TestPintasan(t *testing.T) {
	d := t.TempDir()
	ada := filepath.Join(d, "ada.exe")
	os.WriteFile(ada, nil, 0o755)
	os.Setenv("HJUJI", d)
	for i, k := range []struct {
		l   lnkUji
		mau string
	}{
		{lnkUji{ansi: `C:\a b\x.exe`}, `"C:\a b\x.exe"`},
		{lnkUji{ansi: `C:\????\x.exe`, unikode: `C:\Программа\起動.exe`, arg: "-s ꦲ"}, `"C:\Программа\起動.exe" -s ꦲ`},
		{lnkUji{env: `%ComSpec%`, arg: `/c start C:\x\a.bat`}, `"%ComSpec%" /c start C:\x\a.bat`},
		{lnkUji{ansi: `C:\tidak\ada.exe`, env: `%HJUJI%/ada.exe`}, `"%HJUJI%/ada.exe"`}, // yang benar-benar ada menang
		{lnkUji{relatif: `ada.exe`}, `"` + ada + `"`},
		{lnkUji{}, ""},
	} {
		j := filepath.Join(d, "uji.LNK")
		os.WriteFile(j, buatLnk(k.l), 0o644)
		if c := PerintahPintasan(j); c != k.mau {
			t.Errorf("%d: %q, mau %q", i, c, k.mau)
		}
	}
	os.WriteFile(filepath.Join(d, "b.lnk"), []byte("bukan pintasan"), 0o644)
	if c := PerintahPintasan(filepath.Join(d, "b.lnk")); c != "" {
		t.Errorf("berkas palsu: %q", c)
	}
}

// .lnk berasal dari luar: potongan & isi acak apa pun tidak boleh membuat aplikasi panik.
func FuzzPintasan(f *testing.F) {
	b := buatLnk(lnkUji{ansi: "C:\\a.exe", unikode: "C:\\я.exe", env: "%A%", relatif: "a", arg: "b"})
	for i := range b {
		f.Add(b[:i])
	}
	f.Add(b)
	f.Fuzz(func(t *testing.T, b []byte) { BacaPintasan(b) })
}
