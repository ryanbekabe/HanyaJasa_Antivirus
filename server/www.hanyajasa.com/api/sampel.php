<?php
/**
 * Penerima sampel virus dari HanyaJasa Antivirus:  POST /api/sampel.php  (badan = ZIP berkata sandi, maks. 20 MB)
 * ZIP diteruskan ke Telegram lalu SELALU dihapus dari server, berhasil maupun gagal. Isinya tidak pernah
 * dijalankan, ditulis ke disk tanpa sandi, atau disimpan di folder web. Mandiri (tanpa bootstrap), PHP 7.4.
 * Bila hash-nya sedang dicari (tabel buronan), isi ZIP dibaca di memori untuk memastikan hash-nya benar, lalu
 * hash itu hilang dari daftar. Kiriman bersamaan dari komputer lain diterima sampai MAKS_BURONAN sampel.
 */
declare(strict_types=1);
require __DIR__ . '/os_inti.php';

const MAKS_BITA = 20 * 1024 * 1024 + 4096;
const BATAS_IP_JAM = 5;
const BATAS_IP_HARI = 15;
const BATAS_SEMUA_HARI = 200;
const MAKS_BURONAN = 3; // sampel per hash buronan

$dir = getenv('HJ_SAMPEL_DIR') ?: '/var/lib/hanyajasa-sampel';
$konf = getenv('HJ_SAMPEL_KONF') ?: '/etc/hanyajasa-notif/telegram.conf';
// Grup khusus sampel, terpisah dari grup notifikasi lain. Bila tidak ada, kiriman ditolak (tidak jatuh ke grup lain).
$konfGrup = getenv('HJ_SAMPEL_GRUP') ?: '/etc/hanyajasa-notif/sampel.conf';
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

/** Teks dari header (disandikan rawurlencode): satu baris, tanpa karakter kendali atau pembalik arah. */
function kepala(string $nama, int $maks): string
{
    $s = rawurldecode((string) ($_SERVER['HTTP_' . $nama] ?? ''));
    if (!mb_check_encoding($s, 'UTF-8')) return '';
    return mb_substr(trim((string) preg_replace('/[\p{C}\p{Z}]+/u', ' ', $s)), 0, $maks);
}

/** Catat satu kiriman; false bila batas terlampaui. IP disimpan sebagai hash dan hilang setelah sehari. */
function boleh(string $dir, string $ip): bool
{
    $f = fopen("$dir/batas.json", 'c+');
    if (!$f || !flock($f, LOCK_EX)) return false;
    $kini = time();
    $semua = array_filter((array) json_decode((string) stream_get_contents($f), true), function ($x) use ($kini) {
        return is_array($x) && $x[0] > $kini - 86400;
    });
    $h = substr(hash('sha256', $ip), 0, 16);
    $hari = array_filter($semua, function ($x) use ($h) { return $x[1] === $h; });
    $jam = array_filter($hari, function ($x) use ($kini) { return $x[0] > $kini - 3600; });
    $ok = count($jam) < BATAS_IP_JAM && count($hari) < BATAS_IP_HARI && count($semua) < BATAS_SEMUA_HARI;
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
if (($_SERVER['CONTENT_TYPE'] ?? '') !== 'application/zip') jawab(415, 'Harus application/zip.');
$sha = strtolower(kepala('X_SHA256', 64));
$nama = kepala('X_NAMA', 150);
if (!preg_match('/^[0-9a-f]{64}$/', $sha) || $nama === '') jawab(400, 'Keterangan sampel tidak lengkap.');
if ((int) ($_SERVER['CONTENT_LENGTH'] ?? 0) > MAKS_BITA) jawab(413, 'Sampel terlalu besar (maks. 20 MB).');

$k = @parse_ini_string((string) @file_get_contents($konf), false, INI_SCANNER_RAW) ?: [];
$g = @parse_ini_string((string) @file_get_contents($konfGrup), false, INI_SCANNER_RAW) ?: [];
if (empty($k['TELEGRAM_BOT_TOKEN']) || empty($g['SAMPEL_CHAT_ID']) || !is_dir($dir)) jawab(503, 'Penerimaan sampel sedang tidak tersedia.');
// Sisa bila proses pernah mati mendadak
foreach (glob("$dir/*.zip") ?: [] as $f) if (filemtime($f) < time() - 600) @unlink($f);
// Satu kiriman dalam satu waktu: pekerja PHP situs ini sedikit dan mengirim ke Telegram bisa lama.
$giliran = fopen("$dir/giliran", 'c');
if (!$giliran || !flock($giliran, LOCK_EX | LOCK_NB)) jawab(503, 'Server sedang menerima sampel lain. Coba lagi sebentar.');
// Di dalam giliran, jadi hitungan sampel tidak bisa balapan. Kiriman buronan yang sudah cukup tidak memakan jatah.
$diminta = kepala('X_BURONAN', 1) === '1';
$db = $buronan = null;
try {
    $basis = (getenv('HJ_PROGRAM_DIR') ?: '/var/lib/hanyajasa-program') . '/program.db';
    if (!is_file($basis)) throw new RuntimeException('basis data belum ada');
    $db = new PDO("sqlite:$basis", null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_TIMEOUT => 10]);
    $q = $db->prepare('SELECT terkirim FROM buronan WHERE sha = ?');
    $q->execute([$sha]);
    $x = $q->fetchColumn();
    // Wajib: SELECT yang masih terbuka membuat UPDATE di bawah gagal ("database is locked") bila ada penulis lain selama pengiriman
    $q->closeCursor();
    if ($x !== false && (int) $x < MAKS_BURONAN) $buronan = (int) $x;
} catch (Throwable $e) {
    error_log('sampel: ' . $e->getMessage());
    if ($diminta) jawab(503, 'Daftar buronan sedang tidak tersedia. Coba lagi nanti.');
}
if ($diminta && $buronan === null) jawab(410, 'Sampel ini sudah cukup, tidak perlu dikirim lagi.');
$ip = (string) ($_SERVER['REMOTE_ADDR'] ?? '');
if (!boleh($dir, $ip)) jawab(429, 'Terlalu banyak kiriman. Coba lagi nanti.');

