package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

func acak(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func sama(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// pbkdf2 (RFC 8018) dengan HMAC-SHA256, keluaran 32 byte = satu blok.
func pbkdf2(sandi, garam []byte, putaran int) []byte {
	m := hmac.New(sha256.New, sandi)
	m.Write(garam)
	m.Write(binary.BigEndian.AppendUint32(nil, 1))
	u := m.Sum(nil)
	o := append([]byte{}, u...)
	for i := 1; i < putaran; i++ {
		m.Reset()
		m.Write(u)
		u = m.Sum(u[:0])
		subtle.XORBytes(o, o, u)
	}
	return o
}

var putaranSandi = 600_000

type simpananSandi struct {
	Garam   string `json:"garam"`
	Putaran int    `json:"putaran"`
	Hash    string `json:"hash"`
}

func jalurSandi(dir string) string { return filepath.Join(dir, "sandi.json") }

// buatSandi mengganti sandi dasbor dengan yang acak. Sandi pilihan sendiri sengaja tidak ditawarkan: dasbor ini terbuka
// untuk seluruh jaringan lokal, dan sandi acak tidak bisa ditebak.
func buatSandi(dir string) (string, error) {
	const huruf = "abcdefghjkmnpqrstuvwxyz23456789" // tanpa yang mirip: i l o 0 1
	var s []byte
	for b := make([]byte, 1); len(s) < 23; {
		if len(s)%6 == 5 {
			s = append(s, '-')
			continue
		}
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		if n := int(b[0]); n < 256/len(huruf)*len(huruf) {
			s = append(s, huruf[n%len(huruf)])
		}
	}
	garam := acak(16)
	b, _ := json.Marshal(simpananSandi{garam, putaranSandi, hex.EncodeToString(pbkdf2(s, []byte(garam), putaranSandi))})
	return string(s), tulisAman(jalurSandi(dir), b)
}

func cocokSandi(dir, sandi string) bool {
	var p simpananSandi
	b, err := os.ReadFile(jalurSandi(dir))
	if err != nil || json.Unmarshal(b, &p) != nil || p.Putaran < 1 || len(p.Hash) != 64 {
		return false
	}
	return sama(hex.EncodeToString(pbkdf2([]byte(sandi), []byte(p.Garam), p.Putaran)), p.Hash)
}

const (
	umurSesi    = 8 * time.Hour
	maksGagal   = 5
	lamaDitahan = 15 * time.Minute
)

type gagalMasuk struct {
	kali   int
	hingga time.Time
}

// penjagaMasuk menyimpan sesi dasbor dan menahan alamat yang berulang kali salah sandi.
type penjagaMasuk struct {
	mu    sync.Mutex
	sesi  map[string]time.Time // hash token -> berakhir
	gagal map[string]gagalMasuk
	kerja sync.Mutex // satu perhitungan sandi dalam satu waktu, supaya CPU tidak bisa dihabiskan
}

// izinkan mencatat satu percobaan dari alamat itu, atau menolaknya. Dihitung sebelum sandinya diperiksa supaya
// percobaan yang datang bersamaan tidak lolos dari batas.
func (p *penjagaMasuk) izinkan(ip string, kini time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for a, g := range p.gagal {
		if kini.After(g.hingga) {
			delete(p.gagal, a)
		}
	}
	g := p.gagal[ip]
	if g.kali >= maksGagal || (g.kali == 0 && len(p.gagal) >= 10000) {
		return false
	}
	p.gagal[ip] = gagalMasuk{g.kali + 1, kini.Add(lamaDitahan)}
	return true
}

func (p *penjagaMasuk) buka(ip string, kini time.Time) string {
	t := acak(32)
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.gagal, ip)
	for s, h := range p.sesi {
		if kini.After(h) {
			delete(p.sesi, s)
		}
	}
	p.sesi[hash(t)] = kini.Add(umurSesi)
	return t
}

func (p *penjagaMasuk) sah(token string, kini time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	h, ada := p.sesi[hash(token)]
	return ada && kini.Before(h)
}

func (p *penjagaMasuk) tutup(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.sesi, hash(token))
}
