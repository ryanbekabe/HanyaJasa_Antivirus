package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"

	"hanyajasa/antivirus/pusat/protokol"
)

// Kabar ke tim IT lewat bot Telegram. Satu-satunya data yang keluar dari jaringan lokal, dan hanya setelah dinyalakan:
// nama komputer, nama ancaman, tindakannya, dan perlindungan yang mati. Bot ini tidak menerima perintah.

var alamatTelegram = "https://api.telegram.org"

type setelanTelegram struct {
	Token string `json:"token"`
	Chat  string `json:"chat"`
	Judul string `json:"judul"`
}

type telegram struct {
	jalur string
	klien *http.Client

	ganti    sync.Mutex // satu pengiriman atau perubahan setelan dalam satu waktu
	mu       sync.Mutex
	s        setelanTelegram
	terakhir time.Time
	galat    string
}

type tampilTelegram struct {
	Aktif    bool      `json:"aktif"`
	Judul    string    `json:"judul"`
	Terakhir time.Time `json:"terakhir"`
	Galat    string    `json:"galat"`
}

func telegramBaru(dir string) (*telegram, error) {
	t := &telegram{jalur: filepath.Join(dir, "telegram.json"), klien: &http.Client{Timeout: 20 * time.Second}}
	b, err := os.ReadFile(t.jalur)
	if err == nil {
		err = json.Unmarshal(b, &t.s)
	} else if os.IsNotExist(err) {
		return t, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t.jalur, err)
	}
	return t, nil
}

func (t *telegram) setelan() setelanTelegram {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.s
}

// simpan dengan setelan kosong = matikan.
func (t *telegram) simpan(s setelanTelegram) error {
	b, _ := json.Marshal(s)
	if err := tulisAman(t.jalur, b); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.s, t.galat = s, ""
	return nil
}

func (t *telegram) tampil() tampilTelegram {
	t.mu.Lock()
	defer t.mu.Unlock()
	return tampilTelegram{Aktif: t.s.Token != "", Judul: t.s.Judul, Terakhir: t.terakhir, Galat: t.galat}
}

type galatTelegram struct {
	pesan  string
	tunggu time.Duration // diminta Telegram karena terlalu sering
	pindah string        // grup dinaikkan menjadi supergrup dan nomornya berganti
}

func (g galatTelegram) Error() string { return "Telegram: " + g.pesan }

var (
	reToken = regexp.MustCompile(`^\d{5,20}:[A-Za-z0-9_-]{30,64}$`)
	reChat  = regexp.MustCompile(`^-?\d{1,20}$`)
)

func (t *telegram) panggil(ctx context.Context, token, metode string, isi, hasil any) error {
	b, _ := json.Marshal(isi)
	r, err := http.NewRequestWithContext(ctx, "POST", alamatTelegram+"/bot"+token+"/"+metode, bytes.NewReader(b))
	if err != nil {
		return errors.New("alamat Telegram salah")
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := t.klien.Do(r)
	if err != nil {
		var u *url.Error // pesan aslinya memuat alamat lengkap, termasuk token
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("tidak bisa menghubungi Telegram: %w", err)
	}
	defer res.Body.Close()
	var j struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
		Parameters  struct {
			RetryAfter int   `json:"retry_after"`
			Migrate    int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&j); err != nil {
		return fmt.Errorf("jawaban Telegram tidak dikenal (HTTP %d)", res.StatusCode)
	}
	if !j.OK {
		g := galatTelegram{pesan: protokol.Rapi(j.Description, 200), tunggu: time.Duration(antara(j.Parameters.RetryAfter, 0, 3600)) * time.Second}
		if j.Parameters.Migrate != 0 {
			g.pindah = strconv.FormatInt(j.Parameters.Migrate, 10)
		}
		return g
	}
	if hasil == nil {
		return nil
	}
	return json.Unmarshal(j.Result, hasil)
}

// pesan dikirim sebagai teks biasa: nama komputer dan ancaman berasal dari luar.
func (t *telegram) pesan(ctx context.Context, s setelanTelegram, teks string) error {
	return t.panggil(ctx, s.Token, "sendMessage", map[string]any{"chat_id": s.Chat, "text": teks, "link_preview_options": map[string]bool{"is_disabled": true}}, nil)
}

type tujuanTelegram struct {
	ID    string `json:"id"`
	Judul string `json:"judul"`
}

// cari menampilkan grup atau orang yang baru saja menulis kepada bot, supaya nomornya tidak perlu dicari sendiri.
func (t *telegram) cari(ctx context.Context, token string) ([]tujuanTelegram, error) {
	type chat struct {
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		Nama     string `json:"first_name"`
		Belakang string `json:"last_name"`
	}
	var u []struct {
		Message *struct{ Chat chat } `json:"message"`
		Anggota *struct{ Chat chat } `json:"my_chat_member"`
	}
	if err := t.panggil(ctx, token, "getUpdates", map[string]any{"timeout": 0, "allowed_updates": []string{"message", "my_chat_member"}}, &u); err != nil {
		return nil, err
	}
	o, ada := []tujuanTelegram{}, map[int64]bool{}
	for i := len(u) - 1; i >= 0; i-- {
		var c chat
		switch {
		case u[i].Message != nil:
			c = u[i].Message.Chat
		case u[i].Anggota != nil:
			c = u[i].Anggota.Chat
		}
		if c.ID == 0 || ada[c.ID] {
			continue
		}
		ada[c.ID] = true
		j := protokol.Rapi(c.Title, 80)
		if j == "" {
			j = protokol.Rapi(c.Nama+" "+c.Belakang, 80)
		}
		o = append(o, tujuanTelegram{strconv.FormatInt(c.ID, 10), j})
	}
	return o, nil
}

// kabarkan mengirim yang belum dikabarkan. Baru ditandai setelah Telegram menerimanya, jadi yang gagal dicoba lagi.
func (s *server) kabarkan(ctx context.Context, kini time.Time) error {
	t := s.tg
	t.ganti.Lock()
	defer t.ganti.Unlock()
	st := t.setelan()
	if st.Token == "" {
		return nil
	}
	teks, tandai := s.g.kabarTertunda(kini)
	if teks == "" {
		return nil
	}
	err := t.pesan(ctx, st, teks)
	var g galatTelegram
	if errors.As(err, &g) && g.pindah != "" {
		st.Chat = g.pindah
		if err = t.simpan(st); err == nil {
			err = t.pesan(ctx, st, teks)
		}
	}
	if err == nil {
		tandai()
	}
	t.mu.Lock()
	semula := t.galat
	t.galat = ""
	if err != nil {
		t.galat = err.Error()
	} else {
		t.terakhir = kini
	}
	t.mu.Unlock()
	if err != nil && semula == "" {
		log.Print("kabar gagal dikirim: ", err)
	}
	return err
}

const (
	jedaKabar = 20 * time.Second // sekaligus mengumpulkan kejadian yang datang bersamaan ke satu pesan
	maksJeda  = 10 * time.Minute
)

func (s *server) jagaKabar(ctx context.Context) {
	jeda := jedaKabar
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(jeda):
		}
		err := s.kabarkan(ctx, time.Now())
		if err == nil {
			jeda = jedaKabar
			continue
		}
		jeda = min(jeda*2, maksJeda)
		var g galatTelegram
		if errors.As(err, &g) {
			jeda = max(jeda, g.tunggu)
		}
	}
}