umask(0077);
$berkas = "$dir/" . bin2hex(random_bytes(16)) . '.zip';
register_shutdown_function(function () use ($berkas) { @unlink($berkas); }); // juga saat gagal, exit, atau batas waktu
ignore_user_abort(true);
$masuk = fopen('php://input', 'rb');
$tulis = fopen($berkas, 'xb');
$n = $masuk && $tulis ? stream_copy_to_stream($masuk, $tulis, MAKS_BITA + 1) : false;
if ($tulis) fclose($tulis);
if ($n === false) jawab(500, 'Sampel gagal diterima.');
if ($n > MAKS_BITA) jawab(413, 'Sampel terlalu besar (maks. 20 MB).');

$z = new ZipArchive();
$sah = $z->open($berkas) === true && $z->numFiles === 1;
$s = $sah ? $z->statIndex(0) : false;
if (!$s || empty($s['encryption_method'])) jawab(400, 'Harus ZIP berkata sandi berisi satu berkas.');
if ($buronan !== null) {
    // Tanpa pemeriksaan ini siapa pun bisa mengosongkan daftar buronan dengan berkas palsu.
    // Ukuran dibatasi dulu (bom ZIP). getStream() di PHP 7.4 tidak mendukung ZIP bersandi.
    if ($s['size'] > MAKS_BITA) jawab(413, 'Sampel terlalu besar (maks. 20 MB).');
    $z->setPassword('infected');
    $isi = $z->getFromIndex(0);
    if (!is_string($isi) || !hash_equals($sha, hash('sha256', $isi))) jawab(400, 'Isi sampel tidak sesuai dengan SHA-256-nya.');
    unset($isi);
}
$z->close();

$os = kepala('X_OS', 80);
$osTampil = ($os ?: 'tidak diketahui (aplikasi versi lama)') . ' ' . os_tagar($os);
$rekap = os_rekap($dir, 'sampel', $os, false);
$teks = ($buronan === null ? "🧪 Sampel virus dari HanyaJasa Antivirus\n"
        : '🎯 Sampel BURONAN ke-' . ($buronan + 1) . ' (maks. ' . MAKS_BURONAN . ") dari HanyaJasa Antivirus\n")
    . "Berkas: $nama\n"
    . 'Deteksi: ' . (kepala('X_ANCAMAN', 150) ?: 'tidak terdeteksi') . "\n"
    . "OS: $osTampil\n"
    . 'Ukuran: ' . number_format((int) $s['size'], 0, ',', '.') . " bita\n"
    . "SHA-256: $sha\n"
    . 'Catatan: ' . (kepala('X_CATATAN', 300) ?: '-') . "\n"
    . 'Aplikasi: ' . (kepala('X_VERSI', 20) ?: '?') . " · IP: $ip\n"
    . ($rekap !== '' ? "OS pengirim sampel 30 hari: $rekap\n" : '')
    . "⚠️ Kata sandi ZIP: infected. Jangan dibuka di komputer kerja.";
$ch = curl_init($api . '/bot' . $k['TELEGRAM_BOT_TOKEN'] . '/sendDocument');
curl_setopt_array($ch, [CURLOPT_POST => true, CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => 90, CURLOPT_CONNECTTIMEOUT => 10,
    CURLOPT_POSTFIELDS => ['chat_id' => $g['SAMPEL_CHAT_ID'], 'caption' => mb_substr($teks, 0, 1000),
        'document' => new CURLFile($berkas, 'application/zip', 'sampel-' . substr($sha, 0, 12) . '.zip')]]);
$j = json_decode((string) curl_exec($ch), true);
curl_close($ch);
$hapus = @unlink($berkas);
if (!$hapus) error_log('sampel: berkas sementara gagal dihapus');
if (empty($j['ok'])) {
    error_log('sampel: Telegram menolak, kode ' . (int) ($j['error_code'] ?? 0)); // tanpa URL (berisi token)
    jawab(502, 'Sampel belum terkirim. Coba lagi beberapa saat lagi.');
}
os_rekap($dir, 'sampel', $os, true);
if ($buronan !== null) {
    try {
        $db->prepare('UPDATE buronan SET terkirim = terkirim + 1, terakhir = ? WHERE sha = ?')->execute([time(), $sha]);
    } catch (Throwable $e) {
        error_log('sampel: buronan gagal ditandai selesai: ' . $e->getMessage());
    }
}
jawab(200, 'Sampel terkirim. Terima kasih.');
