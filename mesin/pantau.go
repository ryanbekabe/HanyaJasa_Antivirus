package mesin

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"hanyajasa/antivirus/sistem"
)

// Pemantau melaporkan berkas baru/berubah setelah selesai ditulis. Windows mengabarkan perubahan seketika; pemotretan
// berkala tetap berjalan sebagai cadangan (jarang bila kabar seketika hidup, tiap Interval bila tidak).
// Tidak membutuhkan driver kernel, jadi berkas belum bisa dicegat sebelum dijalankan.
type Pemantau struct {
	Folder     []string
	Kedalaman  int // kedalaman subfolder yang diikuti; lebih dalam dari ini hanya program, skrip, dan ZIP
	Interval   time.Duration
	MaksBerkas int // batas berkas per putaran agar ringan
	Berkas     func(jalur string)

	// diganti saat uji
	kabar   func(ctx context.Context, folder string, siap func(), lapor func(jalur string, baru bool)) error
	ditulis func(jalur string) bool
}

const (
	jedaCadangan = 30 * time.Second       // pemotretan selama semua folder mengabari seketika
	jedaProgram  = 300 * time.Millisecond // tenang selama ini = selesai ditulis
	jedaLain     = 2 * time.Second        // berkas biasa sering ditulis berulang dan tidak berjalan sendiri
	maksAntre    = 20000
	jedaSusulan  = 5 * time.Second  // Windows bisa mengabarkan lagi berkas yang sudah selesai ditulis
	lamaTunggu   = 30 * time.Minute // unduhan yang tetap terbuka lebih lama diserahkan ke pemotretan
)

type antrean struct {
	matang, mulai time.Time
}

type dilaporkan struct {
	jejak
	pada time.Time
}

type perubahan struct {
	jalur string
	baru  bool
}

type jejak struct {
	ukuran int64
	waktu  time.Time
	awan   bool // isinya belum diunduh; berubah menjadi false begitu diunduh, sehingga diperiksa saat itu
}

var hanyaDiAwan = sistem.HanyaDiAwan // diganti saat uji

func jejakDari(i fs.FileInfo) jejak { return jejak{i.Size(), i.ModTime(), hanyaDiAwan(i)} }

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
				m[j] = jejakDari(in)
			}
			return nil
		})
	}
	return m
}

// pentingSegera: berkas yang bisa langsung dijalankan.
func pentingSegera(j string) bool { e := ekstensi(j); return extProgram[e] || e == "zip" }

func (p *Pemantau) dalam(j string) int {
	n := 1 << 30
	for _, akar := range p.Folder {
		akar = filepath.Clean(akar)
		if r, ok := strings.CutPrefix(j, strings.TrimSuffix(akar, string(filepath.Separator))+string(filepath.Separator)); ok {
			n = min(n, strings.Count(r, string(filepath.Separator)))
		}
	}
	return n
}

// diikuti: aturan kedalaman yang sama dengan pemotretan, kecuali untuk program.
func (p *Pemantau) diikuti(j string) bool { return p.dalam(j) < p.Kedalaman || pentingSegera(j) }

