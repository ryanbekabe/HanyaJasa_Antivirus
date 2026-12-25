package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"hanyajasa/antivirus/pusat/protokol"
)

const tokenUji = "123456789:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

type botUji struct {
	pesan []string
	chat  []string
	jawab string // jawaban galat berikutnya
}

func bot(t *testing.T) *botUji {
	b := &botUji{}
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/bot"+tokenUji+"/") {
			fmt.Fprint(w, `{"ok":false,"description":"Unauthorized"}`)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/getUpdates") {
			fmt.Fprint(w, `{"ok":true,"result":[{"message":{"chat":{"id":7,"first_name":"Ani"}}},{"my_chat_member":{"chat":{"id":-100,"title":"Tim IT"}}},{"message":{"chat":{"id":-100,"title":"Tim IT"}}},{}]}`)
			return
		}
		var q struct {
			Chat string `json:"chat_id"`
			Text string `json:"text"`
		}
		json.NewDecoder(r.Body).Decode(&q)
		if j := b.jawab; j != "" {
			b.jawab = ""
			fmt.Fprint(w, j)
			return
		}
		b.pesan, b.chat = append(b.pesan, q.Text), append(b.chat, q.Chat)
		fmt.Fprint(w, `{"ok":true,"result":{}}`)
	}))
	lama := alamatTelegram
	alamatTelegram = h.URL
	t.Cleanup(func() { h.Close(); alamatTelegram = lama })
	return b
}

func (b *botUji) ambil() string {
	s := strings.Join(b.pesan, "\n=====\n")
	b.pesan = nil
	return s
}

