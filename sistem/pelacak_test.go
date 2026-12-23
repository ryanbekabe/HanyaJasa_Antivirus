package sistem

import (
	"strings"
	"testing"
)

const contoh4663 = `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Security-Auditing'/><EventID>4663</EventID><TimeCreated SystemTime='2026-12-22T21:30:01.1234567Z'/></System><EventData><Data Name='SubjectUserSid'>S-1-5-21</Data><Data Name='SubjectUserName'>Budi</Data><Data Name='SubjectDomainName'>PC</Data><Data Name='ObjectName'>C:\Users\Budi\Desktop\zz-umpan.xlsx</Data><Data Name='AccessMask'>AKSES</Data><Data Name='ProcessId'>0x1a2c</Data><Data Name='ProcessName'>C:\Temp\R&amp;D Пуск.exe</Data></EventData></Event>`

func TestBacaJejak(t *testing.T) {
	cocok := func(b string) bool { return samaBerkas(b, []string{"/x/zz-umpan.xlsx"}) }
	teks := strings.Replace(contoh4663, "AKSES", "0x2", 1) + "\r\n" + strings.Replace(contoh4663, "AKSES", "0x1", 1) + // 0x1 = hanya membaca
		strings.Replace(strings.Replace(contoh4663, "AKSES", "0x10000", 1), "zz-umpan", "lain", 1) + strings.Replace(contoh4663, "4663", "4656", 1)
	d := BacaJejak(teks, cocok)
	if len(d) != 1 || d[0].PID != 0x1a2c || d[0].Jalur != `C:\Temp\R&D Пуск.exe` || d[0].Akun != `PC\Budi` || d[0].Waktu.Nanosecond() != 123456700 {
		t.Fatalf("%+v", d)
	}
	if len(BacaJejak("rusak <Event><x", cocok)) != 0 {
		t.Fatal("teks rusak")
	}
}

func TestProsesInti(t *testing.T) {
	for j, mau := range map[string]bool{`C:\Windows\System32\svchost.exe`: true, `c:\windows\explorer.exe`: true, `C:\Users\a\svchost.exe`: false,
		`C:\Windows\System32\notepad.exe`: false, `C:\WindowsPalsu\explorer.exe`: false, "": true, "Registry": true} {
		if ProsesInti(100, j) != mau {
			t.Errorf("%q harus %v", j, mau)
		}
	}
	if !ProsesInti(4, `C:\a.exe`) {
		t.Error("PID 4")
	}
}

func TestSusunRincian(t *testing.T) {
	d := susunRincian([]barisProses{{I: 5, P: 3, N: "a.exe", C: "a.exe -x", M: "2026-01-02"}, {I: 3, P: 2, N: "b.exe", J: `C:\b.exe`, M: "2026-01-01"},
		{I: 2, P: 2, N: "c.exe", M: "2026-01-05"}}, []int{5, 77}) // PID 2 lahir setelah anaknya: sudah dipakai ulang
	if len(d) != 1 || d[5].Perintah != "a.exe -x" || len(d[5].Induk) != 1 || d[5].Induk[0] != `b.exe (PID 3) C:\b.exe` {
		t.Fatalf("%+v", d)
	}
}

func TestBacaLoginGagal(t *testing.T) {
	ev := func(id, jenis, ip, akun string) string {
		return `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><EventID>` + id + `</EventID><TimeCreated SystemTime='2026-12-23T03:00:00.1234567Z'/></System><EventData><Data Name='TargetUserName'>` + akun + `</Data><Data Name='LogonType'>` + jenis + `</Data><Data Name='IpAddress'>` + ip + `</Data></EventData></Event>` + "\r\n"
	}
	d := BacaLoginGagal(ev("4625", "3", "192.168.1.9", "Админ &amp; Co") + ev("4625", "2", "127.0.0.1", "lokal") + ev("4625", "3", "-", "x") + ev("4624", "3", "192.168.1.9", "sukses") + ev("4625", "10", "10.0.0.2", "rdp"))
	if len(d) != 2 || d[0].IP != "192.168.1.9" || d[0].Akun != "Админ & Co" || d[1].Akun != "rdp" || d[0].Waktu.IsZero() {
		t.Fatalf("%+v", d)
	}
}
