# Uji pemasangan HanyaJasa Pusat sebagai Service Windows sungguhan. Hanya untuk GitHub Actions.
# Pemakaian: pwsh pusat/uji_windows.ps1 <ZIP Pusat> <ZIP HanyaJasa Antivirus>
param([Parameter(Mandatory)][string]$ZipPusat, [Parameter(Mandatory)][string]$ZipAV)
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true') { throw 'hanya untuk GitHub Actions' }
$T = "$env:RUNNER_TEMP\uji-pusat"
Expand-Archive $ZipPusat "$T\pusat" -Force; Expand-Archive $ZipAV "$T\av" -Force
$P = (Get-ChildItem "$T\pusat" -Recurse -Filter hanyajasa-pusat.exe).FullName
$Hjav = (Get-ChildItem "$T\av" -Recurse -Filter hjav.exe).FullName
$env:HJAV_DATA = "$T\data"; $null = New-Item -ItemType Directory -Force $env:HJAV_DATA
$D = "$env:ProgramData\HanyaJasaPusat"; $U = 'https://127.0.0.1:47120'
$Exe = "$env:ProgramFiles\HanyaJasa Pusat\hanyajasa-pusat.exe"
function Pastikan([bool]$Ok, [string]$Apa) {
  if (-not $Ok) { if (Test-Path "$D\log.txt") { Get-Content "$D\log.txt" -Tail 30 | Write-Host }; throw "GAGAL: $Apa" }
  Write-Host "OK: $Apa"
}
function Svc { Get-CimInstance Win32_Service -Filter "Name='HanyaJasaPusat'" }
function Jalan([string]$Program, [string[]]$Arg) { $o = (& $Program @Arg 2>&1 | Out-String); [pscustomobject]@{ Kode = $LASTEXITCODE; Isi = $o } }
function Sandi([string]$Isi) { [regex]::Match($Isi, '(?m)^  ([a-z0-9-]{23})\s*$').Groups[1].Value }
function Masuk([string]$S) {
  $script:sesi = [Microsoft.PowerShell.Commands.WebRequestSession]::new()
  (Invoke-WebRequest "$U/api/masuk" -Method POST -Body (@{ sandi = $S } | ConvertTo-Json) -ContentType 'application/json' -SkipCertificateCheck -SkipHttpErrorCheck -WebSession $sesi).StatusCode
}
$PSNativeCommandUseErrorActionPreference = $false

$r = Jalan $P 'pasang'
Pastikan ($r.Kode -ne 0 -and -not (Svc)) 'tanpa alamat ditolak'
$r = Jalan $P 'pasang', '--alamat', '127.0.0.1'
$S = Sandi $r.Isi
if ($S) { Write-Host $r.Isi.Replace($S, '(sandi)') } else { Write-Host $r.Isi }
Pastikan ($r.Kode -eq 0 -and $S.Length -eq 23) "pasang ($($r.Kode))"
$s1 = Svc
Pastikan ($s1.State -eq 'Running' -and $s1.StartMode -eq 'Auto' -and $s1.StartName -eq 'NT SERVICE\HanyaJasaPusat') "service $($s1.State) $($s1.StartMode) $($s1.StartName)"
Pastikan ($s1.PathName -eq "`"$Exe`" layanan") "jalur service berkutip: $($s1.PathName)"
$hak = (Get-Acl $D).Access | ForEach-Object { "$($_.IdentityReference)" } | Sort-Object -Unique
Pastikan (($hak -join ';') -eq 'BUILTIN\Administrators;NT AUTHORITY\SYSTEM;NT SERVICE\HanyaJasaPusat') "folder data: $($hak -join '; ')"
$fw = Get-NetFirewallRule -DisplayName 'HanyaJasa Pusat'
Pastikan (@($fw).Count -eq 1 -and ($fw | Get-NetFirewallAddressFilter).RemoteAddress -eq 'LocalSubnet' -and ($fw | Get-NetFirewallPortFilter).LocalPort -eq '47120') 'firewall hanya untuk jaringan lokal'
Pastikan ((Masuk $S) -eq 200) 'masuk dasbor'
Pastikan (-not (Select-String -Path "$D\log.txt" -SimpleMatch $S -Quiet)) 'sandi tidak tertulis di log'

$k = (Invoke-RestMethod "$U/api/kode" -Method POST -Body '{"jumlah":1,"jam":1}' -ContentType 'application/json' -SkipCertificateCheck -WebSession $sesi).kode
$r = Jalan $Hjav 'pusat', 'daftar', $k
Pastikan ($r.Kode -eq 0) "komputer mendaftar: $($r.Isi)"

Stop-Process -Id (Svc).ProcessId -Force
for ($i = 0; $i -lt 60; $i++) { $x = Svc; if ($x.State -eq 'Running' -and $x.ProcessId -ne $s1.ProcessId) { break }; Start-Sleep -Milliseconds 500 }
Pastikan ((Jalan $Exe 'status').Kode -eq 0) 'dimatikan paksa: menyala lagi'
$r = Jalan $Exe 'sandi'; $S2 = Sandi $r.Isi
Pastikan ((Masuk $S) -eq 403 -and (Masuk $S2) -eq 200) 'sandi baru berlaku, yang lama tidak'
$r = Jalan $P 'pasang'
Pastikan ($r.Kode -eq 0 -and -not (Sandi $r.Isi)) "pasang ulang ($($r.Kode))"
Pastikan (@(Get-NetFirewallRule -DisplayName 'HanyaJasa Pusat').Count -eq 1) 'aturan firewall tidak menumpuk'
Pastikan ((Masuk $S2) -eq 200) 'sandi bertahan setelah pasang ulang'
$x = Invoke-RestMethod "$U/api/data" -SkipCertificateCheck -WebSession $sesi
Pastikan (@($x.komputer).Count -eq 1) 'data bertahan setelah pasang ulang'
$r = Jalan $Hjav 'pusat', 'lepas'
Pastikan ($r.Kode -eq 0 -and $r.Isi -notmatch 'tidak bisa dihubungi') 'komputer masih dikenal'
$r = Jalan $P 'copot'
Pastikan ($r.Kode -eq 0 -and -not (Svc) -and -not (Test-Path $Exe)) "copot: $($r.Isi)"
Pastikan (-not (Get-NetFirewallRule -DisplayName 'HanyaJasa Pusat' -ErrorAction SilentlyContinue)) 'firewall ditutup lagi'
Pastikan (Test-Path "$D\data.json") 'data disimpan setelah dicopot'
