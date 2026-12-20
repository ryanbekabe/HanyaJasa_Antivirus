#!/usr/bin/env bash
# Menyalin rilis GitHub ke halaman unduhan www.hanyajasa.com/unduh/antivirus/ (dijalankan di VPS).
# Pemakaian: bash terbitkan_hanyajasa_com.sh v0.1.1
set -euo pipefail
TAG=${1:?pakai: $0 vX.Y.Z}
V=${TAG#v}
D=/var/www/html/web/www.hanyajasa.com/unduh/antivirus
cd "$(dirname "$0")"
SEM=$(mktemp -d); trap 'rm -rf "$SEM"' EXIT
gh release download "$TAG" -R ryanbekabe/HanyaJasa_Antivirus -D "$SEM"
(cd "$SEM" && sha256sum -c SHA256SUMS)
for A in amd64 386 arm64; do
  install -m 644 "$SEM/HanyaJasaAV-$V-windows-$A.zip" "$D/HanyaJasaAV-$V-windows-$A.zip"
  install -m 644 "$SEM/HanyaJasaAV-$V-windows-$A.zip" "$D/HanyaJasaAV-windows-$A.zip.baru"
  mv -f "$D/HanyaJasaAV-windows-$A.zip.baru" "$D/HanyaJasaAV-windows-$A.zip"   # ganti sekaligus, unduhan berjalan aman
done
install -m 644 tanda/tanda.txt "$D/tanda.txt"
(cd "$D" && sha256sum HanyaJasaAV-*.zip > SHA256SUMS && chmod 644 SHA256SUMS)
echo "Terbit: $TAG → https://www.hanyajasa.com/unduh/antivirus/"
ls -l "$D"
