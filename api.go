package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"hanyajasa/antivirus/dasbor"
	"hanyajasa/antivirus/internet"
	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// tokenDasbor dibuat sekali dan disimpan agar jendela kedua bisa membuka dasbor yang sama.
func tokenDasbor(dir string) string {
	j := filepath.Join(dir, "token.txt")
	if b, err := os.ReadFile(j); err == nil && len(strings.TrimSpace(string(b))) == 32 {
		return strings.TrimSpace(string(b))
	}
	b := make([]byte, 16)
	rand.Read(b)
	t := hex.EncodeToString(b)
	os.WriteFile(j, []byte(t), 0o600)
	return t
}

func kirimJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func kirimGalat(w http.ResponseWriter, kode int, pesan string) {
	w.WriteHeader(kode)
	kirimJSON(w, map[string]string{"galat": pesan})
}

// penjaga: hanya Host lokal (mencegah DNS rebinding) dan token benar (mencegah CSRF).
func penjaga(port int, token string, h http.Handler) http.Handler {
	return penjagaHak(port, func(t string) hak {
		if subtle.ConstantTimeCompare([]byte(t), []byte(token)) == 1 {
			return hakAdmin
		}
		return ""
	}, h)
}

func penjagaHak(port int, periksa func(token string) hak, h http.Handler) http.Handler {
	p := strconv.Itoa(port)
	host := map[string]bool{"127.0.0.1:" + p: true, "localhost:" + p: true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !host[r.Host] {
			http.Error(w, "host ditolak", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'")
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			p := periksa(r.Header.Get("X-Token"))
			if p == "" {
				kirimGalat(w, http.StatusUnauthorized, "token salah — buka dasbor dari ikon/aplikasi HanyaJasa Antivirus")
				return
			}
			if p != hakAdmin && !bolehPegawai[r.Method+" "+r.URL.Path] {
				kirimGalat(w, http.StatusForbidden, pesanTerkunci)
				return
			}
			r.Header.Set(kepalaHak, string(p))
		}
		if r.Method == http.MethodPost && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			kirimGalat(w, http.StatusUnsupportedMediaType, "harus JSON")
			return
		}
		h.ServeHTTP(w, r)
	})
}

