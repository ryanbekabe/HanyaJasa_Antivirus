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

// Versi diisi saat dibangun untuk rilis: -ldflags "-X main.Versi=X.Y.Z".
var Versi = "pengembangan"

const bantuan = `HanyaJasa Pusat

Pemakaian (Windows: Command Prompt sebagai Administrator; Linux: awali dengan sudo):
  hanyajasa-pusat pasang --alamat <IP tetap komputer ini>  pasang supaya menyala sendiri bersama komputer
       --jaringan 192.168.1.0/24,192.168.2.0/24            Windows: jaringan yang boleh menghubungi (bawaan: jaringan yang sama)
  hanyajasa-pusat status                                   periksa layanan yang terpasang
  hanyajasa-pusat sandi                                    buat sandi dasbor baru (yang lama tidak berlaku lagi)
  hanyajasa-pusat copot                                    copot layanan; datanya disimpan
  hanyajasa-pusat jalan --alamat <IP>                      jalankan tanpa dipasang, selama jendela ini terbuka
  hanyajasa-pusat versi

Pilihan:
  --port 47120       port yang didengarkan
  --konfig <berkas>  berkas pengaturan (bawaan: pengaturan.json di folder data)
  --data <folder>    folder data; untuk pasang: data lama yang dipindahkan

Isi berkas pengaturan, dikalahkan parameter perintah:
  {"alamat": "192.168.1.10", "port": 47120}
`

func main() {
	perintah, arg := "", []string(nil)
	if len(os.Args) > 1 {
		perintah, arg = os.Args[1], os.Args[2:]
	}
	f := flag.NewFlagSet(perintah, flag.ExitOnError)
	f.Usage = func() { fmt.Fprint(os.Stderr, bantuan) }
	var q pengaturan
	f.StringVar(&q.Alamat, "alamat", "", "")
	f.IntVar(&q.Port, "port", 0, "")
	f.StringVar(&q.Jaringan, "jaringan", "", "")
	data, konfig := f.String("data", "", ""), f.String("konfig", "", "")
	f.Parse(arg)
	var err error
	switch perintah {
	case "pasang":
		err = pasang(*data, *konfig, q)
	case "copot":
		err = copot()
	case "status":
		err = status()
	case "versi":
		fmt.Println("HanyaJasa Pusat", Versi)
	case "sandi":
		var dir string
		if dir, err = siapkanFolder(*data); err == nil {
			err = gantiSandi(dir)
		}
	case "jalan":
		err = jalanManual(*data, *konfig, q)
	case "layanan": // dipanggil Windows atau systemd
		err = jalankanLayanan(func(berhenti <-chan struct{}) error {
			d := folderLayanan()
			p, err := bacaPengaturan(d, "", pengaturan{})
			if err != nil {
				return err
			}
			if !ada(jalurSandi(d)) { // jangan dibuat di sini: sandinya akan tertulis di log
				return errors.New("sandi dasbor belum ada; jalankan: hanyajasa-pusat sandi")
			}
			ctx, batal := context.WithCancel(context.Background())
			defer batal()
			go func() {
				select {
				case <-berhenti: // nil di Linux: systemd memakai SIGTERM
					batal()
				case <-ctx.Done():
				}
			}()
			return jalan(ctx, d, p)
		})
	default:
		fmt.Print(bantuan)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Gagal:", err)
		os.Exit(1)
	}
}

func jalanManual(data, konfig string, q pengaturan) error {
	dir, err := siapkanFolder(data)
	if err != nil {
		return err
	}
	p, err := bacaPengaturan(dir, konfig, q)
	if err != nil {
		return err
	}
	if err := p.periksaAlamat(); err != nil {
		return err
	}
	if !ada(jalurSandi(dir)) {
		if err := gantiSandi(dir); err != nil {
			return err
		}
	}
	return jalan(context.Background(), dir, p)
}

func folderPribadi() (string, error) {
	c, err := os.UserConfigDir()
	return filepath.Join(c, "HanyaJasaPusat"), err
}

// siapkanFolder memilih folder data: yang disebut, milik layanan yang terpasang, atau milik pengguna ini.
func siapkanFolder(d string) (string, error) {
	if d == "" && layananAda() {
		if !berhakAdmin() {
			return "", errAdmin
		}
		return folderLayanan(), nil
	}
	if d == "" {
		var err error
		if d, err = folderPribadi(); err != nil {
			return "", err
		}
	}
	return d, os.MkdirAll(d, 0o700)
}

type pengaturan struct {
	Alamat   string `json:"alamat"`
	Port     int    `json:"port"`
	Jaringan string `json:"jaringan,omitempty"`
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
	p.Jaringan = cmp.Or(parameter.Jaringan, p.Jaringan)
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

func jalan(ctx context.Context, dir string, p pengaturan) error {
	if err := p.periksaAlamat(); err != nil {
		return err
	}
	alamat, port := p.Alamat, p.Port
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
	fmt.Printf("Dasbor: https://%s/\nSidik SHA-256 sertifikat: %s\nPeramban akan memperingatkan karena sertifikatnya dibuat sendiri; cocokkan sidiknya sebelum melanjutkan.\n", s.alamat, sidik)
	srv := &http.Server{Handler: s.rute(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{c}}, ErrorLog: log.New(diam{}, "", 0)}
	ctx, batal := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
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
