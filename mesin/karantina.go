package mesin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"hanyajasa/antivirus/sistem"
)

// Berkas di karantina diacak dengan XOR agar tidak bisa dijalankan
// atau terdeteksi ulang, lalu berkas aslinya dihapus.
const kunciXOR = 0xA5

// ItemKarantina adalah catatan satu berkas yang dikarantina.
type ItemKarantina struct {
	ID      string    `json:"id"`
	Asal    string    `json:"asal"`
	Ancaman string    `json:"ancaman"`
	SHA256  string    `json:"sha256"`
	Ukuran  int64     `json:"ukuran"`
	Waktu   time.Time `json:"waktu"`

	Unduhan *sistem.Unduhan `json:"unduhan,omitempty"`
}

// Karantina mengelola folder karantina.
type Karantina struct{ Dir string }

func idAcak() string {
	b := make([]byte, 8)
	rand.Read(b)
	return time.Now().Format("20060102-150405-") + hex.EncodeToString(b)[:8]
}

func salinXOR(dst io.Writer, src io.Reader) (int64, error) {
	buf := make([]byte, 64*1024)
	var n int64
	for {
		k, err := src.Read(buf)
		for i := 0; i < k; i++ {
			buf[i] ^= kunciXOR
		}
		if k > 0 {
			if _, e := dst.Write(buf[:k]); e != nil {
				return n, e
			}
			n += int64(k)
		}
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return n, err
		}
	}
}

// Masukkan memindahkan berkas ke karantina.
func (k *Karantina) Masukkan(jalur, ancaman, sha string) (ItemKarantina, error) {
	return k.MasukkanLalu(jalur, ancaman, sha, nil)
}

// Ketat dinyalakan saat berjalan sebagai service, yang berhak menghapus apa pun: hanya berkas yang isinya sama dengan
// yang diperiksa yang boleh dihapus, walau foldernya ditukar akun biasa di tengah jalan.
var Ketat bool

var ErrBerubah = errors.New("berkasnya berubah sejak diperiksa")

// bukaTerperiksa membuka berkas yang akan dihapus.
func bukaTerperiksa(j string) (*os.File, error) {
	if Ketat {
		return sistem.BukaUntukHapus(j)
	}
	return os.Open(j)
}

// HapusTerperiksa menghapus berkas bila isinya masih sama dengan sha.
func HapusTerperiksa(jalur, sha string) error {
	if !Ketat {
		return os.Remove(JalurMentah(jalur))
	}
	f, err := bukaTerperiksa(JalurMentah(jalur))
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sha) {
		return ErrBerubah
	}
	return sistem.HapusTerbuka(f)
}

// MasukkanLalu sama dengan Masukkan; bila berkas asli tidak bisa dihapus sekarang, hapusNanti dipanggil
// dan salinannya tetap disimpan di karantina selama hapusNanti berhasil.
func (k *Karantina) MasukkanLalu(jalur, ancaman, sha string, hapusNanti func(string) error) (ItemKarantina, error) {
	if err := os.MkdirAll(k.Dir, 0o700); err != nil {
		return ItemKarantina{}, err
	}
	abs := jalur
	if !filepath.IsAbs(abs) { // Abs di Windows membuang titik/spasi di akhir nama
		abs, _ = filepath.Abs(jalur)
	}
	src, err := bukaTerperiksa(JalurMentah(abs))
	if err != nil {
		return ItemKarantina{}, err
	}
	it := ItemKarantina{ID: idAcak(), Asal: abs, Ancaman: ancaman, SHA256: sha, Waktu: time.Now(), Unduhan: sistem.AsalUnduhan(JalurMentah(abs))}
	dst, err := os.OpenFile(filepath.Join(k.Dir, it.ID+".bin"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		src.Close()
		return it, err
	}
	h := sha256.New()
	it.Ukuran, err = salinXOR(dst, io.TeeReader(src, h))
	if e := dst.Close(); err == nil {
		err = e
	}
	if err == nil && Ketat {
		if err = ErrBerubah; strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sha) {
			err = sistem.HapusTerbuka(src)
		}
	}
	src.Close()
	if err == nil && !Ketat {
		if err = os.Remove(JalurMentah(abs)); err != nil && !os.IsNotExist(err) && hapusNanti != nil && hapusNanti(JalurMentah(abs)) == nil {
			err = nil
		}
	}
	if err != nil {
		os.Remove(filepath.Join(k.Dir, it.ID+".bin"))
		return it, fmt.Errorf("gagal mengkarantina: %w", err)
	}
	j, _ := json.MarshalIndent(it, "", "  ")
	return it, os.WriteFile(filepath.Join(k.Dir, it.ID+".json"), j, 0o600)
}