func bacaJSON(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func (l *Layanan) rute() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		l.ancamanBaru.Store(false) // pengguna sudah melihat dasbor: ikon tidak merah lagi
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(dasbor.HTML))
	})

	m.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		k := l.kfg.Ambil()
		jeda := ""
		if t := l.jedaHingga(); !t.IsZero() {
			jeda = t.Format("15:04")
		}
		buronan, _ := l.buronanMenunggu()
		seketika, seketikaGalat := l.keadaanSeketika()
		pelacak, pelacakGalat := l.keadaanPelacak()
		s := map[string]any{
			"service": modeService, "hak": hakPeminta(r),
			"pelacak": pelacak, "pelacak_galat": pelacakGalat, "darurat": k.Darurat, "kontak": k.Kontak, "ransom_diizinkan": len(k.RansomDiizinkan),
			"buronan": len(buronan),
			"exe":     l.exe, "terpasang": sistem.Terpasang(l.exe), "bisa_pasang": sistem.FolderPasang(), "usb": k.PindaiUSB, "jeda": jeda,
			"versi": Versi, "os": runtime.GOOS + "/" + runtime.GOARCH, "admin": sistem.Admin(),
			"pantau": l.pantauJalan(), "folder_pantau": l.folderDipantau(),
			"tanda": l.pemindai.Basis().Jumlah(), "karantina": len(l.karantina.Daftar()),
			"web": k.WebAktif, "domain_diblokir": internet.HitungHosts(internet.JalurHosts()),
			"ip": k.IPAktif, "ip_daftar": l.daftarIP().Jumlah(), "windows_mati": l.perlindunganWindowsMati(),
			"pembaruan": k.PembaruanTerakhir, "autostart": modeService || sistem.AutostartAktif(),
			"tugas": l.salinTugas(), "data": l.dir, "pid": os.Getpid(),
			"catat_program": k.CatatProgram, "statistik_os": k.StatistikOS, "statistik_ip": k.StatistikIP, "statistik": k.Statistik,
			"seketika": seketika, "seketika_galat": seketikaGalat, "perilaku": k.Perilaku, "perilaku_bekukan": k.PerilakuBekukan,
			"pantau_saja": k.PantauSaja, "matikan_virus": k.MatikanVirus, "virus": l.daftarVirus(),
			"ransomware": k.Ransomware, "umpan": len(k.Umpan), "alarm_ransomware": l.alarmRansomware(), "jadwal": k.Jadwal,
			"lan_jaga": k.LANJaga, "lan_baru": k.LANBaru, "lan_perangkap": k.LANPerangkap, "lan_login": k.LANLogin, "lan_tutup": k.LANTutup, "lan_alarm": l.daftarAlarmLAN(),
			"aplikasi": k.PerbaruiAplikasi, "app": l.keadaanAplikasi(), "pusat": l.keadaanPusat(),
		}
		if hakPeminta(r) != hakAdmin { // tidak perlu diketahui pegawai
			delete(s, "kontak")
			delete(s, "data")
			s["buronan"] = 0
		}
		kirimJSON(w, s)
	})
	m.HandleFunc("GET /api/baki", l.apiBaki)
	m.HandleFunc("POST /api/sesi/tutup", func(w http.ResponseWriter, r *http.Request) {
		tutupSesi(l.dir, r.Header.Get("X-Token"))
		kirimJSON(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("GET /api/peristiwa", func(w http.ResponseWriter, r *http.Request) { kirimJSON(w, l.daftarPeristiwa()) })

	m.HandleFunc("POST /api/pindai", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Jenis  string   `json:"jenis"`
			Jalur  []string `json:"jalur"`
			Kabari bool     `json:"kabari"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		pegawai := hakPeminta(r) != hakAdmin
		if pegawai {
			err := jalurPegawai(q.Jalur)
			if q.Jenis == "flashdisk" { // ikut mengubah atribut berkas; dijalankan sendiri saat flashdisk dicolok
				err = errors.New(pesanTerkunci)
			}
			if err != nil {
				kirimGalat(w, 400, err.Error())
				return
			}
		}
		t := l.salinTugas()
		mengantre := t != nil && t.Berjalan
		if err := l.mulaiPindai(q.Jenis, q.Jalur, q.Kabari); err != nil {
			kirimGalat(w, 409, err.Error())
			return
		}
		if pegawai && !mengantre {
			l.pindaiPegawai.Store(true)
		}
		kirimJSON(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/pindai/batal", func(w http.ResponseWriter, r *http.Request) {
		if hakPeminta(r) != hakAdmin && !l.pindaiPegawai.Load() {
			kirimGalat(w, http.StatusForbidden, "Pemindaian ini dimulai administrator atau jadwal, jadi tidak bisa dihentikan dari sini.")
			return
		}
		l.batalPindai()
		kirimJSON(w, map[string]bool{"ok": true})
	})

	m.HandleFunc("GET /api/karantina", func(w http.ResponseWriter, r *http.Request) { kirimJSON(w, l.karantina.Daftar()) })
	m.HandleFunc("POST /api/karantina/{aksi}", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID    string `json:"id"`
			Jalur string `json:"jalur"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		var err error
		pesan := ""
		switch r.PathValue("aksi") {
		case "pulihkan":
			var it mesin.ItemKarantina
			if it, err = l.karantina.Cari(q.ID); err == nil {
				if pesan, err = l.karantina.Pulihkan(q.ID); err == nil {
					// berkas yang dipulihkan dianggap aman oleh pengguna
					l.kfg.Ubah(func(k *Konfigurasi) { k.HashDiizinkan = append(k.HashDiizinkan, it.SHA256) })
					l.catat("info", "Dipulihkan & diizinkan: %s", pesan)
				}
			}
		case "hapus":
			if err = l.karantina.Hapus(q.ID); err == nil {
				l.catat("info", "Dihapus permanen dari karantina: %s", q.ID)
			}
		case "masukkan":
			h := l.pemindai.PindaiBerkas(q.Jalur)
			nama := h.Ancaman
			if nama == "" {
				nama = "Manual"
			}
			var it mesin.ItemKarantina
			if it, err = l.karantina.Masukkan(q.Jalur, nama, h.SHA256); err == nil {
				pesan = it.ID
				l.catat("info", "Dikarantina manual: %s", q.Jalur)
			}
		default:
			kirimGalat(w, 404, "aksi tidak dikenal")
			return
		}
		if err != nil {
			kirimGalat(w, 400, err.Error())
			return
		}
		kirimJSON(w, map[string]string{"ok": pesan})
	})

	m.HandleFunc("GET /api/tanda-saya", func(w http.ResponseWriter, r *http.Request) {
		d, err := l.tandaSaya()
		if err != nil {
			kirimGalat(w, 500, err.Error())
			return
		}
		kirimJSON(w, map[string]any{"daftar": d, "berkas": l.berkasTandaSaya()})
	})
	m.HandleFunc("POST /api/tanda-saya/{aksi}", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Baris []string `json:"baris"`
			Jalur string   `json:"jalur"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah atau lebih dari 1 MB")
			return
		}
		switch r.PathValue("aksi") {
		case "tambah":
			n, tolak, err := l.tambahTandaSaya(q.Baris)
			if err != nil {
				kirimGalat(w, 500, err.Error())
				return
			}
			kirimJSON(w, map[string]any{"masuk": n, "tolak": tolak})
		case "hapus":
			if len(q.Baris) != 1 {
				kirimGalat(w, 400, "permintaan salah")
				return
			}
			if err := l.hapusTandaSaya(q.Baris[0]); err != nil {
				kirimGalat(w, 400, err.Error())
				return
			}
			kirimJSON(w, map[string]bool{"ok": true})
		case "batal":
			if len(q.Baris) != 1 {
				kirimGalat(w, 400, "permintaan salah")
				return
			}
			pesan, err := l.batalTanda(q.Baris[0])
			if err != nil {
				kirimGalat(w, 400, err.Error())
				return
			}
			kirimJSON(w, map[string]string{"ok": pesan})
		case "hash":
			h, err := mesin.HashBerkas(strings.Trim(strings.TrimSpace(q.Jalur), `"`))
			if err != nil {
				kirimGalat(w, 400, "berkas tidak bisa dibaca: "+err.Error())
				return
			}
			kirimJSON(w, map[string]string{"sha256": h})
		default:
			kirimGalat(w, 404, "aksi tidak dikenal")
		}
	})

	m.HandleFunc("GET /api/program", func(w http.ResponseWriter, r *http.Request) {
		k := l.kfg.Ambil()
		d := l.daftarProgram()
		l.program.mu.Lock()
		galat := l.program.galat
		l.program.mu.Unlock()
		kirimJSON(w, map[string]any{"daftar": d, "saya": l.hashSaya(), "statistik": k.Statistik, "galat": galat,
			"menunggu_hapus": k.Statistik == statistikTak && k.StatistikID != "" && k.StatistikTunda == "", "tersimpan": k.StatistikTunda != ""})
	})
	m.HandleFunc("GET /api/program/pohon", func(w http.ResponseWriter, r *http.Request) {
		d, err := l.pohonProgram()
		if err != nil {
			kirimGalat(w, 500, err.Error())
			return
		}
		kirimJSON(w, map[string]any{"daftar": d, "waktu": time.Now().UnixMilli(), "inti": runtime.NumCPU()})
	})
	m.HandleFunc("POST /api/program/akhiri", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			PID   int   `json:"pid"`
			Mulai int64 `json:"mulai,string"`
			Anak  bool  `json:"anak"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		pesan, err := l.akhiriProses(q.PID, q.Mulai, q.Anak)
		if err != nil {
			kirimGalat(w, 409, err.Error())
			return
		}
		kirimJSON(w, map[string]string{"pesan": pesan})
	})
	m.HandleFunc("GET /api/program/pratinjau", func(w http.ResponseWriter, r *http.Request) { kirimJSON(w, l.calonStatistik()) })
	m.HandleFunc("POST /api/program/{aksi}", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Setuju *bool `json:"setuju"`
			Hapus  bool  `json:"hapus"` // bersama setuju=false: hapus data di server sekarang
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		var err error
		switch aksi := r.PathValue("aksi"); {
		case aksi == "statistik" && q.Setuju != nil:
			if err = l.aturStatistik(*q.Setuju, q.Hapus); err == nil {
				go l.urusStatistik()
			}
		case aksi == "kosongkan":
			err = l.kosongkanProgram()
		default:
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		if err != nil {
			kirimGalat(w, 500, err.Error())
			return
		}
		kirimJSON(w, map[string]bool{"ok": true})
	})

	m.HandleFunc("POST /api/virus", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID   int    `json:"id"`
			Aksi string `json:"aksi"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		p, err := l.tindakVirus(q.ID, q.Aksi)
		if err != nil {
			kirimGalat(w, 400, err.Error())
			return
		}
		kirimJSON(w, map[string]string{"pesan": p})
	})

	m.HandleFunc("POST /api/sampel", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID      string `json:"id"`
			Jalur   string `json:"jalur"`
			Catatan string `json:"catatan"`
			Setuju  bool   `json:"setuju"`
		}
		if bacaJSON(r, &q) != nil || !q.Setuju {
			kirimGalat(w, 400, "pengiriman sampel harus disetujui dulu")
			return
		}
		pesan, err := l.kirimSampel(q.ID, q.Jalur, q.Catatan)
		if err != nil {
			l.catat("galat", "Kirim sampel: %v", err)
			kirimGalat(w, 502, "Sampel gagal dikirim: "+err.Error())
			return
		}
		kirimJSON(w, map[string]string{"pesan": pesan})
	})

	m.HandleFunc("GET /api/buronan", func(w http.ResponseWriter, r *http.Request) {
		d, galat := l.buronanMenunggu()
		kirimJSON(w, map[string]any{"daftar": d, "galat": galat, "mode": l.kfg.Ambil().Buronan})
	})
	m.HandleFunc("POST /api/buronan/{aksi}", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			SHA256 string  `json:"sha256"`
			Setuju *bool   `json:"setuju"`
			Mode   *string `json:"mode"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		pesan := "Tersimpan"
		var err error
		switch aksi := r.PathValue("aksi"); {
		case aksi == "jawab" && q.Setuju != nil:
			pesan, err = l.jawabBuronan(q.SHA256, *q.Setuju)
		case aksi == "mode" && q.Mode != nil:
			if err = l.aturBuronan(*q.Mode); err == nil {
				go l.periksaBuronan()
			}
		default:
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		if err != nil {
			kirimGalat(w, 502, err.Error())
			return
		}
		kirimJSON(w, map[string]string{"pesan": pesan})
	})

	m.HandleFunc("POST /api/atur", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Fitur string `json:"fitur"`
			Aktif bool   `json:"aktif"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		l.batalLengkap(q.Fitur)
		var pesan string
		switch q.Fitur {
		case "pantau":
			l.kfg.Ubah(func(k *Konfigurasi) { k.PantauAktif = q.Aktif })
			l.aturPantau(q.Aktif)
			pesan = "ok"
		case "web":
			pesan = l.terapkanWeb(q.Aktif)
		case "ip":
			pesan = l.terapkanIP(q.Aktif)
		case "aplikasi":
			l.kfg.Ubah(func(k *Konfigurasi) { k.PerbaruiAplikasi = q.Aktif })
			pesan = "Pembaruan aplikasi otomatis DIMATIKAN"
			if q.Aktif {
				pesan = "Pembaruan aplikasi otomatis AKTIF"
			}
		case "usb":
			l.kfg.Ubah(func(k *Konfigurasi) { k.PindaiUSB = q.Aktif })
			pesan = "Pindai flashdisk otomatis DIMATIKAN"
			if q.Aktif {
				pesan = "Pindai flashdisk otomatis AKTIF"
			}
		case "catat_program":
			l.kfg.Ubah(func(k *Konfigurasi) { k.CatatProgram = q.Aktif })
			pesan = "Pencatatan program berjalan DIMATIKAN"
			if q.Aktif {
				pesan = "Pencatatan program berjalan AKTIF"
			}
		case "perilaku":
			l.kfg.Ubah(func(k *Konfigurasi) { k.Perilaku = q.Aktif })
			pesan = "Deteksi perilaku DIMATIKAN"
			if q.Aktif {
				pesan = "Deteksi perilaku AKTIF"
			}
		case "perilaku_bekukan":
			l.kfg.Ubah(func(k *Konfigurasi) { k.PerilakuBekukan = q.Aktif })
			pesan = "Perilaku berbahaya hanya akan DIPERINGATKAN"
			if q.Aktif {
				pesan = "Perilaku berbahaya akan dibekukan dulu"
			}
		case "matikan_virus":
			l.kfg.Ubah(func(k *Konfigurasi) { k.MatikanVirus = q.Aktif })
			pesan = "Virus yang sedang berjalan hanya akan DILAPORKAN"
			if q.Aktif {
				pesan = "Virus yang sedang berjalan akan dihentikan"
			}
		case "pantau_saja":
			pesan = l.aturPantauSaja(q.Aktif)
		case "ransomware":
			var err error
			if pesan, err = l.aturRansomware(q.Aktif); err != nil {
				pesan = err.Error()
			}
		case "lan_jaga":
			l.kfg.Ubah(func(k *Konfigurasi) { k.LANJaga = q.Aktif })
			pesan = "Penjaga LAN DIMATIKAN"
			if q.Aktif {
				pesan = "Penjaga LAN AKTIF"
			}
		case "lan_perangkap", "lan_login":
			pesan = l.aturPelengkapLAN(q.Fitur, q.Aktif)
		case "lan_baru":
			l.kfg.Ubah(func(k *Konfigurasi) { k.LANBaru = q.Aktif })
			pesan = "Pemberitahuan perangkat baru DIMATIKAN"
			if q.Aktif {
				pesan = "Pemberitahuan perangkat baru AKTIF"
			}
		case "autostart":
			pesan = "ok"
			if modeService {
				kirimGalat(w, 409, "Perlindungan dijalankan Service Windows, jadi selalu menyala bersama komputer.")
				return
			}
			if err := sistem.Autostart(q.Aktif); err != nil {
				pesan = err.Error()
			}
		default:
			kirimGalat(w, 404, "fitur tidak dikenal")
			return
		}
		l.catat("info", "%s", pesan)
		kirimJSON(w, map[string]string{"pesan": pesan})
	})

	m.HandleFunc("POST /api/ransomware/selesai", func(w http.ResponseWriter, r *http.Request) {
		pesan, err := l.selesaiRansomware()
		if err != nil {
			kirimGalat(w, 409, err.Error())
			return
		}
		l.catat("info", "Peringatan ransomware ditutup pengguna. %s", pesan)
		kirimJSON(w, map[string]string{"pesan": pesan})
	})
	m.HandleFunc("POST /api/ransomware/pelaku", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID   int    `json:"id"`
			Aksi string `json:"aksi"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		pesan, err := l.tindakPelaku(q.ID, q.Aksi)
		if err != nil {
			kirimGalat(w, 409, err.Error())
			return
		}
		kirimJSON(w, map[string]string{"pesan": pesan})
	})
	m.HandleFunc("POST /api/ransomware/cabut-izin", func(w http.ResponseWriter, r *http.Request) {
		if err := l.kfg.Ubah(func(k *Konfigurasi) { k.RansomDiizinkan = nil }); err != nil {
			kirimGalat(w, 500, err.Error())
			return
		}
		l.catat("info", "Perisai Ransomware: semua izin program dicabut")
		kirimJSON(w, map[string]string{"pesan": "Semua izin program dicabut"})
	})
	m.HandleFunc("GET /api/ransomware/laporan", func(w http.ResponseWriter, r *http.Request) {
		a := l.alarmRansomware()
		if a == nil {
			kirimGalat(w, 404, "tidak ada peringatan ransomware")
			return
		}
		kirimJSON(w, l.susunLaporan(a))
	})
	m.HandleFunc("POST /api/ransomware/laporan", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Setuju bool `json:"setuju"`
		}
		if bacaJSON(r, &q) != nil || !q.Setuju {
			kirimGalat(w, 400, "pengiriman laporan harus disetujui dulu")
			return
		}
		pesan, err := l.kirimDarurat()
		if err != nil {
			kirimGalat(w, 502, "Laporan belum terkirim: "+err.Error())
			return
		}
		kirimJSON(w, map[string]string{"pesan": pesan})
	})
	m.HandleFunc("POST /api/darurat", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Mode   string `json:"mode"`
			Kontak string `json:"kontak"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		if err := l.aturDarurat(q.Mode, q.Kontak); err != nil {
			kirimGalat(w, 400, err.Error())
			return
		}
		kirimJSON(w, map[string]string{"pesan": "Tersimpan"})
	})
	m.HandleFunc("POST /api/jadwal", func(w http.ResponseWriter, r *http.Request) {
		var q Jadwal
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		if err := l.aturJadwal(q); err != nil {
			kirimGalat(w, 400, err.Error())
			return
		}
		l.catat("info", "Jadwal pindai cepat diubah: %s", map[string]string{"": "mati", jadwalHarian: "tiap hari", jadwalMingguan: "tiap minggu"}[q.Jenis])
		kirimJSON(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("GET /api/keamanan", func(w http.ResponseWriter, r *http.Request) {
		d, err := sistem.PeriksaKeamanan()
		if err != nil {
			kirimGalat(w, 501, err.Error())
			return
		}
		l.catatPerlindungan(d) // ikon dan Ringkasan langsung ikut; pengguna sudah melihatnya, jadi tanpa notifikasi
		kirimJSON(w, d)
	})

	m.HandleFunc("POST /api/perbarui", func(w http.ResponseWriter, r *http.Request) { kirimJSON(w, l.perbarui()) })

	m.HandleFunc("POST /api/keluar", func(w http.ResponseWriter, r *http.Request) {
		if modeService {
			kirimGalat(w, 409, "Perlindungan dijalankan Service Windows; hentikan lewat Windows.")
			return
		}
		kirimJSON(w, map[string]bool{"ok": true})
		time.AfterFunc(300*time.Millisecond, l.keluar)
	})
	// Pemasangan berjalan di proses lain (UAC), yang lalu menghentikan proses ini.
	m.HandleFunc("POST /api/pasang", func(w http.ResponseWriter, r *http.Request) {
		if err := mintaPasang(l.dir); err != nil {
			kirimGalat(w, 409, err.Error())
			return
		}
		kirimJSON(w, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/aplikasi/cek", func(w http.ResponseWriter, r *http.Request) {
		if _, _, err := l.cekAplikasi(); err != nil {
			kirimGalat(w, 502, "cek versi gagal: "+err.Error())
			return
		}
		kirimJSON(w, l.keadaanAplikasi())
	})
	m.HandleFunc("POST /api/aplikasi/pasang", func(w http.ResponseWriter, r *http.Request) {
		if t := l.salinTugas(); t != nil && t.Berjalan {
			kirimGalat(w, 409, errMemindai.Error())
			return
		}
		if l.keadaanAplikasi().Proses {
			kirimGalat(w, 409, "pembaruan aplikasi sedang berjalan")
			return
		}
		go l.pasangAplikasi(false)
		kirimJSON(w, map[string]bool{"ok": true})
	})

	m.HandleFunc("GET /api/firewall", func(w http.ResponseWriter, r *http.Request) { kirimJSON(w, l.kfg.Ambil().AturanFirewall) })
	m.HandleFunc("POST /api/firewall/{aksi}", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Program string `json:"program"`
			Nama    string `json:"nama"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		var err error
		switch r.PathValue("aksi") {
		case "blokir":
			err = l.blokirProgram(q.Program)
		case "hapus":
			err = l.hapusAturan(q.Nama)
		}
		if err != nil {
			kirimGalat(w, 400, err.Error())
			return
		}
		kirimJSON(w, map[string]bool{"ok": true})
	})

	m.HandleFunc("GET /api/lan", func(w http.ResponseWriter, r *http.Request) { l.apiLAN(w) })
	m.HandleFunc("GET /api/lan/periksa", func(w http.ResponseWriter, r *http.Request) {
		b, bagi, err := sistem.PeriksaLAN()
		if err != nil {
			kirimGalat(w, 501, err.Error())
			return
		}
		if bagi == nil {
			bagi = []sistem.Berbagi{}
		}
		kirimJSON(w, map[string]any{"butir": b, "berbagi": bagi})
	})
	m.HandleFunc("POST /api/lan/{aksi}", l.apiAksiLAN)

	m.HandleFunc("GET /api/koneksi", func(w http.ResponseWriter, r *http.Request) {
		k, err := internet.DaftarKoneksi(l.daftarIP())
		if err != nil {
			kirimGalat(w, 500, err.Error())
			return
		}
		if k == nil {
			k = []internet.Koneksi{}
		}
		kirimJSON(w, k)
	})

	m.HandleFunc("GET /api/startup", func(w http.ResponseWriter, r *http.Request) {
		type baris struct {
			sistem.Temuan
			Program string      `json:"program"`
			Skrip   bool        `json:"skrip"`
			Hasil   mesin.Hasil `json:"hasil"`
		}
		daftar, galat := sistem.DaftarOtomatis()
		l.ingatTemuan(daftar)
		out := []baris{}
		for _, t := range daftar {
			p, skrip, h := l.periksaOtomatis(t)
			out = append(out, baris{t, p, skrip, h})
		}
		kirimJSON(w, map[string]any{"daftar": out, "galat": galat, "admin": sistem.Admin()})
	})

	m.HandleFunc("POST /api/startup/cari", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Program string `json:"program"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		h, err := sistem.CariSumber(q.Program)
		if err != nil {
			kirimGalat(w, 400, err.Error())
			return
		}
		h.Lengkapi(l.riwayatNyala(q.Program))
		l.ingatTemuan(h.Temuan)
		kirimJSON(w, h)
	})
	// Hanya temuan yang pernah ditampilkan yang bisa dimatikan, bukan service/tugas sembarang.
	m.HandleFunc("POST /api/startup/matikan", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Jenis  string `json:"jenis"`
			Lokasi string `json:"lokasi"`
			Nama   string `json:"nama"`
		}
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		l.mu.Lock()
		t, ada := l.temuan[[3]string{q.Jenis, q.Lokasi, q.Nama}]
		l.mu.Unlock()
		if !ada {
			kirimGalat(w, 404, "sumber tidak dikenal; muat ulang daftarnya")
			return
		}
		pesan, err := sistem.MatikanSumber(t)
		if err != nil {
			kirimGalat(w, 400, err.Error())
			return
		}
		l.catat("info", "Sumber startup dimatikan [%s] %s: %s", t.Jenis, t.Nama, pesan)
		kirimJSON(w, map[string]string{"pesan": pesan})
	})

	m.HandleFunc("GET /api/konfigurasi", func(w http.ResponseWriter, r *http.Request) {
		k := l.kfg.Ambil()
		for i := range k.Sumber {
			if k.Sumber[i].HeaderNilai != "" {
				k.Sumber[i].HeaderNilai = "********"
			}
		}
		kirimJSON(w, k)
	})
	m.HandleFunc("POST /api/konfigurasi", func(w http.ResponseWriter, r *http.Request) {
		var q Konfigurasi
		if bacaJSON(r, &q) != nil {
			kirimGalat(w, 400, "permintaan salah")
			return
		}
		lama := l.kfg.Ambil()
		l.kfg.Ubah(func(k *Konfigurasi) {
			k.FolderPantau = bersihkan(q.FolderPantau)
			k.Pengecualian = bersihkan(q.Pengecualian)
			k.DomainDiizinkan = bersihkan(q.DomainDiizinkan)
			k.KarantinaOtomatis = q.KarantinaOtomatis
			k.KarantinaMencurigakan = q.KarantinaMencurigakan
			if q.MaksUkuranMB > 0 {
				k.MaksUkuranMB = q.MaksUkuranMB
			}
			if q.PerbaruiOtomatisJam >= 0 {
				k.PerbaruiOtomatisJam = q.PerbaruiOtomatisJam
			}
			if len(q.Sumber) > 0 {
				for i := range q.Sumber {
					if q.Sumber[i].HeaderNilai == "********" {
						for _, s := range lama.Sumber {
							if s.Nama == q.Sumber[i].Nama {
								q.Sumber[i].HeaderNilai = s.HeaderNilai
							}
						}
					}
				}
				k.Sumber = q.Sumber
			}
		})
		l.muatBasis()
		if l.kfg.Ambil().PantauAktif {
			l.aturPantau(true)
		}
		l.catat("info", "Pengaturan disimpan")
		kirimJSON(w, map[string]bool{"ok": true})
	})
	return m
}

func bersihkan(s []string) []string {
	out := []string{}
	for _, x := range s {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// dengarkan membuka port lokal; gagal berarti aplikasi sudah berjalan.
func dengarkan(port int) (net.Listener, error) {
	return net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
}
