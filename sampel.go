package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"hanyajasa/antivirus/mesin"
)

// urlSampel menerima ZIP sampel, meneruskannya ke Telegram HanyaJasa, lalu menghapusnya dari server.
// Variabel agar uji bisa menggantinya lewat -ldflags -X.
var urlSampel = "https://www.hanyajasa.com/api/sampel.php"

const maksSampel = 20 << 20

// kirimSampel mengirim satu berkas dari karantina (id) atau dari jalur mana pun. Hanya dipanggil atas
// permintaan pengguna; aplikasi tidak pernah mengirim berkas sendiri. Yang ikut terkirim: isi berkas,
// nama berkas (tanpa foldernya), hasil deteksi, catatan, dan versi aplikasi.
func (l *Layanan) kirimSampel(id, jalur, catatan string) (string, error) {
	var isi []byte
	var nama, ancaman string
	var err error
	if id != "" {
		it, e := l.karantina.Cari(id)
		if e != nil {
			return "", e
		}
		nama, ancaman = it.Asal, it.Ancaman
		isi, err = l.karantina.Isi(id, maksSampel)
	} else {
		if jalur = strings.Trim(strings.TrimSpace(jalur), `"`); jalur == "" {
			return "", fmt.Errorf("jalur berkas kosong")
		}
		nama = jalur
		if isi, err = mesin.BacaBatas(jalur, maksSampel); err == nil {
			ancaman = l.pemindai.PindaiBerkas(jalur).Ancaman
		}
	}
	if err != nil {
		return "", err
	}
	nama = filepath.Base(strings.ReplaceAll(nama, `\`, "/"))
	z, err := mesin.ZipSandi(nama, isi, mesin.SandiSampel)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(isi)
	sha := hex.EncodeToString(sum[:])
	r, err := http.NewRequest("POST", urlSampel, bytes.NewReader(z))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/zip")
	r.Header.Set("User-Agent", agen())
	for k, v := range map[string]string{"X-Nama": nama, "X-Sha256": sha, "X-Ancaman": ancaman, "X-Catatan": catatan, "X-Versi": Versi} {
		if u := []rune(strings.ToValidUTF8(v, "?")); len(u) > 300 {
			v = string(u[:300])
		}
		r.Header.Set(k, url.PathEscape(v))
	}
	res, err := (&http.Client{Timeout: 3 * time.Minute}).Do(r)
	if err != nil {
		return "", fmt.Errorf("server tidak bisa dihubungi: %w", err)
	}
	defer res.Body.Close()
	var j struct {
		OK           bool
		Pesan, Galat string
	}
	json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&j)
	if res.StatusCode != 200 || !j.OK {
		if j.Galat == "" {
			j.Galat = fmt.Sprintf("server menjawab HTTP %d", res.StatusCode)
		}
		return "", errors.New(j.Galat)
	}
	l.catat("info", "Sampel dikirim ke HanyaJasa atas permintaan pengguna: %s (SHA-256 %s)", nama, sha)
	return j.Pesan, nil
}
