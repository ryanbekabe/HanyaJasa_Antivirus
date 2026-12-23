package lan

import (
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"time"
)

// Jenis kejadian yang dikenali penjaga.
const (
	Router     = "router"     // alamat fisik router berubah (ARP spoofing)
	Serangan   = "serangan"   // perangkat lain mencoba masuk atau memindai komputer ini
	Penyebaran = "penyebaran" // program di komputer ini menghubungi banyak perangkat, ciri khas worm

	Perangkap = "perangkap" // perangkat lain menyentuh port umpan
	Sandi     = "sandi"     // login ke komputer ini gagal berulang kali

	Berbahaya    = "Berbahaya"
	Mencurigakan = "Mencurigakan"
)

const (
	jendela        = 2 * time.Minute
	batasCoba      = 20 // sambungan baru ke layanan masuk dari satu perangkat
	batasPortBeda  = 6  // layanan berbeda yang disentuh satu perangkat
	batasPerangkat = 15 // perangkat berbeda yang dihubungi satu program
)

// PortRawan adalah layanan yang dipakai untuk masuk dan menyebar di LAN.
var PortRawan = map[uint16]string{22: "SSH", 23: "Telnet", 135: "RPC", 139: "berbagi berkas", 445: "berbagi berkas (SMB)",
	3389: "Remote Desktop", 5985: "WinRM", 5986: "WinRM"}

// Kejadian adalah satu temuan penjaga.
type Kejadian struct {
	Jenis, Tingkat, Ket string
	Antarmuka           int
	IP                  netip.Addr // router atau perangkat penyerang
	MAC, MACLama        string
	PID                 int
}

// Kunci sama untuk kejadian yang sama, agar tidak diperingatkan berulang.
func (k Kejadian) Kunci() string {
	switch k.Jenis {
	case Router:
		return fmt.Sprint(k.Jenis, k.Antarmuka, k.IP, k.MAC)
	case Penyebaran:
		return fmt.Sprint(k.Jenis, k.PID)
	}
	return fmt.Sprint(k.Jenis, k.IP)
}

type jaringanAktif struct {
	ip       netip.Addr
	mac      string
	tetangga map[netip.Addr]string
}

type kunciSambungan struct {
	lokal, jauh netip.AddrPort
	pid         int
}

// Penjaga membandingkan potret jaringan yang berurutan. Tidak aman dipakai bersamaan.
type Penjaga struct {
	jaringan map[int]*jaringanAktif
	lihat    map[kunciSambungan]time.Time // kapan sambungan pertama terlihat
	hilang   map[kunciSambungan]time.Time // kapan terakhir ada di tabel
	mulai    bool
	Pindah   func(ip netip.Addr, lama, baru string) // router berganti karena pindah jaringan; boleh nil
}

// Dasar mengembalikan alamat fisik router yang dipercaya untuk sebuah kartu jaringan.
func (p *Penjaga) Dasar(antarmuka int, ip netip.Addr) string {
	if j := p.jaringan[antarmuka]; j != nil && j.ip == ip {
		return j.mac
	}
	return ""
}

// Terima menjadikan alamat fisik baru sebagai router yang sah.
func (p *Penjaga) Terima(antarmuka int, mac string) {
	if j := p.jaringan[antarmuka]; j != nil {
		j.mac = mac
	}
}

// Router memperbarui catatan router dan mengembalikan perubahan yang mencurigakan.
func (p *Penjaga) Router(k *Keadaan) (o []Kejadian) {
	if p.jaringan == nil {
		p.jaringan = map[int]*jaringanAktif{}
	}
	diperiksa := map[int]bool{}
	for _, g := range k.Gerbang {
		if diperiksa[g.Antarmuka] {
			continue
		}
		kini, mac := map[netip.Addr]string{}, ""
		for _, t := range k.Tetangga {
			if t.Antarmuka != g.Antarmuka {
				continue
			}
			if t.IP == g.IP {
				mac = t.MAC
			} else if !k.MilikSendiri(t.IP) {
				kini[t.IP] = t.MAC
			}
		}
		if mac == "" { // router belum menjawab
			continue
		}
		diperiksa[g.Antarmuka] = true
		j := p.jaringan[g.Antarmuka]
		if j == nil || j.ip != g.IP {
			p.jaringan[g.Antarmuka] = &jaringanAktif{g.IP, mac, kini}
			continue
		}
		if mac == j.mac {
			j.tetangga = kini
			continue
		}
		// Perangkat lain yang masih sama berarti komputer ini tidak pindah jaringan: hanya routernya yang berubah.
		tetap, pemilik := false, netip.Addr{}
		for ip, m := range j.tetangga {
			tetap = tetap || kini[ip] == m
		}
		for ip, m := range kini {
			if m == mac && (!pemilik.IsValid() || ip.Less(pemilik)) {
				pemilik = ip
			}
		}
		if !tetap {
			if p.Pindah != nil {
				p.Pindah(g.IP, j.mac, mac)
			}
			p.jaringan[g.Antarmuka] = &jaringanAktif{g.IP, mac, kini}
			continue
		}
		e := Kejadian{Jenis: Router, Tingkat: Mencurigakan, Antarmuka: g.Antarmuka, IP: g.IP, MAC: mac, MACLama: j.mac,
			Ket: "Alamat fisik router berubah, padahal komputer ini masih di jaringan yang sama. Wajar bila router baru saja diganti; bila tidak, perangkat lain mungkin menyamar sebagai router."}
		if pemilik.IsValid() {
			e.Tingkat = Berbahaya
			e.Ket = "Alamat router kini dipegang perangkat " + pemilik.String() + ". Perangkat itu bisa menyadap atau mengubah lalu lintas internet Anda (ARP spoofing)."
		}
		o = append(o, e)
	}
	return o
}

