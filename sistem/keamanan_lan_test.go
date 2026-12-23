package sistem

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestNilaiLAN(t *testing.T) {
	nilai := func(reg map[string]string, l dataLAN, err error) map[string]ButirAman {
		o := map[string]ButirAman{}
		for _, b := range nilaiLAN(func(k string) (d []NilaiReg, _ error) {
			for n, v := range reg {
				if a, b, _ := strings.Cut(n, "|"); a == k {
					d = append(d, NilaiReg{Nama: b, Data: v})
				}
			}
			return d, nil
		}, l, err) {
			o[b.Nama] = b
		}
		return o
	}
	var l dataLAN
	if err := json.Unmarshal([]byte(`{"berbagi":[{"nama":"Data Кантор","jalur":"D:\\Data","akses":[{"akun":"Semua Orang","sid":"S-1-1-0","hak":"Full","tolak":false}]}],"profil":[{"nama":"Rumah","jenis":"Private"}]}`), &l); err != nil {
		t.Fatal(err)
	}
	const lsa, svc = `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, `HKLM\SYSTEM\CurrentControlSet\Services\`
	rawan := nilai(map[string]string{lsa + "|LimitBlankPasswordUse": "0x0", lsa + "|EveryoneIncludesAnonymous": "0x1",
		svc + `LanmanWorkstation\Parameters|AllowInsecureGuestAuth`: "0x1"}, l, nil)
	for n, s := range map[string]string{"Folder berbagi": AmanPerhatian, "Akun tanpa kata sandi": AmanBahaya, "Akses anonim": AmanBahaya,
		"Login tamu ke server berkas": AmanPerhatian, "Tanda tangan SMB": AmanPerhatian, "Pencarian nama LLMNR": AmanPerhatian} {
		if rawan[n].Status != s || rawan[n].Saran == "" {
			t.Errorf("%s: %+v, harus %s", n, rawan[n], s)
		}
	}
	if !strings.Contains(rawan["Folder berbagi"].Ket, "Data Кантор") {
		t.Error("nama folder berbagi hilang")
	}
	l.Berbagi[0].Akses = []AksesBerbagi{{"Budi", "S-1-5-21-1-2-3-1001", "Full", false}, {"Everyone", "S-1-1-0", "Full", true}}
	baik := nilai(map[string]string{lsa + "|LimitBlankPasswordUse": "0x1", svc + `LanmanWorkstation\Parameters|AllowInsecureGuestAuth`: "0x0",
		svc + `LanmanServer\Parameters|RequireSecuritySignature`: "0x1", `HKLM\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient|EnableMulticast`: "0x0"}, l, nil)
	for n, b := range baik {
		if b.Status != AmanBaik {
			t.Errorf("%s: %+v, harus baik", n, b)
		}
	}
	if b := nilai(nil, dataLAN{}, errors.New("x"))["Folder berbagi"]; b.Status != AmanTakTahu {
		t.Errorf("tanpa data: %+v", b)
	}
	if h := (Berbagi{Akses: []AksesBerbagi{{"Guest", "S-1-5-21-1-2-3-501", "Read", false}}}).Umum(); h != "baca" {
		t.Error("akun Guest tidak dikenali:", h)
	}
}
