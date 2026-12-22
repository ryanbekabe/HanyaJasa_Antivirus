<?php
/**
 * Penerima laporan darurat ransomware dari HanyaJasa Antivirus:  POST /api/darurat.php  (JSON, maks. 128 KB)
 * Dikirim aplikasi hanya bila pengguna setuju. Ringkasannya diteruskan ke Telegram bersama laporan lengkap sebagai
 * berkas .txt; yang disimpan di server hanya hitungan batas kiriman dan jumlah kejadian per versi Windows. Isi laporan tidak bisa dipastikan
 * kebenarannya (siapa pun bisa mengirim), jadi perlakukan sebagai petunjuk. Mandiri (tanpa bootstrap), PHP 7.4.
 */
declare(strict_types=1);
require __DIR__ . '/os_inti.php';

const MAKS_BITA = 131072;
const BATAS_IP_JAM = 6;
const BATAS_SEMUA_HARI = 300;

$dir = getenv('HJ_SAMPEL_DIR') ?: '/var/lib/hanyajasa-sampel';
$konf = getenv('HJ_SAMPEL_KONF') ?: '/etc/hanyajasa-notif/telegram.conf';
$konfGrup = getenv('HJ_SAMPEL_GRUP') ?: '/etc/hanyajasa-notif/sampel.conf'; // DARURAT_CHAT_ID bila diisi, selain itu SAMPEL_CHAT_ID
$api = getenv('HJ_SAMPEL_API') ?: 'https://api.telegram.org';

header('Content-Type: application/json; charset=utf-8');
header('Cache-Control: no-store');
header('X-Content-Type-Options: nosniff');

function jawab(int $kode, string $pesan): void
{
    http_response_code($kode);
    echo json_encode($kode === 200 ? ['ok' => true, 'pesan' => $pesan] : ['ok' => false, 'galat' => $pesan], JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES);
    exit;
}

/** Satu baris tanpa karakter kendali atau pembalik arah. */
function baris($s, int $maks): string
{
    if (!is_string($s) && !is_int($s)) return '';
    return mb_substr(trim((string) preg_replace('/[\p{C}\p{Z}]+/u', ' ', (string) $s)), 0, $maks);
}

/** Paling banyak $n baris dari sebuah larik. */
function daftar($d, int $n, int $maks): array
{
    if (!is_array($d)) return [];
    return array_values(array_filter(array_map(function ($x) use ($maks) { return baris($x, $maks); }, array_slice($d, 0, $n)), 'strlen'));
}

/** Catat satu kiriman; false bila batas terlampaui. IP disimpan sebagai hash dan hilang setelah sehari. */
function boleh(string $dir, string $ip): bool
{
    $f = fopen("$dir/batas-darurat.json", 'c+');
    if (!$f || !flock($f, LOCK_EX)) return false;
    $kini = time();
    $semua = array_filter((array) json_decode((string) stream_get_contents($f), true), function ($x) use ($kini) {
        return is_array($x) && $x[0] > $kini - 86400;
    });
    $h = substr(hash('sha256', $ip), 0, 16);
    $jam = array_filter($semua, function ($x) use ($h, $kini) { return $x[1] === $h && $x[0] > $kini - 3600; });
    $ok = count($jam) < BATAS_IP_JAM && count($semua) < BATAS_SEMUA_HARI;
    if ($ok) {
        $semua[] = [$kini, $h];
        ftruncate($f, 0);
        rewind($f);
        fwrite($f, (string) json_encode(array_values($semua)));
    }
    fclose($f);
    return $ok;
}

if (($_SERVER['REQUEST_METHOD'] ?? '') !== 'POST') jawab(405, 'Gunakan metode POST.');
// Bukan jenis isi formulir: halaman web lain tidak bisa mengirimnya lewat peramban pengunjung.
if (($_SERVER['CONTENT_TYPE'] ?? '') !== 'application/json') jawab(415, 'Harus application/json.');
$mentah = (string) file_get_contents('php://input', false, null, 0, MAKS_BITA + 1);
if (strlen($mentah) > MAKS_BITA) jawab(413, 'Laporan terlalu besar.');
$d = json_decode($mentah, true, 8);
if (!is_array($d) || !preg_match('/^RW-[0-9A-F]{8}$/D', is_string($d['id'] ?? null) ? $d['id'] : '')) jawab(400, 'Laporan tidak sah.');

$k = @parse_ini_string((string) @file_get_contents($konf), false, INI_SCANNER_RAW) ?: [];
$g = @parse_ini_string((string) @file_get_contents($konfGrup), false, INI_SCANNER_RAW) ?: [];
$chat = ($g['DARURAT_CHAT_ID'] ?? '') ?: ($g['SAMPEL_CHAT_ID'] ?? '');
if (empty($k['TELEGRAM_BOT_TOKEN']) || $chat === '' || !is_dir($dir)) jawab(503, 'Penerimaan laporan sedang tidak tersedia.');
$ip = (string) ($_SERVER['REMOTE_ADDR'] ?? '');
if (!boleh($dir, $ip)) jawab(429, 'Terlalu banyak laporan. Coba lagi nanti.');

$kontak = baris($d['kontak'] ?? '', 120) ?: 'tidak diisi';
$waktu = baris($d['waktu'] ?? '', 19);
$os = baris($d['windows'] ?? '', 80);
$sistem = 'OS terserang: ' . ($os ?: 'tidak diketahui') . ' ' . os_tagar($os);
$aplikasi = 'Aplikasi: ' . baris($d['versi'] ?? '', 20);
$uji = $d['id'] === 'RW-00000000'; // laporan uji tidak ikut dihitung
$rekap = $uji ? '' : os_rekap($dir, 'darurat', $os, false);
$rekap = $rekap === '' ? '' : "Serangan 30 hari: $rekap";
$ekstensi = implode(', ', daftar($d['ekstensi'] ?? [], 5, 60)) ?: '-';
$pelaku = array_values(array_filter(array_slice(is_array($d['pelaku'] ?? null) ? $d['pelaku'] : [], 0, 20), 'is_array'));
$catatan = array_values(array_filter(array_slice(is_array($d['catatan_tebusan'] ?? null) ? $d['catatan_tebusan'] : [], 0, 3), 'is_array'));

