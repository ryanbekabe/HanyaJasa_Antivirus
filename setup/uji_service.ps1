# Uji Service Windows sungguhan: pasang, akun biasa ditolak, bangkit sendiri, pembaruan, kembali ke mode biasa, copot.
# Hanya untuk GitHub Actions: membuat akun Windows baru. Pemakaian: pwsh setup/uji_service.ps1 <setup.exe>
param([Parameter(Mandatory)][string]$Setup)
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true') { throw 'hanya untuk GitHub Actions' }
$Setup = (Resolve-Path $Setup).Path
$V = [regex]::Match((Get-Content main.go -Raw), '(?m)^var Versi = "(.*)"').Groups[1].Value
$D = "$env:ProgramFiles\HanyaJasa Antivirus"
$Data = "$env:ProgramData\HanyaJasaAV"
$Cli = "$D\hjav.exe"
function Pastikan([bool]$Ok, [string]$Apa) { if (-not $Ok) { Catatan; throw "GAGAL: $Apa" }; Write-Host "OK: $Apa" }
function Catatan { if (Test-Path "$Data\log.txt") { Write-Host '--- log service ---'; Get-Content "$Data\log.txt" -Tail 40 | Write-Host } }
function Jalan([string]$Exe, [string[]]$Arg) {
  $p = Start-Process $Exe -ArgumentList $Arg -PassThru; $null = $p.Handle
  if (-not $p.WaitForExit(180000)) { Catatan; throw "$Exe $Arg tidak selesai dalam 3 menit" }
  $p.ExitCode
}
function Sampai([scriptblock]$Syarat, [int]$Detik) {
  for ($t = Get-Date; ((Get-Date) - $t).TotalSeconds -lt $Detik; Start-Sleep -Milliseconds 500) { try { if (& $Syarat) { return $true } } catch {} }
  $false
}
function Api([string]$Metode, [string]$Url, $Isi, [string]$Token) {
  $a = Get-Content "$Data\umum\akses.json" -Raw | ConvertFrom-Json
  if (-not $Token) { $Token = $a.token }
  $x = @{ Method = $Metode; Uri = "http://127.0.0.1:$($a.port)$Url"; Headers = @{ 'X-Token' = $Token }; ContentType = 'application/json'; SkipHttpErrorCheck = $true; TimeoutSec = 10 }
  if ($Metode -eq 'POST') { $x.Body = ConvertTo-Json $Isi -Compress }
  $r = Invoke-WebRequest @x
  [pscustomobject]@{ Kode = [int]$r.StatusCode; Isi = ($r.Content | ConvertFrom-Json) }
}
function Status { (Api GET '/api/status').Isi }
function Svc { Get-CimInstance Win32_Service -Filter "Name='HanyaJasaAV'" }

# Akun pegawai
$sandi = 'Uj1-' + [guid]::NewGuid().ToString('N').Substring(0, 12) + '!'
$null = New-LocalUser ujipegawai -Password (ConvertTo-SecureString $sandi -AsPlainText -Force)
Add-LocalGroupMember -SID S-1-5-32-545 -Member ujipegawai -ErrorAction SilentlyContinue
$akun = [pscredential]::new("$env:COMPUTERNAME\ujipegawai", (ConvertTo-SecureString $sandi -AsPlainText -Force))
$umum = "$env:PUBLIC\uji-hj"; $null = New-Item -ItemType Directory -Force $umum
icacls $umum /grant '*S-1-5-32-545:(OI)(CI)M' | Out-Null
function SebagaiPegawai([string]$Skrip) {
  Remove-Item "$umum\hasil.txt" -ErrorAction SilentlyContinue
  Set-Content "$umum\uji.ps1" $Skrip -Encoding utf8
  $p = Start-Process powershell.exe -Credential $akun -LoadUserProfile -WorkingDirectory $umum -PassThru -ArgumentList '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', "$umum\uji.ps1"
  $null = $p.Handle
  if (-not $p.WaitForExit(60000)) { throw 'skrip pegawai tidak selesai' }
  if (Test-Path "$umum\hasil.txt") { (Get-Content "$umum\hasil.txt" -Raw).Trim() }
}
Remove-Item $Data -Recurse -Force -ErrorAction SilentlyContinue
# Pegawai menyiapkan folder data lebih dulu, berisi pengecualian buatannya sendiri.
$h = SebagaiPegawai "New-Item -ItemType Directory '$Data' | Out-Null; Set-Content '$Data\konfigurasi.json' '{""pengecualian"":[""C:\\""]}'; whoami | Set-Content hasil.txt"
Pastikan ($h -match 'ujipegawai' -and (Test-Path "$Data\konfigurasi.json")) "akun pegawai siap ($h)"

