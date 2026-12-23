<?php
/**
 * Asal alamat IP (negara & provider) dari basis data offline DB-IP Lite. IP pengguna tidak dikirim ke layanan mana pun.
 * Isinya diunduh tiap bulan oleh asal_perbarui.php. Lisensi CC BY 4.0: halaman yang menampilkannya wajib menautkan db-ip.com.
 */
declare(strict_types=1);

function asal_berkas(): string
{
    return (getenv('HJ_PROGRAM_DIR') ?: '/var/lib/hanyajasa-program') . '/asal-ip.db';
}

/** 16 bita; IPv4 dipetakan ke ::ffff:a.b.c.d agar satu tabel cukup dan urutannya benar. null bila bukan IP. */
function asal_biner(string $ip): ?string
{
    $b = @inet_pton($ip);
    if ($b === false) return null;
    return strlen($b) === 4 ? str_repeat("\0", 10) . "\xff\xff" . $b : $b;
}

/** ['kode' => 'ID', 'negara' => 'Indonesia', 'asn' => 'AS7713', 'provider' => '...'], atau null bila tidak diketahui. */
function asal_ip(string $ip): ?array
{
    static $db = null;
    $b = asal_biner($ip);
    if ($b === null || !is_file(asal_berkas())) return null;
    try {
        if (!$db) $db = new PDO('sqlite:' . asal_berkas(), null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC]);
        $o = ['kode' => '', 'negara' => '', 'asn' => '', 'provider' => ''];
        foreach (['negara' => 'kode', 'provider' => 'asn, nama'] as $tabel => $kolom) {
            $s = $db->prepare("SELECT akhir, $kolom FROM $tabel WHERE awal <= ? ORDER BY awal DESC LIMIT 1");
            $s->bindValue(1, $b, PDO::PARAM_LOB);
            $s->execute();
            $r = $s->fetch();
            $s->closeCursor();
            if (!$r || strcmp($r['akhir'], $b) < 0) continue;
            if ($tabel === 'provider') {
                $o['asn'] = 'AS' . $r['asn'];
                $o['provider'] = $r['nama'];
            } elseif ($r['kode'] !== 'ZZ') {
                $o['kode'] = $r['kode'];
                $o['negara'] = class_exists('Locale') ? (string) Locale::getDisplayRegion('und_' . $r['kode'], 'id') : $r['kode'];
            }
        }
    } catch (Throwable $e) {
        error_log('asal ip: ' . $e->getMessage());
        return null;
    }
    return $o['kode'] . $o['asn'] === '' ? null : $o;
}
