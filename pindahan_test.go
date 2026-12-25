package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"hanyajasa/antivirus/sistem"
)

func TestFolderPindahanDipantau(t *testing.T) {
	d := t.TempDir()
	awan, dok := filepath.Join(d, "OneDrive", "Desktop"), filepath.Join(d, "OneDrive", "Documents")
	for _, j := range []string{awan, dok} {
		if err := os.MkdirAll(j, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	asli := folderPindahan
	defer func() { folderPindahan = asli }()
	folderPindahan = func() []sistem.Pindahan {
		return []sistem.Pindahan{{Asal: filepath.Join(d, "Desktop"), Kini: awan}, {Asal: filepath.Join(d, "Documents"), Kini: dok}}
	}
	l := &Layanan{kfg: &Penyimpan{}}
	// Documents dikeluarkan pengguna dari daftar, jadi pindahannya juga tidak dipantau
	l.kfg.k.FolderPantau = []string{filepath.Join(d, "Desktop")}
	if f := l.folderDipantau(); !slices.Equal(f, []string{awan}) {
		t.Errorf("%v", f)
	}
}