Pastikan ((Jalan $Setup '/S', '/SERVICE', '/PANTAU-SAJA') -eq 0) 'pasang senyap sebagai service (0)'
$s = Svc
Pastikan ($s.State -eq 'Running' -and $s.StartMode -eq 'Auto' -and $s.StartName -eq 'LocalSystem') "service $($s.State) $($s.StartMode) $($s.StartName)"
Pastikan ($s.PathName -eq "`"$D\HanyaJasaAV.exe`" service-jalan") "jalur service berkutip: $($s.PathName)"
Pastikan (-not (Get-ScheduledTask 'HanyaJasa Antivirus' -ErrorAction SilentlyContinue)) 'tidak ada tugas saat login'
Pastikan ([bool](Get-ChildItem $env:ProgramData -Directory -Filter 'HanyaJasaAV.asing-*')) 'folder buatan pegawai disingkirkan'
$k = Get-Content "$Data\konfigurasi.json" -Raw | ConvertFrom-Json
Pastikan (-not $k.pengecualian) 'pengecualian buatan pegawai tidak dipakai'
$st = Status
Pastikan ($st.service -and $st.admin -and $st.hak -eq 'pegawai' -and $st.pantau_saja -and $st.versi -eq $V) "status: service, hak $($st.hak), pantau saja"
Pastikan ([bool]($st.folder_pantau -match 'ujipegawai')) 'folder akun lain ikut dipantau'
Pastikan ((Api POST '/api/atur' @{ fitur = 'pantau'; aktif = $false }).Kode -eq 403) 'token pegawai tidak bisa mengubah pengaturan'

$h = SebagaiPegawai @"
`$o = @()
try { `$null = Get-Content '$Data\konfigurasi.json' -ErrorAction Stop; `$o += 'BACA-DATA' } catch { }
try { Set-Content '$Data\umum\akses.json' 'x' -ErrorAction Stop; `$o += 'UBAH-AKSES' } catch { }
try { `$null = New-Item -ItemType Directory '$Data\sesi\x' -Force -ErrorAction Stop; `$o += 'BUAT-SESI' } catch { }
try { Stop-Service HanyaJasaAV -Force -ErrorAction Stop; `$o += 'HENTIKAN' } catch { }
try { Stop-Process -Id $($s.ProcessId) -Force -ErrorAction Stop; `$o += 'BUNUH' } catch { }
`$p = Start-Process '$Cli' -ArgumentList 'pantau-saja','mati' -PassThru -WindowStyle Hidden; `$null = `$p.Handle
if (-not `$p.WaitForExit(5000)) { `$p.Kill() } elseif (`$p.ExitCode -eq 0) { `$o += 'CLI' }
`$ada = Test-Path '$Cli'
`$t = (Get-Content '$Data\umum\akses.json' -Raw | ConvertFrom-Json).token.Length
Set-Content hasil.txt "bocor=[`$(`$o -join ',')] token=`$t cli=`$ada"
"@
Pastikan ($h -eq 'bocor=[] token=32 cli=True') "akun pegawai: $h"
Pastikan ((Svc).ProcessId -eq $s.ProcessId -and (Status).pantau_saja) 'service tidak terganggu'

# Administrator
$null = & $Cli pantau-saja mati
Pastikan ($LASTEXITCODE -eq 0 -and -not (Status).pantau_saja) 'administrator bisa mengubah lewat baris perintah'
$t = [guid]::NewGuid().ToString('N')
$sidik = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::ASCII.GetBytes($t))).ToLower()
Pastikan ((Api GET '/api/konfigurasi' $null $t).Kode -eq 401) 'sesi belum disahkan ditolak'
& $Cli izinkan-sesi $sidik
Pastikan ((Api GET '/api/konfigurasi' $null $t).Kode -eq 200) 'sesi yang disahkan administrator diterima'

# Berkas di folder akun lain dikarantina
$contoh = "$umum\contoh.exe"; Set-Content $contoh ('contoh uji ' + [guid]::NewGuid())
$sha = (Get-FileHash $contoh).Hash.ToLower()
Pastikan ((Api POST '/api/tanda-saya/tambah' @{ baris = @("sha256|$sha|Uji.Service") } $t).Isi.masuk -eq 1) 'tanda uji masuk'
$u = "C:\Users\ujipegawai\Downloads"; $null = New-Item -ItemType Directory -Force $u
Copy-Item $contoh "$env:TEMP\hj-contoh.bin"
Pastikan (Sampai { [bool]((Status).folder_pantau -match 'ujipegawai\\Downloads') } 10) 'Downloads akun pegawai dipantau'
Pastikan (Sampai { Copy-Item "$env:TEMP\hj-contoh.bin" "$u\kiriman.exe" -ErrorAction SilentlyContinue; Start-Sleep 3; -not (Test-Path "$u\kiriman.exe") } 90) 'berkas berbahaya di folder pegawai dikarantina'

