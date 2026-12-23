package sistem

import (
	"errors"
	"os"
	"strings"
)

// Proses adalah satu proses yang sedang berjalan. Jalur kosong bila Windows menolak membukanya.
type Proses struct {
	PID, Induk int
	Jalur      string
	Mulai      int64 // waktu lahir; bersama PID menjadi penanda yang tidak bisa tertukar
	Anak       bool  // diisi PohonProses: keturunan, bukan proses dari berkas yang dicari
}

// ErrProsesKritis: proses menandai dirinya "kritis" dan tandanya tidak bisa dicabut; mematikannya membuat Windows bluescreen.
var ErrProsesKritis = errors.New("proses menandai dirinya penting bagi Windows; mematikannya membuat komputer mati mendadak")

// PohonProses mengambil semua proses dari berkas jalur, dan bila keturunan = true juga proses yang dijalankannya.
// Proses inti Windows, aplikasi ini sendiri, dan keturunan keduanya tidak pernah ikut.
func PohonProses(semua []Proses, jalur string, keturunan bool, sendiri string) []Proses {
	lewati := func(p Proses) bool {
		return p.PID == os.Getpid() || ProsesInti(p.PID, p.Jalur) || sendiri != "" && strings.EqualFold(p.Jalur, sendiri)
	}
	var o []Proses
	sudah := map[int]bool{}
	for _, p := range semua {
		if !lewati(p) && samaProgram(p.Jalur, jalur) {
			sudah[p.PID] = true
			o = append(o, p)
		}
	}
	for i := 0; keturunan && i < len(o); i++ {
		for _, p := range semua {
			// lahir sebelum induknya berarti PID induk itu sudah dipakai ulang
			if p.Induk == o[i].PID && p.Mulai >= o[i].Mulai && !sudah[p.PID] && !lewati(p) {
				sudah[p.PID] = true
				p.Anak = true
				o = append(o, p)
			}
		}
	}
	return o
}

// samaProgram: jalurnya sama, atau berkas yang sama lewat jalur lain (nama folder pendek, SUBST).
func samaProgram(a, b string) bool {
	if a == "" || b == "" || !strings.EqualFold(namaBerkas(a), namaBerkas(b)) {
		return false
	}
	if strings.EqualFold(a, b) {
		return true
	}
	x, e1 := os.Stat(a)
	y, e2 := os.Stat(b)
	return e1 == nil && e2 == nil && os.SameFile(x, y)
}
