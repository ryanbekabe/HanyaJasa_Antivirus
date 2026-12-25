package main

import (
	"context"
	"slices"
	"time"
)

// Pilihan pemasangan /LENGKAP menyalakan perlindungan yang bawaannya mati. Saat memasang, daftar domain dan IP belum
// diunduh dan komputernya mungkin belum tersambung internet, jadi yang belum menyala dicatat dan dicoba lagi, juga
// setelah komputer dinyalakan ulang.

// mintaLengkap dipanggil pemasang sebelum aplikasi dinyalakan.
func (k *Konfigurasi) mintaLengkap() {
	k.LengkapTunda = nil
	for f, nyala := range map[string]bool{"ransomware": k.Ransomware, "web": k.WebAktif, "ip": k.IPAktif} {
		if !nyala {
			k.LengkapTunda = append(k.LengkapTunda, f)
		}
	}
	slices.Sort(k.LengkapTunda)
}

// batalLengkap: pilihan yang diambil sendiri oleh pengguna mengalahkan permintaan pemasang.
func (l *Layanan) batalLengkap(fitur string) {
	if slices.Contains(l.kfg.Ambil().LengkapTunda, fitur) {
		l.kfg.Ubah(func(k *Konfigurasi) {
			k.LengkapTunda = slices.DeleteFunc(slices.Clone(k.LengkapTunda), func(f string) bool { return f == fitur })
		})
	}
}

// cobaLengkap menyalakan yang masih tertunda dan mengembalikan sisanya beserta alasannya.
func (l *Layanan) cobaLengkap() (gagal map[string]string) {
	gagal = map[string]string{}
	for _, f := range l.kfg.Ambil().LengkapTunda {
		var pesan string
		nyala := false
		switch f {
		case "ransomware":
			p, err := l.aturRansomware(true)
			if pesan, nyala = p, err == nil; err != nil {
				pesan = err.Error()
			}
		case "web":
			pesan = l.terapkanWeb(true)
			nyala = l.kfg.Ambil().WebAktif
		case "ip":
			pesan = l.terapkanIP(true)
			nyala = l.kfg.Ambil().IPAktif
		default: // dari versi lain
			nyala = true
		}
		if !nyala {
			gagal[f] = pesan
			continue
		}
		l.batalLengkap(f)
		if pesan != "" {
			l.catat("info", "Dinyalakan sesuai pilihan pemasangan: %s", pesan)
		}
	}
	return gagal
}

func (l *Layanan) jagaLengkap(ctx context.Context) {
	mulai, dicatat := time.Now(), map[string]string{}
	for len(l.kfg.Ambil().LengkapTunda) > 0 {
		jeda := 10 * time.Second // daftar biasanya selesai diunduh dalam semenit pertama
		if time.Since(mulai) > 3*time.Minute {
			jeda = 5 * time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(jeda):
		}
		gagal := l.cobaLengkap()
		if jeda < time.Minute {
			continue
		}
		for f, p := range gagal {
			if dicatat[f] != p {
				dicatat[f] = p
				l.catat("info", "Pilihan pemasangan belum bisa dinyalakan, dicoba lagi: %s", p)
			}
		}
	}
}
