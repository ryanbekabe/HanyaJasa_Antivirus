package internet

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"hanyajasa/antivirus/sistem"
)

// Awalan nama aturan firewall buatan HanyaJasa (tanpa spasi agar aman dikutip).
const AwalanAturan = "HanyaJasaAV_"

var reNama = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// NamaAturan membuat nama aturan yang aman.
func NamaAturan(s string) string {
	s = reNama.ReplaceAllString(s, "_")
	if len(s) > 60 {
		s = s[:60]
	}
	return AwalanAturan + s
}

func netsh(arg ...string) error {
	out, err := sistem.Perintah("netsh", append([]string{"advfirewall", "firewall"}, arg...)...).CombinedOutput()
	if err != nil {
		pesan := strings.TrimSpace(string(out))
		if pesan == "" {
			pesan = err.Error()
		}
		return fmt.Errorf("netsh gagal (perlu Administrator?): %s", pesan)
	}
	return nil
}

// HapusAturan menghapus aturan firewall berdasarkan nama (hanya milik HanyaJasa).
func HapusAturan(nama string) error {
	if !strings.HasPrefix(nama, AwalanAturan) {
		return fmt.Errorf("hanya aturan %s* yang boleh dihapus", AwalanAturan)
	}
	return netsh("delete", "rule", "name="+nama)
}

// BlokirProgram memblokir akses internet keluar & masuk sebuah program.
func BlokirProgram(nama, program string) ([]string, error) {
	program = sistem.JalurPanjang(program)
	var dibuat []string
	for _, arah := range []string{"out", "in"} {
		n := nama + "_" + arah
		HapusAturan(n) // abaikan galat bila belum ada
		if err := netsh("add", "rule", "name="+n, "dir="+arah, "action=block", "enable=yes", "program="+program); err != nil {
			return dibuat, err
		}
		dibuat = append(dibuat, n)
	}
	return dibuat, nil
}

// BlokirIP memblokir daftar IP/CIDR, dipecah beberapa aturan agar baris perintah tidak terlalu panjang.
func BlokirIP(awalanNama string, ip []netip.Prefix) ([]string, error) {
	const perAturan = 250
	var dibuat []string
	for i := 0; i < len(ip); i += perAturan {
		j := i + perAturan
		if j > len(ip) {
			j = len(ip)
		}
		s := make([]string, 0, j-i)
		for _, p := range ip[i:j] {
			if p.IsSingleIP() {
				s = append(s, p.Addr().String())
			} else {
				s = append(s, p.String())
			}
		}
		for _, arah := range []string{"out", "in"} {
			n := fmt.Sprintf("%s%d_%s", awalanNama, i/perAturan+1, arah)
			HapusAturan(n)
			if err := netsh("add", "rule", "name="+n, "dir="+arah, "action=block", "enable=yes", "remoteip="+strings.Join(s, ",")); err != nil {
				return dibuat, err
			}
			dibuat = append(dibuat, n)
		}
	}
	return dibuat, nil
}

// IzinkanPortLAN membolehkan perangkat di jaringan yang sama menghubungi port program ini.
func IzinkanPortLAN(nama, program, port string) error {
	program = sistem.JalurPanjang(program)
	if err := netsh("add", "rule", "name="+nama, "dir=in", "action=allow", "enable=yes", "profile=any", "protocol=TCP", "localport="+port, "remoteip=localsubnet", "program="+program); err != nil {
		return fmt.Errorf("%w (%s)", err, program)
	}
	return nil
}

// TutupPort memblokir sambungan masuk ke daftar port (mis. "139,445") dari alamat yang disebutkan.
func TutupPort(nama, proto, port string, dari []string) error {
	return netsh("add", "rule", "name="+nama, "dir=in", "action=block", "enable=yes", "profile=any", "protocol="+proto, "localport="+port, "remoteip="+strings.Join(dari, ","))
}