func TestTelegram(t *testing.T) {
	u, b := ujiBaru(t), bot(t)
	for _, j := range []string{"cari", "simpan", "mati"} {
		if k := u.panggil("POST", "/api/telegram/"+j, "", struct{}{}, nil); k != 401 {
			t.Error(j, "tanpa masuk:", k)
		}
	}
	u.masuk()
	sah, _ := u.daftar(u.kode(1), "LOKET-1")
	n := 0
	l := protokol.Laporan{Nama: "LOKET-1", Pantau: true, Ransomware: true}
	lapor := func(nama, tindakan string) {
		t.Helper()
		l.Kejadian = nil
		if nama != "" {
			n++
			l.Kejadian = []protokol.Kejadian{{ID: fmt.Sprint(n), Waktu: time.Now(), Sumber: "Pemindaian", Tingkat: "Berbahaya", Nama: nama, Tindakan: tindakan, Kali: 1}}
		}
		if k := u.panggil("POST", "/agen/lapor", sah, l, nil); k != 200 {
			t.Fatal(k)
		}
	}
	kini := time.Now()
	kabar := func() string {
		t.Helper()
		if err := u.s.kabarkan(context.Background(), kini); err != nil {
			t.Fatal(err)
		}
		return b.ambil()
	}

	lapor("Uji.Lama", "Dikarantina")
	if s := kabar(); s != "" {
		t.Error("dikirim sebelum dinyalakan:", s)
	}
	if k := u.panggil("POST", "/api/telegram/cari", "", map[string]string{"token": "salah"}, nil); k != 400 {
		t.Error("token salah:", k)
	}
	var d []tujuanTelegram
	if k := u.panggil("POST", "/api/telegram/cari", "", map[string]string{"token": tokenUji}, &d); k != 200 || len(d) != 2 || d[0] != (tujuanTelegram{"-100", "Tim IT"}) || d[1].Judul != "Ani" {
		t.Fatal(k, d)
	}
	b.jawab = `{"ok":false,"description":"Forbidden: bot was kicked"}`
	st := setelanTelegram{tokenUji, "-100", "Tim IT"}
	if k := u.panggil("POST", "/api/telegram/simpan", "", st, nil); k != 502 || u.s.tg.tampil().Aktif {
		t.Error("tersimpan walau pesan uji gagal:", k)
	}
	if k := u.panggil("POST", "/api/telegram/simpan", "", st, nil); k != 200 || !strings.Contains(b.ambil(), "tersambung") {
		t.Fatal(k)
	}
	if s := kabar(); s != "" {
		t.Error("kejadian lama membanjiri grup:", s)
	}
	var data json.RawMessage
	u.panggil("GET", "/api/data", "", nil, &data)
	if strings.Contains(string(data), tokenUji) || !strings.Contains(string(data), "Tim IT") {
		t.Error("token bot keluar ke dasbor, atau keadaannya tidak tampil")
	}

	lapor("Uji.A", "Dikarantina")
	lapor("Uji.A", "Dikarantina")
	b.jawab = `{"ok":false,"description":"Too Many Requests","parameters":{"retry_after":9}}`
	if err := u.s.kabarkan(context.Background(), kini); err == nil || u.s.tg.tampil().Galat == "" {
		t.Fatal("kegagalan tidak tampak")
	}
	if s := kabar(); strings.Count(s, "LOKET-1: Uji.A (Berbahaya, Pemindaian). Dikarantina") != 1 || u.s.tg.tampil().Galat != "" {
		t.Errorf("setelah gagal harus dikirim lagi, sekali: %q", s)
	}
	lapor("Uji.A", "Dikarantina")
	if s := kabar(); s != "" {
		t.Error("ancaman yang sama dalam satu jam:", s)
	}
	kini = kini.Add(ulangKabar + time.Minute)
	lapor("Uji.A", "Dikarantina")
	if s := kabar(); !strings.Contains(s, "Uji.A") {
		t.Error("terulang setelah satu jam harus dikabarkan")
	}
	lapor("Uji.A", "Gagal dikarantina")
	if s := kabar(); !strings.Contains(s, "Gagal") {
		t.Error("tindakan berbeda harus dikabarkan")
	}

	// perlindungan mati: ditahan dulu, lalu dikabarkan sekali, lalu pulih sekali
	k := u.s.g.isi.Komputer[strings.Split(sah, ".")[0]]
	l.Pantau = false
	lapor("", "")
	if s := kabar(); s != "" {
		t.Error("jeda sebentar dikabarkan:", s)
	}
	kini = kini.Add(time.Hour) // komputernya mati selama itu
	if s := kabar(); s != "" {
		t.Error("komputer yang dimatikan dianggap perlindungannya mati lama:", s)
	}
	k.Kondisi["pantau"].Sejak = time.Now().Add(-tahanKabar - time.Minute)
	if s := kabar(); !strings.Contains(s, "PERLINDUNGAN KURANG\n- LOKET-1: Perlindungan waktu-nyata mati") {
		t.Errorf("%q", s)
	}
	if s := kabar(); s != "" {
		t.Error("dikabarkan dua kali:", s)
	}
	l.Pantau = true
	lapor("", "")
	if s := kabar(); !strings.Contains(s, "SUDAH PULIH\n- LOKET-1") {
		t.Errorf("%q", s)
	}
	if s := kabar(); s != "" || len(k.Kondisi) != 0 {
		t.Error("pulih dikabarkan dua kali:", s)
	}

	// grup berganti nomor, dan setelan bertahan
	lapor("Uji.B", "Dikarantina")
	b.jawab = `{"ok":false,"description":"group upgraded","parameters":{"migrate_to_chat_id":-200}}`
	if s := kabar(); !strings.Contains(s, "Uji.B") || b.chat[len(b.chat)-1] != "-200" {
		t.Error("grup yang berganti nomor:", s, b.chat)
	}
	if x, err := telegramBaru(u.s.dir); err != nil || x.s.Chat != "-200" {
		t.Error(err)
	}
	if k := u.panggil("POST", "/api/telegram/mati", "", struct{}{}, nil); k != 200 {
		t.Fatal(k)
	}
	if isi, _ := os.ReadFile(u.s.tg.jalur); strings.Contains(string(isi), tokenUji) {
		t.Error("token masih tersimpan setelah dimatikan")
	}
}

func TestTokenTidakBocorDiGalat(t *testing.T) {
	bot(t)
	alamatTelegram = "http://127.0.0.1:1"
	x, _ := telegramBaru(t.TempDir())
	if err := x.pesan(context.Background(), setelanTelegram{Token: tokenUji, Chat: "1"}, "x"); err == nil || strings.Contains(err.Error(), tokenUji) {
		t.Error(err)
	}
}

func TestPesanDipotong(t *testing.T) {
	a := []string{"ANCAMAN"}
	for range 100 {
		a = append(a, strings.Repeat("x", 200))
	}
	s := susunPesan(a, []string{"PERLINDUNGAN KURANG", "B"})
	if utf8.RuneCountInString(s) > 4096 || !strings.Contains(s, "lainnya ada di dasbor") || strings.Contains(s, "KURANG") {
		t.Error(utf8.RuneCountInString(s), s[len(s)-80:])
	}
	if susunPesan([]string{"ANCAMAN"}) != "" {
		t.Error("pesan kosong")
	}
}
