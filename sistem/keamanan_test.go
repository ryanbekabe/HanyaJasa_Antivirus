package sistem

import (
	"errors"
	"strings"
	"testing"
)

func TestNilaiKeamanan(t *testing.T) {
	const cv, svc = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\`, `HKLM\SYSTEM\CurrentControlSet\Services\`
	const nt, ts = `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`, `HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server`
	const hkcu, fw = `HKCU\Software\Microsoft\Windows\CurrentVersion\`, svc + `SharedAccess\Parameters\FirewallPolicy\`
	nilai := func(reg map[string]string, av []ProdukAV, err error) map[string]ButirAman {
		o := map[string]ButirAman{}
		for _, b := range nilaiKeamanan(func(k string) ([]NilaiReg, error) {
			var d []NilaiReg
			for n, v := range reg {
				if a, b, _ := strings.Cut(n, "|"); a == k {
					d = append(d, NilaiReg{Nama: b, Data: v})
				}
			}
			return d, nil
		}, av, err) {
			o[b.Nama] = b
		}
		return o
	}
	rawan := nilai(map[string]string{
		fw + "DomainProfile|EnableFirewall": "0x1", fw + "StandardProfile|EnableFirewall": "0x1", fw + "PublicProfile|EnableFirewall": "0x0",
		nt + "|CurrentBuildNumber": "19045", svc + "wuauserv|Start": "0x4", cv + `Policies\System|EnableLUA`: "0x0", cv + "Explorer|SmartScreenEnabled": "Off",
		ts + "|fDenyTSConnections": "0x0", ts + `\WinStations\RDP-Tcp|UserAuthentication`: "0x0", svc + `LanmanServer\Parameters|SMB1`: "0x1",
		nt + `\Winlogon|DefaultPassword`: "RAHASIA", hkcu + "Internet Settings|ProxyEnable": "0x1", hkcu + "Internet Settings|ProxyServer": "127.0.0.1:8080",
	}, []ProdukAV{{"Windows Defender", 393472}}, nil) // 0x60100: mati
	for n, s := range map[string]string{"Antivirus utama": AmanBahaya, "Windows Firewall": AmanBahaya, "Versi Windows": AmanPerhatian, "Windows Update": AmanBahaya,
		"Izin Administrator (UAC)": AmanBahaya, "SmartScreen": AmanPerhatian, "Remote Desktop": AmanBahaya, "Berbagi berkas SMB1": AmanPerhatian,
		"Login otomatis": AmanBahaya, "Proxy internet": AmanPerhatian, "Ekstensi nama berkas": AmanPerhatian} {
		if rawan[n].Status != s || rawan[n].Saran == "" {
			t.Errorf("%s: %+v, harus %s", n, rawan[n], s)
		}
	}
	for _, b := range rawan {
		if strings.Contains(b.Ket+b.Saran, "RAHASIA") {
			t.Fatal("kata sandi ikut ditampilkan")
		}
	}
	baik := nilai(map[string]string{
		fw + "DomainProfile|EnableFirewall": "0x1", fw + "StandardProfile|EnableFirewall": "0x1", fw + "PublicProfile|EnableFirewall": "0x1",
		nt + "|CurrentBuildNumber": "26200", svc + "wuauserv|Start": "0x3", cv + `Policies\System|EnableLUA`: "0x1",
		ts + "|fDenyTSConnections": "0x1", hkcu + `Explorer\Advanced|HideFileExt`: "0x0",
	}, []ProdukAV{{"Windows Defender", 397568}}, nil) // 0x61100: aktif & terbaru
	for n, b := range baik {
		if b.Status != AmanBaik || b.Saran != "" {
			t.Errorf("%s: %+v, harus baik", n, b)
		}
	}
	// 0x62100: perlindungan waktu-nyata Defender mati; nama produknya disebut.
	if b := nilai(nil, []ProdukAV{{"Windows Defender", 401664}}, nil)["Antivirus utama"]; b.Status != AmanBahaya || !strings.Contains(b.Ket, "Windows Defender") {
		t.Errorf("Defender dimatikan sementara: %+v", b)
	}
	if b := nilai(map[string]string{nt + "|InstallationType": "Server"}, nil, nil)["Antivirus utama"]; b.Status != AmanTakTahu {
		t.Errorf("Windows Server tanpa daftar antivirus: %+v", b)
	}
	kosong := nilai(nil, nil, errors.New("x"))
	for _, n := range []string{"Antivirus utama", "Windows Firewall", "Versi Windows", "Windows Update", "Izin Administrator (UAC)", "Remote Desktop"} {
		if kosong[n].Status != AmanTakTahu {
			t.Errorf("%s tanpa data: %+v", n, kosong[n])
		}
	}
}
