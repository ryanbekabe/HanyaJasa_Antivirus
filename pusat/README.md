# HanyaJasa Pusat (dalam pengembangan)

Satu dasbor untuk melihat keadaan banyak komputer di jaringan kantor sendiri. Servernya milik Anda; tidak ada data yang lewat HanyaJasa. Data keluar dari jaringan lokal hanya bila kabar Telegram dinyalakan.

- **Hanya membaca.** Komputer melapor tiap menit dan Pusat mencatat. Pusat tidak bisa menyuruh komputer melakukan apa pun.
- **Yang dilaporkan:** nama komputer, alamat IP lokal, versi Windows dan aplikasi, keadaan perlindungan, umur tanda virus, serta nama, tingkat, dan tindakan atas ancaman. **Nama berkas, lokasi berkas, nama akun, dan alamat web tidak dikirim**, karena nama berkas pun bisa memuat data pelanggan.
- **Sambungan** memakai TLS 1.3. Sidik sertifikat Pusat ada di dalam kode pendaftaran, jadi komputer tidak bisa diarahkan ke Pusat palsu.
- Saat Pusat mati, komputer tetap terlindungi; ancaman dikirim setelah Pusat hidup lagi (paling banyak 100 jenis per komputer).

Server (Windows atau Linux, dengan IP tetap). Belum ikut dalam rilis, jadi dikompilasi dulu dari folder utama repo:

```
go build -o hanyajasa-pusat ./pusat          # Windows: -o hanyajasa-pusat.exe
hanyajasa-pusat jalan --alamat 192.168.1.10  # sandi dasbor ditampilkan sekali saat pertama kali
hanyajasa-pusat sandi                        # membuat sandi baru bila lupa
```

Alamat dan port juga bisa ditulis di `pengaturan.json` di folder data (atau berkas lain lewat `--konfig <berkas>`), sehingga server cukup dijalankan dengan `hanyajasa-pusat jalan`. Parameter perintah mengalahkan isi berkas. Alamat ini tertanam di komputer yang mendaftar, jadi bila berubah, komputer harus didaftarkan ulang.

```json
{"alamat": "192.168.1.10", "port": 47120}
```

Buka `https://192.168.1.10:47120/`. Peramban memperingatkan karena sertifikatnya dibuat sendiri: cocokkan sidiknya dengan yang ditampilkan server. Izinkan TCP 47120 di firewall hanya untuk jaringan lokal, dan jangan membukanya ke internet. Cadangkan folder datanya (Linux `~/.config/HanyaJasaPusat`, Windows `%APPDATA%\HanyaJasaPusat`): bila kuncinya hilang, semua komputer harus didaftarkan ulang.

**Kabar Telegram (opsional).** Buat bot khusus lewat @BotFather, masukkan ke grup tim IT, kirim `/start` di grup itu, lalu atur di dasbor bagian **Kabar Telegram**. Ancaman dikabarkan dalam ±20 detik setelah diterima Pusat; perlindungan yang mati dikabarkan setelah 20 menit, dan sekali lagi saat pulih. Ancaman yang sama di komputer yang sama dikabarkan paling sering sejam sekali. Hanya nama komputer, nama ancaman, tindakan, dan perlindungan yang mati yang keluar lewat Telegram. Bot tidak menerima perintah.

Di setiap komputer, dari Command Prompt sebagai Administrator, dengan kode dari menu **Tambah komputer**:

```
hjav.exe pusat daftar HJP1-...
hjav.exe pusat status
hjav.exe pusat lepas
```
