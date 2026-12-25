package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hanyajasa/antivirus/pusat/protokol"
)

const (
	maksKomputer = 500
	maksKejadian = 5000
	maksCatatan  = 5000
	umurKejadian = 90 * 24 * time.Hour
	batasLuring  = 5 * protokol.JedaLapor
	batasHilang  = 7 * 24 * time.Hour
	batasTanda   = 72 // jam
)

type Komputer struct {
	ID        string                      `json:"id"`
	Token     string                      `json:"token"` // hash
	Terdaftar time.Time                   `json:"terdaftar"`
	Terakhir  time.Time                   `json:"terakhir"` // jam server; nol = belum pernah melapor
	Alamat    string                      `json:"alamat"`
	Lapor     protokol.Laporan            `json:"lapor"`
	Kondisi   map[string]*KondisiTercatat `json:"kondisi,omitempty"`
}

// KejadianPusat memakai nama komputer saat itu, supaya tetap terbaca setelah komputernya dihapus.
type KejadianPusat struct {
	protokol.Kejadian
	Komputer string    `json:"komputer"`
	NamaKomp string    `json:"nama_komputer"`
	Diterima time.Time `json:"diterima"`
	Selesai  bool      `json:"selesai"`
	Kabar    time.Time `json:"kabar"` // terkirim ke Telegram; nol = belum
}

type KodeDaftar struct {
	ID       string    `json:"id"`
	Hash     string    `json:"hash"`
	Sisa     int       `json:"sisa"`
	Berakhir time.Time `json:"berakhir"`
}

type Catatan struct {
	Waktu time.Time `json:"waktu"`
	Dari  string    `json:"dari"`
	Pesan string    `json:"pesan"`
}

type isiData struct {
	Komputer map[string]*Komputer `json:"komputer"`
	Kejadian []*KejadianPusat     `json:"kejadian"`
	Kode     []*KodeDaftar        `json:"kode"`
	Catatan  []Catatan            `json:"catatan"`
}

type gudang struct {
	mu    sync.Mutex
	jalur string
	isi   isiData
	kotor bool
}

// tulisAman mengganti berkas sekaligus: listrik padam di tengah penulisan tidak merusak isi lama.
func tulisAman(jalur string, b []byte) error {
	// Selalu berkas baru: tautan jebakan bernama sama tidak boleh diikuti, sebab yang menulis kadang root.
	os.Remove(jalur + ".tmp")
	f, err := os.OpenFile(jalur+".tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = samakanPemilik(jalur + ".tmp")
	}
	if err != nil {
		return err
	}
	return os.Rename(jalur+".tmp", jalur)
}

func bukaGudang(dir string) (*gudang, error) {
	g := &gudang{jalur: filepath.Join(dir, "data.json")}
	b, err := os.ReadFile(g.jalur)
	if err == nil {
		if err := json.Unmarshal(b, &g.isi); err != nil { // jangan ditimpa: mungkin masih bisa diselamatkan
			return nil, fmt.Errorf("%s rusak: %w", g.jalur, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if g.isi.Komputer == nil {
		g.isi.Komputer = map[string]*Komputer{}
	}
	return g, nil
}

func (g *gudang) simpanKunci() error {
	b, err := json.Marshal(g.isi)
	if err == nil {
		err = tulisAman(g.jalur, b)
	}
	g.kotor = err != nil
	return err
}

// simpanBilaPerlu menulis laporan rutin secara berkala; yang penting sudah ditulis saat terjadi.
func (g *gudang) simpanBilaPerlu() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.kotor {
		return nil
	}
	return g.simpanKunci()
}

func (g *gudang) catatKunci(kini time.Time, dari, format string, a ...any) {
	g.isi.Catatan = append(g.isi.Catatan, Catatan{kini, dari, fmt.Sprintf(format, a...)})
	if n := len(g.isi.Catatan); n > maksCatatan {
		g.isi.Catatan = slices.Clone(g.isi.Catatan[n-maksCatatan:])
	}
	g.kotor = true
}

func (g *gudang) catat(dari, format string, a ...any) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.catatKunci(time.Now(), dari, format, a...)
	return g.simpanKunci()
}

func (g *gudang) buangKodeUsang(kini time.Time) {
	g.isi.Kode = slices.DeleteFunc(g.isi.Kode, func(k *KodeDaftar) bool { return k.Sisa < 1 || !kini.Before(k.Berakhir) })
}

// buatKode mengembalikan rahasianya; yang disimpan hanya hash-nya.
func (g *gudang) buatKode(dari string, jumlah, jam int) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	kini, r := time.Now(), acak(16)
	g.buangKodeUsang(kini)
	k := &KodeDaftar{ID: acak(4), Hash: hash(r), Sisa: jumlah, Berakhir: kini.Add(time.Duration(jam) * time.Hour)}
	g.isi.Kode = append(g.isi.Kode, k)
	g.catatKunci(kini, dari, "Kode pendaftaran %s dibuat untuk %d komputer, berlaku %d jam", k.ID, jumlah, jam)
	return r, g.simpanKunci()
}

