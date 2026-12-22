package mesin

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"hanyajasa/antivirus/tanda"
)

func basisUji(t *testing.T) *Pemindai {
	t.Helper()
	b := BasisBaru()
	b.Baca(strings.NewReader(tanda.Bawaan()), "bawaan")
	return PemindaiBaru(b)
}

var isiEicar = []byte(eicar)

// TestNamaUnicode: pindai, karantina, dan pulihkan berkas di folder bernama Unicode.
func TestNamaUnicode(t *testing.T) {
	nama := []string{"日本語", "Документы", "العربية", "ꦲꦤꦕꦫꦏ", "ภาษาไทย", "😀🛡️", "e\u0301 gabungan", "\u00a0", "a\u200bb"}
	if runtime.GOOS == "windows" {
		nama = append(nama, "akhir titik.", "akhir spasi ")
	}
	p := basisUji(t)
	d := t.TempDir()
	// Pembersih t.TempDir berputar tanpa henti pada nama berakhiran titik/spasi di Windows.
	t.Cleanup(func() {
		if err := os.RemoveAll(JalurMentah(filepath.Join(d, "data"))); err != nil {
			t.Error(err)
		}
	})
	k := &Karantina{Dir: filepath.Join(d, "karantina")}
	for _, n := range nama {
		folder := filepath.Join(d, "data") + string(filepath.Separator) + n
		berkas := folder + string(filepath.Separator) + n
		if err := os.MkdirAll(JalurMentah(folder), 0o755); err != nil {
			t.Fatalf("%q: %v", n, err)
		}
		if err := os.WriteFile(JalurMentah(berkas), isiEicar, 0o644); err != nil {
			t.Fatalf("%q: %v", n, err)
		}
	}
	ketemu := map[string]Hasil{}
	if err := p.PindaiJalur(context.Background(), filepath.Join(d, "data"), func(h Hasil) { ketemu[filepath.Base(h.Jalur)] = h }); err != nil {
		t.Fatal(err)
	}
	for _, n := range nama {
		h, ada := ketemu[n]
		if !ada || h.Tingkat != Berbahaya {
			t.Errorf("%q tidak terdeteksi: %+v", n, h)
			continue
		}
		it, err := k.Masukkan(h.Jalur, h.Ancaman, h.SHA256)
		if err != nil {
			t.Errorf("%q karantina: %v", n, err)
			continue
		}
		if _, err := os.Stat(JalurMentah(h.Jalur)); !os.IsNotExist(err) {
			t.Errorf("%q masih ada setelah dikarantina", n)
		}
		if j, err := k.Pulihkan(it.ID); err != nil || j != h.Jalur {
			t.Errorf("%q dipulihkan ke %q: %v", n, j, err)
		}
		if b, _ := os.ReadFile(JalurMentah(h.Jalur)); string(b) != string(isiEicar) {
			t.Errorf("%q isi berubah setelah dipulihkan", n)
		}
	}
}

func TestNamaMenyamar(t *testing.T) {
	p := basisUji(t)
	for n, ancam := range map[string]bool{
		"Faktur.pdf\u00a0\u00a0\u3000.exe": true, "Foto.jpg\u200b.scr": true, "Faktur\u202efdp.exe": true, "Faktur\u2067fdp.exe": true,
		"تقرير.pdf": false, "می\u200cخواهم.txt": false, "👨\u200d👩\u200d👧.jpg": false, "日本語.exe": false, "laporan\u200e.pdf": false,
	} {
		h := Hasil{}
		p.analisis(&h, n, n, []byte("isi"))
		if (h.Skor >= 45) != ancam {
			t.Errorf("%q: skor %d %v", n, h.Skor, h.Alasan)
		}
	}
}
