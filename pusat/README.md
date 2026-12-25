# HanyaJasa Pusat (dalam pengembangan)

Satu dasbor untuk melihat keadaan banyak komputer di jaringan kantor sendiri. Servernya milik Anda; tidak ada data yang lewat HanyaJasa. Data keluar dari jaringan lokal hanya bila kabar Telegram dinyalakan.

- **Hanya membaca.** Komputer melapor tiap menit dan Pusat mencatat. Pusat tidak bisa menyuruh komputer melakukan apa pun.
- **Yang dilaporkan:** nama komputer, alamat IP lokal, versi Windows dan aplikasi, keadaan perlindungan, umur tanda virus, serta nama, tingkat, dan tindakan atas ancaman. **Nama berkas, lokasi berkas, nama akun, dan alamat web tidak dikirim**, karena nama berkas pun bisa memuat data pelanggan.
- **Sambungan** memakai TLS 1.3. Sidik sertifikat Pusat ada di dalam kode pendaftaran, jadi komputer tidak bisa diarahkan ke Pusat palsu.
- Saat Pusat mati, komputer tetap terlindungi; ancaman dikirim setelah Pusat hidup lagi (paling banyak 100 jenis per komputer).

## Memasang server

Pakai satu komputer Windows atau Linux yang selalu menyala dan ber-IP tetap. Contoh di bawah memakai `192.168.1.10`; ganti dengan IP server Anda. Alamat ini tertanam di komputer yang mendaftar, jadi bila berubah, semua komputer harus didaftarkan ulang.

**1. Ambil programnya:** `HanyaJasaPusat-X.Y.Z-windows-amd64.zip` atau `HanyaJasaPusat-X.Y.Z-linux-amd64.zip` (juga `arm64`) dari halaman [Releases](https://github.com/ryanbekabe/HanyaJasa_Antivirus/releases), mulai v0.14.0. Bisa juga dikompilasi sendiri dengan Go 1.22 dari folder utama repo: `go build -o hanyajasa-pusat ./pusat` (Windows: `-o hanyajasa-pusat.exe`).

**2. Pasang.** Server langsung berjalan dan menyala sendiri setiap komputer dinyalakan, walau belum ada yang masuk.

```
Windows (Command Prompt sebagai Administrator, di folder hasil ekstrak):
hanyajasa-pusat.exe pasang --alamat 192.168.1.10

Linux dengan systemd:
sudo ./hanyajasa-pusat pasang --alamat 192.168.1.10
```

Sandi dasbor ditampilkan **sekali** saat pertama kali; simpan di tempat aman. Server berjalan dengan akun khusus berhak minim, bukan Administrator atau root.

| Perintah (Linux: awali dengan `sudo`) | Guna |
|---|---|
| `hanyajasa-pusat status` | memeriksa apakah server menjawab |
| `hanyajasa-pusat sandi` | membuat sandi baru bila lupa |
| `hanyajasa-pusat pasang` | memperbarui dari program versi baru; alamat, sandi, dan daftar komputer tetap |
| `hanyajasa-pusat copot` | mencopot; datanya disimpan |
| `hanyajasa-pusat jalan --alamat 192.168.1.10` | mencoba tanpa memasang, selama jendelanya terbuka |

Di Windows, programnya dipasang di `C:\Program Files\HanyaJasa Pusat`; jalankan perintah di atas dari folder itu.

Alamat dan port juga bisa ditulis di `pengaturan.json` lalu dipakai dengan `pasang --konfig pengaturan.json`. Parameter perintah mengalahkan isi berkas.

```json
{"alamat": "192.168.1.10", "port": 47120}
```

**3. Firewall.** Port 47120 hanya boleh dibuka untuk jaringan lokal. Jangan membukanya ke internet lewat router.

- **Windows:** sudah dibuka otomatis untuk jaringan yang sama dengan server. Bila kantor memakai beberapa subnet atau VLAN, tambahkan `--jaringan 192.168.1.0/24,192.168.2.0/24` saat memasang.
- **Linux:** tidak diubah otomatis. Dengan ufw: `sudo ufw allow from 192.168.1.0/24 to any port 47120 proto tcp`

**4. Buka dasbor** di `https://192.168.1.10:47120/`. Peramban memperingatkan karena sertifikatnya dibuat sendiri: cocokkan sidiknya dengan yang ditampilkan server sebelum melanjutkan.

**5. Cadangkan folder data** (Linux `/var/lib/hanyajasa-pusat`, Windows `C:\ProgramData\HanyaJasaPusat`). Bila kuncinya hilang, semua komputer harus didaftarkan ulang. Isinya rahasia, jadi simpan cadangannya di tempat yang aman.

## Kabar Telegram

Opsional. Buat bot khusus lewat @BotFather, masukkan ke grup tim IT, kirim `/start` di grup itu, lalu atur di dasbor bagian **Kabar Telegram**. Ancaman dikabarkan dalam ±20 detik setelah diterima Pusat; perlindungan yang mati dikabarkan setelah 20 menit, dan sekali lagi saat pulih. Ancaman yang sama di komputer yang sama dikabarkan paling sering sejam sekali. Hanya nama komputer, nama ancaman, tindakan, dan perlindungan yang mati yang keluar lewat Telegram. Bot tidak menerima perintah.

## Mendaftarkan komputer

Di setiap komputer, dari Command Prompt sebagai Administrator, dengan kode dari menu **Tambah komputer**:

```
hjav.exe pusat daftar HJP1-...
hjav.exe pusat status
hjav.exe pusat lepas
```

## Bila komputer tidak muncul

| Gejala | Periksa |
|---|---|
| `hjav.exe pusat daftar` tidak bisa terhubung | `hanyajasa-pusat status` di server, IP-nya benar, dan port 47120 terbuka di firewall server |
| Kode pendaftaran ditolak | Kode sudah habis dipakai, dibatalkan, atau berakhir; buat kode baru |
| Sertifikat tidak cocok | Kode dibuat oleh server lain, atau folder data server diganti; pulihkan cadangannya atau daftarkan ulang |
| Terdaftar tetapi **Luring** | Jalankan `hjav.exe pusat status` di komputer itu sebagai Administrator; galat terakhirnya tampil di sana |