// Daftar mengembalikan isi karantina, terbaru dahulu.
func (k *Karantina) Daftar() []ItemKarantina {
	var out []ItemKarantina
	m, _ := filepath.Glob(filepath.Join(k.Dir, "*.json"))
	for _, f := range m {
		b, err := os.ReadFile(f)
		var it ItemKarantina
		if err == nil && json.Unmarshal(b, &it) == nil && it.ID != "" {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Waktu.After(out[j].Waktu) })
	return out
}

func (k *Karantina) cari(id string) (ItemKarantina, error) {
	if id == "" || strings.ContainsAny(id, `/\.`) {
		return ItemKarantina{}, fmt.Errorf("ID tidak sah")
	}
	b, err := os.ReadFile(filepath.Join(k.Dir, id+".json"))
	if err != nil {
		return ItemKarantina{}, fmt.Errorf("ID %s tidak ada di karantina", id)
	}
	var it ItemKarantina
	return it, json.Unmarshal(b, &it)
}

// Pulihkan mengembalikan berkas ke lokasi asal (atau nama baru bila sudah ada).
func (k *Karantina) Pulihkan(id string) (string, error) {
	it, err := k.cari(id)
	if err != nil {
		return "", err
	}
	tujuan := it.Asal
	if _, err := os.Stat(JalurMentah(tujuan)); err == nil {
		ext := filepath.Ext(tujuan)
		tujuan = strings.TrimSuffix(tujuan, ext) + " (dipulihkan)" + ext
	}
	if err := os.MkdirAll(JalurMentah(filepath.Dir(tujuan)), 0o755); err != nil {
		return "", err
	}
	if Ketat { // folder asalnya bisa saja sudah diganti tautan ke folder Windows
		asal := sistem.JalurPanjang(filepath.Dir(tujuan)) // nama pendek (RUNNER~1) bukan pengalihan
		if d, err := filepath.EvalSymlinks(asal); err != nil || !strings.EqualFold(d, asal) {
			return "", fmt.Errorf("folder asalnya sekarang dialihkan ke tempat lain: %s", d)
		}
	}
	src, err := os.Open(filepath.Join(k.Dir, id+".bin"))
	if err != nil {
		return "", err
	}
	defer src.Close()
	dst, err := os.OpenFile(JalurMentah(tujuan), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	_, err = salinXOR(dst, src)
	if e := dst.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(JalurMentah(tujuan))
		return "", err
	}
	src.Close()
	return tujuan, k.Hapus(id)
}

// Isi membaca isi asli berkas yang dikarantina, hanya di memori.
func (k *Karantina) Isi(id string, maks int64) ([]byte, error) {
	if _, err := k.cari(id); err != nil {
		return nil, err
	}
	b, err := BacaBatas(filepath.Join(k.Dir, id+".bin"), maks)
	for i := range b {
		b[i] ^= kunciXOR
	}
	return b, err
}

// BacaBatas membaca berkas biasa yang tidak kosong dan tidak lebih besar dari maks.
func BacaBatas(jalur string, maks int64) ([]byte, error) {
	f, err := os.Open(JalurMentah(jalur))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("bukan berkas biasa")
	}
	b, err := io.ReadAll(io.LimitReader(f, maks+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maks {
		return nil, fmt.Errorf("berkas lebih besar dari %d MB", maks>>20)
	}
	if len(b) == 0 {
		return nil, fmt.Errorf("berkas kosong")
	}
	return b, nil
}

// Hapus menghapus berkas dari karantina secara permanen.
func (k *Karantina) Hapus(id string) error {
	if _, err := k.cari(id); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(k.Dir, id+".bin")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Remove(filepath.Join(k.Dir, id+".json"))
}

// Cari mengembalikan catatan karantina berdasarkan ID.
func (k *Karantina) Cari(id string) (ItemKarantina, error) { return k.cari(id) }
