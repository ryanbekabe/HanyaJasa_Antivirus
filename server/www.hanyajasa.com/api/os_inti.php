<?php
/**
 * Rekap sistem operasi untuk pesan Telegram sampel.php dan darurat.php. Hanya fungsi, tidak menghasilkan apa-apa
 * bila dibuka langsung. Yang disimpan hanya jumlah per hari per versi Windows selama 90 hari, tanpa IP atau ID.
 */
declare(strict_types=1);

/** "Windows 11 24H2 (build 26100) x64" → "Windows 11 24H2"; '' bila tidak dikenal. */
function os_ringkas(string $os): string
{
    if (!preg_match('/^Windows (Server \d{4}(?: R2)?|XP|Vista|\d{1,2}(?:\.\d)?)(?=\s|$)/i', $os, $m)) return '';
    return 'Windows ' . $m[1] . (preg_match('/ (\d{2}H\d|\d{4}) \(build /', substr($os, strlen($m[0])), $v) ? ' ' . $v[1] : '');
}

/** Tagar agar semua kejadian pada satu OS bisa dicari di grup Telegram, mis. #Windows11. */
function os_tagar(string $os): string
{
    return preg_match('/^Windows (?:Server \d{4}(?: R2)?|\S+)/', os_ringkas($os), $m) ? '#' . preg_replace('/[^A-Za-z0-9]/', '', str_replace('.', '_', $m[0])) : '#OSTidakDiketahui';
}

/**
 * Rekap 30 hari menurut jenis kiriman ("darurat"/"sampel"), sudah termasuk kejadian ini. Dengan $simpan, kejadian ini
 * dicatat; panggil setelah Telegram menerima pesannya agar kiriman ulang tidak terhitung dua kali.
 */
function os_rekap(string $dir, string $jenis, string $os, bool $simpan): string
{
    $f = @fopen("$dir/rekap-os.json", 'c+');
    if (!$f || !flock($f, LOCK_EX)) return '';
    $d = json_decode((string) stream_get_contents($f), true);
    $d = is_array($d) ? $d : [];
    $hari = date('Y-m-d');
    $nama = os_ringkas($os) ?: 'Tidak diketahui';
    $d[$hari][$jenis][$nama] = ($d[$hari][$jenis][$nama] ?? 0) + 1;
    if ($simpan) {
        $batas = date('Y-m-d', time() - 90 * 86400);
        $d = array_filter($d, function ($h) use ($batas) { return $h >= $batas; }, ARRAY_FILTER_USE_KEY);
        ftruncate($f, 0);
        rewind($f);
        fwrite($f, (string) json_encode($d));
    }
    fclose($f);
    $awal = date('Y-m-d', time() - 29 * 86400);
    $n = [];
    foreach ($d as $h => $x) {
        if ($h >= $awal) foreach ($x[$jenis] ?? [] as $o => $j) $n[$o] = ($n[$o] ?? 0) + $j;
    }
    arsort($n);
    $t = [];
    foreach (array_slice($n, 0, 5, true) as $o => $j) $t[] = "$o ×$j";
    return implode(', ', $t) . (count($n) > 5 ? ', …' : '');
}
