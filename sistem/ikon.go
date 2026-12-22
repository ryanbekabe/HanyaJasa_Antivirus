package sistem

import (
	"bytes"
	"encoding/binary"
)

// Warna adalah keadaan yang ditunjukkan ikon di dekat jam.
type Warna int

const (
	Hijau  Warna = iota // terlindungi
	Kuning              // sebagian perlindungan mati
	Merah               // ada ancaman yang belum dilihat
)

// MenuTray adalah satu baris menu klik kanan. Teks kosong = garis pemisah.
type MenuTray struct {
	ID      int
	Teks    string
	Centang bool
	Mati    bool
}

// Tray menghubungkan ikon dengan aplikasi. Fungsi dipanggil di goroutine sendiri kecuali Menu.
type Tray struct {
	Menu  func() []MenuTray
	Pilih func(id int)
	Buka  func() // klik ganda atau klik notifikasi
}

func jarak2(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	t = max(0, min(1, t))
	x, y := px-ax-t*dx, py-ay-t*dy
	return x*x + y*y
}

func dalamPerisai(x, y float64) bool {
	if y < 0.04 || y > 0.98 {
		return false
	}
	lebar := 0.44
	if y > 0.48 {
		t := (y - 0.48) / 0.5
		lebar *= 1 - t*t
	}
	atas := 0.04 + 0.10*abs(x-0.5)/0.44 // bahu sedikit turun
	return abs(x-0.5) <= lebar && y >= atas
}

func abs(a float64) float64 { return max(a, -a) }

func dalamTanda(w Warna, x, y float64) bool {
	const t2 = 0.065 * 0.065
	switch w {
	case Hijau: // centang
		return jarak2(x, y, 0.29, 0.48, 0.44, 0.64) < t2 || jarak2(x, y, 0.44, 0.64, 0.72, 0.31) < t2
	case Kuning: // tanda seru
		return jarak2(x, y, 0.5, 0.25, 0.5, 0.52) < t2 || jarak2(x, y, 0.5, 0.71, 0.5, 0.711) < t2
	}
	return jarak2(x, y, 0.33, 0.29, 0.67, 0.63) < t2 || jarak2(x, y, 0.67, 0.29, 0.33, 0.63) < t2 // silang
}

// GambarIkon menggambar perisai n×n piksel (BGRA, baris atas dahulu, alfa tidak dikalikan).
func GambarIkon(w Warna, n int) []byte {
	dasar := [3]float64{0x3a, 0x9d, 0x16} // BGR hijau
	switch w {
	case Kuning:
		dasar = [3]float64{0x06, 0x8f, 0xe0}
	case Merah:
		dasar = [3]float64{0x26, 0x26, 0xdc}
	}
	const s = 4
	out := make([]byte, n*n*4)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			isi, putih := 0.0, 0.0
			for i := 0; i < s*s; i++ {
				fx := (float64(x) + (float64(i%s)+0.5)/s) / float64(n)
				fy := (float64(y) + (float64(i/s)+0.5)/s) / float64(n)
				if dalamPerisai(fx, fy) {
					isi++
					if dalamTanda(w, fx, fy) {
						putih++
					}
				}
			}
			if isi == 0 {
				continue
			}
			p := out[(y*n+x)*4:]
			for c := 0; c < 3; c++ {
				p[c] = byte(dasar[c] + (255-dasar[c])*putih/isi)
			}
			p[3] = byte(255 * isi / (s * s))
		}
	}
	return out
}

// dibIkon menyusun gambar dalam bentuk sumber daya ikon Windows (DIB 32-bit + masker).
func dibIkon(w Warna, n int) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, struct {
		Ukuran          uint32
		Lebar, Tinggi   int32
		Bidang, Bit     uint16
		Kompres, Besar  uint32
		X, Y            int32
		Warna, WarnaUtm uint32
	}{Ukuran: 40, Lebar: int32(n), Tinggi: int32(2 * n), Bidang: 1, Bit: 32})
	g := GambarIkon(w, n)
	for y := n - 1; y >= 0; y-- {
		b.Write(g[y*n*4 : (y+1)*n*4])
	}
	b.Write(make([]byte, (n+31)/32*4*n)) // masker kosong; transparansi memakai alfa
	return b.Bytes()
}

// BerkasICO menyusun ikon aplikasi (.ico) untuk pintasan dan menu Explorer.
func BerkasICO() []byte {
	ukuran := []int{16, 32, 48}
	var kepala, isi bytes.Buffer
	binary.Write(&kepala, binary.LittleEndian, []uint16{0, 1, uint16(len(ukuran))})
	for _, n := range ukuran {
		d := dibIkon(Hijau, n)
		kepala.Write([]byte{byte(n), byte(n), 0, 0, 1, 0, 32, 0})
		binary.Write(&kepala, binary.LittleEndian, []uint32{uint32(len(d)), uint32(6 + 16*len(ukuran) + isi.Len())})
		isi.Write(d)
	}
	return append(kepala.Bytes(), isi.Bytes()...)
}
