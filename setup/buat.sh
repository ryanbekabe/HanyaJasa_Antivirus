#!/usr/bin/env bash
# Membuat setup.exe 64-bit dari HanyaJasaAV.exe dan hjav.exe yang sudah jadi (dan sudah ditandatangani).
# Dipanggil buat_rilis.sh. Pemakaian: bash setup/buat.sh <folder kedua .exe> <versi> <keluaran.exe>
# Butuh windres. Linux: sudo apt-get install binutils-mingw-w64-x86-64
# Windows: winget install BrechtSanders.WinLibs.POSIX.UCRT GnuWin32.Zip
set -euo pipefail
D=$(realpath "$1"); V=$2; K=$(realpath -m "$3")
cd "$(dirname "$0")/.."
T=$(mktemp -d)
trap 'rm -rf "$T" setup/isi.zip setup/sumberdaya_windows_amd64.syso' EXIT
rm -f setup/isi.zip
zip -qj9 setup/isi.zip "$D/HanyaJasaAV.exe" "$D/hjav.exe"
# Ikon, manifes, dan keterangan versi (Properties → Details).
go run ./alat/ikon > "$T/ikon.ico"
cp setup/setup.manifest "$T/"
cat > "$T/setup.rc" <<RC
1 ICON "ikon.ico"
1 24 "setup.manifest"
1 VERSIONINFO
FILEVERSION ${V//./,},0
PRODUCTVERSION ${V//./,},0
FILEOS 0x40004
FILETYPE 1
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "042104B0"
    BEGIN
      VALUE "CompanyName", "HanyaJasa.Com"
      VALUE "FileDescription", "Pemasang HanyaJasa Antivirus"
      VALUE "FileVersion", "$V"
      VALUE "ProductName", "HanyaJasa Antivirus"
      VALUE "ProductVersion", "$V"
      VALUE "OriginalFilename", "$(basename "$K")"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x0421, 1200
  END
END
RC
if command -v x86_64-w64-mingw32-windres >/dev/null; then
  # Linux. Tanpa makro, jadi praprosesor tidak diperlukan (windres bawaannya mencari gcc mingw).
  printf '#!/bin/sh\nfor f; do :; done\nexec cat "$f"\n' > "$T/apaadanya"; chmod +x "$T/apaadanya"
  (cd "$T" && x86_64-w64-mingw32-windres --preprocessor="$T/apaadanya" -O coff -i setup.rc -o setup.syso)
else
  # Windows (WinLibs): windres tanpa awalan, praprosesornya gcc di folder yang sama.
  (cd "$T" && windres -F pe-x86-64 -O coff -i setup.rc -o setup.syso)
fi
cp "$T/setup.syso" setup/sumberdaya_windows_amd64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags isi -trimpath -ldflags "-s -w -H windowsgui -X main.Versi=$V" -o "$K" ./setup
