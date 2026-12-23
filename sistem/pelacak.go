package sistem

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Pelacak pelaku: berkas umpan diberi aturan audit (SACL), sehingga Windows mencatat proses yang menulis atau
// menghapusnya sebagai event 4663 di log Security. Butuh Administrator.

// ErrProsesBerakhir: proses itu sudah tidak ada, atau PID-nya sudah dipakai proses lain.
var ErrProsesBerakhir = errors.New("proses sudah berakhir")

const (
	AuditSukses = 1 // POLICY_AUDIT_EVENT_SUCCESS
	AuditGagal  = 2 // POLICY_AUDIT_EVENT_FAILURE
	auditKosong = 4 // POLICY_AUDIT_EVENT_NONE
	aksesUbah   = 0x2 | 0x4 | 0x10000
)

// JejakTulis adalah satu catatan audit: siapa mengubah berkas apa.
type JejakTulis struct {
	Waktu  time.Time
	PID    int
	Jalur  string // program pelaku
	Akun   string
	Berkas string
}

// BacaJejak mengurai keluaran wevtutil (deretan <Event> tanpa akar) dan mengambil perubahan pada berkas yang cocok.
func BacaJejak(teks string, cocok func(berkas string) bool) []JejakTulis {
	var o []JejakTulis
	bacaEvent(teks, 4663, func(w time.Time, v map[string]string) {
		akses, _ := strconv.ParseUint(v["AccessMask"], 0, 32)
		pid, _ := strconv.ParseUint(v["ProcessId"], 0, 32)
		if akses&aksesUbah != 0 && cocok(v["ObjectName"]) {
			o = append(o, JejakTulis{Waktu: w, PID: int(pid), Jalur: v["ProcessName"], Akun: v["SubjectDomainName"] + `\` + v["SubjectUserName"], Berkas: v["ObjectName"]})
		}
	})
	return o
}

// GagalLogin adalah satu percobaan login yang ditolak.
type GagalLogin struct {
	Waktu time.Time
	IP    string
	Akun  string
}

// BacaLoginGagal mengambil percobaan dari jaringan (jenis 3) dan Remote Desktop (jenis 10) yang alamat asalnya tercatat.
func BacaLoginGagal(teks string) []GagalLogin {
	var o []GagalLogin
	bacaEvent(teks, 4625, func(w time.Time, v map[string]string) {
		if ip := v["IpAddress"]; (v["LogonType"] == "3" || v["LogonType"] == "10") && ip != "" && ip != "-" {
			o = append(o, GagalLogin{w, ip, v["TargetUserName"]})
		}
	})
	return o
}

// bacaEvent mengurai deretan <Event> dan memberikan isi event bernomor id.
func bacaEvent(teks string, id int, f func(time.Time, map[string]string)) {
	d := xml.NewDecoder(strings.NewReader(teks))
	d.Strict = false
	for {
		t, err := d.Token()
		if err != nil {
			return
		}
		s, ok := t.(xml.StartElement)
		if !ok || s.Name.Local != "Event" {
			continue
		}
		var e struct {
			System struct {
				EventID     int
				TimeCreated struct {
					SystemTime string `xml:",attr"`
				}
			}
			EventData struct {
				Data []struct {
					Name string `xml:",attr"`
					Isi  string `xml:",chardata"`
				}
			}
		}
		if d.DecodeElement(&e, &s) != nil || e.System.EventID != id {
			continue
		}
		v := map[string]string{}
		for _, x := range e.EventData.Data {
			v[x.Name] = x.Isi
		}
		if w, err := time.Parse(time.RFC3339Nano, e.System.TimeCreated.SystemTime); err == nil {
			f(w, v)
		}
	}
}

// MilikWindows: program di folder Windows tidak boleh dikarantina atau dipercaya selamanya, karena
// powershell.exe dan sejenisnya bisa ditumpangi program lain. C:\Windows\Temp tidak dihitung: siapa pun bisa menulis di sana.
func MilikWindows(j string) bool {
	r := os.Getenv("SystemRoot")
	if r == "" {
		r = `C:\Windows`
	}
	j = filepath.Clean(strings.TrimPrefix(j, `\\?\`))
	j, r = strings.ToLower(strings.ReplaceAll(j, "/", `\`)), strings.ToLower(strings.TrimRight(strings.ReplaceAll(r, "/", `\`), `\`))+`\`
	return strings.HasPrefix(j, r) && !strings.HasPrefix(j, r+`temp\`)
}

// ProsesInti: membekukan atau mematikannya membuat Windows macet atau mati mendadak.
func ProsesInti(pid int, jalur string) bool {
	if pid <= 4 || jalur == "" || !strings.ContainsAny(jalur, `\/`) {
		return true
	}
	if !MilikWindows(jalur) {
		return false // program lain yang meniru nama proses Windows tetap boleh dihentikan
	}
	switch strings.ToLower(namaBerkas(jalur)) {
	case "explorer.exe", "csrss.exe", "wininit.exe", "winlogon.exe", "services.exe", "lsass.exe", "lsaiso.exe", "smss.exe",
		"svchost.exe", "dwm.exe", "fontdrvhost.exe", "sihost.exe", "taskhostw.exe", "logonui.exe", "ctfmon.exe", "runtimebroker.exe", "conhost.exe":
		return true
	}
	return false
}

// RincianProses adalah baris perintah dan asal-usul sebuah proses.
type RincianProses struct {
	Perintah string
	Induk    []string // induk, kakek, ... beserta baris perintahnya
}

// RincikanProses membaca baris perintah dan rantai induk beberapa proses sekaligus.
func RincikanProses(pid []int) (map[int]RincianProses, error) {
	out, err := keluaran("powershell", "-NoProfile", "-NonInteractive", "-Command", skripProses)
	if err != nil {
		return nil, err
	}
	var ps struct {
		P []barisProses `json:"p"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &ps); err != nil {
		return nil, err
	}
	return susunRincian(ps.P, pid), nil
}

func susunRincian(semua []barisProses, pid []int) map[int]RincianProses {
	id := map[int]barisProses{}
	for _, p := range semua {
		id[p.I] = p
	}
	o := map[int]RincianProses{}
	for _, n := range pid {
		p, ada := id[n]
		if !ada {
			continue
		}
		r := RincianProses{Perintah: p.C, Induk: []string{}}
		for i := 0; i < 6; i++ {
			q, ada := id[p.P]
			if !ada || q.I == p.I || q.I == 0 || q.M != "" && p.M != "" && q.M > p.M { // PID induk sudah dipakai ulang
				break
			}
			t := q.C
			if t == "" {
				t = q.J
			}
			r.Induk = append(r.Induk, strings.TrimSpace(fmt.Sprintf("%s (PID %d) %s", q.N, q.I, t)))
			p = q
		}
		o[n] = r
	}
	return o
}

// samaBerkas membandingkan nama berkas saja; folder di log bisa memakai nama pendek (RUNNER~1).
func samaBerkas(a string, b []string) bool {
	for _, x := range b {
		if strings.EqualFold(namaBerkas(a), filepath.Base(x)) {
			return true
		}
	}
	return false
}
