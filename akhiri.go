package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"hanyajasa/antivirus/sistem"
)

// lindungiProses: proses yang tidak boleh diakhiri dari pohon proses, yaitu inti Windows dan aplikasi ini sendiri.
func (l *Layanan) lindungiProses(p sistem.ProsesRinci) bool {
	return p.PID == os.Getpid() || sistem.ProsesInti(p.PID, p.Jalur) || l.exe != "" && samaJalur(p.Jalur, l.exe)
}

// akhiriProses mengakhiri satu proses atas permintaan pengguna; anak = true juga semua keturunannya.
// mulai (waktu lahir) memastikan prosesnya sama dengan yang dilihat pengguna, bukan proses baru yang memakai ulang PID itu.
// Berkas programnya tidak disentuh.
func (l *Layanan) akhiriProses(pid int, mulai int64, anak bool) (string, error) {
	d, err := daftarRinci()
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(d, func(p sistem.ProsesRinci) bool { return p.PID == pid && p.Mulai == mulai })
	if i < 0 || mulai == 0 {
		return "", errors.New("proses itu sudah tidak berjalan")
	}
	if l.lindungiProses(d[i]) {
		return "", errors.New(d[i].Nama + " tidak bisa diakhiri: proses inti Windows atau HanyaJasa Antivirus sendiri")
	}
	sasaran := []sistem.ProsesRinci{d[i]}
	lewati := -1 // kedalaman proses yang dilindungi; keturunannya ikut dilewati
	for _, p := range d[i+1:] {
		if !anak || p.Dalam <= d[i].Dalam {
			break
		}
		if lewati >= 0 && p.Dalam > lewati {
			continue
		}
		if lewati = -1; l.lindungiProses(p) {
			lewati = p.Dalam
			continue
		}
		sasaran = append(sasaran, p)
	}
	n := 0
	var gagal []string
	for _, p := range sasaran {
		switch err := lacak.matikan(p.PID, p.Jalur, p.Mulai); {
		case err == nil:
			n++
			l.catat("info", "Proses diakhiri pengguna: %s (PID %d) %s", p.Nama, p.PID, p.Jalur)
		case errors.Is(err, sistem.ErrProsesBerakhir): // berakhir sendiri, misalnya karena induknya
		default:
			gagal = append(gagal, fmt.Sprintf("%s (PID %d): %v", p.Nama, p.PID, err))
			l.catat("galat", "Proses gagal diakhiri: %s (PID %d): %v", p.Nama, p.PID, err)
		}
	}
	if len(gagal) > 0 {
		saran := ""
		if !sistem.Admin() {
			saran = ". Coba jalankan HanyaJasa Antivirus sebagai Administrator"
		}
		return "", fmt.Errorf("%d proses diakhiri, %d gagal: %s%s", n, len(gagal), strings.Join(gagal[:min(len(gagal), 3)], "; "), saran)
	}
	if len(sasaran) == 1 {
		return d[i].Nama + " diakhiri.", nil
	}
	return fmt.Sprintf("%s dan program anaknya diakhiri (%d proses).", d[i].Nama, len(sasaran)), nil
}
