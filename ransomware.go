package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// Variabel agar uji tidak menyentuh folder sungguhan.
var (
	folderUmpan   = sistem.FolderDokumen
	programJalan  = sistem.ProgramBerjalan
	jedaUmpan     = 3 * time.Second
	tungguUmpan   = time.Minute // umpan yang dihapus di satu folder saja dipasang lagi setelah ini
	umurDicurigai = time.Hour
)

// AlarmRansomware ditampilkan sampai pengguna menyatakan sudah menanganinya.
type AlarmRansomware struct {
	Waktu    string   `json:"waktu"`
	Berkas   []string `json:"berkas"`
	Dicuriga []string `json:"dicurigai"` // program yang baru terlihat atau terdeteksi; petunjuk, bukan bukti
}

type perisaiRansomware struct {
	mu     sync.Mutex
	hilang map[string]time.Time
	alarm  *AlarmRansomware
}

// aturRansomware memasang atau mencabut berkas umpan.
func (l *Layanan) aturRansomware(aktif bool) (string, error) {
	r := &l.ransomware
	r.mu.Lock()
	defer r.mu.Unlock()
	if !aktif {
		if err := l.cabutUmpan(false); err != nil {
			return "", err
		}
		r.alarm, r.hilang = nil, nil
		return "Perisai Ransomware DIMATIKAN", l.kfg.Ubah(func(k *Konfigurasi) { k.Ransomware, k.Umpan = false, nil })
	}
	return l.pasangUmpan()
}

func sembunyikanUmpan(j string) {
	if mesin.UmpanTersembunyi(j) {
		sistem.Sembunyikan(j)
	}
}

// pasangUmpan dipanggil dengan mu terkunci.
func (l *Layanan) pasangUmpan() (string, error) {
	var semua []string
	var g []error
	folder := 0
	for _, f := range mesin.FolderAda(folderUmpan()) {
		j, err := mesin.PasangUmpan(f)
		if err != nil {
			g = append(g, err)
		}
		for _, x := range j {
			sembunyikanUmpan(x)
		}
		if len(j) > 0 {
			folder++
		}
		semua = append(semua, j...)
	}
	if folder == 0 {
		return "", fmt.Errorf("Perisai Ransomware: umpan tidak bisa dipasang: %w", errors.Join(append(g, errors.New("tidak ada folder dokumen yang bisa ditulis"))...))
	}
	l.ransomware.hilang = nil
	if err := l.kfg.Ubah(func(k *Konfigurasi) { k.Ransomware, k.Umpan = true, semua }); err != nil {
		return "", err
	}
	p := fmt.Sprintf("Perisai Ransomware AKTIF: umpan dipasang di %d folder", folder)
	if len(g) > 0 {
		p += " (sebagian gagal: " + strings.ReplaceAll(errors.Join(g...).Error(), "\n", "; ") + ")"
	}
	return p, nil
}

func (l *Layanan) cabutUmpan(paksa bool) error {
	var g []error
	for _, j := range l.kfg.Ambil().Umpan {
		g = append(g, mesin.HapusUmpan(j, paksa))
	}
	return errors.Join(g...)
}

// selesaiRansomware menutup alarm lalu memasang umpan baru.
func (l *Layanan) selesaiRansomware() (string, error) {
	r := &l.ransomware
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.alarm == nil {
		return "", errors.New("tidak ada peringatan ransomware")
	}
	if err := l.cabutUmpan(true); err != nil {
		return "", err
	}
	p, err := l.pasangUmpan()
	if err == nil {
		r.alarm = nil
	}
	return p, err
}

func (l *Layanan) alarmRansomware() *AlarmRansomware {
	l.ransomware.mu.Lock()
	defer l.ransomware.mu.Unlock()
	if l.ransomware.alarm == nil {
		return nil
	}
	a := *l.ransomware.alarm
	return &a
}

