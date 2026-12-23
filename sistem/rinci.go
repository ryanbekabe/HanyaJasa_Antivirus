package sistem

import "sort"

// ProsesRinci adalah satu baris di pohon proses. Baris perintah bisa memuat kata sandi, jadi hanya untuk
// ditampilkan di dasbor: jangan dicatat ke berkas atau dikirim.
type ProsesRinci struct {
	PID        int    `json:"pid"`
	Induk      int    `json:"induk"`
	Mulai      int64  `json:"mulai,string"` // bersama PID menjadi penanda yang tidak bisa tertukar
	Nama       string `json:"nama"`
	Jalur      string `json:"jalur"`
	Perintah   string `json:"perintah"`
	Keterangan string `json:"keterangan"`
	Perusahaan string `json:"perusahaan"`
	Privat     uint64 `json:"privat"` // byte
	Memori     uint64 `json:"memori"` // byte, working set
	CPU        int64  `json:"cpu"`    // total waktu CPU sejak lahir, milidetik
	Dalam      int    `json:"dalam"`  // 0 = tanpa induk yang masih hidup
}

// SusunPohon mengurutkan proses: setiap induk langsung diikuti keturunannya, dengan Dalam terisi.
// Proses yang induknya sudah berakhir menjadi akar.
func SusunPohon(d []ProsesRinci) []ProsesRinci {
	d = append([]ProsesRinci(nil), d...)
	sort.SliceStable(d, func(i, j int) bool {
		if d[i].Mulai != d[j].Mulai {
			return d[i].Mulai < d[j].Mulai
		}
		return d[i].PID < d[j].PID
	})
	letak := map[int]int{}
	for i, p := range d {
		letak[p.PID] = i
	}
	anak := map[int][]int{}
	var akar []int
	for i, p := range d {
		j, ada := letak[p.Induk]
		// lahir sebelum induknya berarti PID induk itu sudah dipakai ulang; waktu 0 = tidak terbaca
		if !ada || i == j || p.Mulai != 0 && d[j].Mulai > p.Mulai {
			akar = append(akar, i)
		} else {
			anak[j] = append(anak[j], i)
		}
	}
	o := make([]ProsesRinci, 0, len(d))
	sudah := make([]bool, len(d))
	var telusuri func(i, dalam int)
	telusuri = func(i, dalam int) {
		if sudah[i] {
			return
		}
		sudah[i] = true
		d[i].Dalam = dalam
		o = append(o, d[i])
		for _, a := range anak[i] {
			telusuri(a, dalam+1)
		}
	}
	for _, i := range akar {
		telusuri(i, 0)
	}
	for i := range d { // lingkaran induk karena waktu lahir tidak terbaca
		telusuri(i, 0)
	}
	return o
}
