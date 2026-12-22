// Alat penerbit: membuat kunci penanda tangan dan manifes pembaruan aplikasi.
//
//	go run ./alat/manifes kunci <berkas-kunci-privat>
//	go run ./alat/manifes buat  <berkas-kunci-privat> <versi> <folder-zip> <url-dasar>   (hasil ke stdout)
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"hanyajasa/antivirus/pembaruan"
)

func main() {
	log.SetFlags(0)
	a := os.Args[1:]
	switch {
	case len(a) == 2 && a[0] == "kunci":
		pub, prv, err := ed25519.GenerateKey(nil)
		cek(err)
		f, err := os.OpenFile(a[1], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // tidak pernah menimpa
		cek(err)
		_, err = f.WriteString(base64.StdEncoding.EncodeToString(prv.Seed()) + "\n")
		cek(err)
		cek(f.Close())
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
	case len(a) == 5 && a[0] == "buat":
		b, err := os.ReadFile(a[1])
		cek(err)
		seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
		cek(err)
		if len(seed) != ed25519.SeedSize {
			log.Fatal("kunci privat salah")
		}
		m := pembaruan.Manifes{Versi: a[2], Berkas: map[string]pembaruan.Berkas{}}
		for _, arch := range []string{"amd64", "386", "arm64"} {
			n := "HanyaJasaAV-" + a[2] + "-windows-" + arch + ".zip"
			z, err := os.ReadFile(filepath.Join(a[3], n))
			cek(err)
			s := sha256.Sum256(z)
			m.Berkas["windows-"+arch] = pembaruan.Berkas{URL: strings.TrimRight(a[4], "/") + "/" + n, SHA256: hex.EncodeToString(s[:]), Ukuran: int64(len(z))}
		}
		o, err := pembaruan.Segel(m, ed25519.NewKeyFromSeed(seed))
		cek(err)
		_, err = pembaruan.Buka(o) // harus cocok dengan kunci publik di dalam aplikasi
		cek(err)
		os.Stdout.Write(o)
	default:
		log.Fatal("pakai: manifes kunci <berkas> | manifes buat <berkas-kunci> <versi> <folder-zip> <url-dasar>")
	}
}

func cek(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
