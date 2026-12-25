package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"hanyajasa/antivirus/pembaruan"
	"hanyajasa/antivirus/sistem"
)

// KeadaanAplikasi menjelaskan pembaruan program (bukan basis tanda) untuk dasbor.
type KeadaanAplikasi struct {
	Tersedia string `json:"tersedia,omitempty"` // versi baru yang belum dipasang
	Dicek    string `json:"dicek,omitempty"`
	Galat    string `json:"galat,omitempty"`
	Proses   bool   `json:"proses"`
}

func (l *Layanan) keadaanAplikasi() KeadaanAplikasi {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.aplikasi
}

func (l *Layanan) ubahAplikasi(f func(a *KeadaanAplikasi)) {
	l.mu.Lock()
	f(&l.aplikasi)
	l.mu.Unlock()
}

func agen() string { return "HanyaJasa-Antivirus/" + Versi }

// cekAplikasi menanyakan versi terbaru ke server.
func (l *Layanan) cekAplikasi() (pembaruan.Manifes, bool, error) {
	m, err := pembaruan.Cek(context.Background(), agen())
	baru := err == nil && pembaruan.LebihBaru(m.Versi, Versi)
	l.ubahAplikasi(func(a *KeadaanAplikasi) {
		a.Dicek, a.Galat = time.Now().Format("2006-01-02 15:04:05"), ""
		if err != nil {
			a.Galat = err.Error()
			return
		}
		a.Tersedia = ""
		if baru {
			a.Tersedia = m.Versi
		}
	})
	return m, baru, err
}

// pasangAplikasi mengunduh & memasang versi terbaru. Bila berhasil, proses ini digantikan versi baru.
func (l *Layanan) pasangAplikasi(otomatis bool) (err error) {
	sudah := false
	l.ubahAplikasi(func(a *KeadaanAplikasi) { sudah, a.Proses = a.Proses, true })
	if sudah {
		return fmt.Errorf("pembaruan aplikasi sedang berjalan")
	}
	defer func() {
		l.ubahAplikasi(func(a *KeadaanAplikasi) {
			a.Proses = false
			if err != nil {
				a.Galat = err.Error()
			}
		})
		if err != nil {
			l.catat("galat", "Pembaruan aplikasi: %v", err)
		}
	}()
	m, baru, err := l.cekAplikasi()
	if err != nil || !baru {
		return err
	}
	if otomatis && l.kfg.Ambil().VersiGagal == m.Versi {
		return nil // pernah gagal menyala di komputer ini; hanya dicoba lagi secara manual
	}
	l.catat("info", "Mengunduh HanyaJasa Antivirus %s", m.Versi)
	exe, err := pembaruan.Unduh(context.Background(), m, runtime.GOOS+"-"+runtime.GOARCH, agen())
	if err != nil {
		return err
	}
	isi := map[string][]byte{}
	for i, j := range pembaruan.Berpasangan(l.exe) {
		n := "hanyajasaav.exe"
		if i > 0 {
			n = "hjav.exe"
		}
		if exe[n] == nil {
			return fmt.Errorf("%s tidak ada di dalam rilis", n)
		}
		isi[j] = exe[n]
	}
	// Tunggu pembaruan daftar/hosts/firewall selesai dan tahan yang baru selama pergantian.
	l.sibuk.Lock()
	defer l.sibuk.Unlock()
	if t := l.salinTugas(); t != nil && t.Berjalan {
		return errMemindai
	}
	mundur, err := pembaruan.Tukar(isi, l.exe, func(j string) error { return cobaVersi(j, m.Versi) })
	if err != nil {
		return err
	}
	l.catat("info", "HanyaJasa Antivirus %s terpasang, memulai ulang", m.Versi)
	return l.alihkan(m.Versi, mundur)
}

var errMemindai = fmt.Errorf("pemindaian masih berjalan; pasang pembaruan setelah selesai")

