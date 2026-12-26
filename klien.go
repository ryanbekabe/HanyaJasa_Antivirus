package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"hanyajasa/antivirus/sistem"
)

// klien berbicara dengan HanyaJasa Antivirus yang sedang berjalan lewat API dasbornya.
type klien struct {
	port  int
	token string
	dir   string // terisi bila yang dihubungi service: alamatnya dibaca ulang karena bisa berubah
	sesi  string // sesi admin yang sudah disahkan proses ini
}

type statusKlien struct {
	Tanda      int          `json:"tanda"`
	Pembaruan  string       `json:"pembaruan"`
	Versi      string       `json:"versi"`
	PID        int          `json:"pid"`
	Exe        string       `json:"exe"`
	PantauSaja bool         `json:"pantau_saja"`
	Pusat      *tampilPusat `json:"pusat"`
}

func klienDari(dir string) (*klien, error) {
	if modeService {
		c := &klien{dir: sistem.FolderService()}
		c.segarkan()
		return c, nil
	}
	k, err := bukaKonfigurasi(dir)
	if err != nil {
		return nil, fmt.Errorf("konfigurasi rusak: %w", err)
	}
	return &klien{port: k.Ambil().Port, token: tokenDasbor(dir)}, nil
}

func (c *klien) segarkan() {
	if a, err := bacaAkses(c.dir); err == nil {
		c.port, c.token = a.Port, a.Token
	}
}

// kunciUntuk memilih token. Perintah pengubah dari proses berhak admin memakai sesi yang disahkannya sendiri. Sesi
// tidak dikirim bila service tidak berjalan, sebab portnya bisa sedang ditempati program lain.
func (c *klien) kunciUntuk(metode string) string {
	if c.dir == "" {
		return c.token
	}
	c.segarkan()
	if metode == "GET" || !sistem.Admin() {
		return c.token
	}
	if k, _ := sistem.KeadaanService(); k != sistem.SvcBerjalan {
		return c.token
	}
	if c.sesi == "" {
		if t := acakHeks(); izinkanSesi(c.dir, sidik(t)) == nil {
			c.sesi = t
		}
	}
	if c.sesi == "" {
		return c.token
	}
	return c.sesi
}

func (c *klien) panggil(metode, u string, isi, hasil any) error {
	token := c.kunciUntuk(metode)
	b, _ := json.Marshal(isi)
	r, err := http.NewRequest(metode, "http://127.0.0.1:"+strconv.Itoa(c.port)+u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	r.Header.Set("X-Token", token)
	r.Header.Set("Content-Type", "application/json")
	r.Close = true
	// Proxy sistem diabaikan: alamatnya selalu komputer ini.
	res, err := (&http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}).Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		var g struct{ Galat string }
		json.NewDecoder(res.Body).Decode(&g)
		return fmt.Errorf("HTTP %d %s", res.StatusCode, g.Galat)
	}
	if hasil == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(hasil)
}

func (c *klien) status() (s statusKlien, err error) {
	return s, c.panggil("GET", "/api/status", nil, &s)
}

// tunggu menanti sampai aplikasi yang berjalan memenuhi syarat.
func (c *klien) tunggu(lama time.Duration, cocok func(statusKlien) bool) bool {
	for batas := time.Now().Add(lama); time.Now().Before(batas); time.Sleep(300 * time.Millisecond) {
		if s, err := c.status(); err == nil && cocok(s) {
			return true
		}
	}
	return false
}

func apaSaja(statusKlien) bool { return true }
