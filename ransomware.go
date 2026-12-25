package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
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
	jedaUmpan     = time.Second
	tungguUmpan   = time.Minute // umpan yang dihapus di satu folder saja dipasang lagi setelah ini
	umurDicurigai = time.Hour
)

// AlarmRansomware ditampilkan sampai pengguna menyatakan sudah menanganinya.
type AlarmRansomware struct {
	ID           string   `json:"id"`
	Waktu        string   `json:"waktu"`
	Berkas       []string `json:"berkas"`
	Pelacak      bool     `json:"pelacak"`   // audit Windows aktif saat serangan
	Pelaku       []Pelaku `json:"pelaku"`    // menurut catatan audit
	Galat        string   `json:"galat"`     // kenapa pelaku tidak bisa dilacak
	Dicuriga     []string `json:"dicurigai"` // program yang baru terlihat atau terdeteksi; petunjuk, bukan bukti
	Laporan      string   `json:"laporan"`   // waktu laporan darurat terkirim
	LaporanGalat string   `json:"laporan_galat"`
	Sampel       []string `json:"sampel"` // SHA-256 program yang sudah dikirim
}

type perisaiRansomware struct {
	mu      sync.Mutex // dipegang sebentar saja: ikon di dekat jam dan dasbor membacanya terus
	hilang  map[string]time.Time
	sejak   time.Time // awal pencarian catatan audit untuk alarm yang sedang terbuka
	utuh    time.Time // terakhir semua umpan terlihat utuh
	alarm   *AlarmRansomware
	kerja   sync.Mutex // melacak dan menindak pelaku
	kirim   sync.Mutex // satu pengiriman laporan dalam satu waktu
	pelacak struct {
		sync.Mutex
		aktif bool
		galat string
	}
}

// aturRansomware memasang atau mencabut berkas umpan beserta pelacaknya.
func (l *Layanan) aturRansomware(aktif bool) (string, error) {
	if !aktif {
		if a := l.alarmRansomware(); a != nil && len(a.masihBeku()) > 0 {
			return "", errProgramBeku(a)
		}
		return l.matikanRansomware()
	}
	r := &l.ransomware
	r.mu.Lock()
	p, err := l.pasangUmpan()
	r.mu.Unlock()
	if err != nil {
		return "", err
	}
	if err := l.siapkanPelacak(); err != nil {
		p += ". Pelacak pelaku tidak aktif: " + err.Error()
	}
	return p, nil
}

func errProgramBeku(a *AlarmRansomware) error {
	return fmt.Errorf("masih ada program yang dibekukan (%s); pilih dulu Matikan atau Lanjutkan", strings.Join(a.masihBeku(), ", "))
}

