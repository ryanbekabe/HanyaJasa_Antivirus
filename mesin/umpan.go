package mesin

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Berkas umpan perisai ransomware. Ransomware menelusuri folder dan mengubah semua dokumen, jadi berkas
// yang tidak pernah disentuh pengguna ini ikut berubah. Namanya berada di awal dan akhir urutan abjad.
var namaUmpan = []string{"!00-umpan-hanyajasa-jangan-diubah.docx", "zz-umpan-hanyajasa-jangan-diubah.xlsx"}

// UmpanTersembunyi: hanya umpan pertama yang disembunyikan. Windows menolak penimpaan langsung (CREATE_ALWAYS)
// pada berkas tersembunyi dan sebagian ransomware melewatinya, jadi umpan kedua harus tetap terlihat.
func UmpanTersembunyi(j string) bool { return filepath.Base(j) == namaUmpan[0] }

// KeadaanUmpan adalah hasil pemeriksaan sebuah berkas umpan.
type KeadaanUmpan int

const (
	UmpanUtuh    KeadaanUmpan = iota
	UmpanBerubah              // isinya diubah atau namanya ditambahi ekstensi
	UmpanHilang
	UmpanTakTerbaca // sedang dikunci program lain, atau foldernya tidak ada; bukan tanda serangan
)

func isiUmpan(nama string) []byte {
	return []byte(strings.Repeat("Berkas umpan Perisai Ransomware HanyaJasa Antivirus ("+nama+").\r\n"+
		"Jangan diubah atau dihapus. Bila berkas ini berubah, aplikasi memperingatkan adanya ransomware.\r\n"+
		"Untuk menghilangkannya, matikan Perisai Ransomware di dasbor.\r\n\r\n", 8))
}

// PasangUmpan menaruh berkas umpan di sebuah folder dan mengembalikan jalurnya. Berkas bernama sama yang
// isinya berbeda tidak ditimpa.
func PasangUmpan(folder string) ([]string, error) {
	var o []string
	var g []error
	for _, n := range namaUmpan {
		j := filepath.Join(folder, n)
		if err := buatUmpan(j); err != nil {
			g = append(g, err)
			continue
		}
		o = append(o, j)
	}
	return o, errors.Join(g...)
}

func buatUmpan(j string) error {
	isi := isiUmpan(filepath.Base(j))
	if b, err := os.ReadFile(j); err == nil {
		if bytes.Equal(b, isi) {
			return nil
		}
		return fmt.Errorf("%s sudah ada dengan isi lain", j)
	} else if !os.IsNotExist(err) {
		return err
	}
	// Ditulis ke nama sementara dulu agar umpan yang terpotong tidak dikira diserang.
	tmp := j + ".tmp"
	if err := os.WriteFile(tmp, isi, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, j); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// PeriksaUmpan membandingkan umpan dengan isi aslinya.
func PeriksaUmpan(j string) KeadaanUmpan {
	b, err := os.ReadFile(j)
	if err == nil {
		if bytes.Equal(b, isiUmpan(filepath.Base(j))) {
			return UmpanUtuh
		}
		return UmpanBerubah
	}
	if !os.IsNotExist(err) {
		return UmpanTakTerbaca
	}
	d, err := os.ReadDir(filepath.Dir(j))
	if err != nil {
		return UmpanTakTerbaca
	}
	for _, x := range d { // laporan.docx -> laporan.docx.terkunci
		n := x.Name()
		if len(n) > len(filepath.Base(j)) && strings.HasPrefix(n, filepath.Base(j)) && !strings.HasSuffix(n, ".tmp") {
			return UmpanBerubah
		}
	}
	return UmpanHilang
}

// HapusUmpan menghapus umpan yang masih utuh; paksa = juga yang sudah diubah. Nama lain tidak pernah dihapus.
func HapusUmpan(j string, paksa bool) error {
	dikenal := false
	for _, n := range namaUmpan {
		dikenal = dikenal || filepath.Base(j) == n
	}
	if !dikenal || !paksa && PeriksaUmpan(j) != UmpanUtuh {
		return nil
	}
	if err := os.Remove(j); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// CatatanTebusan adalah berkas teks yang ditinggalkan ransomware.
type CatatanTebusan struct {
	Nama string `json:"nama"`
	Isi  string `json:"isi"`
}

// BuktiSerangan dikumpulkan dari berkas umpan dan folder tempatnya untuk mengenali keluarga ransomware.
type BuktiSerangan struct {
	Ekstensi []string         `json:"ekstensi"` // ditambahkan ransomware, mis. ".locked"
	Kepala   []string         `json:"kepala"`   // ukuran dan bita awal umpan yang sudah diubah
	Catatan  []CatatanTebusan `json:"catatan_tebusan"`
}

// KumpulkanBukti hanya membaca umpan sendiri dan berkas teks/HTML bernama sama yang baru muncul di sedikitnya dua
// folder umpan, ciri khas catatan tebusan. Dokumen lain tidak dibuka.
func KumpulkanBukti(umpan []string, sejak time.Time) BuktiSerangan {
	b := BuktiSerangan{Ekstensi: []string{}, Kepala: []string{}, Catatan: []CatatanTebusan{}}
	folder := map[string]bool{}
	teks := map[string][]string{}
	kepala := func(j string) {
		f, err := os.Open(j)
		if err != nil {
			return
		}
		defer f.Close()
		st, _ := f.Stat()
		k := make([]byte, 48)
		n, _ := io.ReadFull(f, k)
		b.Kepala = append(b.Kepala, fmt.Sprintf("%s: %d bita, %x", filepath.Base(j), st.Size(), k[:n]))
	}
	for _, j := range umpan {
		if PeriksaUmpan(j) == UmpanBerubah && len(b.Kepala) < 4 {
			kepala(j)
		}
		d := filepath.Dir(j)
		isi, _ := os.ReadDir(d)
		for _, x := range isi {
			n := x.Name()
			if e := strings.TrimPrefix(n, filepath.Base(j)); e != n && e != "" && e != ".tmp" {
				if !slices.Contains(b.Ekstensi, e) && len(b.Ekstensi) < 5 {
					b.Ekstensi = append(b.Ekstensi, e)
				}
				if len(b.Kepala) < 4 {
					kepala(filepath.Join(d, n))
				}
			}
			if folder[d] || !x.Type().IsRegular() {
				continue
			}
			switch strings.ToLower(filepath.Ext(n)) {
			case ".txt", ".html", ".htm", ".hta":
				if st, err := x.Info(); err == nil && st.Size() > 0 && st.Size() <= 64<<10 && st.ModTime().After(sejak) {
					teks[n] = append(teks[n], filepath.Join(d, n))
				}
			}
		}
		folder[d] = true
	}
	var nama []string
	for n, j := range teks {
		if len(j) > 1 {
			nama = append(nama, n)
		}
	}
	slices.Sort(nama)
	for _, n := range nama[:min(len(nama), 3)] {
		isi, err := os.ReadFile(teks[n][0])
		if err != nil {
			continue
		}
		s := strings.ToValidUTF8(strings.ReplaceAll(string(isi), "\x00", ""), "")
		b.Catatan = append(b.Catatan, CatatanTebusan{n, strings.ToValidUTF8(s[:min(len(s), 4000)], "")})
	}
	return b
}
