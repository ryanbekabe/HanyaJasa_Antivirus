package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// urlBuronan berisi SHA-256 berkas yang sampelnya dicari HanyaJasa. Variabel agar uji bisa menggantinya.
var urlBuronan = "https://www.hanyajasa.com/api/buronan.php"

const (
	buronanTanya = ""      // bawaan: tanya untuk setiap berkas
	buronanYa    = "ya"    // program (.exe/.dll) dikirim otomatis, selain itu tetap ditanyakan
	buronanTidak = "tidak" // daftar tidak diunduh sama sekali
	maksBuronan  = 200
	maksOtomatis = 3 // kiriman otomatis per putaran (server membatasi 5 per jam)
)

// errCukup: server sudah punya cukup sampel berkas itu.
var errCukup = errors.New("sampel ini sudah cukup")

// errBerubah: berkas sudah tidak sama dengan yang diminta, jadi tidak dikirim.
var errBerubah = errors.New("berkas sudah berubah atau tidak ada lagi; tidak ada yang dikirim")

// TemuanBuronan adalah berkas di komputer ini yang hash-nya ada di daftar buronan.
type TemuanBuronan struct {
	SHA256  string `json:"sha256"`
	Nama    string `json:"nama"`
	Jalur   string `json:"jalur"` // tidak pernah dikirim
	Ukuran  int64  `json:"ukuran"`
	Ancaman string `json:"ancaman"`
	id      string // ID karantina; kosong = berkas di Jalur
}

type keadaanBuronan struct {
	kerja  sync.Mutex // satu pemeriksaan/pengiriman dalam satu waktu
	mu     sync.Mutex // menjaga isian di bawah
	tunggu []TemuanBuronan
	galat  string
}

func (l *Layanan) buronanMenunggu() ([]TemuanBuronan, string) {
	l.buronan.mu.Lock()
	defer l.buronan.mu.Unlock()
	return append([]TemuanBuronan{}, l.buronan.tunggu...), l.buronan.galat
}

