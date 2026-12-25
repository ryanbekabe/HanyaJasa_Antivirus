# Petunjuk untuk agen AI (Linux dan Windows)

- Repo ini dikerjakan bergantian dari Linux dan Windows. Sebelum mulai: `git fetch`, lalu bekerja dari `main` terbaru di cabang sendiri. Alurnya ada di README bagian "Bekerja di Windows dan Linux".
- **Akhir baris (LF/CRLF) diurus `.gitattributes`.** Abaikan peringatan `CRLF will be replaced by LF`. Jangan mengubah `core.autocrlf`, mengonversi berkas massal, atau membuat commit khusus akhir baris.
- Bila `gofmt -l .` menandai berkas di Windows, jalankan `gofmt -w` pada berkas yang sedang diubah saja.
- Jalankan skrip `.sh` dengan `bash nama.sh` (di Windows: Git Bash).
- Sebelum push: `go vet ./...` dan `go test ./...`. CI menguji keduanya di Linux dan Windows.
