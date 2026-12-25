package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// klien berbicara dengan HanyaJasa Antivirus yang sedang berjalan lewat API dasbornya.
type klien struct {
	port  int
	token string
}

type statusKlien struct {
	Versi      string `json:"versi"`
	PID        int    `json:"pid"`
	Exe        string `json:"exe"`
	PantauSaja bool   `json:"pantau_saja"`
}

func klienDari(dir string) (*klien, error) {
	k, err := bukaKonfigurasi(dir)
	if err != nil {
		return nil, fmt.Errorf("konfigurasi rusak: %w", err)
	}
	return &klien{k.Ambil().Port, tokenDasbor(dir)}, nil
}

func (c *klien) panggil(metode, u string, isi, hasil any) error {
	b, _ := json.Marshal(isi)
	r, err := http.NewRequest(metode, "http://127.0.0.1:"+strconv.Itoa(c.port)+u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	r.Header.Set("X-Token", c.token)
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