// jagaKabar menerima kabar satu folder dan mencobanya lagi bila terputus. hidup dihitung selama kabarnya berlaku.
func (p *Pemantau) jagaKabar(ctx context.Context, folder string, hidup *atomic.Int32, kirim chan<- perubahan) {
	for {
		jalan := false
		p.kabar(ctx, folder, func() { jalan = true; hidup.Add(1) }, func(j string, baru bool) {
			select {
			case kirim <- perubahan{j, baru}:
			case <-ctx.Done():
			}
		})
		if jalan {
			hidup.Add(-1)
			select { // yang berubah selama terputus dicari lewat pemotretan
			case kirim <- perubahan{}:
			case <-ctx.Done():
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(jedaCadangan):
		}
	}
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
	if p.kabar == nil {
		p.kabar, p.ditulis = sistem.PantauPerubahan, sistem.SedangDitulis
	}
	var hidup atomic.Int32
	kirim := make(chan perubahan, 4096)
	antre := map[string]antrean{}
	baruSaja := map[string]dilaporkan{}
	for _, f := range p.Folder {
		go p.jagaKabar(ctx, f, &hidup, kirim)
	}
	lama := p.potret()
	tunda := map[string]jejak{} // berubah, menunggu stabil
	terakhir := time.Now()
	potretLagi := terakhir.Add(p.Interval)
	t := time.NewTicker(min(p.Interval, 100*time.Millisecond))
	defer t.Stop()

	tambah := func(j string) {
		if !p.diikuti(j) || len(antre) >= maksAntre { // sisanya ditemukan pemotretan
			return
		}
		jeda, kini := jedaLain, time.Now()
		if pentingSegera(j) {
			jeda = jedaProgram
		}
		a, ada := antre[j]
		if !ada {
			a.mulai = kini
		}
		a.matang = kini.Add(jeda)
		antre[j] = a
	}
	for {
		select {
		case <-ctx.Done():
			return
		case k := <-kirim:
			if k.jalur == "" {
				if t := terakhir.Add(p.Interval); t.Before(potretLagi) {
					potretLagi = t
				}
				continue
			}
			if k.baru { // folder yang dipindahkan masuk hanya dikabarkan sebagai satu nama
				if st, err := os.Lstat(JalurMentah(k.jalur)); err == nil && st.IsDir() {
					n := 0
					filepath.WalkDir(JalurMentah(k.jalur), func(j string, d fs.DirEntry, err error) error {
						if n++; n > maksAntre || ctx.Err() != nil {
							return fs.SkipAll
						}
						if err == nil && d.Type().IsRegular() {
							tambah(jalurBiasa(j))
						}
						return nil
					})
					continue
				}
			}
			tambah(k.jalur)
			continue
		case <-t.C:
		}

		kini := time.Now()
		for j, a := range antre {
			if kini.Before(a.matang) {
				continue
			}
			st, err := os.Lstat(JalurMentah(j))
			if err != nil || !st.Mode().IsRegular() || kini.Sub(a.mulai) > lamaTunggu {
				delete(antre, j)
				continue
			}
			b := jejakDari(st)
			if b.awan { // memeriksanya berarti mengunduhnya
				delete(antre, j)
				delete(tunda, j)
				if p.dalam(j) < p.Kedalaman {
					lama[j] = b
				}
				continue
			}
			if p.ditulis(JalurMentah(j)) { // masih diunduh atau disalin
				a.matang = kini.Add(time.Second)
				antre[j] = a
				continue
			}
			delete(antre, j)
			delete(tunda, j)
			if x, ada := baruSaja[j]; ada && x.jejak == b && kini.Sub(x.pada) < jedaSusulan {
				continue
			}
			baruSaja[j] = dilaporkan{b, kini}
			if p.dalam(j) < p.Kedalaman {
				lama[j] = b // jangan dilaporkan lagi oleh pemotretan
			}
			p.Berkas(j)
			if ctx.Err() != nil {
				return
			}
		}

		for j, x := range baruSaja {
			if kini.Sub(x.pada) >= jedaSusulan {
				delete(baruSaja, j)
			}
		}

		if time.Now().Before(potretLagi) {
			continue
		}
		baru := p.potret()
		for j, b := range baru {
			if l, ada := lama[j]; ada && l == b {
				if tb, ok := tunda[j]; ok && tb == b {
					delete(tunda, j)
					delete(antre, j)
					if !b.awan {
						p.Berkas(j)
					}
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
		terakhir = time.Now()
		potretLagi = terakhir.Add(p.Interval)
		if len(tunda) == 0 && len(p.Folder) > 0 && int(hidup.Load()) == len(p.Folder) {
			potretLagi = terakhir.Add(max(p.Interval, jedaCadangan))
		}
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
