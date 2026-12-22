package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/user"
	"regexp"
	"slices"
	"strings"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// urlDarurat menerima laporan serangan ransomware dan meneruskannya ke Telegram HanyaJasa.
var urlDarurat = "https://www.hanyajasa.com/api/darurat.php"

const (
	daruratYa    = "ya"
	daruratTidak = "tidak"
	maksKontak   = 120
)

// PelakuLaporan adalah keterangan pelaku yang dikirim; nama akun tidak ikut.
type PelakuLaporan struct {
	Nama     string   `json:"nama"`
	Jalur    string   `json:"jalur"`
	PID      int      `json:"pid"`
	Waktu    string   `json:"waktu"`
	SHA256   string   `json:"sha256"`
	Ukuran   int64    `json:"ukuran"`
	Hasil    string   `json:"hasil"`
	Perintah string   `json:"perintah"`
	Induk    []string `json:"induk"`
	Status   string   `json:"status"`
	Berkas   []string `json:"berkas"`
}

// LaporanDarurat adalah semua yang dikirim ke HanyaJasa. Nama pengguna dan komputer disamarkan.
type LaporanDarurat struct {
	ID       string          `json:"id"`
	Waktu    string          `json:"waktu"`
	Versi    string          `json:"versi"`
	Windows  string          `json:"windows"`
	Pelacak  bool            `json:"pelacak"`
	Kontak   string          `json:"kontak"`
	Umpan    []string        `json:"umpan"`
	Pelaku   []PelakuLaporan `json:"pelaku"`
	Dicuriga []string        `json:"dicurigai"`
	mesin.BuktiSerangan
}

var rePengguna = regexp.MustCompile(`(?i)([a-z]:[\\/]+users[\\/]+|/home/)[^\\/"'<>|:*?\r\n]+`)

// samarkan mengganti nama pengguna dan nama komputer di dalam teks.
func samarkan(s string, maks int) string {
	s = rePengguna.ReplaceAllString(strings.ToValidUTF8(s, "?"), "${1}<pengguna>")
	nama := []string{}
	if h, err := os.Hostname(); err == nil {
		nama = append(nama, h)
	}
	if u, err := user.Current(); err == nil {
		nama = append(nama, u.Username[strings.LastIndexByte(u.Username, '\\')+1:])
	}
	for _, n := range nama {
		if len(n) >= 3 {
			s = regexp.MustCompile(`(?i)(^|[^\pL\pN])`+regexp.QuoteMeta(n)+`($|[^\pL\pN])`).ReplaceAllString(s, "${1}<disamarkan>${2}")
		}
	}
	if r := []rune(s); len(r) > maks {
		s = string(r[:maks]) + "…"
	}
	return s
}

func (l *Layanan) susunLaporan(a *AlarmRansomware) LaporanDarurat {
	k := l.kfg.Ambil()
	o := LaporanDarurat{ID: a.ID, Waktu: a.Waktu, Versi: Versi, Windows: sistem.NamaWindows(), Pelacak: a.Pelacak, Kontak: k.Kontak,
		Umpan: []string{}, Pelaku: []PelakuLaporan{}, Dicuriga: []string{}}
	for _, j := range a.Berkas {
		o.Umpan = append(o.Umpan, samarkan(j, 300))
	}
	for _, j := range a.Dicuriga {
		o.Dicuriga = append(o.Dicuriga, samarkan(j, 300))
	}
	for _, p := range a.Pelaku {
		if p.Status == pelakuDiizinkan {
			continue
		}
		x := PelakuLaporan{Nama: samarkan(p.Nama, 150), Jalur: samarkan(p.Jalur, 400), PID: p.PID, Waktu: p.Waktu, SHA256: p.SHA256, Ukuran: p.Ukuran, Hasil: p.Hasil,
			Perintah: samarkan(p.Perintah, 1500), Induk: []string{}, Status: p.Status, Berkas: p.Berkas}
		for _, i := range p.Induk {
			x.Induk = append(x.Induk, samarkan(i, 600))
		}
		o.Pelaku = append(o.Pelaku, x)
	}
	t, _ := time.ParseInLocation(formatWaktu, a.Waktu, time.Local)
	o.BuktiSerangan = mesin.KumpulkanBukti(k.Umpan, t.Add(-10*time.Minute))
	for i := range o.Catatan {
		o.Catatan[i].Isi = samarkan(o.Catatan[i].Isi, 4000)
	}
	return o
}

