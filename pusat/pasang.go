package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"hanyajasa/antivirus/pusat/protokol"
)

// Pemasangan sebagai layanan yang menyala bersama komputer: Service Windows atau systemd. Server ini terbuka ke
// jaringan, jadi dijalankan akun khusus berhak minim, bukan SYSTEM atau root.

const namaLayanan = "HanyaJasa Pusat"

var errAdmin = errors.New("jalankan sebagai Administrator (Windows) atau dengan sudo (Linux)")

// berkasData adalah semua yang membentuk satu Pusat; dipindahkan bersama-sama.
var berkasData = []string{"kunci.pem", "sertifikat.pem", "data.json", "sandi.json", "telegram.json", "pengaturan.json"}

func ada(j string) bool {
	_, err := os.Lstat(j)
	return !errors.Is(err, os.ErrNotExist)
}

// periksaAlamat dipakai saat menjalankan dan memasang.
func (p pengaturan) periksaAlamat() error {
	if ip := net.ParseIP(p.Alamat); ip == nil || ip.IsUnspecified() {
		return errors.New("tulis alamat IP tetap komputer ini, dengan --alamat 192.168.1.10 atau di pengaturan.json; semua komputer akan melapor ke sana")
	}
	return nil
}

// jaringanFirewall memeriksa rentang yang diizinkan firewall Windows. Kosong = jaringan yang sama dengan server.
func (p pengaturan) jaringanFirewall() (string, error) {
	if p.Jaringan == "" {
		return "LocalSubnet", nil
	}
	d := strings.Split(strings.ReplaceAll(p.Jaringan, " ", ""), ",")
	for _, x := range d {
		n, err := netip.ParsePrefix(x)
		if err != nil || n.Bits() == 0 {
			return "", fmt.Errorf("jaringan %q salah; contoh: 192.168.1.0/24,192.168.2.0/24", x)
		}
	}
	return strings.Join(d, ","), nil
}

