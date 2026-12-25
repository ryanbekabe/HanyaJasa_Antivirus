package main

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/pembaruan"
	"hanyajasa/antivirus/sistem"
)

// Perlindungan sebagai Service Windows: menyala sebelum siapa pun masuk, melindungi semua akun, dan pengaturannya
// hanya bisa diubah Administrator. Pilihan; bawaannya aplikasi tetap berjalan di akun yang memasangnya.

// butuhAdmin adalah perintah yang menyentuh data service secara langsung.
var butuhAdmin = []string{"pindai", "perbarui", "karantina", "autostart", "pantau-saja", "lan", "izinkan-sesi", "ganti-service", "pusat"}

// jalankanSebagaiService dipanggil Windows, bukan pengguna.
func jalankanSebagaiService() {
	err := sistem.JalankanService(func(berhenti <-chan struct{}) {
		go layaniService()
		<-berhenti
		sistem.HentikanSesiProses()
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Galat:", err)
		os.Exit(2)
	}
}

func layaniService() {
	modeService, sistem.SemuaPengguna, mesin.Ketat = true, true, true
	gagalkan := func(err error) { // Windows menyalakannya lagi beberapa detik kemudian
		if f, e := os.OpenFile(filepath.Join(sistem.FolderService(), "log.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); e == nil {
			fmt.Fprintf(f, "%s [galat] Service tidak bisa menyala: %v\r\n", time.Now().Format(formatWaktu), err)
			f.Close()
		}
		os.Exit(2)
	}
	if err := sistem.SiapkanFolderService(); err != nil {
		gagalkan(err)
	}
	dir := sistem.FolderService()
	os.RemoveAll(folderSesi(dir)) // sesi admin tidak pernah bertahan melewati penyalaan ulang
	for i := 0; !sistem.KunciTunggal(dir); i++ {
		if i >= 80 {
			gagalkan(errors.New("HanyaJasa Antivirus lain masih berjalan"))
		}
		time.Sleep(250 * time.Millisecond)
	}
	k, err := bukaKonfigurasi(dir)
	if err != nil {
		gagalkan(err)
	}
	ln, err := dengarkan(k.Ambil().Port)
	for i := 0; err != nil && i < 20; i++ {
		time.Sleep(250 * time.Millisecond)
		ln, err = dengarkan(k.Ambil().Port)
	}
	if err != nil { // port ditempati program lain: perlindungan tidak boleh ikut gagal
		if ln, err = dengarkan(0); err != nil {
			gagalkan(err)
		}
	}
	if err := tulisAkses(dir, aksesUmum{ln.Addr().(*net.TCPAddr).Port, tokenDasbor(dir)}); err != nil {
		gagalkan(err)
	}
	layani(dir, ln, false)
}

// bukaService menggantikan penyalaan biasa saat perlindungan sudah dijalankan service.
func bukaService(dir string, buka bool) {
	if !buka {
		return
	}
	c, err := klienDari(dir)
	if err != nil {
		gagalTampil(err)
	}
	if !c.tunggu(20*time.Second, apaSaja) {
		gagalTampil(fmt.Errorf("perlindungan tidak berjalan. Mulai ulang komputer; bila tetap begini, hubungi administrator"))
	}
	sistem.BukaURL(alamatDasbor(c.port, c.token))
}

// salinData menyalin pengaturan, karantina, dan catatan ke folder lain. Token dan pintasan tidak ikut.
func salinData(dari, ke string) error {
	return filepath.WalkDir(dari, func(j string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) && j == dari {
				return fs.SkipAll
			}
			return err
		}
		r, _ := filepath.Rel(dari, j)
		if d.IsDir() {
			if r == "umum" || r == "sesi" {
				return fs.SkipDir
			}
			return os.MkdirAll(filepath.Join(ke, r), 0o700)
		}
		if !d.Type().IsRegular() || slices.Contains([]string{"token.txt", "dasbor.url", "kunci"}, r) || strings.HasSuffix(r, ".tmp") {
			return nil
		}
		b, err := os.ReadFile(j)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(ke, r), b, 0o600)
	})
}

// nyalakanService memindahkan perlindungan dari akun pengguna ke service. dirLama = data yang dipakai sebelumnya;
// hanya disalin bila service belum pernah punya data. Bila gagal, keadaan semula dikembalikan.
func nyalakanService(dirLama, pengguna string, pantauSaja bool) (err error) {
	sebelum, d := modeService, sistem.FolderService()
	defer func() {
		if err == nil || sebelum {
			return
		}
		g := sistem.HapusService()
		modeService = false
		if e := sistem.PasangTugas(exeTerpasang(), pengguna); e == nil {
			sistem.JalankanTugas()
		} else {
			g = errors.Join(g, e)
		}
		err = errors.Join(err, g)
	}()
	if err := sistem.SiapkanFolderService(); err != nil {
		return err
	}
	if _, e := os.Stat(filepath.Join(d, "konfigurasi.json")); os.IsNotExist(e) && dirLama != "" && !samaJalur(dirLama, d) {
		if err := salinData(dirLama, d); err != nil {
			return fmt.Errorf("data lama tidak bisa disalin: %w", err)
		}
	}
	if pantauSaja {
		k, err := bukaKonfigurasi(d)
		if err != nil {
			return err
		}
		if err := k.Ubah(func(k *Konfigurasi) { k.PantauSaja = true }); err != nil {
			return err
		}
	}
	if err := errors.Join(sistem.HapusTugas(), sistem.PasangService(exeTerpasang())); err != nil {
		return err
	}
	modeService = true
	if err := sistem.MulaiService(); err != nil {
		return err
	}
	return tungguVersi(d, Versi, 60*time.Second)
}