func postDarurat(o LaporanDarurat) error {
	b, _ := json.Marshal(o)
	r, err := http.NewRequest("POST", urlDarurat, bytes.NewReader(b))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", agen())
	res, err := (&http.Client{Timeout: 45 * time.Second}).Do(r)
	if err != nil {
		return errors.New("server HanyaJasa tidak bisa dihubungi")
	}
	defer res.Body.Close()
	var j struct {
		OK    bool
		Galat string
	}
	json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&j)
	if res.StatusCode != 200 || !j.OK {
		if j.Galat == "" {
			j.Galat = fmt.Sprintf("server menjawab HTTP %d", res.StatusCode)
		}
		return errors.New(j.Galat)
	}
	return nil
}

// kirimDarurat mengirim laporan lalu berkas program pelakunya. Hanya dipanggil bila pengguna sudah setuju,
// lewat pilihan "kirim otomatis" atau tombol di peringatan.
func (l *Layanan) kirimDarurat() (string, error) {
	r := &l.ransomware
	r.kirim.Lock()
	defer r.kirim.Unlock()
	a := l.alarmRansomware()
	if a == nil {
		return "", errors.New("tidak ada peringatan ransomware")
	}
	if a.Laporan == "" || a.LaporanGalat != "" {
		err := postDarurat(l.susunLaporan(a))
		l.ubahAlarm(a.ID, func(x *AlarmRansomware) {
			x.LaporanGalat = ""
			if err != nil {
				x.LaporanGalat = err.Error()
			} else {
				x.Laporan = time.Now().Format(formatWaktu)
			}
		})
		if err != nil {
			l.catat("galat", "Laporan darurat %s belum terkirim: %v", a.ID, err)
			return "", err
		}
		l.catat("info", "Laporan darurat %s terkirim ke HanyaJasa", a.ID)
	}
	pesan := "Laporan terkirim ke HanyaJasa."
	n := len(a.Sampel)
	for _, p := range a.Pelaku {
		// Hanya berkas program yang tercatat mengubah umpan; milik Windows dan yang diizinkan pengguna tidak dikirim.
		if p.Windows || p.Inti || p.SHA256 == "" || p.Status == pelakuDiizinkan || p.Status == pelakuLanjut || slices.Contains(a.Sampel, p.SHA256) || n >= 3 {
			continue
		}
		n++
		id, jalur := p.Karantina, p.Jalur
		if id != "" {
			jalur = ""
		}
		if _, err := l.kirimBerkas(id, jalur, "Pelaku pada laporan darurat "+a.ID, ""); err != nil {
			l.catat("galat", "Sampel %s belum terkirim: %v", p.Nama, err)
			pesan += " Berkas " + p.Nama + " belum terkirim: " + err.Error() + "."
			continue
		}
		l.ubahAlarm(a.ID, func(x *AlarmRansomware) { x.Sampel = append(x.Sampel, p.SHA256) })
		pesan += " Berkas " + p.Nama + " ikut dikirim untuk diteliti."
	}
	return pesan, nil
}

// aturDarurat menyimpan jawaban pengguna tentang laporan otomatis dan kontak yang boleh dihubungi.
func (l *Layanan) aturDarurat(mode, kontak string) error {
	if mode != daruratYa && mode != daruratTidak {
		return errors.New("pilihan tidak dikenal")
	}
	kontak = strings.Join(strings.Fields(strings.ToValidUTF8(kontak, "")), " ")
	if len([]rune(kontak)) > maksKontak {
		return fmt.Errorf("kontak terlalu panjang (maks. %d huruf)", maksKontak)
	}
	if err := l.kfg.Ubah(func(k *Konfigurasi) { k.Darurat, k.Kontak = mode, kontak }); err != nil {
		return err
	}
	l.catat("info", "Laporan darurat otomatis ke HanyaJasa: %s", mode)
	return nil
}