// cobaVersi menjalankan "<exe> versi" untuk memastikan program baru bisa berjalan di komputer ini.
func cobaVersi(jalur, versi string) error {
	c := sistem.Perintah(jalur, "versi")
	var o bytes.Buffer
	c.Stdout = &o
	if err := c.Start(); err != nil {
		return err
	}
	t := time.AfterFunc(30*time.Second, func() { c.Process.Kill() })
	defer t.Stop()
	if err := c.Wait(); err != nil {
		return err
	}
	if !bytes.Contains(o.Bytes(), []byte("HanyaJasa Antivirus "+versi)) {
		return fmt.Errorf("keluaran tidak dikenal")
	}
	return nil
}

// alihkan menutup port, menyalakan program baru, dan keluar setelah program baru menjawab.
// Bila tidak menjawab, versi lama dikembalikan dan dinyalakan lagi.
func (l *Layanan) alihkan(versi string, mundur func() error) error {
	if modeService {
		return l.alihkanService(versi, mundur)
	}
	port := l.kfg.Ambil().Port
	time.Sleep(500 * time.Millisecond) // beri waktu jawaban ke dasbor terkirim
	l.beralih.Store(true)
	if l.pendengar != nil {
		l.pendengar.Close()
	}
	sistem.TutupTray()
	sistem.LepasKunci() // versi baru yang memegang kunci satu-proses
	anak := sistem.Perintah(l.exe, "lanjut", strconv.Itoa(port))
	err := anak.Start()
	if err == nil {
		mati := make(chan struct{})
		go func() { anak.Wait(); close(mati) }()
		if menjawab(port, mati) {
			os.Exit(0)
		}
		anak.Process.Kill()
		<-mati
		err = fmt.Errorf("versi %s tidak menyala", versi)
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.VersiGagal = versi })
	if e := mundur(); e != nil {
		err = fmt.Errorf("%w; gagal mengembalikan versi lama: %v", err, e)
	}
	l.catat("galat", "Pembaruan aplikasi dibatalkan: %v. Kembali ke %s", err, Versi)
	if e := sistem.Perintah(l.exe, "lanjut", strconv.Itoa(port)).Start(); e != nil {
		// tetap lindungi komputer dengan proses ini walau tanpa dasbor
		l.catat("galat", "Gagal memulai ulang: %v", e)
		sistem.Peringatan("HanyaJasa Antivirus", "Pembaruan gagal. Tutup lalu jalankan lagi HanyaJasa Antivirus.")
		return err
	}
	os.Exit(1)
	return nil
}

func menjawab(port int, mati <-chan struct{}) bool {
	cl := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	for i := 0; i < 80; i++ {
		select {
		case <-mati:
			return false
		case <-time.After(500 * time.Millisecond):
		}
		if r, err := cl.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/"); err == nil {
			r.Body.Close()
			if r.StatusCode == 200 {
				return true
			}
		}
	}
	return false
}

// aplikasiBerkala memeriksa versi baru sesaat setelah menyala lalu tiap 6 jam.
func (l *Layanan) aplikasiBerkala(ctx context.Context) {
	tunggu := 20 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(tunggu):
		}
		tunggu = 6 * time.Hour
		if !l.kfg.Ambil().PerbaruiAplikasi {
			continue
		}
		if t := l.salinTugas(); t != nil && t.Berjalan {
			tunggu = 10 * time.Minute
			continue
		}
		if l.pasangAplikasi(true) != nil {
			tunggu = time.Hour
		}
	}
}

// lanjutkan dijalankan oleh versi lama: tunggu port dilepas sebelum menyentuh data.
func lanjutkan(dir string, arg []string) {
	port := 0
	if len(arg) > 0 {
		port, _ = strconv.Atoi(arg[0])
	}
	for terkunci, i := false, 0; i < 120; i++ {
		if terkunci = terkunci || sistem.KunciTunggal(dir); !terkunci {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if ln, err := dengarkan(port); err == nil {
			layani(dir, ln, false)
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	gagal(fmt.Errorf("port %d masih dipakai (%s)", port, filepath.Base(os.Args[0])))
}