func (g *gudang) batalkanKode(dari, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := len(g.isi.Kode)
	g.isi.Kode = slices.DeleteFunc(g.isi.Kode, func(k *KodeDaftar) bool { return k.ID == id })
	if len(g.isi.Kode) == n {
		return errTidakAda
	}
	g.catatKunci(time.Now(), dari, "Kode pendaftaran %s dibatalkan", id)
	return g.simpanKunci()
}

var (
	errTidakAda = errors.New("tidak ditemukan")
	errKode     = errors.New("kode pendaftaran sudah terpakai, dibatalkan, atau berakhir")
	errPenuh    = fmt.Errorf("sudah ada %d komputer", maksKomputer)
)

func (g *gudang) daftarkan(d protokol.Daftar, ip string) (t protokol.Terdaftar, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	kini, h := time.Now(), hash(d.Rahasia)
	g.buangKodeUsang(kini)
	i := slices.IndexFunc(g.isi.Kode, func(k *KodeDaftar) bool { return sama(k.Hash, h) })
	if i < 0 {
		return t, errKode
	}
	if len(g.isi.Komputer) >= maksKomputer {
		return t, errPenuh
	}
	kode := g.isi.Kode[i]
	t = protokol.Terdaftar{ID: acak(8), Token: acak(32)}
	k := &Komputer{ID: t.ID, Token: hash(t.Token), Terdaftar: kini, Alamat: ip}
	k.Lapor.Nama = namaKomputer(d.Nama)
	kode.Sisa--
	g.isi.Komputer[t.ID] = k
	g.catatKunci(kini, ip, "Komputer %s didaftarkan dengan kode %s", k.Lapor.Nama, kode.ID)
	return t, g.simpanKunci()
}

func namaKomputer(s string) string {
	if s = protokol.Rapi(s, 64); s == "" {
		return "(tanpa nama)"
	}
	return s
}

func (g *gudang) kenal(id, token string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	k := g.isi.Komputer[id]
	return k != nil && sama(k.Token, hash(token))
}

func antara(n, bawah, atas int) int { return max(bawah, min(n, atas)) }

