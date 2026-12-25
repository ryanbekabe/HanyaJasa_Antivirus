package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// lacak membungkus bagian Windows agar alurnya bisa diuji di sistem lain.
var lacak = struct {
	audit     func() (uint32, error)
	aturAudit func(uint32) error
	tandai    func(string) error
	jejak     func([]string, time.Time) ([]sistem.JejakTulis, error)
	bekukan   func(int, string, time.Time) (int64, error)
	lanjutkan func(int, string, int64) error
	matikan   func(int, string, int64) error
	rincikan  func([]int) (map[int]sistem.RincianProses, error)
}{sistem.AuditBerkas, sistem.AturAudit, sistem.TandaiLacak, sistem.JejakUmpan, sistem.BekukanProses, sistem.LanjutkanProses, sistem.MatikanProses, sistem.RincikanProses}

var tungguJejak = 3 * time.Second // catatan audit bisa muncul sesaat setelah berkasnya berubah

const (
	pelakuBeku      = "dibekukan"
	pelakuJalan     = "masih berjalan"
	pelakuBerakhir  = "sudah berakhir"
	pelakuMati      = "dimatikan"
	pelakuLanjut    = "dilanjutkan"
	pelakuDiizinkan = "diizinkan"
)

// Pelaku adalah proses yang menurut catatan audit Windows mengubah berkas umpan.
type Pelaku struct {
	ID        int      `json:"id"`
	PID       int      `json:"pid"`
	Mulai     int64    `json:"mulai,string"` // waktu lahir proses, mencegah salah sasaran bila PID dipakai ulang
	Nama      string   `json:"nama"`
	Jalur     string   `json:"jalur"`
	Akun      string   `json:"akun"`
	Waktu     string   `json:"waktu"`
	Berkas    []string `json:"berkas"`
	SHA256    string   `json:"sha256"`
	Ukuran    int64    `json:"ukuran"`
	Hasil     string   `json:"hasil"`
	Perintah  string   `json:"perintah"`
	Induk     []string `json:"induk"`
	Windows   bool     `json:"windows"` // program bawaan Windows: tidak dikarantina atau dipercaya selamanya
	Inti      bool     `json:"inti"`    // tidak boleh dibekukan atau dimatikan
	Status    string   `json:"status"`
	Ket       string   `json:"ket"`
	Karantina string   `json:"karantina,omitempty"`
}

func (l *Layanan) berkasAlarm() string { return filepath.Join(l.dir, "ransomware.json") }

// simpanAlarm dipanggil dengan mu terkunci. Alarm harus bertahan bila aplikasi dimulai ulang, sebab
// proses yang dibekukan tetap beku dan masih menunggu keputusan pengguna.
func (l *Layanan) simpanAlarm() {
	if l.ransomware.alarm == nil {
		os.Remove(l.berkasAlarm())
		return
	}
	b, _ := json.MarshalIndent(l.ransomware.alarm, "", " ")
	if os.WriteFile(l.berkasAlarm()+".tmp", b, 0o600) == nil {
		os.Rename(l.berkasAlarm()+".tmp", l.berkasAlarm())
	}
}

func (l *Layanan) muatAlarm() {
	b, err := os.ReadFile(l.berkasAlarm())
	var a AlarmRansomware
	if err == nil && json.Unmarshal(b, &a) == nil && a.Waktu != "" {
		l.ransomware.alarm = &a
	}
}

// ubahAlarm menjalankan f pada alarm dengan ID itu, bila masih ada.
func (l *Layanan) ubahAlarm(id string, f func(a *AlarmRansomware)) {
	r := &l.ransomware
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.alarm != nil && r.alarm.ID == id {
		f(r.alarm)
		l.simpanAlarm()
	}
}

