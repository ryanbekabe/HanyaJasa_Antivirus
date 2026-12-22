package pembaruan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	akhiranLama = ".lama"
	akhiranBaru = ".baru.exe"
)

// Tukar mengganti berkas program. Windows mengizinkan .exe yang sedang berjalan diganti
// namanya (tidak ditimpa), jadi versi lama dipindah ke <nama>.lama lebih dulu.
// coba dipanggil dengan jalur program utama versi baru sebelum ada yang ditukar.
// Fungsi mundur mengembalikan versi lama.
func Tukar(isi map[string][]byte, utama string, coba func(jalur string) error) (mundur func() error, err error) {
	var daftar []string
	for j := range isi {
		daftar = append(daftar, j)
	}
	defer func() {
		for _, j := range daftar {
			os.Remove(j + akhiranBaru)
		}
	}()
	for _, j := range daftar {
		if err := os.WriteFile(j+akhiranBaru, isi[j], 0o755); err != nil {
			if os.IsPermission(err) {
				return nil, fmt.Errorf("folder aplikasi tidak bisa ditulis; jalankan sebagai Administrator (%w)", err)
			}
			return nil, err
		}
	}
	if err := coba(utama + akhiranBaru); err != nil {
		return nil, fmt.Errorf("versi baru gagal dicoba: %w", err)
	}
	var selesai []string
	mundur = func() error {
		var galat error
		for _, j := range selesai {
			if _, err := os.Stat(j); err == nil {
				if err := ulang(func() error { return os.Remove(j) }); err != nil {
					galat = err
					continue
				}
			}
			if err := os.Rename(j+akhiranLama, j); err != nil {
				galat = err
			}
		}
		return galat
	}
	for _, j := range daftar {
		os.Remove(j + akhiranLama)
		if err = os.Rename(j, j+akhiranLama); err == nil {
			selesai = append(selesai, j)
			err = ulang(func() error { return os.Rename(j+akhiranBaru, j) })
		}
		if err != nil {
			if e := mundur(); e != nil {
				err = fmt.Errorf("%w; gagal mengembalikan versi lama: %v", err, e)
			}
			return nil, err
		}
	}
	return mundur, nil
}

// ulang mencoba lagi sebentar: antivirus lain kadang mengunci .exe yang baru ditulis.
func ulang(f func() error) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = f(); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

// Bersihkan menghapus sisa versi lama di samping program (dipanggil setelah versi baru berjalan).
func Bersihkan(utama string) {
	for _, j := range Berpasangan(utama) {
		if _, err := os.Stat(j + akhiranLama); err == nil {
			ulang(func() error { return os.Remove(j + akhiranLama) })
		}
	}
}

// Berpasangan mengembalikan program utama dan hjav.exe di folder yang sama (bila ada).
func Berpasangan(utama string) []string {
	o := []string{utama}
	h := filepath.Join(filepath.Dir(utama), "hjav.exe")
	if st, err := os.Stat(h); err == nil && st.Mode().IsRegular() && !strings.EqualFold(h, utama) {
		o = append(o, h)
	}
	return o
}