// terima menyimpan satu laporan. Isinya dianggap tidak tepercaya: komputer yang terinfeksi bisa mengirim apa saja.
func (g *gudang) terima(id string, l protokol.Laporan, ip string) (protokol.Tanda, error) {
	tanda := protokol.Tanda{Diterima: []string{}}
	kini := time.Now()
	kejadian := l.Kejadian
	l.Kejadian = nil
	l.Nama, l.OS, l.Versi = namaKomputer(l.Nama), protokol.Rapi(l.OS, 80), protokol.Rapi(l.Versi, 20)
	l.WindowsMati = l.WindowsMati[:min(len(l.WindowsMati), 8)]
	for i, w := range l.WindowsMati {
		l.WindowsMati[i] = protokol.Rapi(w, 40)
	}
	l.UsiaTandaJam = antara(l.UsiaTandaJam, -1, 1<<20)
	for _, n := range []*int{&l.Tanda, &l.Karantina, &l.AlarmLAN, &l.VirusMenunggu} {
		*n = antara(*n, 0, 1<<30)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	k := g.isi.Komputer[id]
	if k == nil {
		return tanda, errTidakAda
	}
	k.Lapor, k.Terakhir, k.Alamat, g.kotor = l, kini, ip, true
	for _, e := range kejadian[:min(len(kejadian), protokol.MaksKejadian)] {
		if len(e.ID) == 0 || len(e.ID) > 64 {
			continue
		}
		tanda.Diterima = append(tanda.Diterima, e.ID)
		e.Sumber, e.Tingkat, e.Tindakan = protokol.Rapi(e.Sumber, 40), protokol.Rapi(e.Tingkat, 20), protokol.Rapi(e.Tindakan, 60)
		e.Nama, e.Kali = protokol.NamaAncaman(e.Nama), antara(e.Kali, 1, 1<<30)
		if e.Waktu.After(kini) || kini.Sub(e.Waktu) > umurKejadian { // jam komputernya salah
			e.Waktu = kini
		}
		i := slices.IndexFunc(g.isi.Kejadian, func(x *KejadianPusat) bool { return x.Komputer == id && x.ID == e.ID })
		if i < 0 {
			g.isi.Kejadian = append(g.isi.Kejadian, &KejadianPusat{Kejadian: e, Komputer: id, NamaKomp: l.Nama, Diterima: kini})
			continue
		}
		if x := g.isi.Kejadian[i]; x.Kali != e.Kali || x.Tindakan != e.Tindakan { // terulang lagi: perlu dilihat lagi
			if x.Tindakan != e.Tindakan {
				x.Kabar = time.Time{}
			}
			x.Kejadian, x.Diterima, x.Selesai = e, kini, false
		}
	}
	if len(tanda.Diterima) == 0 {
		return tanda, nil
	}
	g.rapikanKejadian(kini)
	return tanda, g.simpanKunci() // tanda terima baru dikirim setelah tersimpan
}

// rapikanKejadian membuang yang lama. Bila penuh, yang sudah selesai dibuang lebih dulu, lalu yang terlama milik
// komputer dengan kejadian terbanyak: satu komputer yang ribut tidak bisa menghapus peringatan komputer lain.
func (g *gudang) rapikanKejadian(kini time.Time) {
	d := slices.DeleteFunc(g.isi.Kejadian, func(e *KejadianPusat) bool { return kini.Sub(e.Diterima) > umurKejadian })
	lebih := len(d) - maksKejadian
	d = slices.DeleteFunc(d, func(e *KejadianPusat) bool {
		if lebih <= 0 || !e.Selesai {
			return false
		}
		lebih--
		return true
	})
	for len(d) > maksKejadian {
		n := map[string]int{}
		ribut := d[0].Komputer
		for _, e := range d {
			if n[e.Komputer]++; n[e.Komputer] > n[ribut] {
				ribut = e.Komputer
			}
		}
		i := slices.IndexFunc(d, func(e *KejadianPusat) bool { return e.Komputer == ribut })
		d = slices.Delete(d, i, i+1)
	}
	g.isi.Kejadian = d
}

func (g *gudang) hapusKomputer(dari, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	k := g.isi.Komputer[id]
	if k == nil {
		return errTidakAda
	}
	delete(g.isi.Komputer, id)
	g.catatKunci(time.Now(), dari, "Komputer %s dihapus dari daftar", k.Lapor.Nama)
	return g.simpanKunci()
}

// selesaikan menandai kejadian sudah diperiksa di Pusat. Tidak mengubah apa pun di komputernya.
func (g *gudang) selesaikan(dari, komputer, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, e := range g.isi.Kejadian {
		if e.Komputer == komputer && e.ID == id {
			if e.Selesai {
				return nil
			}
			e.Selesai = true
			g.catatKunci(time.Now(), dari, "Kejadian %s di %s ditandai sudah diperiksa", e.Nama, e.NamaKomp)
			return g.simpanKunci()
		}
	}
	return errTidakAda
}

type tampilKomputer struct {
	ID       string           `json:"id"`
	Alamat   string           `json:"alamat"`
	Terakhir time.Time        `json:"terakhir"`
	Daring   bool             `json:"daring"`
	Gawat    bool             `json:"gawat"`
	Alasan   []string         `json:"alasan"`
	Lapor    protokol.Laporan `json:"lapor"`
}

type tampilan struct {
	Waktu    time.Time        `json:"waktu"`
	Komputer []tampilKomputer `json:"komputer"`
	Kejadian []*KejadianPusat `json:"kejadian"`
	Kode     []KodeDaftar     `json:"kode"`
	Catatan  []Catatan        `json:"catatan"`
	Telegram tampilTelegram   `json:"telegram"`
}

// nilai menentukan alasan sebuah komputer perlu diperhatikan.
func nilai(k *Komputer, belum int, kini time.Time) (alasan []string, gawat bool) {
	alasan = []string{}
	tambah := func(syarat bool, ket string, a ...any) {
		if syarat {
			alasan = append(alasan, fmt.Sprintf(ket, a...))
		}
	}
	if k.Terakhir.IsZero() {
		tambah(kini.Sub(k.Terdaftar) > batasLuring, "Belum pernah melapor")
		return alasan, false
	}
	l := k.Lapor
	tambah(l.AlarmRansomware, "Kemungkinan ransomware")
	tambah(l.VirusMenunggu > 0, "%d program terdeteksi menunggu keputusan", l.VirusMenunggu)
	tambah(l.AlarmLAN > 0, "%d peringatan jaringan LAN", l.AlarmLAN)
	tambah(belum > 0, "%d ancaman belum diperiksa", belum)
	gawat = len(alasan) > 0
	for _, x := range kondisiKomputer(k, kini) {
		alasan = append(alasan, x.ket)
	}
	// Hanya di dasbor: keduanya bawaannya mati, jadi tidak dikabarkan lewat Telegram.
	tambah(!l.Web, "Perlindungan Web mati")
	tambah(!l.IP, "Blokir IP mati")
	return alasan, gawat
}

func (g *gudang) tampilkan(kini time.Time) tampilan {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.buangKodeUsang(kini)
	t := tampilan{Waktu: kini, Komputer: []tampilKomputer{}, Kejadian: []*KejadianPusat{}, Kode: []KodeDaftar{}, Catatan: []Catatan{}}
	belum := map[string]int{}
	for i := len(g.isi.Kejadian) - 1; i >= 0; i-- {
		e := *g.isi.Kejadian[i]
		if !e.Selesai {
			belum[e.Komputer]++
		}
		if len(t.Kejadian) < 300 {
			t.Kejadian = append(t.Kejadian, &e)
		}
	}
	for _, k := range g.isi.Komputer {
		x := tampilKomputer{ID: k.ID, Alamat: k.Alamat, Terakhir: k.Terakhir, Daring: kini.Sub(k.Terakhir) <= batasLuring, Lapor: k.Lapor}
		x.Alasan, x.Gawat = nilai(k, belum[k.ID], kini)
		t.Komputer = append(t.Komputer, x)
	}
	urut := func(k tampilKomputer) int {
		switch {
		case k.Gawat:
			return 0
		case len(k.Alasan) > 0:
			return 1
		}
		return 2
	}
	slices.SortFunc(t.Komputer, func(a, b tampilKomputer) int {
		if c := urut(a) - urut(b); c != 0 {
			return c
		}
		if c := strings.Compare(strings.ToLower(a.Lapor.Nama), strings.ToLower(b.Lapor.Nama)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	for _, k := range g.isi.Kode {
		x := *k
		x.Hash = ""
		t.Kode = append(t.Kode, x)
	}
	for i := len(g.isi.Catatan) - 1; i >= 0 && len(t.Catatan) < 100; i-- {
		t.Catatan = append(t.Catatan, g.isi.Catatan[i])
	}
	return t
}