// siapkanPelacak menyalakan audit Windows untuk berkas umpan. Pengaturan semula dicatat sebelum diubah agar bisa dikembalikan.
func (l *Layanan) siapkanPelacak() error {
	kini, err := lacak.audit()
	if err == nil && kini&sistem.AuditSukses == 0 {
		if l.kfg.Ambil().AuditSemula == nil {
			err = l.kfg.Ubah(func(k *Konfigurasi) { k.AuditSemula = &kini })
		}
		if err == nil {
			err = lacak.aturAudit(kini | sistem.AuditSukses)
		}
	}
	berhasil := 0
	if err == nil {
		for _, j := range l.kfg.Ambil().Umpan {
			if e := lacak.tandai(j); e != nil {
				err = e
			} else {
				berhasil++
			}
		}
	}
	p := &l.ransomware.pelacak
	p.Lock()
	defer p.Unlock()
	p.aktif, p.galat = berhasil > 0, ""
	if err != nil {
		p.galat = err.Error()
	}
	return err
}

func (l *Layanan) lepasPelacak() error {
	p := &l.ransomware.pelacak
	p.Lock()
	p.aktif, p.galat = false, ""
	p.Unlock()
	s := l.kfg.Ambil().AuditSemula
	if s == nil {
		return nil
	}
	if err := lacak.aturAudit(*s); err != nil {
		return fmt.Errorf("kebijakan audit Windows belum dikembalikan: %w", err)
	}
	return l.kfg.Ubah(func(k *Konfigurasi) { k.AuditSemula = nil })
}

func (l *Layanan) keadaanPelacak() (bool, string) {
	p := &l.ransomware.pelacak
	p.Lock()
	defer p.Unlock()
	return p.aktif, p.galat
}