func (l *Layanan) matikanRansomware() (string, error) {
	r := &l.ransomware
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := l.cabutUmpan(false); err != nil {
		return "", err
	}
	r.alarm, r.hilang = nil, nil
	l.simpanAlarm()
	err := l.lepasPelacak()
	return "Perisai Ransomware DIMATIKAN", errors.Join(err, l.kfg.Ubah(func(k *Konfigurasi) { k.Ransomware, k.Umpan = false, nil }))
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
	l.ransomware.hilang, l.ransomware.utuh = nil, time.Now()
	if err := l.kfg.Ubah(func(k *Konfigurasi) {
		k.Ransomware, k.Umpan, k.UmpanSejak = true, semua, time.Now().Format(formatWaktu)
	}); err != nil {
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
	r.kerja.Lock()
	defer r.kerja.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.alarm == nil {
		return "", errors.New("tidak ada peringatan ransomware")
	}
	if len(r.alarm.masihBeku()) > 0 {
		return "", errProgramBeku(r.alarm)
	}
	if err := l.cabutUmpan(true); err != nil {
		return "", err
	}
	p, err := l.pasangUmpan()
	if err == nil {
		r.alarm = nil
		l.simpanAlarm()
		l.siapkanPelacak()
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
	a.Pelaku = append([]Pelaku{}, a.Pelaku...)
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
		if len(folder) == 0 {
			r.utuh = kini
		}
		for f := range pasang {
			j, err := mesin.PasangUmpan(f)
			for _, x := range j {
				sembunyikanUmpan(x)
				lacak.tandai(x)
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
	aktif, galat := l.keadaanPelacak()
	id := idLaporan()
	r.alarm = &AlarmRansomware{ID: id, Waktu: kini.Format(formatWaktu), Berkas: kena, Pelacak: aktif, Galat: galat, Pelaku: []Pelaku{}, Dicuriga: []string{}, Sampel: []string{}}
	l.simpanAlarm()
	// Catatan audit yang lebih tua dari pemeriksaan utuh terakhir berasal dari pemasangan umpan atau kejadian lama.
	sejak := r.utuh.Add(-2 * time.Second)
	if t, err := time.ParseInLocation(formatWaktu, k.UmpanSejak, time.Local); r.utuh.IsZero() || err == nil && sejak.Before(t) {
		sejak = t
	}
	r.sejak = sejak
	r.mu.Unlock()

	pelaku := l.kejarPelaku(id, k.Umpan, sejak, aktif)
	if len(pelaku) > 0 && !slices.ContainsFunc(pelaku, func(p Pelaku) bool { return p.Status != pelakuDiizinkan }) {
		l.catat("info", "Perisai Ransomware: umpan diubah program yang sudah diizinkan pengguna (%s); umpan dipasang lagi", pelaku[0].Nama)
		if _, err := l.selesaiRansomware(); err == nil {
			return false
		}
	}

	l.kabariPusat(sumberPerisai, mesin.Berbahaya, "KemungkinanRansomware", tindakLapor)
	l.catat("ancaman", "[perisai ransomware] KEMUNGKINAN RANSOMWARE: berkas umpan berubah atau hilang: %s", strings.Join(kena, "; "))
	l.ancamanBaru.Store(true)
	sistem.Peringatan("KEMUNGKINAN RANSOMWARE", "Berkas umpan HanyaJasa Antivirus diubah atau dihapus. Ini tanda ada program yang sedang mengunci dokumen Anda.\n\n"+ringkasPelaku(pelaku)+
		"1. Putuskan internet/jaringan dan cabut flashdisk atau hard disk luar.\n2. Bila berkas Anda ikut berubah, matikan komputer sekarang.\n3. Jangan sambungkan hard disk cadangan.\n\nRinciannya ada di dasbor.")
	l.lengkapiPelaku(id)
	if d := l.programDicurigai(kini); len(pelaku) == 0 && len(d) > 0 {
		l.ubahAlarm(id, func(a *AlarmRansomware) { a.Dicuriga = d })
		l.catat("info", "Perisai Ransomware: program yang baru terlihat atau terdeteksi: %s", strings.Join(d, "; "))
	}
	if l.kfg.Ambil().Darurat == daruratYa {
		go l.kirimDarurat() // jangan menahan pencarian pelaku lain
	}
	return true
}

func idLaporan() string {
	b := make([]byte, 4)
	rand.Read(b)
	return "RW-" + strings.ToUpper(hex.EncodeToString(b))
}

// kejarPelaku menunggu catatan audit muncul lalu membekukan prosesnya.
func (l *Layanan) kejarPelaku(id string, umpan []string, sejak time.Time, aktif bool) []Pelaku {
	if !aktif {
		return nil
	}
	l.ransomware.kerja.Lock()
	defer l.ransomware.kerja.Unlock()
	for batas := time.Now().Add(tungguJejak); ; time.Sleep(200 * time.Millisecond) {
		if p := l.tangkapPelaku(id, umpan, sejak); len(p) > 0 || time.Now().After(batas) {
			return p
		}
	}
}

func ringkasPelaku(d []Pelaku) string {
	s := ""
	for _, p := range d {
		if p.Status != pelakuDiizinkan {
			s += fmt.Sprintf("Pelaku: %s (PID %d)\n%s\nStatus: %s. %s\n\n", p.Nama, p.PID, p.Jalur, p.Status, p.Ket)
		}
	}
	return s
}

// susulan mencari proses lain yang ikut mengubah umpan selama peringatan masih terbuka, dan mengulang laporan yang gagal.
func (l *Layanan) susulan(kini time.Time, putaran int) {
	a := l.alarmRansomware()
	if a == nil {
		return
	}
	t, _ := time.ParseInLocation(formatWaktu, a.Waktu, time.Local)
	if a.Pelacak && putaran%3 == 0 && kini.Sub(t) < 10*time.Minute {
		r := &l.ransomware
		r.mu.Lock()
		sejak := r.sejak
		r.mu.Unlock()
		if sejak.IsZero() { // aplikasi baru dimulai ulang
			sejak = t.Add(-5 * time.Second)
		}
		r.kerja.Lock()
		baru := l.tangkapPelaku(a.ID, l.kfg.Ambil().Umpan, sejak)
		r.kerja.Unlock()
		if len(baru) > 0 {
			l.lengkapiPelaku(a.ID)
			if s := ringkasPelaku(baru); s != "" {
				sistem.Notifikasi("Program lain ikut mengubah berkas umpan", s, true)
			}
		}
	}
	if putaran%60 == 0 && a.LaporanGalat != "" && l.kfg.Ambil().Darurat == daruratYa && kini.Sub(t) < 24*time.Hour {
		go l.kirimDarurat()
	}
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
	if l.kfg.Ambil().Ransomware {
		if err := l.siapkanPelacak(); err != nil {
			l.catat("info", "Pelacak pelaku ransomware tidak aktif: %v", err)
		}
	}
	for n := 1; ; n++ {
		l.periksaUmpan(time.Now())
		l.susulan(time.Now(), n)
		select {
		case <-ctx.Done():
			return
		case <-time.After(jedaUmpan):
		}
	}
}