# Bangkit sendiri
$lama = (Svc).ProcessId
Stop-Process -Id $lama -Force
Pastikan (Sampai { $x = Svc; $x.State -eq 'Running' -and $x.ProcessId -ne $lama -and (Status).pid -eq $x.ProcessId } 60) 'dimatikan paksa: menyala lagi sendiri'
Pastikan ((Api GET '/api/konfigurasi' $null $t).Kode -eq 401) 'sesi lama gugur setelah menyala ulang'

$ikon = @(Get-CimInstance Win32_Process -Filter "Name='HanyaJasaAV.exe'" | Where-Object CommandLine -match ' baki$')
Write-Host "Ikon: $($ikon.Count) (sesi: $($ikon.SessionId -join ',')); sesi pengguna: $((quser 2>$null) -join ' | ')"
Pastikan ((Jalan $Setup '/S') -eq 0 -and (Svc).State -eq 'Running' -and (Status).versi -eq $V) 'pasang ulang tetap sebagai service'
$kode = Jalan $Setup '/S'
Pastikan ($kode -eq 0 -and (Status).service) "pasang ulang kedua kali ($kode)"

# Ikon yang menyala saat service sedang diganti harus menyusul ke program baru, bukan bertahan mengunci yang lama
Stop-Service HanyaJasaAV
Get-CimInstance Win32_Process -Filter "Name='HanyaJasaAV.exe'" | Where-Object CommandLine -match ' baki$' | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }
$b = Start-Process "$D\HanyaJasaAV.exe" 'baki' -PassThru; $null = $b.Handle; $sesi = $b.SessionId
Start-Sleep 2
Pastikan (-not $b.HasExited) 'ikon menunggu service'
Start-Service HanyaJasaAV
Pastikan ($b.WaitForExit(20000)) 'ikon mengganti dirinya setelah service dinyalakan'
Start-Sleep 5
$ikon = @(Get-CimInstance Win32_Process -Filter "Name='HanyaJasaAV.exe'" | Where-Object { $_.CommandLine -match ' baki$' -and $_.SessionId -eq $sesi })
Pastikan ($ikon.Count -eq 1) "tepat satu ikon pengganti ($($ikon.Count))"
$tetap = $ikon[0].ProcessId; Start-Sleep 5
Pastikan ([bool](Get-Process -Id $tetap -ErrorAction SilentlyContinue)) 'ikon pengganti menetap'

# Salinan lama yang masih dijalankan program lain tidak boleh menggagalkan pemasangan
Pastikan (Sampai { Remove-Item "$D\HanyaJasaAV.exe.lama" -Force -ErrorAction SilentlyContinue; -not (Test-Path "$D\HanyaJasaAV.exe.lama") } 60) 'salinan lama bebas'
Copy-Item "$env:SystemRoot\System32\PING.EXE" "$D\HanyaJasaAV.exe.lama"
$i = [Diagnostics.ProcessStartInfo]::new("$D\HanyaJasaAV.exe.lama", '-t 127.0.0.1'); $i.UseShellExecute = $false; $i.RedirectStandardOutput = $true
$kunci = [Diagnostics.Process]::Start($i)
$kode = Jalan $Setup '/S'
Pastikan ($kode -eq 0 -and -not $kunci.HasExited -and (Status).service) "pasang ulang selama salinan lama terkunci ($kode)"
Pastikan (Test-Path "$D\HanyaJasaAV.exe.lama1") 'salinan terkunci disisihkan'
$kunci.Kill(); $kunci.WaitForExit()

