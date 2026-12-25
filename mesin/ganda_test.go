package mesin

import "testing"

// Nama yang menyamar sebagai dokumen diperingatkan walau tidak ada tanda lain, tetapi tidak dikarantina sendiri.
func TestEkstensiGanda(t *testing.T) {
	p := PemindaiBaru(&Basis{})
	for _, x := range []struct {
		nama, folder string
		isi          string
		mau          string
	}{
		{"Faktur.pdf.exe", "C:/Users/a/Downloads", "MZ", Mencurigakan},
		{"Faktur.pdf   .exe", "C:/Users/a/Downloads", "MZ", Mencurigakan},
		{"Faktur.pdf.exe", "C:/Users/a/AppData/Local/Temp", "MZ", Mencurigakan},
		{"foto.jpg.scr", "D:/", "MZ", Mencurigakan},
		{"undangan.pdf.js", "C:/Users/a/Downloads", "var a", Mencurigakan},
		{"laporan.pdf.lnk", "C:/Users/a/AppData/Roaming/Microsoft/Windows/Recent", "L", Bersih},
		{"Iterator.zip.js", `D:\proyek\node_modules\core-js`, "var a", Bersih},
		{"laporan.pdf", "C:/Users/a/Downloads", "%PDF", Bersih},
		{"setup-1.2.exe", "C:/Users/a/Downloads", "MZ", Bersih},
	} {
		h := Hasil{}
		p.analisis(&h, x.nama, x.folder+"/"+x.nama, []byte(x.isi))
		if h.Tingkat != x.mau {
			t.Errorf("%s di %s: %s (skor %d), mau %s", x.nama, x.folder, h.Tingkat, h.Skor, x.mau)
		}
	}
}
