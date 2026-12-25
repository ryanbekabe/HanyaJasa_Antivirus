package sistem

import (
	"path/filepath"
	"testing"
)

func TestSusunPindahan(t *testing.T) {
	r := t.TempDir()
	awan := filepath.Join(r, "OneDrive", "Desktop")
	d := susunPindahan(r, []NilaiReg{
		{Nama: "Desktop", Data: awan},
		{Nama: "Personal", Data: filepath.Join(r, "Documents")}, // tidak dipindahkan
		{Nama: "My Pictures", Data: `\\server\gambar`},
		{Nama: "{374DE290-123F-4565-9164-39C4925E467B}", Data: ""},
		{Nama: "Cache", Data: filepath.Join(r, "cache")},
	})
	if len(d) != 1 || d[0] != (Pindahan{filepath.Join(r, "Desktop"), awan}) {
		t.Errorf("%+v", d)
	}
}