// Sambungan mencari percobaan masuk beruntun, pindai port, dan penyebaran dari program di komputer ini.
func (p *Penjaga) Sambungan(k *Keadaan, kini time.Time) (o []Kejadian) {
	if p.lihat == nil {
		p.lihat, p.hilang = map[kunciSambungan]time.Time{}, map[kunciSambungan]time.Time{}
	}
	dengar := map[uint16]bool{}
	for _, s := range k.Sambungan {
		if s.Dengar {
			dengar[s.Lokal.Port()] = true
		}
	}
	for _, s := range k.Sambungan {
		if s.Dengar || !k.DiLAN(s.Jauh.Addr()) {
			continue
		}
		x := kunciSambungan{s.Lokal, s.Jauh, s.PID}
		if dengar[s.Lokal.Port()] {
			x.pid = 0 // PID hilang saat sambungan ditutup; sambungannya tetap yang sama
		} else if s.PID == 0 {
			continue
		}
		if _, ada := p.lihat[x]; !ada {
			p.lihat[x] = kini
			if !p.mulai { // sudah ada sebelum penjaga menyala
				p.lihat[x] = kini.Add(-2 * jendela)
			}
		}
		p.hilang[x] = kini
	}
	p.mulai = true

	coba, portBeda, tuju := map[netip.Addr]map[uint16]int{}, map[netip.Addr]map[uint16]bool{}, map[int]map[netip.Addr]uint16{}
	for x, t := range p.lihat {
		if kini.Sub(t) > jendela {
			if kini.Sub(p.hilang[x]) > jendela {
				delete(p.lihat, x)
				delete(p.hilang, x)
			}
			continue
		}
		a := x.jauh.Addr()
		if x.pid == 0 {
			if portBeda[a] == nil {
				portBeda[a], coba[a] = map[uint16]bool{}, map[uint16]int{}
			}
			portBeda[a][x.lokal.Port()] = true
			if PortRawan[x.lokal.Port()] != "" {
				coba[a][x.lokal.Port()]++
			}
		} else if PortRawan[x.jauh.Port()] != "" {
			if tuju[x.pid] == nil {
				tuju[x.pid] = map[netip.Addr]uint16{}
			}
			tuju[x.pid][a] = x.jauh.Port()
		}
	}
	for a, d := range portBeda {
		e := Kejadian{Jenis: Serangan, Tingkat: Mencurigakan, IP: a}
		for pt, n := range coba[a] {
			if n >= batasCoba {
				e.Ket = fmt.Sprintf("Membuka %d sambungan baru ke %s (port %d) dalam 2 menit. Ini bisa berarti menebak kata sandi.", n, PortRawan[pt], pt)
			}
		}
		if e.Ket == "" && len(d) >= batasPortBeda {
			e.Ket = fmt.Sprintf("Menyentuh %d layanan berbeda di komputer ini dalam 2 menit. Ini ciri pemindaian port.", len(d))
		}
		if e.Ket != "" {
			for _, t := range k.Tetangga {
				if t.IP == a {
					e.MAC = t.MAC
				}
			}
			o = append(o, e)
		}
	}
	for pid, d := range tuju {
		if len(d) < batasPerangkat {
			continue
		}
		var pt []int
		for _, x := range d {
			if !slices.Contains(pt, int(x)) {
				pt = append(pt, int(x))
			}
		}
		sort.Ints(pt)
		o = append(o, Kejadian{Jenis: Penyebaran, Tingkat: Mencurigakan, PID: pid,
			Ket: fmt.Sprintf("Menghubungi %d perangkat di jaringan ini dalam 2 menit (port %v). Worm dan ransomware menyebar dengan cara ini; aplikasi pemindai jaringan juga.", len(d), pt)})
	}
	sort.Slice(o, func(i, j int) bool { return o[i].Kunci() < o[j].Kunci() })
	return o
}