func tungguVersi(dir, versi string, lama time.Duration) error {
	c, err := klienDari(dir)
	if err != nil {
		return err
	}
	if !c.tunggu(lama, func(s statusKlien) bool { return s.Versi == versi && samaJalur(s.Exe, exeTerpasang()) }) {
		return fmt.Errorf("service versi %s tidak menjawab; lihat %s", versi, filepath.Join(dir, "log.txt"))
	}
	return nil
}

// matikanService mengembalikan perlindungan ke akun pengguna beserta datanya.
func matikanService(dir, pengguna string) error {
	d := sistem.FolderService()
	if err := hentikan(d); err != nil { // service dan ikonnya
		return errors.Join(err, sistem.MulaiService())
	}
	if err := salinData(d, dir); err != nil {
		return errors.Join(fmt.Errorf("data tidak bisa dikembalikan: %w", err), sistem.MulaiService())
	}
	if err := sistem.HapusService(); err != nil {
		return errors.Join(err, sistem.MulaiService())
	}
	modeService = false
	// penyalaan berikutnya harus mulai dari data terbaru, bukan salinan yang sudah usang ini
	os.Remove(filepath.Join(d, "konfigurasi.json"))
	if err := sistem.PasangTugas(exeTerpasang(), pengguna); err != nil {
		return err
	}
	if err := sistem.JalankanTugas(); err != nil {
		return err
	}
	return tungguVersi(dir, Versi, 40*time.Second)
}

// cliService: service [nyala|mati] [folder data pengguna] [nama pengguna]
func cliService(arg []string) {
	if len(arg) == 0 {
		k, err := sistem.KeadaanService()
		if err != nil {
			gagal(err)
		}
		fmt.Println("Service:", map[sistem.KeadaanSvc]string{sistem.SvcTidakAda: "tidak dipakai", sistem.SvcBerhenti: "terpasang, TIDAK berjalan", sistem.SvcBerjalan: "berjalan"}[k])
		return
	}
	nyala := strings.EqualFold(arg[0], "nyala")
	if !nyala && !strings.EqualFold(arg[0], "mati") {
		gagalTampil(fmt.Errorf("pakai: hjav.exe service nyala|mati"))
	}
	if versiTerpasang() == "" {
		gagalTampil(fmt.Errorf("pasang dulu HanyaJasa Antivirus di komputer ini"))
	}
	var dir, pengguna string
	if len(arg) == 3 { // diteruskan proses tanpa hak admin; UAC bisa memakai akun admin yang berbeda
		dir, pengguna = arg[1], arg[2]
	} else {
		u, err := user.Current()
		if err != nil {
			gagalTampil(err)
		}
		if dir, err = folderPengguna(); err != nil {
			gagalTampil(err)
		}
		pengguna = u.Username
	}
	if !sistem.Admin() {
		exe, err := os.Executable()
		if err == nil {
			err = sistem.JalankanAdmin(exe, "service", arg[0], dir, pengguna)
		}
		if err != nil {
			gagalTampil(err)
		}
		return
	}
	var err error
	switch {
	case nyala == modeService:
	case nyala:
		if err = hentikan(dir); err == nil {
			err = nyalakanService(dir, pengguna, false)
		}
	default:
		err = matikanService(dir, pengguna)
	}
	if err != nil {
		gagalTampil(err)
	}
	fmt.Println("Service:", map[bool]string{true: "berjalan", false: "tidak dipakai"}[nyala])
}

// ---------- Pembaruan aplikasi ----------

const akhiranLama = ".lama"

// alihkanService menitipkan pergantian ke salinan program lama, karena proses ini ikut berhenti bersama servicenya.
func (l *Layanan) alihkanService(versi string, mundur func() error) error {
	err := sistem.Perintah(l.exe+akhiranLama, "ganti-service", versi).Start()
	if err != nil {
		err = errors.Join(fmt.Errorf("pergantian versi tidak bisa dimulai: %w", err), mundur())
	}
	return err
}

// gantiService menyalakan versi baru, dan mengembalikan versi lama bila yang baru tidak menjawab.
func gantiService(dir, versi string) error {
	err := sistem.HentikanService()
	if err == nil {
		if err = sistem.MulaiService(); err == nil {
			if err = tungguVersi(dir, versi, 90*time.Second); err == nil {
				return nil
			}
		}
	}
	err = errors.Join(err, sistem.HentikanService())
	for _, n := range []string{"HanyaJasaAV.exe", "hjav.exe"} {
		j := filepath.Join(sistem.FolderPasang(), n)
		if _, e := os.Stat(j + akhiranLama); e != nil {
			continue
		}
		for i := 0; i < 40; i++ { // berkas programnya dilepas Windows sesaat setelah service berhenti
			if e := os.Remove(j); e == nil || os.IsNotExist(e) {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		err = errors.Join(err, os.Rename(j+akhiranLama, j))
	}
	if k, e := bukaKonfigurasi(dir); e == nil {
		k.Ubah(func(k *Konfigurasi) { k.VersiGagal = versi })
	}
	return errors.Join(err, sistem.MulaiService())
}

func bersihkanLama(exe string) {
	if modeService { // salinan lama masih dibutuhkan sampai pergantian dipastikan berhasil
		time.Sleep(3 * time.Minute)
	}
	pembaruan.Bersihkan(exe)
}
