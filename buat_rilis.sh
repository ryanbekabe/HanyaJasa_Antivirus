#!/usr/bin/env bash
# Mengompilasi HanyaJasa Antivirus untuk Windows (amd64, 386, arm64) ke folder dist/.
# Dipakai GitHub Actions; bisa juga dijalankan manual di Linux/macOS yang punya Go 1.22+.
set -euo pipefail
cd "$(dirname "$0")"
V=$(sed -n 's/^var Versi = "\(.*\)"/\1/p' main.go)
rm -rf dist && mkdir -p dist
# Setiap .exe dan ZIP harus lolos mesin sendiri (mencegah salah deteksi seperti v0.1.0-v0.1.1).
UJI=$(mktemp -d)
env -u GOOS -u GOARCH go build -o "$UJI/hjav" .
lolos() { HJAV_DATA="$UJI/data" "$UJI/hjav" pindai "$@" || { echo "GAGAL: hasil rilis terdeteksi mesin sendiri: $*"; exit 1; }; }
for ARCH in amd64 386 arm64; do
  D="dist/HanyaJasaAV-$V-windows-$ARCH"
  mkdir -p "$D"
  # HanyaJasaAV.exe: tanpa jendela konsol (dasbor + perlindungan); hjav.exe: baris perintah.
  GOOS=windows GOARCH=$ARCH CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "$D/HanyaJasaAV.exe" .
  GOOS=windows GOARCH=$ARCH CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$D/hjav.exe" .
  # sebelum ZIP dan SHA-256 dibuat, karena menandatangani mengubah isinya
  bash tandatangani.sh "$D/HanyaJasaAV.exe"
  bash tandatangani.sh "$D/hjav.exe"
  cp README.md "$D/BACA-SAYA.md"
  (cd dist && zip -qr "HanyaJasaAV-$V-windows-$ARCH.zip" "HanyaJasaAV-$V-windows-$ARCH")
  lolos "$D" "$D.zip"
  if [ $ARCH = amd64 ]; then # pemasang satu berkas, dari .exe yang sama dengan isi ZIP
    S="dist/HanyaJasaAV-$V-setup-x64.exe"
    bash setup/buat.sh "$D" "$V" "$S"
    bash tandatangani.sh "$S"
    lolos "$S"
  fi
  rm -rf "$D"
done
# HanyaJasa Pusat: server dasbor untuk jaringan kantor.
for T in windows/amd64 linux/amd64 linux/arm64; do
  OS=${T%/*}; N="HanyaJasaPusat-$V-$OS-${T#*/}"; D="dist/$N"; F="$D/hanyajasa-pusat"
  [ $OS = windows ] && F="$F.exe"
  mkdir -p "$D"
  GOOS=$OS GOARCH=${T#*/} CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.Versi=$V" -o "$F" ./pusat
  [ $OS = windows ] && bash tandatangani.sh "$F"
  cp pusat/README.md "$D/BACA-SAYA.md"
  (cd dist && zip -qr "$N.zip" "$N")
  lolos "$D" "$D.zip"
  rm -rf "$D"
done
(cd dist && sha256sum *.zip *.exe > SHA256SUMS)
ls -l dist
