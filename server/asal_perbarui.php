<?php
/**
 * Mengunduh DB-IP Lite (negara & ASN) dan menyusunnya menjadi asal-ip.db. Berjalan tiap bulan lewat
 * hanyajasa-antivirus-asal.timer; manual: sudo -u www-data php7.4 /usr/local/lib/hanyajasa-antivirus/asal_perbarui.php
 * Basis lama tetap dipakai bila unduhan gagal atau isinya janggal.
 */
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit;
require __DIR__ . '/asal_inti.php';

const MIN_BARIS = 200000;
$sumber = getenv('HJ_DBIP') ?: 'https://download.db-ip.com/free';
$min = (int) (getenv('HJ_DBIP_MIN') ?: MIN_BARIS);
$tujuan = asal_berkas();
$dir = dirname($tujuan);

function unduh(string $url, string $ke): bool
{
    $f = fopen($ke, 'wb');
    $ch = curl_init($url);
    curl_setopt_array($ch, [CURLOPT_FILE => $f, CURLOPT_FOLLOWLOCATION => true, CURLOPT_MAXREDIRS => 3, CURLOPT_FAILONERROR => true,
        CURLOPT_CONNECTTIMEOUT => 20, CURLOPT_TIMEOUT => 900, CURLOPT_USERAGENT => 'ip-db-updater/1.0']);
    $ok = curl_exec($ch) !== false;
    curl_close($ch);
    fclose($f);
    return $ok;
}

$baru = "$dir/asal-ip.baru";
$gz = ['negara' => "$dir/asal-negara.gz", 'provider' => "$dir/asal-provider.gz"];
$bersih = function () use ($baru, $gz): void {
    foreach (array_merge([$baru], array_values($gz)) as $f) if (is_file($f)) unlink($f);
};
register_shutdown_function($bersih);
$bersih();

// Terbitan bulan ini; awal bulan mungkin belum ada, jadi pakai bulan lalu
$bulan = '';
foreach ([date('Y-m'), date('Y-m', strtotime('first day of last month'))] as $b) {
    if (unduh("$sumber/dbip-country-lite-$b.csv.gz", $gz['negara']) && unduh("$sumber/dbip-asn-lite-$b.csv.gz", $gz['provider'])) { $bulan = $b; break; }
}
if ($bulan === '') { fwrite(STDERR, "Unduhan DB-IP gagal; basis lama tetap dipakai.\n"); exit(1); }

$db = new PDO("sqlite:$baru", null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION]);
$db->exec('PRAGMA journal_mode = OFF; PRAGMA synchronous = OFF;
    CREATE TABLE negara (awal BLOB PRIMARY KEY, akhir BLOB NOT NULL, kode TEXT NOT NULL) WITHOUT ROWID;
    CREATE TABLE provider (awal BLOB PRIMARY KEY, akhir BLOB NOT NULL, asn INTEGER NOT NULL, nama TEXT NOT NULL) WITHOUT ROWID;');
foreach ($gz as $tabel => $f) {
    $db->beginTransaction();
    $s = $db->prepare("INSERT OR REPLACE INTO $tabel VALUES (?, ?, ?" . ($tabel === 'provider' ? ', ?' : '') . ')');
    $h = gzopen($f, 'rb');
    $n = 0;
    while (($r = fgetcsv($h, 4096, ',', '"', '')) !== false) {
        $a = asal_biner((string) $r[0]);
        $z = asal_biner((string) ($r[1] ?? ''));
        if ($a === null || $z === null || !isset($r[2])) continue;
        if ($tabel === 'negara' && !preg_match('/^[A-Z]{2}$/D', $r[2])) continue;
        $s->bindValue(1, $a, PDO::PARAM_LOB);
        $s->bindValue(2, $z, PDO::PARAM_LOB);
        $s->bindValue(3, $tabel === 'provider' ? (int) $r[2] : $r[2]);
        if ($tabel === 'provider') $s->bindValue(4, mb_substr(mb_scrub((string) ($r[3] ?? ''), 'UTF-8'), 0, 120));
        $s->execute();
        $n++;
    }
    gzclose($h);
    $db->commit();
    if ($n < $min) { fwrite(STDERR, "Isi $tabel janggal ($n baris); basis lama tetap dipakai.\n"); exit(1); }
    echo "$tabel: $n baris ($bulan)\n";
}
$s = $db = null;
rename($baru, $tujuan);