// tangkapPelaku mencari proses yang mengubah umpan sejak waktu itu dan langsung membekukannya.
// Mengembalikan pelaku yang baru ditemukan. Dipanggil dengan kerja terkunci.
func (l *Layanan) tangkapPelaku(id string, umpan []string, sejak time.Time) []Pelaku {
	jejak, err := lacak.jejak(umpan, sejak)
	if err != nil {
		l.ubahAlarm(id, func(a *AlarmRansomware) { a.Galat = err.Error() })
		return nil
	}
	slices.SortFunc(jejak, func(a, b sistem.JejakTulis) int { return a.Waktu.Compare(b.Waktu) })
	a := l.alarmRansomware()
	if a == nil {
		return nil
	}
	var baru []Pelaku
	for _, j := range jejak {
		if j.Waktu.Before(sejak) || samaJalur(j.Jalur, l.exe) {
			continue
		}
		n := filepath.Base(strings.ReplaceAll(j.Berkas, `\`, "/"))
		sama := func(p Pelaku) bool {
			w, _ := time.ParseInLocation(formatWaktu, p.Waktu, time.Local)
			// PID yang sama untuk program yang sama, kecuali prosesnya sudah berakhir jauh sebelum catatan ini
			return p.PID == j.PID && samaJalur(p.Jalur, j.Jalur) && (p.Status == pelakuBeku || p.Status == pelakuLanjut || p.Status == pelakuJalan && p.Mulai != 0 || j.Waktu.Sub(w) < 2*time.Minute)
		}
		if slices.ContainsFunc(a.Pelaku, sama) {
			continue
		}
		if i := slices.IndexFunc(baru, sama); i >= 0 {
			if !slices.Contains(baru[i].Berkas, n) {
				baru[i].Berkas = append(baru[i].Berkas, n)
			}
			continue
		}
		if len(a.Pelaku)+len(baru) >= 20 {
			break
		}
		p := Pelaku{ID: len(a.Pelaku) + len(baru) + 1, PID: j.PID, Jalur: j.Jalur, Nama: filepath.Base(strings.ReplaceAll(j.Jalur, `\`, "/")), Akun: j.Akun,
			Waktu: j.Waktu.Local().Format(formatWaktu), Berkas: []string{n}, Induk: []string{},
			Windows: sistem.MilikWindows(j.Jalur), Inti: sistem.ProsesInti(j.PID, j.Jalur)}
		switch {
		case p.PID <= 4:
			p.Nama, p.Status, p.Ket = "System", pelakuJalan, "Biasanya perubahan dari komputer lain lewat folder berbagi. Putuskan jaringan dan periksa komputer lain."
		case p.Inti:
			p.Status, p.Ket = pelakuJalan, "Proses inti Windows, tidak bisa dibekukan."
			if strings.EqualFold(p.Nama, "explorer.exe") {
				p.Ket = "File Explorer. Kemungkinan besar berkas umpan diubah atau dihapus oleh pengguna sendiri."
			}
		case l.kfg.Ambil().PantauSaja:
			pantauPelaku(&p, j.Waktu)
		default:
			mulai, err := lacak.bekukan(j.PID, j.Jalur, j.Waktu)
			p.Mulai = mulai
			switch {
			case err == nil:
				p.Status = pelakuBeku
			case errors.Is(err, sistem.ErrProsesBerakhir):
				p.Status = pelakuBerakhir
			default:
				p.Status, p.Ket = pelakuJalan, "Gagal dibekukan: "+err.Error()
			}
		}
		baru = append(baru, p)
	}
	for i := range baru {
		p := &baru[i]
		if p.PID > 4 {
			h := l.pemindai.PindaiBerkas(p.Jalur)
			p.SHA256, p.Hasil = h.SHA256, strings.TrimSpace(h.Tingkat+" "+h.Ancaman)
			if p.SHA256 == "" {
				p.SHA256, _ = mesin.HashBerkas(p.Jalur)
			}
			if st, err := os.Stat(mesin.JalurMentah(p.Jalur)); err == nil {
				p.Ukuran = st.Size()
			}
		}
		if !p.Windows && p.SHA256 != "" && slices.Contains(l.kfg.Ambil().RansomDiizinkan, p.SHA256) {
			switch {
			case p.Status == pelakuJalan && p.Mulai != 0, // dipantau saja, tidak pernah dibekukan
				p.Status == pelakuBeku && lacak.lanjutkan(p.PID, p.Jalur, p.Mulai) == nil:
				p.Status, p.Ket = pelakuDiizinkan, ""
			}
		}
		l.catat("ancaman", "[perisai ransomware] %s (PID %d) mengubah umpan %s — %s. %s", p.Jalur, p.PID, strings.Join(p.Berkas, ", "), p.Status, p.Ket)
	}
	if len(baru) > 0 {
		l.ubahAlarm(id, func(a *AlarmRansomware) { a.Pelaku = append(a.Pelaku, baru...) })
	}
	return baru
}

// lengkapiPelaku menambahkan baris perintah dan proses induk; lebih lambat, jadi setelah proses dibekukan.
func (l *Layanan) lengkapiPelaku(id string) {
	a := l.alarmRansomware()
	if a == nil {
		return
	}
	var pid []int
	for _, p := range a.Pelaku {
		if p.PID > 4 && p.Perintah == "" && p.Status != pelakuBerakhir {
			pid = append(pid, p.PID)
		}
	}
	if len(pid) == 0 {
		return
	}
	d, err := lacak.rincikan(pid)
	if err != nil {
		return
	}
	l.ubahAlarm(id, func(a *AlarmRansomware) {
		for i := range a.Pelaku {
			if x, ada := d[a.Pelaku[i].PID]; ada && a.Pelaku[i].Perintah == "" {
				a.Pelaku[i].Perintah, a.Pelaku[i].Induk = x.Perintah, x.Induk
			}
		}
	})
}

// tindakPelaku menjalankan pilihan pengguna: "matikan" (dan karantina) atau "lanjut".
func (l *Layanan) tindakPelaku(idPelaku int, aksi string) (string, error) {
	r := &l.ransomware
	r.kerja.Lock()
	defer r.kerja.Unlock()
	a := l.alarmRansomware()
	if a == nil {
		return "", errors.New("tidak ada peringatan ransomware")
	}
	i := slices.IndexFunc(a.Pelaku, func(p Pelaku) bool { return p.ID == idPelaku })
	if i < 0 {
		return "", errors.New("program itu tidak ada di peringatan ini")
	}
	p := a.Pelaku[i]
	if p.Inti {
		return "", errors.New("proses inti Windows tidak boleh dihentikan")
	}
	simpan := func() {
		l.ubahAlarm(a.ID, func(a *AlarmRansomware) {
			x := &a.Pelaku[i] // baris perintah bisa baru saja dilengkapi, jadi jangan ditimpa seluruhnya
			x.Status, x.Ket, x.Karantina = p.Status, p.Ket, p.Karantina
		})
		l.catat("info", "Perisai Ransomware: %s (PID %d) %s. %s", p.Jalur, p.PID, p.Status, p.Ket)
	}
	switch aksi {
	case "matikan":
		if p.Status == pelakuMati {
			return "", errors.New("program itu sudah dimatikan")
		}
		if p.Status != pelakuBerakhir {
			if p.Mulai == 0 {
				return "", errors.New("proses itu tidak bisa dibuka oleh aplikasi; akhiri lewat Task Manager")
			}
			if err := lacak.matikan(p.PID, p.Jalur, p.Mulai); err != nil && !errors.Is(err, sistem.ErrProsesBerakhir) {
				return "", fmt.Errorf("gagal dimatikan: %w", err)
			}
		}
		p.Status = pelakuMati
		if p.Windows {
			p.Ket = "Programnya bawaan Windows, jadi berkasnya tidak dikarantina. Pelaku sebenarnya kemungkinan skrip atau program induknya."
			simpan()
			return p.Nama + " dimatikan. " + p.Ket, nil
		}
		var it mesin.ItemKarantina
		var err error
		if it, _, err = l.karantinaSetelahMati(p.Jalur, "Dugaan ransomware", p.SHA256); err != nil {
			p.Ket = "Berkasnya gagal dikarantina: " + err.Error()
			simpan()
			return p.Nama + " dimatikan. " + p.Ket, nil
		}
		p.Karantina, p.Ket = it.ID, "Berkasnya dikarantina."
		simpan()
		return p.Nama + " dimatikan dan dikarantina.", nil
	case "lanjut":
		dipantau := p.Status == pelakuJalan && p.Mulai != 0 // Mode Pantau Saja: tidak pernah dibekukan
		if p.Status != pelakuBeku && !dipantau {
			return "", errors.New("program itu tidak sedang dibekukan")
		}
		var err error
		if !dipantau {
			err = lacak.lanjutkan(p.PID, p.Jalur, p.Mulai)
		}
		if errors.Is(err, sistem.ErrProsesBerakhir) {
			p.Status = pelakuBerakhir
			simpan()
			return p.Nama + " ternyata sudah berakhir.", nil
		}
		if err != nil {
			return "", fmt.Errorf("gagal dilanjutkan: %w", err)
		}
		p.Status, p.Ket = pelakuLanjut, "Diizinkan pengguna; tidak akan dibekukan lagi selama berkasnya tidak berubah."
		if p.Windows || p.SHA256 == "" {
			p.Ket = "Dilanjutkan sekali ini saja; program bawaan Windows bisa ditumpangi program lain."
		} else if err := l.kfg.Ubah(func(k *Konfigurasi) {
			if !slices.Contains(k.RansomDiizinkan, p.SHA256) {
				k.RansomDiizinkan = append(k.RansomDiizinkan, p.SHA256)
			}
		}); err != nil {
			p.Ket = "Izinnya gagal disimpan: " + err.Error()
		}
		simpan()
		return p.Nama + " dilanjutkan. " + p.Ket, nil
	}
	return "", errors.New("aksi tidak dikenal")
}

// masihBeku menyebut program yang menunggu keputusan pengguna.
func (a *AlarmRansomware) masihBeku() []string {
	var o []string
	for _, p := range a.Pelaku {
		if p.Status == pelakuBeku {
			o = append(o, p.Nama)
		}
	}
	return o
}
