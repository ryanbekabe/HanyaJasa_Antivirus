<?php
/**
 * Database virus untuk aplikasi. Dibuka lewat /unduh/antivirus/tanda.txt (unduh/antivirus/.htaccess):
 * tanda.txt dari rilis terakhir + yang ditambahkan di admin/tanda.php. Bila gagal menjawab 503, dan aplikasi
 * tetap memakai database terakhirnya. PHP 7.4.
 */
declare(strict_types=1);

header('X-Content-Type-Options: nosniff');
header('Cache-Control: no-cache');
try {
    $f = (getenv('HJ_PROGRAM_DIR') ?: '/var/lib/hanyajasa-program') . '/program.db';
    $dasar = @file_get_contents(getenv('HJ_TANDA_DASAR') ?: dirname(__DIR__) . '/unduh/antivirus/tanda.txt');
    if (!$dasar || !is_file($f)) throw new RuntimeException('berkas dasar atau basis data tidak ada');
    $db = new PDO("sqlite:$f", null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_TIMEOUT => 5]);
    $isi = rtrim($dasar) . "\n";
    foreach ($db->query('SELECT sha, nama FROM tanda ORDER BY dibuat, sha', PDO::FETCH_NUM) as [$sha, $nama]) $isi .= "sha256|$sha|$nama\n";
    header('Content-Type: text/plain; charset=utf-8');
    echo $isi;
} catch (Throwable $e) {
    error_log('tanda: ' . $e->getMessage());
    http_response_code(503);
}
