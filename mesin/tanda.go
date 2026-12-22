// Paket mesin berisi inti antivirus: basis tanda, pemindai, heuristik,
// karantina, dan pemantau berkas waktu-nyata.
package mesin

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Syarat adalah satu potongan byte yang harus ada di dalam berkas.
type Syarat struct {
	Byte []byte // untuk teks: sudah huruf kecil
	Teks bool   // teks dicari tanpa peka huruf besar/kecil, juga dalam UTF-16LE
	u16  []byte
}

// Pola adalah aturan sederhana gaya YARA: semua syarat harus ditemukan.
type Pola struct {
	Nama     string
	Bobot    int
	Ekstensi map[string]bool // nil = semua ekstensi
	Syarat   []Syarat
	kunci    string // baris asal tanpa awalan "pola|", huruf kecil
}

// Basis adalah kumpulan tanda yang dipakai pemindai.
type Basis struct {
	Hash  map[string]string // sha256 (huruf kecil) -> nama ancaman
	Aman  map[string]bool   // sha256 rilis resmi HanyaJasa Antivirus
	Pola  []Pola
	kunci map[string]bool // mencegah pola yang sama termuat dua kali (bawaan + unduhan)
}

// BasisBaru membuat basis kosong.
func BasisBaru() *Basis {
	return &Basis{Hash: map[string]string{}, Aman: map[string]bool{}, kunci: map[string]bool{}}
}

// BacaAman memuat daftar SHA-256 aman (kolom pertama tiap baris). Hanya untuk daftar
// bawaan program: sumber unduhan tidak boleh menandai berkas sebagai aman.
func (b *Basis) BacaAman(daftar string) {
	for _, baris := range strings.Split(daftar, "\n") {
		if k := strings.Fields(baris); len(k) > 0 && heks64(k[0]) {
			b.Aman[strings.ToLower(k[0])] = true
		}
	}
}

// Jumlah mengembalikan banyaknya tanda.
func (b *Basis) Jumlah() int { return len(b.Hash) + len(b.Pola) }

func heks64(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// Baca membaca berkas tanda (format lihat tanda/tanda.txt) ke dalam basis.
// Baris yang rusak dilewati; jumlahnya dikembalikan sebagai peringatan.
func (b *Basis) Baca(r io.Reader, sumber string) (masuk, rusak int, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		baris := strings.TrimSpace(sc.Text())
		if baris == "" || strings.HasPrefix(baris, "#") || strings.HasPrefix(baris, ";") {
			continue
		}
		low := strings.ToLower(baris)
		if heks64(low) {
			b.Hash[low] = "Daftar." + sumber
			masuk++
			continue
		}
		bag := strings.Split(baris, "|")
		switch strings.ToLower(bag[0]) {
		case "sha256":
			if len(bag) >= 3 && heks64(strings.ToLower(bag[1])) && bag[2] != "" {
				b.Hash[strings.ToLower(bag[1])] = bag[2]
				masuk++
				continue
			}
		case "pola":
			if p, e := bacaPola(bag); e == nil {
				k := strings.ToLower(strings.Join(bag[1:], "|"))
				if b.kunci == nil {
					b.kunci = map[string]bool{}
				}
				if !b.kunci[k] {
					b.kunci[k] = true
					p.kunci = k
					b.Pola = append(b.Pola, p)
				}
				masuk++
				continue
			}
		}
		rusak++
	}
	return masuk, rusak, sc.Err()
}

func bacaPola(bag []string) (Pola, error) {
	if len(bag) < 5 || bag[1] == "" {
		return Pola{}, fmt.Errorf("kolom kurang")
	}
	bobot, err := strconv.Atoi(bag[2])
	if err != nil || bobot < 1 || bobot > 100 {
		return Pola{}, fmt.Errorf("bobot salah")
	}
	p := Pola{Nama: bag[1], Bobot: bobot}
	if e := strings.TrimSpace(bag[3]); e != "*" && e != "" {
		p.Ekstensi = map[string]bool{}
		for _, x := range strings.Split(e, ",") {
			p.Ekstensi[strings.TrimPrefix(strings.ToLower(strings.TrimSpace(x)), ".")] = true
		}
	}
	for _, s := range bag[4:] {
		switch {
		case strings.HasPrefix(s, "teks:") && len(s) > 5:
			t := []byte(strings.ToLower(s[5:]))
			u := make([]byte, 0, len(t)*2)
			for _, c := range t {
				u = append(u, c, 0)
			}
			p.Syarat = append(p.Syarat, Syarat{Byte: t, Teks: true, u16: u})
		case strings.HasPrefix(s, "hex:"):
			h, err := hex.DecodeString(strings.ReplaceAll(s[4:], " ", ""))
			if err != nil || len(h) == 0 {
				return Pola{}, fmt.Errorf("hex salah")
			}
			p.Syarat = append(p.Syarat, Syarat{Byte: h})
		default:
			return Pola{}, fmt.Errorf("syarat salah")
		}
	}
	return p, nil
}
