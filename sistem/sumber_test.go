package sistem

import (
	"strings"
	"testing"
	"unicode/utf16"
)

const jalurWPS = `C:\Users\a\AppData\Local\Kingsoft\WPS Office\12.1.0.30319\office6\wpscloudsvr.exe`

func TestSasaran(t *testing.T) {
	for _, k := range [][3]string{
		{jalurWPS, "wpscloudsvr.exe", `kingsoft\wps office\`},
		{`"C:\Program Files\Zoom\bin\Zoom.exe"`, "zoom.exe", `zoom\bin\`},
		{`C:\Program Files (x86)\Foo\1.2.3\foo.exe`, "foo.exe", `foo\`},
		{`C:\Users\a\AppData\Local\Microsoft\x.exe`, "x.exe", ``},
		{`C:\Users\a\AppData\Local\Programs\Ap\ap.exe`, "ap.exe", `ap\`},
		{`wpscloudsvr`, "wpscloudsvr.exe", ``},
	} {
		s, err := BuatSasaran(k[0])
		if err != nil || s.Berkas != k[1] || s.Folder != k[2] {
			t.Errorf("%s: %+v %v", k[0], s, err)
		}
	}
	for _, x := range []string{"", `C:\`, "a*b.exe"} {
		if _, err := BuatSasaran(x); err == nil {
			t.Errorf("%q diterima", x)
		}
	}
	s, _ := BuatSasaran(jalurWPS)
	for _, k := range []struct {
		teks         string
		kena, persis bool
	}{
		{`"` + jalurWPS + `" /run`, true, true},
		{`C:\Users\a\AppData\Local\Kingsoft\WPS Office\ksolaunch.exe /x`, true, false},
		{`C:\lain\bukanwpscloudsvr.exe`, false, false},
		{`C:\Windows\explorer.exe`, false, false},
	} {
		if a, b := s.Cocok(k.teks); a != k.kena || b != k.persis {
			t.Errorf("%s: %v %v", k.teks, a, b)
		}
	}
}

func u16(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

func TestNilaiReg(t *testing.T) {
	for _, k := range []struct {
		tipe uint32
		data []byte
		mau  string
	}{
		{2, u16(`"C:\Пользователи\日本\a.exe" -x` + "\x00sisa"), `"C:\Пользователи\日本\a.exe" -x`},
		{1, nil, ""}, {4, []byte{3, 0, 0, 0}, "0x3"}, {3, []byte{3, 0xab}, "03AB"}, {7, u16("a\x00b\x00\x00"), `a\0b`},
	} {
		if v := nilaiReg("K", "", k.tipe, k.data); v.Data != k.mau || v.Nama != "(Default)" {
			t.Errorf("%+v, mau %q", v, k.mau)
		}
	}
	for _, awal := range []string{"", "x"} { // UTF-16 di posisi genap maupun ganjil
		if !strings.Contains(teksPintasan(append([]byte(awal), u16(`D:\программа\я.exe`)...)), `D:\программа\я.exe`) {
			t.Errorf("pintasan awal %q tidak terbaca", awal)
		}
	}
	s, _ := BuatSasaran(`C:\Users\Иван\AppData\Local\Программа\ПУСК.exe`)
	if kena, persis := s.Cocok(`"c:\users\иван\appdata\local\программа\пуск.exe" /x`); !kena || !persis {
		t.Error("jalur Kiril tidak cocok", s)
	}
}

func TestBacaTugas(t *testing.T) {
	x := `<?xml version="1.0" encoding="UTF-16"?><Tasks>
<!-- \WpsUpdateTask_a -->
<Task version="1.2" xmlns="http://x"><Triggers><LogonTrigger><Enabled>true</Enabled></LogonTrigger><TimeTrigger><Repetition><Interval>PT1H</Interval></Repetition></TimeTrigger></Triggers>
<Settings><Enabled>true</Enabled></Settings><Actions><Exec><Command>C:\A &amp; B\wpsupdate.exe</Command><Arguments>/from=task</Arguments></Exec></Actions></Task>
<!-- \Mati -->
<Task version="1.2"><Triggers /><Settings><Enabled>false</Enabled></Settings><Actions><Exec><Command>b.exe</Command></Exec></Actions></Task>
</Tasks>`
	d := BacaTugas(x)
	if len(d) != 2 || d[0].Nama != `\WpsUpdateTask_a` || d[0].Perintah != `C:\A & B\wpsupdate.exe /from=task` || !d[0].Aktif ||
		strings.Join(d[0].Pemicu, ",") != "saat login,terjadwal,berulang tiap 1 jam" || d[1].Aktif {
		t.Fatalf("%+v", d)
	}
}

func TestSusunProses(t *testing.T) {
	s, _ := BuatSasaran(jalurWPS)
	p := SusunProses([]barisProses{
		{I: 4, N: "System"}, {I: 600, P: 500, N: "services.exe", M: "2026-01-01 07:00:00"},
		{I: 900, P: 600, N: "wpscloudsvr.exe", M: "2026-01-01 07:01:00"},
		{I: 901, P: 900, N: "wpscloudsvr.exe", M: "2026-01-01 07:01:05"},
		{I: 902, P: 903, N: "wpscloudsvr.exe", M: "2026-01-01 07:02:00"}, {I: 903, P: 600, N: "baru.exe", M: "2026-01-01 09:00:00"},
	}, s)
	if len(p) != 3 || !strings.Contains(p[0].Petunjuk, "Service") || !strings.Contains(p[1].Petunjuk, "Service") || len(p[1].Rantai) != 2 {
		t.Fatalf("%+v", p)
	}
	if len(p[2].Rantai) != 0 || !strings.Contains(p[2].Petunjuk, "sudah tertutup") {
		t.Fatalf("PID terpakai ulang dianggap induk: %+v", p[2])
	}
}
