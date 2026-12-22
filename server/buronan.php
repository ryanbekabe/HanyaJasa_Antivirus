<?php
/**
 * Mengatur daftar buronan sampel. Di server: sudo hanyajasa-antivirus-buronan <perintah>
 *   daftar                      semua buronan dan jumlah sampel yang sudah diterima
 *   tambah <sha256> [catatan]   minta sampelnya dari komputer pengguna
 *   hapus <sha256>              berhenti mencari / hapus riwayatnya (agar bisa dicari lagi)
 * Versi webnya: https://www.hanyajasa.com/admin/buronan.php
 */
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit;
require __DIR__ . '/buronan_inti.php';

try {
    $db = buronan_db();
    switch ($argv[1] ?? 'daftar') {
        case 'daftar':
            $d = buronan_daftar($db);
            foreach ($d as $r) {
                printf("%s  %s  %s  %s\n", $r['sha'], date('Y-m-d H:i', (int) $r['dibuat']),
                    $r['terkirim'] > 0 ? "SELESAI ({$r['terkirim']} sampel, terakhir " . date('Y-m-d H:i', (int) $r['terakhir']) . ')' : (($x = buronan_kendala($r['ukuran'])) ? "TIDAK BISA DIKIRIM ($x)" : 'dicari'), $r['catatan']);
            }
            if (!$d) echo "Daftar buronan kosong.\n";
            break;
        case 'tambah':
            echo buronan_tambah($db, $argv[2] ?? '', implode(' ', array_slice($argv, 3)));
            break;
        case 'hapus':
            buronan_hapus($db, $argv[2] ?? '');
            echo "Dihapus dari daftar.\n";
            break;
        default:
            throw new DomainException('Perintah: daftar | tambah <sha256> [catatan] | hapus <sha256>');
    }
} catch (DomainException $e) {
    fwrite(STDERR, $e->getMessage() . "\n");
    exit(1);
}
