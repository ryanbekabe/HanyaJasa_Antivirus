package main

import (
	"embed"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"hanyajasa/antivirus/pusat/protokol"
)

//go:embed web
var berkasWeb embed.FS

type server struct {
	dir    string
	alamat string // yang ditulis di kode pendaftaran
	sidik  string
	g      *gudang
	masuk  *penjagaMasuk
	tg     *telegram
}

func serverBaru(dir, alamat, sidik string) (*server, error) {
	g, err := bukaGudang(dir)
	if err != nil {
		return nil, err
	}
	tg, err := telegramBaru(dir)
	if err != nil {
		return nil, err
	}
	return &server{tg: tg, dir: dir, alamat: alamat, sidik: sidik, g: g, masuk: &penjagaMasuk{sesi: map[string]time.Time{}, gagal: map[string]gagalMasuk{}}}, nil
}

func kirim(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func tolak(w http.ResponseWriter, kode int, pesan string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(kode)
	json.NewEncoder(w).Encode(map[string]string{"galat": pesan})
}

// hasil menjawab permintaan yang hanya bisa berhasil atau gagal.
func hasil(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		kirim(w, map[string]bool{"ok": true})
	case errors.Is(err, errTidakAda):
		tolak(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errKode), errors.Is(err, errPenuh):
		tolak(w, http.StatusForbidden, err.Error())
	default:
		log.Print("gagal menyimpan: ", err)
		tolak(w, http.StatusInternalServerError, "gagal menyimpan di Pusat")
	}
}

func baca(w http.ResponseWriter, r *http.Request, v any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		tolak(w, http.StatusUnsupportedMediaType, "harus JSON")
		return false
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, protokol.MaksIsi)).Decode(v) != nil {
		tolak(w, http.StatusBadRequest, "permintaan salah")
		return false
	}
	return true
}

func alamatIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

const namaKuki = "__Host-hjpusat"

