package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	tahanKabar  = 20 * time.Minute // perlindungan yang dijeda sebentar tidak perlu dikabarkan
	ulangKabar  = time.Hour        // ancaman yang sama di komputer yang sama
	maksBaris   = 30
	maksPanjang = 3500 // batas Telegram 4096
)

// kondisi adalah perlindungan yang kurang pada satu komputer.
type kondisi struct {
	kunci, ket string
	tahan      time.Duration // harus bertahan selama ini sebelum dikabarkan
}

func kondisiKomputer(k *Komputer, kini time.Time) (o []kondisi) {
	if k.Terakhir.IsZero() {
		return nil
	}
	tambah := func(syarat bool, kunci string, tahan time.Duration, ket string, a ...any) {
		if syarat {
			o = append(o, kondisi{kunci, fmt.Sprintf(ket, a...), tahan})
		}
	}
	l, diam := k.Lapor, kini.Sub(k.Terakhir)
	tambah(!l.Pantau, "pantau", tahanKabar, "Perlindungan waktu-nyata mati")
	tambah(!l.Ransomware, "perisai", tahanKabar, "Perisai Ransomware mati")
	tambah(len(l.WindowsMati) > 0, "windows", tahanKabar, "Windows mati: %s", strings.Join(l.WindowsMati, ", "))
	tambah(l.UsiaTandaJam < 0, "tanda", tahanKabar, "Tanda virus belum pernah diperbarui")
	tambah(l.UsiaTandaJam > batasTanda, "tanda", tahanKabar, "Tanda virus berumur %d hari", l.UsiaTandaJam/24)
	tambah(diam > batasHilang, "hilang", 0, "Tidak melapor %d hari", int(diam.Hours()/24))
	return o
}

// KondisiTercatat mengingat kondisi mana yang sudah dikabarkan, juga setelah server dijalankan ulang.
type KondisiTercatat struct {
	Sejak time.Time `json:"sejak"`
	Kabar bool      `json:"kabar"`
	Ket   string    `json:"ket"`
}

// susunPesan memotong di batas baris; yang tidak muat dihitung.
func susunPesan(bagian ...[]string) string {
	var b strings.Builder
	b.WriteString("HanyaJasa Pusat")
	baris, sisa, panjang := 0, 0, 0
	for _, d := range bagian {
		if len(d) < 2 { // hanya judul
			continue
		}
		if baris < maksBaris && panjang < maksPanjang {
			b.WriteString("\n\n" + d[0])
		}
		for _, x := range d[1:] {
			if panjang += utf8.RuneCountInString(x); baris >= maksBaris || panjang > maksPanjang {
				sisa++
				continue
			}
			baris++
			b.WriteString("\n- " + x)
		}
	}
	if baris == 0 {
		return ""
	}
	if sisa > 0 {
		fmt.Fprintf(&b, "\n\n%d lainnya ada di dasbor.", sisa)
	}
	return b.String()
}

// kabarTertunda menyusun satu pesan dari semua yang belum dikabarkan, dan fungsi untuk menandainya terkirim.
// Hanya dipanggil satu per satu (telegram.ganti).
func (g *gudang) kabarTertunda(kini time.Time) (string, func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ancaman, mati, pulih := []string{"ANCAMAN"}, []string{"PERLINDUNGAN KURANG"}, []string{"SUDAH PULIH"}
	var tandai []func()

	pernah := map[[4]string]time.Time{}
	kunci := func(e *KejadianPusat) [4]string { return [4]string{e.Komputer, e.Sumber, e.Nama, e.Tindakan} }
	for _, e := range g.isi.Kejadian {
		if e.Kabar.After(pernah[kunci(e)]) {
			pernah[kunci(e)] = e.Kabar
		}
	}
	for _, e := range g.isi.Kejadian {
		if !e.Kabar.IsZero() || e.Selesai {
			continue
		}
		if t := pernah[kunci(e)]; kini.Sub(t) < ulangKabar {
			tandai = append(tandai, func() { e.Kabar = t })
			if !t.Equal(kini) { // sudah terkirim di pesan sebelumnya
				e.Kabar, g.kotor = t, true
			}
			continue
		}
		pernah[kunci(e)] = kini
		tindakan := e.Tindakan
		tandai = append(tandai, func() {
			if e.Tindakan == tindakan { // berubah selama pengiriman: kabarkan lagi
				e.Kabar = kini
			}
		})
		ancaman = append(ancaman, fmt.Sprintf("%s: %s (%s, %s). %s", e.NamaKomp, e.Nama, e.Tingkat, e.Sumber, e.Tindakan))
	}

	id := make([]string, 0, len(g.isi.Komputer))
	for i := range g.isi.Komputer {
		id = append(id, i)
	}
	slices.SortFunc(id, func(a, b string) int {
		return strings.Compare(g.isi.Komputer[a].Lapor.Nama+a, g.isi.Komputer[b].Lapor.Nama+b)
	})
	for _, i := range id {
		k := g.isi.Komputer[i]
		ada := map[string]bool{}
		for _, x := range kondisiKomputer(k, kini) {
			ada[x.kunci] = true
			c := k.Kondisi[x.kunci]
			if c == nil {
				if k.Kondisi == nil {
					k.Kondisi = map[string]*KondisiTercatat{}
				}
				c = &KondisiTercatat{Sejak: k.Terakhir}
				k.Kondisi[x.kunci], g.kotor = c, true
			}
			c.Ket = x.ket
			// Diukur sampai laporan terakhir, bukan sampai sekarang: komputer yang dimatikan tidak menua.
			if c.Kabar || k.Terakhir.Sub(c.Sejak) < x.tahan {
				continue
			}
			mati = append(mati, k.Lapor.Nama+": "+x.ket)
			tandai = append(tandai, func() { c.Kabar = true })
		}
		for q, c := range k.Kondisi {
			if ada[q] {
				continue
			}
			if !c.Kabar {
				delete(k.Kondisi, q)
				g.kotor = true
				continue
			}
			pulih = append(pulih, k.Lapor.Nama+": "+c.Ket)
			tandai = append(tandai, func() { delete(k.Kondisi, q) })
		}
	}
	slices.Sort(pulih[1:])
	return susunPesan(ancaman, mati, pulih), func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, f := range tandai {
			f()
		}
		if err := g.simpanKunci(); err != nil {
			g.kotor = true // dicoba lagi oleh penyimpanan berkala
		}
	}
}

// anggapDikabari dipakai saat Telegram baru dinyalakan, supaya kejadian lama tidak membanjiri grup.
func (g *gudang) anggapDikabari(kini time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, e := range g.isi.Kejadian {
		if e.Kabar.IsZero() {
			e.Kabar = kini.Add(-ulangKabar)
		}
	}
	return g.simpanKunci()
}
