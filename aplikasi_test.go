package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/pembaruan"
)

func kompilasi(t *testing.T, tujuan, sumber, ld string) []byte {
	t.Helper()
	if o, err := exec.Command("go", "build", "-ldflags", ld, "-o", tujuan, sumber).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, o)
	}
	b, err := os.ReadFile(tujuan)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestPembaruanAplikasi menjalankan aplikasi versi 0.0.1 sungguhan dan memperbaruinya lewat API dasbor.
func TestPembaruanAplikasi(t *testing.T) {
	if testing.Short() {
		t.Skip("mengompilasi aplikasi")
	}
	pub, prv, _ := ed25519.GenerateKey(nil)
	_, prvPalsu, _ := ed25519.GenerateKey(nil)
	var manifes, berkasZip []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/versi.json" {
			w.Write(manifes)
		} else {
			w.Write(berkasZip)
		}
	}))
	defer srv.Close()
	ld := "-X hanyajasa/antivirus/pembaruan.URL=" + srv.URL + "/versi.json -X hanyajasa/antivirus/pembaruan.KunciPublik=" +
		base64.StdEncoding.EncodeToString(pub) + " -X main.Versi="
	bangun := t.TempDir()
	lama := kompilasi(t, filepath.Join(bangun, "lama.exe"), ".", ld+"0.0.1")
	baru := kompilasi(t, filepath.Join(bangun, "baru.exe"), ".", ld+"0.0.2")
	// lolos percobaan "versi" tetapi langsung mati saat dijalankan
	src := filepath.Join(bangun, "rusak.go")
	os.WriteFile(src, []byte("package main\nimport (\"fmt\";\"os\")\nfunc main(){ if len(os.Args)>1&&os.Args[1]==\"versi\" {fmt.Println(\"HanyaJasa Antivirus 0.0.2\");return}; os.Exit(3)}\n"), 0o644)
	rusak := kompilasi(t, filepath.Join(bangun, "rusak.exe"), src, "")

	for _, k := range []struct {
		nama, versi, mau, galat string
		isi                     []byte
		kunci                   ed25519.PrivateKey
		rusakZip                bool
	}{
		{"berhasil", "0.0.2", "0.0.2", "", baru, prv, false},
		{"tanda tangan palsu", "0.0.2", "0.0.1", "tidak sah", baru, prvPalsu, false},
		{"zip diubah", "0.0.2", "0.0.1", "SHA-256", baru, prv, true},
		{"versi lebih lama ditolak", "0.0.0", "0.0.1", "", baru, prv, false},
		{"gagal menyala lalu kembali", "0.0.2", "0.0.1", "", rusak, prv, false},
	} {
		t.Run(k.nama, func(t *testing.T) {
			var z bytes.Buffer
			w := zip.NewWriter(&z)
			for _, n := range []string{"rilis/HanyaJasaAV.exe", "rilis/hjav.exe"} {
				f, _ := w.Create(n)
				f.Write(k.isi)
			}
			w.Close()
			berkasZip = z.Bytes()
			s := sha256.Sum256(berkasZip)
			if k.rusakZip {
				berkasZip = append(berkasZip, 0)
			}
			manifes, _ = pembaruan.Segel(pembaruan.Manifes{Versi: k.versi, Berkas: map[string]pembaruan.Berkas{
				runtime.GOOS + "-" + runtime.GOARCH: {URL: srv.URL + "/a.zip", SHA256: hex.EncodeToString(s[:])}}}, k.kunci)

			d := t.TempDir()
			utama, cli, data := filepath.Join(d, "HanyaJasaAV.exe"), filepath.Join(d, "hjav.exe"), filepath.Join(d, "data")
			os.WriteFile(utama, lama, 0o755)
			os.WriteFile(cli, lama, 0o755)
			os.MkdirAll(data, 0o700)
			ln, _ := net.Listen("tcp", "127.0.0.1:0")
			port := ln.Addr().(*net.TCPAddr).Port
			ln.Close()
			os.WriteFile(filepath.Join(data, "konfigurasi.json"),
				[]byte(fmt.Sprintf(`{"port":%d,"pantau_aktif":false,"perbarui_otomatis_jam":0,"perbarui_aplikasi":false}`, port)), 0o600)

			api := func(metode, u string) (map[string]any, error) {
				tok, _ := os.ReadFile(filepath.Join(data, "token.txt"))
				r, _ := http.NewRequest(metode, fmt.Sprintf("http://127.0.0.1:%d%s", port, u), strings.NewReader("{}"))
				r.Header.Set("X-Token", string(tok))
				r.Header.Set("Content-Type", "application/json")
				r.Close = true
				res, err := (&http.Client{Timeout: 5 * time.Second}).Do(r)
				if err != nil {
					return nil, err
				}
				defer res.Body.Close()
				var o map[string]any
				return o, json.NewDecoder(res.Body).Decode(&o)
			}
			tunggu := func(apa string, f func(st map[string]any) bool) map[string]any {
				t.Helper()
				var st map[string]any
				for i := 0; i < 240; i++ {
					var err error
					if st, err = api("GET", "/api/status"); err == nil && f(st) {
						return st
					}
					time.Sleep(250 * time.Millisecond)
				}
				l, _ := os.ReadFile(filepath.Join(data, "log.txt"))
				t.Fatalf("%s: tidak tercapai; status %v\nlog:\n%s", apa, st, l)
				return nil
			}
			c := exec.Command(utama, "latar")
			c.Env = append(os.Environ(), "HJAV_DATA="+data)
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			keluar := make(chan struct{})
			go func() { c.Wait(); close(keluar) }()
			mulai := time.Now()
			pid := tunggu("menyala", func(st map[string]any) bool { return st["versi"] == "0.0.1" })["pid"].(float64)
			t.Cleanup(func() {
				if st, err := api("GET", "/api/status"); err == nil {
					if p, err := os.FindProcess(int(st["pid"].(float64))); err == nil {
						p.Kill()
					}
				}
				time.Sleep(time.Second) // Windows melepas kunci berkas .exe
			})
			t.Logf("menyala dalam %v", time.Since(mulai))
			if _, err := api("POST", "/api/aplikasi/pasang"); err != nil {
				t.Fatal(err)
			}
			gantiProses := k.nama == "berhasil" || k.nama == "gagal menyala lalu kembali"
			st := tunggu("hasil", func(st map[string]any) bool {
				if gantiProses {
					return st["pid"].(float64) != pid
				}
				a := st["app"].(map[string]any)
				return a["dicek"] != nil && a["proses"] == false
			})
			t.Logf("hasil dalam %v", time.Since(mulai))
			if gantiProses {
				select {
				case <-keluar: // proses lama harus berakhir setelah penggantinya menjawab
				case <-time.After(60 * time.Second):
					c.Process.Kill()
					t.Fatal("proses lama tidak berakhir")
				}
			}
			if st["versi"] != k.mau {
				t.Fatalf("versi %v, mau %s", st["versi"], k.mau)
			}
			if g, _ := st["app"].(map[string]any)["galat"].(string); (k.galat == "") != (g == "") || !strings.Contains(g, k.galat) {
				t.Fatalf("galat %q, mau %q", g, k.galat)
			}
			mau := lama
			if k.mau == "0.0.2" {
				mau = baru
			}
			for _, j := range []string{utama, cli} {
				if b, _ := os.ReadFile(j); !bytes.Equal(b, mau) {
					t.Errorf("isi %s salah", filepath.Base(j))
				}
			}
			for i := 0; ; i++ {
				sisa, _ := filepath.Glob(filepath.Join(d, "*.lama"))
				b, _ := filepath.Glob(filepath.Join(d, "*.baru.exe"))
				if len(sisa)+len(b) == 0 {
					break
				}
				if i > 40 {
					t.Fatalf("sisa berkas: %v %v", sisa, b)
				}
				time.Sleep(250 * time.Millisecond)
			}
			if k.nama == "gagal menyala lalu kembali" {
				b, _ := os.ReadFile(filepath.Join(data, "konfigurasi.json"))
				if !strings.Contains(string(b), `"versi_gagal": "0.0.2"`) {
					t.Error("versi gagal tidak dicatat")
				}
			}
		})
	}
}

func TestLebihBaru(t *testing.T) {
	for _, k := range []struct {
		a, b string
		mau  bool
	}{{"0.1.10", "0.1.9", true}, {"0.1.9", "0.1.10", false}, {"1.0.0", "1.0.0", false}, {"1.0", "0.1.0", false}, {"x.1.2", "0.0.1", false}} {
		if pembaruan.LebihBaru(k.a, k.b) != k.mau {
			t.Errorf("LebihBaru(%s,%s)", k.a, k.b)
		}
	}
}

func TestPerluPerbarui(t *testing.T) {
	for _, x := range []struct {
		ada, ini  string
		sama, mau bool
	}{{"", "0.8.0", false, false}, {"0.7.1", "0.8.0", false, true}, {"0.8.0", "0.8.0", true, false}, {"0.8.0", "0.8.0", false, true}, {"0.9.0", "0.8.0", false, false}} {
		if perluPerbarui(x.ada, x.ini, func() bool { return x.sama }) != x.mau {
			t.Errorf("%+v", x)
		}
	}
}