$ringkas = "🚨 DARURAT RANSOMWARE {$d['id']}\nKontak: $kontak\nWaktu: $waktu\n$sistem\n" . ($rekap !== '' ? "$rekap\n" : '') . "$aplikasi · IP: $ip\n";
if (!$pelaku) $ringkas .= "\nPelaku: belum diketahui" . (empty($d['pelacak']) ? ' (pelacak tidak aktif)' : '') . "\n";
foreach (array_slice($pelaku, 0, 2) as $p) {
    $ringkas .= "\nPelaku: " . baris($p['nama'] ?? '', 60) . ' (PID ' . baris($p['pid'] ?? '', 10) . ') — ' . baris($p['status'] ?? '', 30)
        . "\n" . baris($p['jalur'] ?? '', 150) . "\nDeteksi: " . (baris($p['hasil'] ?? '', 60) ?: '-') . "\nSHA-256: " . baris($p['sha256'] ?? '', 64) . "\n";
}
if (count($pelaku) > 2) $ringkas .= '… dan ' . (count($pelaku) - 2) . " program lain\n";
$ringkas .= "\nEkstensi baru: " . mb_substr($ekstensi, 0, 80) . "\nCatatan tebusan: " . (mb_substr(implode(', ', array_map(function ($c) { return baris($c['nama'] ?? '', 60); }, $catatan)), 0, 100) ?: '-');

$t = ["LAPORAN DARURAT RANSOMWARE {$d['id']}", "Kontak: $kontak", "Waktu kejadian: $waktu (jam komputer pengguna)", "Diterima: " . date('Y-m-d H:i:s T'), $sistem, $rekap ?: 'Serangan 30 hari: -', $aplikasi, "IP: $ip",
    'Pelacak pelaku: ' . (empty($d['pelacak']) ? 'tidak aktif' : 'aktif'), '', '== UMPAN YANG BERUBAH =='];
$t = array_merge($t, daftar($d['umpan'] ?? [], 20, 300), ["Ekstensi baru: $ekstensi"], daftar($d['kepala'] ?? [], 4, 250));
foreach ($pelaku as $n => $p) {
    $t = array_merge($t, ['', '== PELAKU ' . ($n + 1) . ' ==', 'Nama: ' . baris($p['nama'] ?? '', 150), 'Lokasi: ' . baris($p['jalur'] ?? '', 401), 'PID: ' . baris($p['pid'] ?? '', 10),
        'Waktu: ' . baris($p['waktu'] ?? '', 19), 'Status: ' . baris($p['status'] ?? '', 30), 'SHA-256: ' . baris($p['sha256'] ?? '', 64), 'Ukuran: ' . baris($p['ukuran'] ?? '', 20) . ' bita',
        'Hasil pindai: ' . baris($p['hasil'] ?? '', 150), 'Baris perintah: ' . baris($p['perintah'] ?? '', 1501), 'Umpan yang diubah: ' . implode(', ', daftar($p['berkas'] ?? [], 10, 150)), 'Dijalankan oleh:']);
    foreach (daftar($p['induk'] ?? [], 6, 601) as $i) $t[] = '  <- ' . $i;
}
$curiga = daftar($d['dicurigai'] ?? [], 15, 300);
if ($curiga) $t = array_merge($t, ['', '== PROGRAM BARU ATAU TERDETEKSI (petunjuk saja) =='], $curiga);
foreach ($catatan as $c) {
    $isi = is_string($c['isi'] ?? null) ? mb_substr((string) preg_replace('/[^\P{C}\r\n\t]+/u', ' ', $c['isi']), 0, 4001) : '';
    $t = array_merge($t, ['', '== CATATAN TEBUSAN: ' . baris($c['nama'] ?? '', 150) . ' ==', $isi]);
}

// Dikirim dari memori sebagai teks biasa; tidak ada berkas yang ditulis di server.
$ch = curl_init($api . '/bot' . $k['TELEGRAM_BOT_TOKEN'] . '/sendDocument');
$batas = '----hj' . bin2hex(random_bytes(16));
$badan = '';
foreach (['chat_id' => $chat, 'caption' => mb_substr($ringkas, 0, 1000)] as $n => $v) $badan .= "--$batas\r\nContent-Disposition: form-data; name=\"$n\"\r\n\r\n$v\r\n";
$badan .= "--$batas\r\nContent-Disposition: form-data; name=\"document\"; filename=\"darurat-{$d['id']}.txt\"\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n\xEF\xBB\xBF" . implode("\r\n", $t) . "\r\n--$batas--\r\n";
curl_setopt_array($ch, [CURLOPT_POST => true, CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => 30, CURLOPT_CONNECTTIMEOUT => 10,
    CURLOPT_HTTPHEADER => ["Content-Type: multipart/form-data; boundary=$batas"], CURLOPT_POSTFIELDS => $badan]);
$j = json_decode((string) curl_exec($ch), true);
curl_close($ch);
if (empty($j['ok'])) {
    error_log('darurat: Telegram menolak, kode ' . (int) ($j['error_code'] ?? 0)); // tanpa URL (berisi token)
    jawab(502, 'Laporan belum terkirim. Dicoba lagi nanti.');
}
if (!$uji) os_rekap($dir, 'darurat', $os, true);
jawab(200, 'Laporan diterima.');
