package main

import (
	"context"
	"fmt"
	"time"
)

const (
	jadwalHarian   = "harian"
	jadwalMingguan = "mingguan"
)

// Jadwal pemindaian cepat otomatis. Jenis kosong = mati.
type Jadwal struct {
	Jenis    string `json:"jenis"`
	Jam      int    `json:"jam"`      // 0-23, waktu komputer
	Hari     int    `json:"hari"`     // 0 = Minggu; hanya untuk mingguan
	Terakhir string `json:"terakhir"` // terakhir dijalankan, atau saat jadwal disimpan
}

func (j Jadwal) periksa() error {
	if j.Jenis != "" && j.Jenis != jadwalHarian && j.Jenis != jadwalMingguan || j.Jam < 0 || j.Jam > 23 || j.Hari < 0 || j.Hari > 6 {
		return fmt.Errorf("jadwal tidak dikenal")
	}
	return nil
}

// jatuhTempo: waktu jadwal terbaru sudah lewat dan belum dijalankan. Jadwal yang terlewat karena
// komputer mati dijalankan sekali setelah menyala.
func (j Jadwal) jatuhTempo(kini time.Time) bool {
	if j.Jenis == "" || j.periksa() != nil {
		return false
	}
	mundur, langkah := 0, 1
	if j.Jenis == jadwalMingguan {
		mundur, langkah = (int(kini.Weekday())-j.Hari+7)%7, 7
	}
	t := time.Date(kini.Year(), kini.Month(), kini.Day()-mundur, j.Jam, 0, 0, 0, kini.Location())
	if t.After(kini) {
		t = time.Date(kini.Year(), kini.Month(), kini.Day()-mundur-langkah, j.Jam, 0, 0, 0, kini.Location())
	}
	akhir, err := time.ParseInLocation(formatWaktu, j.Terakhir, kini.Location())
	return err != nil || akhir.Before(t) || akhir.After(kini.Add(24*time.Hour)) // jam komputer pernah salah
}

func (l *Layanan) aturJadwal(j Jadwal) error {
	if err := j.periksa(); err != nil {
		return err
	}
	j.Terakhir = time.Now().Format(formatWaktu)
	return l.kfg.Ubah(func(k *Konfigurasi) { k.Jadwal = j })
}

// jalankanJadwal memulai pemindaian bila waktunya; bila pemindaian lain berjalan, dicoba lagi nanti.
func (l *Layanan) jalankanJadwal(kini time.Time) bool {
	if !l.kfg.Ambil().Jadwal.jatuhTempo(kini) || l.mulaiPindai("cepat", nil, true) != nil {
		return false
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.Jadwal.Terakhir = kini.Format(formatWaktu) })
	return true
}

func (l *Layanan) jagaJadwal(ctx context.Context) {
	t := 5 * time.Minute // biarkan Windows selesai menyala
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(t):
		}
		l.jalankanJadwal(time.Now())
		t = time.Minute
	}
}