// periksaUmpan mengembalikan true bila alarm baru saja berbunyi. Satu umpan yang isinya berubah sudah cukup;
// umpan yang hilang baru dianggap serangan bila terjadi di dua folder, sebab pengguna bisa menghapusnya sendiri.
func (l *Layanan) periksaUmpan(kini time.Time) bool {
	r := &l.ransomware
	r.mu.Lock()
	k := l.kfg.Ambil()
	if !k.Ransomware || r.alarm != nil {
		r.mu.Unlock()
		return false
	}
	if r.hilang == nil {
		r.hilang = map[string]time.Time{}
	}
	var kena, hilang []string
	folder := map[string]bool{}
	pasang := map[string]bool{}
	for _, j := range k.Umpan {
		switch mesin.PeriksaUmpan(j) {
		case mesin.UmpanUtuh:
			delete(r.hilang, j)
		case mesin.UmpanBerubah:
			kena = append(kena, j)
		case mesin.UmpanHilang:
			if r.hilang[j].IsZero() {
				r.hilang[j] = kini
			}
			hilang = append(hilang, j)
			folder[filepath.Dir(j)] = true
			if kini.Sub(r.hilang[j]) >= tungguUmpan {
				pasang[filepath.Dir(j)] = true
			}
		}
	}
	if len(kena) == 0 && len(folder) < 2 {
		for f := range pasang {
			j, err := mesin.PasangUmpan(f)
			for _, x := range j {
				sembunyikanUmpan(x)
				delete(r.hilang, x)
			}
			if err == nil {
				l.catat("info", "Perisai Ransomware: umpan yang terhapus di %s dipasang lagi", f)
			}
		}
		r.mu.Unlock()
		return false
	}
	kena = append(kena, hilang...)
	r.alarm = &AlarmRansomware{Waktu: kini.Format(formatWaktu), Berkas: kena, Dicuriga: []string{}}
	r.mu.Unlock()

	l.catat("ancaman", "[perisai ransomware] KEMUNGKINAN RANSOMWARE: berkas umpan berubah atau hilang: %s", strings.Join(kena, "; "))
	l.ancamanBaru.Store(true)
	sistem.Peringatan("KEMUNGKINAN RANSOMWARE", "Berkas umpan HanyaJasa Antivirus diubah atau dihapus. Ini tanda ada program yang sedang mengunci dokumen Anda.\n\n"+
		"1. Putuskan internet/jaringan dan cabut flashdisk atau hard disk luar.\n2. Bila berkas Anda ikut berubah, matikan komputer sekarang.\n3. Jangan sambungkan hard disk cadangan.\n\nRinciannya ada di dasbor.")
	if d := l.programDicurigai(kini); len(d) > 0 {
		r.mu.Lock()
		if r.alarm != nil {
			r.alarm.Dicuriga = d
		}
		r.mu.Unlock()
		l.catat("info", "Perisai Ransomware: program yang baru terlihat atau terdeteksi: %s", strings.Join(d, "; "))
	}
	return true
}

// programDicurigai menyebut program berjalan yang terdeteksi atau baru muncul menurut catatan program.
func (l *Layanan) programDicurigai(kini time.Time) []string {
	if !l.kfg.Ambil().CatatProgram {
		return nil // tanpa catatan, semua program akan tampak baru
	}
	jalan, err := programJalan()
	if err != nil {
		return nil
	}
	kenal := map[string]CatatanProgram{}
	for _, c := range l.daftarProgram() {
		kenal[strings.ToLower(c.Jalur)] = c
	}
	if len(kenal) == 0 {
		return nil
	}
	var o []string
	for _, j := range jalan {
		c, ada := kenal[strings.ToLower(j)]
		t, _ := time.ParseInLocation(formatWaktu, c.Pertama, time.Local)
		lama := ada && kini.Sub(t) > umurDicurigai && c.Tingkat != mesin.Berbahaya && c.Tingkat != mesin.Mencurigakan
		if !lama && !l.dikecualikan(j) && len(o) < 15 {
			o = append(o, j)
		}
	}
	return o
}

func (l *Layanan) jagaRansomware(ctx context.Context) {
	for {
		l.periksaUmpan(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-time.After(jedaUmpan):
		}
	}
}
