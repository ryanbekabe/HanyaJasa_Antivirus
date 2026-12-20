package internet

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDaftar(t *testing.T) {
	d := BacaDomain(strings.NewReader("# komentar\n0.0.0.0 jahat.example\n127.0.0.1 Phish.Example # x\nlocalhost\n0.0.0.0 localhost\nbukan_domain\nsatu.example\nsatu.example\n! adblock\n"))
	if strings.Join(d, ",") != "jahat.example,phish.example,satu.example" {
		t.Fatalf("domain: %v", d)
	}
	ip := BacaIP(strings.NewReader("; spamhaus\n1.10.16.0/20 ; SBL1\n203.0.113.5\n192.168.1.1\n10.0.0.0/8\n0.0.0.0/0\n2001:db8::/32\nbukan\n"))
	var s []string
	for _, p := range ip {
		s = append(s, p.String())
	}
	if strings.Join(s, ",") != "1.10.16.0/20,2001:db8::/32,203.0.113.5/32" {
		t.Fatalf("ip: %v", s)
	}
	di := DaftarIPBaru(ip)
	if di.Berisi("1.10.20.3") == "" || di.Berisi("203.0.113.5") == "" || di.Berisi("8.8.8.8") != "" || di.Berisi("::ffff:203.0.113.5") == "" {
		t.Fatal("pencocokan IP salah")
	}
}

func TestHosts(t *testing.T) {
	j := filepath.Join(t.TempDir(), "hosts")
	asli := "# hosts asli\r\n127.0.0.1 localhost\r\n10.0.0.5 nas.lokal\r\n"
	os.WriteFile(j, []byte(asli), 0o644)
	n, err := TerapkanHosts(j, []string{"a.example", "b.example", "izin.example"}, map[string]bool{"izin.example": true})
	if err != nil || n != 2 || HitungHosts(j) != 2 {
		t.Fatalf("n=%d err=%v hitung=%d", n, err, HitungHosts(j))
	}
	// terapkan ulang tidak menggandakan bagian
	TerapkanHosts(j, []string{"c.example"}, nil)
	b, _ := os.ReadFile(j)
	if strings.Count(string(b), tandaAwal) != 1 || HitungHosts(j) != 1 || !strings.Contains(string(b), "nas.lokal") {
		t.Fatalf("hosts:\n%s", b)
	}
	if err := LepasHosts(j); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(j)
	if strings.TrimSpace(string(b)) != strings.TrimSpace(asli) {
		t.Fatalf("hosts tidak kembali seperti semula:\n%q", b)
	}
}

func TestNetstatTasklist(t *testing.T) {
	out := `
Koneksi Aktif

  Proto  Alamat Lokal          Alamat Asing           Status          PID
  TCP    0.0.0.0:135            0.0.0.0:0              LISTENING       1040
  TCP    192.168.1.7:50312      203.0.113.5:443        ESTABLISHED     8812
  TCP    [::1]:49670            [::1]:49671            ESTABLISHED     4400
  TCP    [2001:db8::5]:5000     [2001:db8::9%12]:443   TIME_WAIT       0
  UDP    0.0.0.0:5353           *:*                                    2210
`
	k := BacaNetstat(out)
	if len(k) != 5 || k[1].IPJauh != "203.0.113.5" || k[1].PID != 8812 || k[1].Status != "ESTABLISHED" || k[3].IPJauh != "2001:db8::9" || k[4].PID != 2210 {
		t.Fatalf("%+v", k)
	}
	m := BacaTasklist("\"System Idle Process\",\"0\",\"Services\",\"0\",\"8 K\"\r\n\"chrome.exe\",\"8812\",\"Console\",\"1\",\"120.000 K\"\r\n")
	if m[8812] != "chrome.exe" {
		t.Fatalf("%v", m)
	}
	if NamaAturan("Prog_aplikasi saya (x86).exe") != "HanyaJasaAV_Prog_aplikasi_saya_x86_.exe" {
		t.Fatal(NamaAturan("Prog_aplikasi saya (x86).exe"))
	}
}
