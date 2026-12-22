// Paket pembaruan memeriksa, mengunduh, dan memasang versi baru aplikasi.
//
// Manifes versi ditandatangani (Ed25519) di komputer penerbit. Aplikasi menolak manifes
// tanpa tanda tangan sah, sehingga server unduhan yang dibobol pun tidak bisa menyebarkan .exe palsu.
package pembaruan

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// Variabel (bukan konstanta) agar uji otomatis bisa menggantinya lewat -ldflags -X.
var (
	// URL lokasi manifes versi terbaru.
	URL = "https://www.hanyajasa.com/unduh/antivirus/versi.json"
	// KunciPublik penerbit (base64). Kunci privatnya hanya ada di komputer penerbit.
	KunciPublik = "ruDVcPIsb1WkxG3nDcQyzv0Vt0IVWzVG/iYHB60YP2I="
)

const maksUnduh = 64 << 20

// Berkas adalah satu ZIP rilis.
type Berkas struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Ukuran int64  `json:"ukuran"`
}

// Manifes menjelaskan versi terbaru.
type Manifes struct {
	Versi  string            `json:"versi"`
	Berkas map[string]Berkas `json:"berkas"` // "windows-amd64" -> ZIP
}

type amplop struct {
	Data []byte `json:"data"`
	Ttd  []byte `json:"ttd"`
}

// Segel menandatangani manifes.
func Segel(m Manifes, privat ed25519.PrivateKey) ([]byte, error) {
	d, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return json.Marshal(amplop{Data: d, Ttd: ed25519.Sign(privat, d)})
}

// Buka memeriksa tanda tangan lalu membaca manifes.
func Buka(b []byte) (Manifes, error) {
	var a amplop
	var m Manifes
	pub, err := base64.StdEncoding.DecodeString(KunciPublik)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return m, fmt.Errorf("kunci publik salah")
	}
	if err := json.Unmarshal(b, &a); err != nil {
		return m, fmt.Errorf("manifes rusak: %w", err)
	}
	if !ed25519.Verify(pub, a.Data, a.Ttd) {
		return m, fmt.Errorf("tanda tangan manifes tidak sah")
	}
	if err := json.Unmarshal(a.Data, &m); err != nil {
		return m, fmt.Errorf("manifes rusak: %w", err)
	}
	if _, ok := urai(m.Versi); !ok {
		return m, fmt.Errorf("versi salah: %q", m.Versi)
	}
	return m, nil
}

func urai(v string) (o [3]int, ok bool) {
	b := strings.Split(v, ".")
	if len(b) != 3 {
		return o, false
	}
	for i, x := range b {
		n, err := strconv.Atoi(x)
		if err != nil || n < 0 {
			return o, false
		}
		o[i] = n
	}
	return o, true
}

// LebihBaru bernilai benar bila versi a lebih baru daripada b (format X.Y.Z).
func LebihBaru(a, b string) bool {
	x, ok1 := urai(a)
	y, ok2 := urai(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func ambil(ctx context.Context, url, ua string, maks int64) ([]byte, error) {
	ctx, batal := context.WithTimeout(ctx, 5*time.Minute)
	defer batal()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ua)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maks+1))
	if err == nil && int64(len(b)) > maks {
		err = fmt.Errorf("unduhan terlalu besar")
	}
	return b, err
}

// Cek mengunduh manifes versi terbaru dan memeriksa tanda tangannya.
func Cek(ctx context.Context, ua string) (Manifes, error) {
	b, err := ambil(ctx, URL, ua, 1<<20)
	if err != nil {
		return Manifes{}, err
	}
	return Buka(b)
}

// Unduh mengambil ZIP untuk platform ini, memeriksa SHA-256, dan mengembalikan isi .exe di dalamnya
// (nama berkas huruf kecil -> isi).
func Unduh(ctx context.Context, m Manifes, platform, ua string) (map[string][]byte, error) {
	f, ok := m.Berkas[platform]
	if !ok {
		return nil, fmt.Errorf("versi %s tidak tersedia untuk %s", m.Versi, platform)
	}
	b, err := ambil(ctx, f.URL, ua, maksUnduh)
	if err != nil {
		return nil, err
	}
	s := sha256.Sum256(b)
	if !strings.EqualFold(hex.EncodeToString(s[:]), f.SHA256) {
		return nil, fmt.Errorf("SHA-256 unduhan tidak cocok")
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, e := range zr.File {
		n := strings.ToLower(path.Base(e.Name))
		if e.FileInfo().IsDir() || !strings.HasSuffix(n, ".exe") {
			continue
		}
		r, err := e.Open()
		if err != nil {
			return nil, err
		}
		isi, err := io.ReadAll(io.LimitReader(r, maksUnduh+1))
		r.Close()
		if err != nil {
			return nil, err
		}
		if len(isi) > maksUnduh {
			return nil, fmt.Errorf("%s terlalu besar", n)
		}
		out[n] = isi
	}
	return out, nil
}
