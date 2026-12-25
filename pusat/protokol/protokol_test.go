package protokol

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKode(t *testing.T) {
	k := Kode{Alamat: "192.168.1.10:47120", Sidik: strings.Repeat("ab", 32), Rahasia: strings.Repeat("0f", 16)}
	s := k.String()
	if b, err := BacaKode("  " + s[:30] + "\r\n" + s[30:] + " "); err != nil || b != k {
		t.Fatalf("%+v %v", b, err)
	}
	for _, x := range []string{"", s[1:], s[:len(s)-1], strings.Replace(s, s[20:21], map[bool]string{true: "B", false: "A"}[s[20] == 'A'], 1), "HJP1-", "HJP1-AAAA"} {
		if _, err := BacaKode(x); err == nil {
			t.Errorf("kode rusak diterima: %q", x)
		}
	}
	k.Alamat = "tanpa-port"
	if _, err := BacaKode(k.String()); err == nil {
		t.Error("alamat tanpa port diterima")
	}
}

func TestNamaAncaman(t *testing.T) {
	for a, b := range map[string]string{
		"Heur.EkstensiGanda": "Heur.EkstensiGanda",
		"Heur.EkstensiGanda (di dalam ZIP: Data Budi.pdf.exe)": "Heur.EkstensiGanda",
		"Saya.data Budi": "Saya", "Saya.Budi": "Saya", `C:\Budi\x.exe`: "Lainnya", "": "Lainnya", "<b>": "Lainnya",
	} {
		if h := NamaAncaman(a); h != b {
			t.Errorf("%q menjadi %q, seharusnya %q", a, h, b)
		}
	}
}

func TestSidikDicocokkan(t *testing.T) {
	s := httptest.NewUnstartedServer(nil)
	s.StartTLS()
	defer s.Close()
	benar := Sidik(s.Certificate().Raw)
	r, err := Klien(benar).Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	for _, salah := range []string{"", strings.Repeat("0", 64)} {
		if _, err := Klien(salah).Get(s.URL); !errors.Is(err, ErrSidik) {
			t.Errorf("sidik %q: %v", salah, err)
		}
	}
}
