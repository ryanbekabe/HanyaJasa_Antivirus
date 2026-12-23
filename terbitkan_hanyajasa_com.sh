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
# setup.exe hanya bernama versi. Isinya tidak boleh berubah setelah alamatnya didaftarkan di Microsoft Store.
S="HanyaJasaAV-$V-setup-x64.exe"
if [ -f "$SEM/$S" ]; then
  if [ -f "$D/$S" ]; then
    cmp "$SEM/$S" "$D/$S" || { echo "GAGAL: $S sudah terbit dengan isi berbeda; naikkan versinya"; exit 1; }
  else
    install -m 644 "$SEM/$S" "$D/$S"
  fi
fi
install -m 644 tanda/tanda.txt "$D/tanda.txt"
(cd "$D" && sha256sum HanyaJasaAV-*.zip $(ls HanyaJasaAV-*-setup-x64.exe 2>/dev/null) > SHA256SUMS && chmod 644 SHA256SUMS)
# Manifes pembaruan otomatis, terakhir agar ZIP-nya pasti sudah tersedia. Ditandatangani kunci penerbit.
go run ./alat/manifes buat "${KUNCI_AV:-$HOME/.config/hanyajasa/antivirus-pembaruan-privat.key}" "$V" "$SEM" https://www.hanyajasa.com/unduh/antivirus > "$SEM/versi.json"
install -m 644 "$SEM/versi.json" "$D/versi.json.baru"
mv -f "$D/versi.json.baru" "$D/versi.json"
echo "Terbit: $TAG → https://www.hanyajasa.com/unduh/antivirus/"
ls -l "$D"
