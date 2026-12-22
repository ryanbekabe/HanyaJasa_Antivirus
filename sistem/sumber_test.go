package sistem

import (
	"strings"
	"testing"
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

func TestBacaRegDalam(t *testing.T) {
	v := BacaRegDalam("\r\nHKEY_LOCAL_MACHINE\\SYSTEM\\CurrentControlSet\\Services\\wpscloudsvr\r\n    ImagePath    REG_EXPAND_SZ    \"C:\\a b\\wpscloudsvr.exe\" LocalService\r\n    Start    REG_DWORD    0x3\r\n    Kosong    REG_SZ    \r\n\r\nEnd of search: 1 match(es) found.\r\n")
	if len(v) != 3 || v[0].Nama != "ImagePath" || !strings.HasSuffix(v[0].Kunci, "wpscloudsvr") || v[1].Data != "0x3" || v[2].Data != "" {
		t.Fatalf("%+v", v)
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
		strings.Join(d[0].Pemicu, ",") != "saat login,terjadwal,berulang tiap 1H" || d[1].Aktif {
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
