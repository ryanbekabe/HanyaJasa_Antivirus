#!/usr/bin/env bash
# Mengompilasi HanyaJasa Antivirus untuk Windows (amd64, 386, arm64) ke folder dist/.
# Dipakai GitHub Actions; bisa juga dijalankan manual di Linux/macOS yang punya Go 1.22+.
set -euo pipefail
cd "$(dirname "$0")"
V=$(sed -n 's/^const Versi = "\(.*\)"/\1/p' main.go)
rm -rf dist && mkdir -p dist
for ARCH in amd64 386 arm64; do
  D="dist/HanyaJasaAV-$V-windows-$ARCH"
  mkdir -p "$D"
  # HanyaJasaAV.exe: tanpa jendela konsol (dasbor + perlindungan); hjav.exe: baris perintah.
  GOOS=windows GOARCH=$ARCH CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "$D/HanyaJasaAV.exe" .
  GOOS=windows GOARCH=$ARCH CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$D/hjav.exe" .
  cp README.md "$D/BACA-SAYA.md"
  (cd dist && zip -qr "HanyaJasaAV-$V-windows-$ARCH.zip" "HanyaJasaAV-$V-windows-$ARCH")
  rm -rf "$D"
done
(cd dist && sha256sum *.zip > SHA256SUMS)
ls -l dist
