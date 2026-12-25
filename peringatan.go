package main

import (
	"context"
	"runtime"
	"strings"
	"time"

	"hanyajasa/antivirus/sistem"
)

// Butir Pemeriksaan Keamanan yang diperingatkan tanpa menunggu pengguna membukanya, dan sebutan pendeknya.
var butirDijaga = []struct{ nama, sebutan string }{
	{"Antivirus utama", "Antivirus"},
	{"Windows Firewall", "Firewall"},
}

// catatPerlindungan menyimpan perlindungan Windows yang mati dan mengembalikan yang baru saja mati,
// supaya tiap kejadian hanya diperingatkan sekali. Hasil "tidak diketahui" tidak mengubah keadaan.
func (l *Layanan) catatPerlindungan(butir []sistem.ButirAman) (baru []sistem.ButirAman) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.winMati == nil {
		l.winMati = map[string]bool{}
	}
	for _, d := range butirDijaga {
		for _, b := range butir {
			if b.Nama != d.nama || b.Status == sistem.AmanTakTahu {
				continue
			}
			mati := b.Status == sistem.AmanBahaya
			if mati && !l.winMati[b.Nama] {
				baru = append(baru, b)
			}
			l.winMati[b.Nama] = mati
		}
	}
	return baru
}

func (l *Layanan) perlindunganWindowsMati() []string {
	o := []string{} // bukan nil: dasbor membaca panjangnya
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, d := range butirDijaga {
		if l.winMati[d.nama] {
			o = append(o, d.sebutan)
		}
	}
	return o
}

// firewallWindowsMati: aturan Blokir IP tetap terpasang, tetapi Windows tidak menjalankannya.
func (l *Layanan) firewallWindowsMati() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.winMati["Windows Firewall"]
}

// jagaPerlindungan memeriksa antivirus dan firewall Windows secara berkala. Hanya membaca.
func (l *Layanan) jagaPerlindungan(ctx context.Context) {
	if runtime.GOOS != "windows" {
		return
	}
	t := time.Minute // Security Center butuh waktu setelah Windows menyala
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(t):
		}
		t = 5 * time.Minute
		butir, err := sistem.PeriksaKeamanan()
		if err != nil {
			continue
		}
		var ket []string
		for _, b := range l.catatPerlindungan(butir) {
			l.catat("info", "Pemeriksaan Keamanan: %s: %s", b.Nama, b.Ket)
			ket = append(ket, b.Nama+": "+b.Ket)
		}
		if len(ket) > 0 {
			sistem.Notifikasi("Perlindungan Windows mati", strings.Join(ket, "\n")+"\nBuka dasbor → Pemeriksaan Keamanan.", true)
		}
	}
}