func unduhBuronan() (map[string]bool, error) {
	r, err := http.NewRequest("GET", urlBuronan, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", agen())
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(r)
	if err != nil {
		return nil, errors.New("server buronan tidak bisa dihubungi")
	}
	defer res.Body.Close()
	var j struct {
		OK      bool
		Buronan []string
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&j)
	if res.StatusCode != 200 || err != nil || !j.OK {
		return nil, fmt.Errorf("daftar buronan tidak tersedia (HTTP %d)", res.StatusCode)
	}
	d := map[string]bool{}
	for _, s := range j.Buronan[:min(len(j.Buronan), maksBuronan)] {
		if len(s) == 64 {
			d[strings.ToLower(s)] = true
		}
	}
	return d, nil
}

// cariBuronan hanya melihat program yang pernah berjalan dan isi karantina, bukan seluruh disk,
// sehingga daftar dari server tidak bisa dipakai untuk mencari dokumen pengguna.
func (l *Layanan) cariBuronan(dicari map[string]bool) []TemuanBuronan {
	var o []TemuanBuronan
	ada := map[string]bool{}
	tambah := func(t TemuanBuronan) {
		if dicari[t.SHA256] && !ada[t.SHA256] && t.Ukuran > 0 && t.Ukuran <= maksSampel {
			ada[t.SHA256] = true
			o = append(o, t)
		}
	}
	for _, i := range l.karantina.Daftar() {
		tambah(TemuanBuronan{strings.ToLower(i.SHA256), filepath.Base(strings.ReplaceAll(i.Asal, `\`, "/")), i.Asal, i.Ukuran, i.Ancaman, i.ID})
	}
	for _, c := range l.daftarProgram() {
		if !dicari[c.SHA256] || l.dikecualikan(c.Jalur) {
			continue
		}
		if st, err := os.Stat(mesin.JalurMentah(c.Jalur)); err == nil && st.Size() == c.Ukuran {
			tambah(TemuanBuronan{c.SHA256, c.Nama, c.Jalur, c.Ukuran, c.Ancaman, ""})
		}
	}
	return o
}

// periksaBuronan mencocokkan daftar dari server dengan berkas di komputer ini. Server tidak diberi tahu hasilnya;
// berkas baru dikirim setelah pengguna setuju, untuk berkas itu atau lewat pilihan "kirim otomatis".
func (l *Layanan) periksaBuronan() {
	l.buronan.kerja.Lock()
	defer l.buronan.kerja.Unlock()
	simpan := func(t []TemuanBuronan, galat string) {
		l.buronan.mu.Lock()
		l.buronan.tunggu, l.buronan.galat = t, galat
		l.buronan.mu.Unlock()
	}
	if l.kfg.Ambil().Buronan == buronanTidak {
		simpan(nil, "")
		return
	}
	lama, _ := l.buronanMenunggu()
	dicari, err := unduhBuronan()
	if err != nil {
		simpan(lama, err.Error())
		return
	}
	// Jawaban untuk hash yang sudah tidak dicari tidak perlu diingat lagi
	basi := func(s string) bool { return !dicari[s] }
	if slices.ContainsFunc(l.kfg.Ambil().BuronanDijawab, basi) {
		l.kfg.Ubah(func(k *Konfigurasi) { k.BuronanDijawab = slices.DeleteFunc(k.BuronanDijawab, basi) })
	}
	var tunggu []TemuanBuronan
	galat, dikirim := "", 0
	for _, t := range l.cariBuronan(dicari) {
		k := l.kfg.Ambil() // pilihan pengguna bisa berubah di tengah pengiriman
		if k.Buronan == buronanTidak {
			tunggu = nil
			break
		}
		if slices.Contains(k.BuronanDijawab, t.SHA256) {
			continue
		}
		if k.Buronan == buronanYa && l.berkasProgramWindows(t) {
			if dikirim >= maksOtomatis {
				continue // putaran berikutnya
			}
			dikirim++
			_, err := l.kirimBuronan(t)
			if err == nil {
				sistem.Notifikasi("Sampel dikirim ke HanyaJasa", t.Nama+"\nSesuai pilihan Kirim otomatis di menu Karantina.", false)
			} else if !errors.Is(err, errCukup) && !errors.Is(err, errBerubah) {
				galat = err.Error()
			}
			continue
		}
		tunggu = append(tunggu, t)
		if !slices.ContainsFunc(lama, func(x TemuanBuronan) bool { return x.SHA256 == t.SHA256 }) {
			l.catat("info", "HanyaJasa meminta sampel %s (SHA-256 %s); menunggu jawaban Anda di menu Karantina", t.Nama, t.SHA256)
			sistem.Notifikasi("HanyaJasa meminta sampel berkas", t.Nama+"\nBuka dasbor untuk mengizinkan atau menolak.", false)
		}
	}
	simpan(tunggu, galat)
}

// berkasProgramWindows memeriksa dua bita awal (MZ). Dokumen atau skrip tidak pernah dikirim otomatis.
func (l *Layanan) berkasProgramWindows(t TemuanBuronan) bool {
	var b []byte
	if t.id != "" {
		b, _ = l.karantina.Isi(t.id, maksSampel)
	} else {
		b, _ = mesin.BacaBatas(t.Jalur, maksSampel)
	}
	return len(b) > 2 && b[0] == 'M' && b[1] == 'Z'
}

// kirimBuronan dipanggil dengan kerja terkunci.
func (l *Layanan) kirimBuronan(t TemuanBuronan) (string, error) {
	jalur := t.Jalur
	if t.id != "" {
		jalur = ""
	}
	p, err := l.kirimBerkas(t.id, jalur, "Diminta lewat daftar buronan", t.SHA256)
	if err == nil || errors.Is(err, errCukup) {
		l.jawabanBuronan(t.SHA256)
	}
	return p, err
}

func (l *Layanan) jawabanBuronan(sha string) error {
	return l.kfg.Ubah(func(k *Konfigurasi) {
		if !slices.Contains(k.BuronanDijawab, sha) {
			k.BuronanDijawab = append(k.BuronanDijawab, sha)
		}
	})
}

// jawabBuronan menjalankan jawaban pengguna untuk satu berkas yang diminta.
func (l *Layanan) jawabBuronan(sha string, setuju bool) (string, error) {
	l.buronan.kerja.Lock()
	defer l.buronan.kerja.Unlock()
	d, _ := l.buronanMenunggu()
	i := slices.IndexFunc(d, func(t TemuanBuronan) bool { return t.SHA256 == sha })
	if i < 0 {
		return "", errors.New("permintaan itu sudah tidak ada")
	}
	pesan := "Ditolak. Berkas tidak dikirim."
	var err error
	if setuju {
		if pesan, err = l.kirimBuronan(d[i]); errors.Is(err, errCukup) {
			pesan, err = "HanyaJasa sudah menerima cukup sampel berkas ini. Tidak ada yang perlu dikirim.", nil
		}
	} else if err = l.jawabanBuronan(sha); err == nil {
		l.catat("info", "Permintaan sampel ditolak pengguna: %s", d[i].Nama)
	}
	if err == nil || errors.Is(err, errBerubah) {
		l.buronan.mu.Lock()
		l.buronan.tunggu = slices.Delete(d, i, i+1)
		l.buronan.mu.Unlock()
	}
	return pesan, err
}

func (l *Layanan) aturBuronan(mode string) error {
	arti := map[string]string{buronanTanya: "tanya setiap kali", buronanYa: "kirim otomatis", buronanTidak: "tidak pernah"}[mode]
	if arti == "" {
		return errors.New("pilihan tidak dikenal")
	}
	if err := l.kfg.Ubah(func(k *Konfigurasi) { k.Buronan = mode }); err != nil {
		return err
	}
	if mode == buronanTidak {
		l.buronan.mu.Lock()
		l.buronan.tunggu, l.buronan.galat = nil, ""
		l.buronan.mu.Unlock()
	}
	l.catat("info", "Permintaan sampel dari HanyaJasa: %s", arti)
	return nil
}