// salinDataPusat memindahkan Pusat yang sebelumnya dijalankan manual, supaya komputer yang sudah terdaftar tetap dikenal.
func salinDataPusat(dari, ke string) (bool, error) {
	if dari == ke || ada(filepath.Join(ke, "kunci.pem")) || !ada(filepath.Join(dari, "kunci.pem")) {
		return false, nil
	}
	for _, n := range berkasData {
		b, err := os.ReadFile(filepath.Join(dari, n))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			err = tulisAman(filepath.Join(ke, n), b)
		}
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

func pasang(data, konfig string, parameter pengaturan) (err error) {
	if !berhakAdmin() {
		return errAdmin
	}
	ke := folderLayanan()
	if data == "" {
		if data, err = folderPribadi(); err != nil {
			return err
		}
	}
	// Semua yang bisa salah diperiksa sebelum layanan yang sedang berjalan dihentikan.
	dari := data
	if ada(filepath.Join(ke, "pengaturan.json")) {
		dari = ke
	}
	p, err := bacaPengaturan(dari, konfig, parameter)
	if err != nil {
		return err
	}
	if err := p.periksaAlamat(); err != nil {
		return err
	}
	if _, err := p.jaringanFirewall(); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if layananAda() {
		if err := hentikanLayanan(); err != nil {
			return err
		}
		defer func() {
			if err != nil {
				err = errors.Join(err, nyalakanLayanan())
			}
		}()
	}
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(p.Port))
	if err != nil {
		return fmt.Errorf("port %d sedang dipakai; hentikan dulu HanyaJasa Pusat yang dijalankan manual: %w", p.Port, err)
	}
	ln.Close()
	if err := siapkanLayanan(); err != nil {
		return err
	}
	if disalin, err := salinDataPusat(data, ke); err != nil {
		return err
	} else if disalin {
		fmt.Printf("Data dari %s dipindahkan. Salinan lamanya tidak dihapus; hapus sendiri setelah semuanya berjalan baik.\n", data)
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	if err := tulisAman(filepath.Join(ke, "pengaturan.json"), append(b, '\n')); err != nil {
		return err
	}
	c, err := sertifikat(ke)
	if err != nil {
		return err
	}
	if !ada(jalurSandi(ke)) {
		if err := gantiSandi(ke); err != nil {
			return err
		}
	}
	if err := salinExe(exe, exeLayanan()); err != nil {
		return err
	}
	if err := daftarkanLayanan(p); err != nil {
		return err
	}
	if err := nyalakanLayanan(); err != nil {
		return err
	}
	sidik := protokol.Sidik(c.Certificate[0])
	if !menjawab(p.Port, sidik, 30*time.Second) {
		return fmt.Errorf("layanan sudah dipasang tetapi belum menjawab di port %d. %s", p.Port, petunjukLog)
	}
	fmt.Printf("%s berjalan dan akan menyala sendiri bersama komputer.\nDasbor: https://%s/\nSidik SHA-256 sertifikat: %s\n%s\n", namaLayanan, net.JoinHostPort(p.Alamat, strconv.Itoa(p.Port)), sidik, petunjukFirewall)
	return nil
}

// menjawab memastikan yang menjawab memang Pusat ini, bukan program lain di port yang sama.
func menjawab(port int, sidik string, lama time.Duration) bool {
	k := protokol.Klien(sidik)
	k.Timeout = 5 * time.Second
	for batas := time.Now().Add(lama); ; time.Sleep(500 * time.Millisecond) {
		if r, err := k.Get("https://127.0.0.1:" + strconv.Itoa(port) + "/"); err == nil {
			r.Body.Close()
			return r.StatusCode == 200
		}
		if time.Now().After(batas) {
			return false
		}
	}
}

func salinExe(dari, ke string) error {
	if a, err := os.Stat(dari); err == nil {
		if b, err := os.Stat(ke); err == nil && os.SameFile(a, b) {
			return nil
		}
	}
	b, err := os.ReadFile(dari)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ke), 0o755); err != nil {
		return err
	}
	baru := ke + ".baru"
	if err := os.WriteFile(baru, b, 0o755); err != nil {
		return err
	}
	for i := 0; ; i++ { // Windows melepas berkas program sesaat setelah layanannya berhenti
		if err = os.Rename(baru, ke); err == nil || i >= 40 {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func copot() error {
	if !berhakAdmin() {
		return errAdmin
	}
	if err := lepasLayanan(); err != nil {
		return err
	}
	if err := os.Remove(exeLayanan()); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Printf("%s tidak bisa dihapus karena sedang dipakai; hapus sendiri setelah jendela ini ditutup.\n", exeLayanan())
	} else if d := filepath.Dir(exeLayanan()); filepath.Base(d) == namaLayanan {
		os.Remove(d)
	}
	fmt.Printf("%s sudah dicopot. Datanya tetap ada di %s.\n", namaLayanan, folderLayanan())
	return nil
}

func status() error {
	if !layananAda() {
		fmt.Println(namaLayanan, "belum dipasang sebagai layanan.")
		return nil
	}
	if !berhakAdmin() {
		return errAdmin
	}
	d := folderLayanan()
	p, err := bacaPengaturan(d, "", pengaturan{})
	if err != nil {
		return err
	}
	c, err := sertifikat(d)
	if err != nil {
		return err
	}
	sidik := protokol.Sidik(c.Certificate[0])
	fmt.Printf("Dasbor: https://%s/\nSidik SHA-256 sertifikat: %s\n", net.JoinHostPort(p.Alamat, strconv.Itoa(p.Port)), sidik)
	if !menjawab(p.Port, sidik, 3*time.Second) {
		return errors.New("layanan TIDAK menjawab. " + petunjukLog)
	}
	fmt.Println("Layanan: berjalan")
	return nil
}
