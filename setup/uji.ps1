# Uji setup.exe sungguhan: pasang senyap, pasang ulang, dua sekaligus, tolak versi lama, copot senyap.
# Hanya untuk GitHub Actions. Pemakaian: pwsh setup/uji.ps1 <setup.exe>
param([Parameter(Mandatory)][string]$Setup)
$ErrorActionPreference = 'Stop'
$Setup = (Resolve-Path $Setup).Path
$V = [regex]::Match((Get-Content main.go -Raw), '(?m)^var Versi = "(.*)"').Groups[1].Value
$D = "$env:ProgramFiles\HanyaJasa Antivirus"
$K = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\HanyaJasaAV'
function Mulai([string[]]$Arg) { $p = Start-Process $Setup -ArgumentList $Arg -PassThru; $null = $p.Handle; $p }
# Bukan -Wait: itu ikut menunggu antivirus yang dinyalakannya.
function Tunggu($p) { if (-not $p.WaitForExit(180000)) { throw 'setup tidak selesai dalam 3 menit' }; $p.ExitCode }
function Pastikan([bool]$Ok, [string]$Apa) { if (-not $Ok) { throw "GAGAL: $Apa" }; Write-Host "OK: $Apa" }
function Jumlah { @(Get-Process HanyaJasaAV -ErrorAction SilentlyContinue).Count }
function Terpasang { (& "$D\hjav.exe" versi) -replace '^HanyaJasa Antivirus ', '' }

$i = (Get-Item $Setup).VersionInfo
Pastikan ($i.FileVersion -eq $V -and $i.CompanyName -eq 'HanyaJasa.Com') "keterangan berkas: $($i.FileDescription) $($i.FileVersion)"
Pastikan ((Tunggu (Mulai '/ngawur')) -eq 1639) 'parameter salah ditolak (1639)'
Pastikan (-not (Test-Path $D)) 'belum ada yang terpasang'

Pastikan ((Tunggu (Mulai '/S')) -eq 0) 'pasang senyap (0)'
Pastikan ((Terpasang) -eq $V) "versi terpasang $V"
Pastikan ((Jumlah) -eq 1) 'satu proses berjalan'
Pastikan ((Get-Process HanyaJasaAV).Path -eq "$D\HanyaJasaAV.exe") 'yang berjalan dari Program Files'
Pastikan ((Get-ItemProperty $K).DisplayVersion -eq $V) 'terdaftar di Settings -> Apps'

Pastikan ((Tunggu (Mulai '/S')) -eq 0 -and (Jumlah) -eq 1) 'pasang ulang (0), tetap satu proses'

$a = Mulai '/S'; $b = Mulai '/S'
$h = (Tunggu $a), (Tunggu $b) | Sort-Object
Pastikan ($h[0] -eq 0 -and $h[1] -in 0, 1618) "dua pemasang bersamaan ($h)"
Pastikan ((Jumlah) -eq 1 -and (Terpasang) -eq $V) 'tetap utuh setelahnya'

# Versi lebih baru sudah terpasang: tidak boleh ditimpa.
go build -ldflags '-X main.Versi=99.0.0' -o "$env:RUNNER_TEMP\baru.exe" .
Get-Process HanyaJasaAV | Stop-Process -Force
Start-Sleep 2
Copy-Item "$env:RUNNER_TEMP\baru.exe" "$D\HanyaJasaAV.exe" -Force
Pastikan ((Tunggu (Mulai '/S')) -eq 1638) 'versi lebih baru tidak ditimpa (1638)'
$o = & "$D\HanyaJasaAV.exe" versi | Out-String
Pastikan ($o -match '99\.0\.0') 'versi lebih baru masih di tempatnya'

$q = (Get-ItemProperty $K).QuietUninstallString
Pastikan ($q -eq "`"$D\HanyaJasaAV.exe`" copot --yakin") "perintah copot senyap: $q"
$p = Start-Process "$D\HanyaJasaAV.exe" -ArgumentList 'copot', '--yakin' -PassThru; $null = $p.Handle
Pastikan ((Tunggu $p) -eq 0) 'copot senyap (0)'
for ($n = 0; (Test-Path $D) -and $n -lt 30; $n++) { Start-Sleep 1 }
Pastikan (-not (Test-Path $D) -and -not (Test-Path $K) -and (Jumlah) -eq 0) 'tercopot bersih'
Pastikan (-not (Get-ChildItem $env:ProgramFiles -Filter 'HanyaJasaAV-setup-*')) 'tidak ada folder sementara tertinggal'
