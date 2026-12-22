package mesin

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

// PeriksaTanda memeriksa satu baris tanda buatan pengguna dan mengembalikan bentuk bakunya. Lebih ketat
// daripada Baca: pola yang terlalu pendek ditolak karena akan mengenai berkas yang tidak bersalah.
func PeriksaTanda(baris string) (string, error) {
	baris = strings.TrimSpace(baris)
	if low := strings.ToLower(baris); heks64(low) {
		return "sha256|" + low + "|Saya.Hash", nil
	}
	bag := strings.Split(baris, "|")
	if len(bag) > 1 {
		bag[1] = strings.TrimSpace(bag[1])
	}
	switch strings.ToLower(bag[0]) {
	case "sha256":
		if len(bag) != 3 {
			return "", fmt.Errorf("harus sha256|<hash>|<nama>")
		}
		h, nama := strings.ToLower(bag[1]), strings.TrimSpace(bag[2])
		if !heks64(h) {
			return "", fmt.Errorf("SHA-256 harus 64 karakter heksadesimal")
		}
		if err := namaTanda(nama); err != nil {
			return "", err
		}
		return "sha256|" + h + "|" + nama, nil
	case "pola":
		if len(bag) < 5 {
			return "", fmt.Errorf("harus pola|<nama>|<bobot>|<ekstensi>|<syarat>")
		}
		if err := namaTanda(bag[1]); err != nil {
			return "", err
		}
		p, err := bacaPola(bag)
		if err != nil {
			return "", err
		}
		n := 0
		for _, s := range p.Syarat {
			n = max(n, len(s.Byte))
			for _, c := range s.Byte {
				if s.Teks && c >= 0x80 {
					return "", fmt.Errorf("syarat teks hanya untuk huruf Latin tanpa aksen; pakai hex: untuk huruf lain")
				}
			}
		}
		if n < 6 {
			return "", fmt.Errorf("pola terlalu pendek: minimal satu syarat sepanjang 6 byte")
		}
		return "pola|" + strings.Join(bag[1:], "|"), nil
	}
	return "", fmt.Errorf("format tidak dikenal")
}

func namaTanda(s string) error {
	if s == "" || len(s) > 100 || strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == '|' }) {
		return fmt.Errorf("nama ancaman wajib diisi, maksimum 100 karakter, tanpa tanda |")
	}
	return nil
}

// HashBerkas menghitung SHA-256 tanpa memuat seluruh berkas ke memori.
func HashBerkas(jalur string) (string, error) {
	f, err := os.Open(JalurMentah(jalur))
	if err != nil {
		return "", err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("bukan berkas biasa")
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
