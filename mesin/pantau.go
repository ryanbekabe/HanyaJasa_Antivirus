package mesin

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Pemantau memeriksa folder secara berkala dan melaporkan berkas baru/berubah
// setelah ukurannya stabil (selesai diunduh/disalin). Cara polling dipilih agar
// sederhana dan tidak membutuhkan driver kernel seperti antivirus komersial.
type Pemantau struct {
	Folder     []string
	Kedalaman  int // kedalaman subfolder yang diikuti
	Interval   time.Duration
	MaksBerkas int // batas berkas per putaran agar ringan
	Berkas     func(jalur string)
	Galat      func(error)
}

type jejak struct {
	ukuran int64
	waktu  time.Time
}

func (p *Pemantau) potret() map[string]jejak {
	m := map[string]jejak{}
	for _, akar := range p.Folder {
		akar = filepath.Clean(akar)
		dasar := strings.Count(akar, string(filepath.Separator))
		filepath.WalkDir(JalurMentah(akar), func(j string, d fs.DirEntry, err error) error {
			j = jalurBiasa(j)
			if err != nil {
				if d != nil && d.IsDir() && j != akar {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if strings.Count(j, string(filepath.Separator))-dasar >= p.Kedalaman && j != akar {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || len(m) >= p.MaksBerkas {
				return nil
			}
			if in, err := d.Info(); err == nil {
				m[j] = jejak{in.Size(), in.ModTime()}
			}
			return nil
		})
	}
	return m
}

// Jalankan memantau sampai ctx dibatalkan. Berkas yang sudah ada saat mulai
// tidak dilaporkan (dianggap sudah diperiksa lewat pemindaian manual).
func (p *Pemantau) Jalankan(ctx context.Context) {
	if p.Interval <= 0 {
		p.Interval = 3 * time.Second
	}
	if p.Kedalaman <= 0 {
		p.Kedalaman = 2
	}
	if p.MaksBerkas <= 0 {
		p.MaksBerkas = 50000
	}
	lama := p.potret()
	tunda := map[string]jejak{} // berubah, menunggu stabil
	t := time.NewTicker(p.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		baru := p.potret()
		for j, b := range baru {
			if l, ada := lama[j]; ada && l == b {
				if tb, ok := tunda[j]; ok && tb == b {
					delete(tunda, j)
					p.Berkas(j)
				}
				continue
			}
			tunda[j] = b // baru/berubah: tunggu satu putaran lagi
		}
		for j := range tunda {
			if _, ok := baru[j]; !ok {
				delete(tunda, j)
			}
		}
		lama = baru
	}
}

// FolderAda menyaring folder yang benar-benar ada.
func FolderAda(f []string) []string {
	var out []string
	for _, x := range f {
		if st, err := os.Stat(x); err == nil && st.IsDir() {
			out = append(out, x)
		}
	}
	return out
}
