package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"hanyajasa/antivirus/mesin"
)

const kepalaTandaSaya = "# Tanda Saya: tanda virus buatan pengguna komputer ini (format sama dengan tanda.txt).\n"

func (l *Layanan) berkasTandaSaya() string { return filepath.Join(l.dir, "tanda-saya.txt") }

// tandaSaya mengembalikan baris tanda buatan pengguna.
func (l *Layanan) tandaSaya() ([]string, error) {
	b, err := os.ReadFile(l.berkasTandaSaya())
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	o := []string{}
	for _, x := range strings.Split(string(b), "\n") {
		if x = strings.TrimSpace(x); x != "" && x[0] != '#' {
			o = append(o, x)
		}
	}
	return o, nil
}

func (l *Layanan) simpanTandaSaya(d []string) error {
	j := l.berkasTandaSaya()
	isi := kepalaTandaSaya
	if len(d) > 0 {
		isi += strings.Join(d, "\n") + "\n"
	}
	if err := os.WriteFile(j+".tmp", []byte(isi), 0o600); err != nil {
		return err
	}
	if err := os.Rename(j+".tmp", j); err != nil {
		return err
	}
	l.muatBasis()
	return nil
}

// berkasAcuan adalah program sehat yang tidak boleh terkena tanda buatan pengguna.
func (l *Layanan) berkasAcuan() []string {
	o := []string{l.exe}
	if w := os.Getenv("SystemRoot"); w != "" {
		for _, n := range []string{"explorer.exe", "notepad.exe", `System32\cmd.exe`, `System32\svchost.exe`, `System32\kernel32.dll`,
			`System32\shell32.dll`, `System32\WindowsPowerShell\v1.0\powershell.exe`} {
			o = append(o, filepath.Join(w, n))
		}
	}
	return o
}

// tambahTandaSaya memeriksa lalu menyimpan tanda baru. Baris yang ditolak dilaporkan beserta alasannya;
// baris lain tetap masuk.
func (l *Layanan) tambahTandaSaya(baris []string) (masuk int, tolak []string, err error) {
	l.kunciTanda.Lock()
	defer l.kunciTanda.Unlock()
	d, err := l.tandaSaya()
	if err != nil {
		return 0, nil, err
	}
	ada := map[string]bool{}
	for _, x := range d {
		ada[kunciTanda(x)] = true
	}
	var calon []string
	uji := mesin.BasisBaru()
	for _, x := range baris {
		if x = strings.TrimSpace(x); x == "" || x[0] == '#' {
			continue
		}
		t, e := mesin.PeriksaTanda(x)
		if e == nil && ada[kunciTanda(t)] {
			e = fmt.Errorf("sudah ada")
		}
		if e != nil {
			tolak = append(tolak, potong(x, 80)+": "+e.Error())
			continue
		}
		ada[kunciTanda(t)] = true
		calon = append(calon, t)
	}
	// Tanda yang mengenai berkas Windows atau aplikasi ini hampir pasti salah.
	kena := map[string]string{}
	uji.Baca(strings.NewReader(strings.Join(calon, "\n")), "saya")
	p := mesin.PemindaiBaru(uji)
	for _, f := range l.berkasAcuan() {
		for _, t := range p.CocokTanda(f) {
			kena[t] = filepath.Base(f)
		}
	}
	hash := map[string]bool{}
	for _, t := range calon {
		b := strings.Split(t, "|")
		if f := kena[kunciTanda(t)]; f != "" {
			tolak = append(tolak, potong(t, 80)+": terlalu umum, ikut mengenai berkas sehat "+f)
			continue
		}
		if b[0] == "sha256" {
			hash[b[1]] = true
		}
		d = append(d, t)
		masuk++
	}
	if masuk == 0 {
		return 0, tolak, nil
	}
	// Berkas yang dulu diizinkan lalu ditandai sendiri oleh pengguna: tanda yang lebih baru berlaku.
	l.kfg.Ubah(func(k *Konfigurasi) {
		var sisa []string
		for _, h := range k.HashDiizinkan {
			if !hash[strings.ToLower(h)] {
				sisa = append(sisa, h)
			}
		}
		k.HashDiizinkan = sisa
	})
	if err = l.simpanTandaSaya(d); err != nil {
		return 0, tolak, err
	}
	l.catat("info", "Tanda Saya: %d tanda ditambahkan", masuk)
	return masuk, tolak, nil
}

// kunciTanda: satu hash hanya boleh punya satu tanda, pola dibandingkan utuh.
func kunciTanda(t string) string {
	if b := strings.Split(t, "|"); b[0] == "sha256" && len(b) > 1 {
		return b[1]
	}
	return strings.ToLower(t)
}

func (l *Layanan) hapusTandaSaya(baris string) error {
	l.kunciTanda.Lock()
	defer l.kunciTanda.Unlock()
	d, err := l.tandaSaya()
	if err != nil {
		return err
	}
	for i, x := range d {
		if x == baris {
			if err := l.simpanTandaSaya(append(d[:i:i], d[i+1:]...)); err != nil {
				return err
			}
			l.catat("info", "Tanda Saya dihapus: %s", potong(x, 120))
			return nil
		}
	}
	return fmt.Errorf("tanda tidak ditemukan")
}

func potong(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
