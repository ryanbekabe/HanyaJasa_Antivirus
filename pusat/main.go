// HanyaJasa Pusat — satu dasbor untuk keadaan banyak komputer yang memakai HanyaJasa Antivirus di jaringan sendiri.
//
// Tahap ini hanya membaca: komputer melapor, dan Pusat tidak bisa menyuruh mereka melakukan apa pun.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"hanyajasa/antivirus/pusat/protokol"
)

const bantuan = `HanyaJasa Pusat

Pemakaian:
  hanyajasa-pusat jalan --alamat <IP tetap komputer ini>   jalankan server dan dasbor
       --port 47120                                        port yang didengarkan
  hanyajasa-pusat sandi                                    buat sandi dasbor baru (yang lama tidak berlaku lagi)
       --data <folder>                                     folder data (berlaku untuk keduanya)

Alamat dan port juga bisa ditulis di berkas pengaturan.json di folder data, atau di berkas lain lewat --konfig <berkas>:
  {"alamat": "192.168.1.10", "port": 47120}
Parameter perintah mengalahkan isi berkas.
`

func main() {
	perintah, arg := "", []string(nil)
	if len(os.Args) > 1 {
		perintah, arg = os.Args[1], os.Args[2:]
	}
	f := flag.NewFlagSet(perintah, flag.ExitOnError)
	f.Usage = func() { fmt.Fprint(os.Stderr, bantuan) }
	data, alamat, port := f.String("data", "", ""), f.String("alamat", "", ""), f.Int("port", 0, "")
	konfig := f.String("konfig", "", "")
	f.Parse(arg)
	var err error
	switch perintah {
	case "jalan", "sandi":
		var dir string
		if dir, err = siapkanFolder(*data); err != nil {
			break
		}
		if perintah == "sandi" {
			err = gantiSandi(dir)
		} else {
			var p pengaturan
			if p, err = bacaPengaturan(dir, *konfig, pengaturan{*alamat, *port}); err == nil {
				err = jalan(dir, p.Alamat, p.Port)
			}
		}
	default:
		fmt.Print(bantuan)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Gagal:", err)
		os.Exit(1)
	}
}

func siapkanFolder(d string) (string, error) {
	if d == "" {
		c, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		d = filepath.Join(c, "HanyaJasaPusat")
	}
	return d, os.MkdirAll(d, 0o700)
}

type pengaturan struct {
	Alamat string `json:"alamat"`
	Port   int    `json:"port"`
}

// bacaPengaturan menggabungkan berkas dengan parameter perintah. Berkas bawaan boleh tidak ada; yang disebut lewat
// --konfig harus ada.
func bacaPengaturan(dir, jalur string, parameter pengaturan) (p pengaturan, err error) {
	bawaan := jalur == ""
	if bawaan {
		jalur = filepath.Join(dir, "pengaturan.json")
	}
	b, err := os.ReadFile(jalur)
	if err == nil {
		d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")))) // Notepad bisa menambah BOM
		d.DisallowUnknownFields()                                                          // salah ketik tidak boleh diabaikan diam-diam
		if err = d.Decode(&p); err != nil {
			return p, fmt.Errorf("%s: %w", jalur, err)
		}
	} else if !bawaan || !errors.Is(err, os.ErrNotExist) {
		return p, err
	}
	p.Alamat = cmp.Or(parameter.Alamat, p.Alamat)
	p.Port = cmp.Or(parameter.Port, p.Port, 47120)
	if p.Port < 1 || p.Port > 65535 {
		return p, fmt.Errorf("port %d salah; pakai 1-65535", p.Port)
	}
	return p, nil
}

func gantiSandi(dir string) error {
	s, err := buatSandi(dir)
	if err == nil {
		fmt.Println("Sandi dasbor (hanya ditampilkan sekali, simpan di tempat aman):\n\n  " + s + "\n")
	}
	return err
}

// sertifikat membuat sertifikat sendiri saat pertama kali. Kuncinya tidak boleh berganti: sidiknya tertanam di semua
// komputer yang sudah terdaftar.
func sertifikat(dir string) (c tls.Certificate, err error) {
	jc, jk := filepath.Join(dir, "sertifikat.pem"), filepath.Join(dir, "kunci.pem")
	if c, err = tls.LoadX509KeyPair(jc, jk); err == nil || !errors.Is(err, os.ErrNotExist) {
		return c, err
	}
	for _, j := range []string{jc, filepath.Join(dir, "data.json")} {
		if _, e := os.Stat(j); e == nil {
			return c, fmt.Errorf("sertifikat atau kunci hilang dari %s; pulihkan dari cadangan", dir)
		}
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return c, err
	}
	nomor, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return c, err
	}
	p := &x509.Certificate{SerialNumber: nomor, Subject: pkix.Name{CommonName: "HanyaJasa Pusat"}, NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(20, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	b, err := x509.CreateCertificate(rand.Reader, p, p, &k.PublicKey, k)
	if err != nil {
		return c, err
	}
	kb, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return c, err
	}
	if err = tulisAman(jk, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb})); err != nil {
		return c, err
	}
	if err = tulisAman(jc, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b})); err != nil {
		return c, err
	}
	return tls.LoadX509KeyPair(jc, jk)
}

func jalan(dir, alamat string, port int) error {
	if ip := net.ParseIP(alamat); ip == nil || ip.IsUnspecified() {
		return errors.New("tulis alamat IP tetap komputer ini, dengan --alamat 192.168.1.10 atau di pengaturan.json; semua komputer akan melapor ke sana")
	}
	// Mendengarkan dulu: port yang sudah terpakai berarti Pusat lain mungkin sedang memakai data yang sama.
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return err
	}
	c, err := sertifikat(dir)
	if err != nil {
		return err
	}
	sidik := protokol.Sidik(c.Certificate[0])
	s, err := serverBaru(dir, net.JoinHostPort(alamat, strconv.Itoa(port)), sidik)
	if err != nil {
		return err
	}
	if _, err := os.Stat(jalurSandi(dir)); os.IsNotExist(err) {
		if err := gantiSandi(dir); err != nil {
			return err
		}
	}
	fmt.Printf("Dasbor: https://%s/\nSidik SHA-256 sertifikat: %s\nPeramban akan memperingatkan karena sertifikatnya dibuat sendiri; cocokkan sidiknya sebelum melanjutkan.\n", s.alamat, sidik)
	srv := &http.Server{Handler: s.rute(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{c}}, ErrorLog: log.New(diam{}, "", 0)}
	ctx, batal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer batal()
	go s.jagaKabar(ctx)
	selesai := make(chan struct{})
	go func() {
		defer close(selesai)
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if err := s.g.simpanBilaPerlu(); err != nil {
					log.Print("gagal menyimpan: ", err)
				}
			case <-ctx.Done():
				h, b := context.WithTimeout(context.Background(), 5*time.Second)
				srv.Shutdown(h)
				b()
				return
			}
		}
	}()
	if err := srv.ServeTLS(ln, "", ""); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-selesai
	return s.g.simpanBilaPerlu()
}

// diam membuang galat jabat tangan TLS; peramban yang belum menerima sertifikat membuatnya terus-menerus.
type diam struct{}

func (diam) Write(b []byte) (int, error) { return len(b), nil }