func (s *server) rute() http.Handler {
	m := http.NewServeMux()
	for jalur, b := range map[string][2]string{"GET /{$}": {"index.html", "text/html"}, "GET /pusat.js": {"pusat.js", "text/javascript"}, "GET /pusat.css": {"pusat.css", "text/css"}} {
		isi, err := berkasWeb.ReadFile("web/" + b[0])
		if err != nil {
			panic(err)
		}
		m.HandleFunc(jalur, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", b[1]+"; charset=utf-8")
			w.Write(isi)
		})
	}

	// ---------- Dipanggil komputer ----------
	m.HandleFunc("POST /agen/daftar", func(w http.ResponseWriter, r *http.Request) {
		var q protokol.Daftar
		if !baca(w, r, &q) {
			return
		}
		t, err := s.g.daftarkan(q, alamatIP(r))
		if err != nil {
			hasil(w, err)
			return
		}
		kirim(w, t)
	})
	agen := func(f func(w http.ResponseWriter, r *http.Request, id string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			id, token, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
			if !s.g.kenal(id, token) {
				tolak(w, http.StatusUnauthorized, "komputer ini tidak terdaftar")
				return
			}
			f(w, r, id)
		}
	}
	m.HandleFunc("POST /agen/lapor", agen(func(w http.ResponseWriter, r *http.Request, id string) {
		var q protokol.Laporan
		if !baca(w, r, &q) {
			return
		}
		t, err := s.g.terima(id, q, alamatIP(r))
		if err != nil {
			hasil(w, err)
			return
		}
		kirim(w, t)
	}))
	m.HandleFunc("POST /agen/lepas", agen(func(w http.ResponseWriter, r *http.Request, id string) {
		hasil(w, s.g.hapusKomputer(alamatIP(r)+" (dilepas dari komputernya)", id))
	}))

	// ---------- Dipanggil dasbor ----------
	m.HandleFunc("POST /api/masuk", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Sandi string `json:"sandi"`
		}
		if !baca(w, r, &q) {
			return
		}
		ip := alamatIP(r)
		if !s.masuk.izinkan(ip, time.Now()) {
			tolak(w, http.StatusTooManyRequests, "Terlalu banyak percobaan. Coba lagi 15 menit lagi.")
			return
		}
		s.masuk.kerja.Lock()
		cocok := len(q.Sandi) <= 200 && cocokSandi(s.dir, strings.TrimSpace(q.Sandi))
		s.masuk.kerja.Unlock()
		if !cocok {
			s.g.catat(ip, "Gagal masuk ke dasbor")
			tolak(w, http.StatusForbidden, "Sandi salah")
			return
		}
		if err := s.g.catat(ip, "Masuk ke dasbor"); err != nil {
			hasil(w, err)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: namaKuki, Value: s.masuk.buka(ip, time.Now()), Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(umurSesi.Seconds())})
		kirim(w, map[string]bool{"ok": true})
	})
	admin := func(f http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(namaKuki)
			if err != nil || !s.masuk.sah(c.Value, time.Now()) {
				tolak(w, http.StatusUnauthorized, "belum masuk")
				return
			}
			f(w, r)
		}
	}
	m.HandleFunc("GET /api/data", admin(func(w http.ResponseWriter, r *http.Request) {
		t := s.g.tampilkan(time.Now())
		t.Telegram = s.tg.tampil()
		kirim(w, t)
	}))
	m.HandleFunc("POST /api/keluar", admin(func(w http.ResponseWriter, r *http.Request) {
		if !baca(w, r, &struct{}{}) {
			return
		}
		c, _ := r.Cookie(namaKuki)
		s.masuk.tutup(c.Value)
		http.SetCookie(w, &http.Cookie{Name: namaKuki, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		kirim(w, map[string]bool{"ok": true})
	}))
	m.HandleFunc("POST /api/kode", admin(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Jumlah int `json:"jumlah"`
			Jam    int `json:"jam"`
		}
		if !baca(w, r, &q) {
			return
		}
		if q.Jumlah < 1 || q.Jumlah > 200 || q.Jam < 1 || q.Jam > 168 {
			tolak(w, http.StatusBadRequest, "Jumlah 1-200 komputer, masa berlaku 1-168 jam")
			return
		}
		rahasia, err := s.g.buatKode(alamatIP(r), q.Jumlah, q.Jam)
		if err != nil {
			hasil(w, err)
			return
		}
		kirim(w, map[string]string{"kode": protokol.Kode{Alamat: s.alamat, Sidik: s.sidik, Rahasia: rahasia}.String()})
	}))
	// token kosong = pakai yang sudah tersimpan
	tokenDari := func(w http.ResponseWriter, token string) (string, bool) {
		if token = strings.TrimSpace(token); token == "" {
			token = s.tg.setelan().Token
		}
		if !reToken.MatchString(token) {
			tolak(w, http.StatusBadRequest, "Token bot salah. Salin seluruhnya dari @BotFather.")
			return "", false
		}
		return token, true
	}
	m.HandleFunc("POST /api/telegram/cari", admin(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Token string `json:"token"`
		}
		if !baca(w, r, &q) {
			return
		}
		token, ok := tokenDari(w, q.Token)
		if !ok {
			return
		}
		d, err := s.tg.cari(r.Context(), token)
		if err != nil {
			tolak(w, http.StatusBadGateway, err.Error())
			return
		}
		kirim(w, d)
	}))
	m.HandleFunc("POST /api/telegram/simpan", admin(func(w http.ResponseWriter, r *http.Request) {
		var q setelanTelegram
		if !baca(w, r, &q) {
			return
		}
		token, ok := tokenDari(w, q.Token)
		if !ok {
			return
		}
		if !reChat.MatchString(q.Chat) {
			tolak(w, http.StatusBadRequest, "Pilih dulu grup atau penerimanya")
			return
		}
		q.Token, q.Judul = token, protokol.Rapi(q.Judul, 80)
		s.tg.ganti.Lock()
		defer s.tg.ganti.Unlock()
		if err := s.tg.pesan(r.Context(), q, "HanyaJasa Pusat tersambung. Ancaman dan perlindungan yang mati akan dikabarkan di sini."); err != nil {
			tolak(w, http.StatusBadGateway, err.Error())
			return
		}
		if s.tg.setelan().Token == "" {
			if err := s.g.anggapDikabari(time.Now()); err != nil {
				hasil(w, err)
				return
			}
		}
		if err := s.tg.simpan(q); err != nil {
			hasil(w, err)
			return
		}
		hasil(w, s.g.catat(alamatIP(r), "Kabar Telegram dikirim ke %s", q.Judul))
	}))
	m.HandleFunc("POST /api/telegram/mati", admin(func(w http.ResponseWriter, r *http.Request) {
		if !baca(w, r, &struct{}{}) {
			return
		}
		s.tg.ganti.Lock()
		defer s.tg.ganti.Unlock()
		if err := s.tg.simpan(setelanTelegram{}); err != nil {
			hasil(w, err)
			return
		}
		hasil(w, s.g.catat(alamatIP(r), "Kabar Telegram dimatikan"))
	}))
	type sasaran struct {
		ID       string `json:"id"`
		Komputer string `json:"komputer"`
	}
	ubah := func(f func(dari string, q sasaran) error) http.HandlerFunc {
		return admin(func(w http.ResponseWriter, r *http.Request) {
			var q sasaran
			if baca(w, r, &q) {
				hasil(w, f(alamatIP(r), q))
			}
		})
	}
	m.HandleFunc("POST /api/kode/batal", ubah(func(d string, q sasaran) error { return s.g.batalkanKode(d, q.ID) }))
	m.HandleFunc("POST /api/komputer/hapus", ubah(func(d string, q sasaran) error { return s.g.hapusKomputer(d, q.ID) }))
	m.HandleFunc("POST /api/kejadian/selesai", ubah(func(d string, q sasaran) error { return s.g.selesaikan(d, q.Komputer, q.ID) }))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		m.ServeHTTP(w, r)
	})
}