# Pembaruan: versi baru yang sehat dipakai, yang rusak dibatalkan
function Tukar([string]$Baru, [string]$Versi) {
  Pastikan (Sampai { Remove-Item "$D\HanyaJasaAV.exe.lama" -Force -ErrorAction SilentlyContinue; -not (Test-Path "$D\HanyaJasaAV.exe.lama") } 60) 'salinan lama sudah dilepas'
  Rename-Item "$D\HanyaJasaAV.exe" 'HanyaJasaAV.exe.lama'
  Copy-Item $Baru "$D\HanyaJasaAV.exe"
  $i = [Diagnostics.ProcessStartInfo]::new("$D\HanyaJasaAV.exe.lama", "ganti-service $Versi"); $i.UseShellExecute = $false
  $p = [Diagnostics.Process]::Start($i)
  if (-not $p.WaitForExit(200000)) { Catatan; throw 'pergantian versi tidak selesai' }
}
go build -ldflags "-H windowsgui -X main.Versi=$V.1" -o "$env:RUNNER_TEMP\sehat.exe" .
Tukar "$env:RUNNER_TEMP\sehat.exe" "$V.1"
Pastikan ((Status).versi -eq "$V.1" -and (Svc).State -eq 'Running') 'versi baru dipakai service'
Tukar "$env:SystemRoot\System32\whoami.exe" '99.0.0'
Pastikan ((Status).versi -eq "$V.1" -and (Svc).State -eq 'Running') 'versi rusak dibatalkan, versi sebelumnya menyala lagi'

# Kembali ke mode biasa, lalu service lagi
Pastikan ((Jalan "$D\HanyaJasaAV.exe" 'service', 'mati') -eq 0) 'service mati (0)'
Pastikan (-not (Svc) -and [bool](Get-ScheduledTask 'HanyaJasa Antivirus' -ErrorAction SilentlyContinue)) 'kembali ke tugas saat login'
$k = Get-Content "$env:APPDATA\HanyaJasaAV\konfigurasi.json" -Raw | ConvertFrom-Json
Pastikan ($k.versi_gagal -eq '99.0.0') 'pengaturan ikut kembali'
Pastikan ((Jalan "$D\HanyaJasaAV.exe" 'service', 'nyala') -eq 0 -and (Status).service) 'service nyala lagi (0)'

# Pilihan /LENGKAP di komputer yang sudah terpasang
Pastikan (-not (Status).ransomware) 'Perisai Ransomware bawaannya mati'
Pastikan ((Jalan $Setup '/S', '/LENGKAP') -eq 0) 'pasang ulang dengan /LENGKAP (0)'
Pastikan (Sampai { (Status).ransomware } 60) 'Perisai Ransomware menyala sendiri'
Write-Host "Setelah 90 detik (perlu unduhan dari internet): $(Sampai { $x = Status; $x.web -and $x.ip } 90) web=$((Status).web) ip=$((Status).ip)"
$k = Get-Content "$Data\konfigurasi.json" -Raw | ConvertFrom-Json
Pastikan ($k.lengkap_tunda -notcontains 'ransomware') 'yang sudah menyala tidak lagi tertunda'
$umpan = @($k.umpan)

# Mode senyap tidak boleh menunggu klik: dijalankan dari luar folder pemasangan pasti gagal, dan harus langsung kembali
Copy-Item "$D\HanyaJasaAV.exe" "$env:RUNNER_TEMP\bukan-terpasang.exe"
Pastikan ((Jalan "$env:RUNNER_TEMP\bukan-terpasang.exe" 'copot', '--yakin') -eq 2) 'copot senyap yang gagal langsung kembali (2)'
# Program lain sedang membaca hosts saat dicopot
$hosts = "$env:SystemRoot\System32\drivers\etc\hosts"
$adaBlokir = [bool](Select-String -Path $hosts -Pattern '^0\.0\.0\.0 ' -Quiet)
$pembaca = Start-Process pwsh -PassThru -WindowStyle Hidden -ArgumentList '-NoProfile', '-Command', "`$f = [IO.File]::Open('$hosts', 'Open', 'Read', 'Read'); New-Item '$env:RUNNER_TEMP\hosts-dibuka' | Out-Null; Start-Sleep 5; `$f.Close()"
Pastikan (Sampai { Test-Path "$env:RUNNER_TEMP\hosts-dibuka" } 20) 'hosts sedang dibaca program lain'
Pastikan ((Jalan "$D\HanyaJasaAV.exe" 'copot', '--yakin') -eq 0) 'copot senyap (0)'
Pastikan (-not (Select-String -Path $hosts -Pattern '^0\.0\.0\.0 ' -Quiet)) "blokir situs dilepas dari hosts (tadinya ada: $adaBlokir)"
Pastikan ($umpan.Count -gt 0 -and -not ($umpan | Where-Object { Test-Path -LiteralPath $_ })) "berkas umpan dicabut ($($umpan.Count))"
Pastikan (Sampai { -not (Test-Path $D) -and -not (Svc) -and -not (Get-Process HanyaJasaAV -ErrorAction SilentlyContinue) } 60) 'tercopot bersih'
