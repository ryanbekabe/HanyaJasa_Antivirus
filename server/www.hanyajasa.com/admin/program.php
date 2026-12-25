<?php
/** Admin: statistik program HanyaJasa Antivirus (isi api/program.php) dengan saringan dan halaman. Sumber: repo HanyaJasa_Antivirus, dipasang server/pasang.sh. */
require dirname(__DIR__) . '/includes/bootstrap.php';
require __DIR__ . '/partials/layout.php';
require dirname(__DIR__) . '/includes/ip_penyerang.php';
require (getenv('HJ_ANTIVIRUS_INTI') ?: '/usr/local/lib/hanyajasa-antivirus') . '/buronan_inti.php';
require (getenv('HJ_ANTIVIRUS_INTI') ?: '/usr/local/lib/hanyajasa-antivirus') . '/asal_inti.php';
require_login();

$teks = function (string $k): string { $v = $_REQUEST[$k] ?? ''; return is_string($v) ? trim($v) : ''; };
$TINGKAT = ['Bersih', 'Mencurigakan', 'Berbahaya', 'Dilewati'];
$HASIL = ['belum' => 'Belum dicek', 'berbahaya' => 'Berbahaya', 'mencurigakan' => 'Mencurigakan', 'tak-dikenal' => 'Tidak dikenal', 'dikenal' => 'Dikenal sah (CIRCL)', 'bersih' => 'Bersih (VirusTotal)'];
$URUT = [
    'komputer' => ['Komputer terbanyak', 'n DESC, p.pertama DESC'],
    'baru' => ['Terbaru', 'p.pertama DESC'],
    'lama' => ['Terlama', 'p.pertama ASC'],
    'nama' => ['Nama A-Z', 'p.nama COLLATE NOCASE ASC'],
    'besar' => ['Ukuran terbesar', 'p.ukuran DESC'],
];
$PER = [25, 50, 100];

// Saringan dari alamat; yang tidak dikenal diabaikan
$f = [
    'q' => mb_substr($teks('q'), 0, 100),
    'tingkat' => in_array($teks('tingkat'), $TINGKAT, true) ? $teks('tingkat') : '',
    'hasil' => isset($HASIL[$teks('hasil')]) ? $teks('hasil') : '',
    'pc' => preg_match('/^[0-9a-f]{12}$/D', $teks('pc')) ? $teks('pc') : '',
    'urut' => isset($URUT[$teks('urut')]) ? $teks('urut') : 'komputer',
    'per' => in_array((int) $teks('per'), $PER, true) ? (int) $teks('per') : 25,
];
$hal = max(1, (int) $teks('hal'));
$alamat = function (array $ganti = []) use ($f, $hal): string {
    $q = array_merge($f, ['hal' => $hal], $ganti);
    $q = array_filter($q, function ($v, $k) { return $v !== '' && !($k === 'urut' && $v === 'komputer') && !($k === 'per' && $v === 25) && !($k === 'hal' && $v === 1); }, ARRAY_FILTER_USE_BOTH);
    return url('admin/program.php') . ($q ? '?' . http_build_query($q) : '');
};

if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    csrf_check();
    try {
        $sha = buronan_sha($teks('sha'));
        $db = buronan_db();
        $op = $teks('op');
        if ($op === 'tingkat') {
            if (!in_array($teks('nilai'), $TINGKAT, true)) throw new DomainException('Tingkat tidak dikenal.');
            $s = $db->prepare('UPDATE program SET tingkat = ? WHERE sha = ?');
            $s->execute([$teks('nilai'), $sha]);
            if (!$s->rowCount()) throw new DomainException('Program itu tidak ada lagi di statistik.');
            flash('ok', 'Tingkat diubah menjadi ' . $teks('nilai') . '. Kiriman berikutnya dari aplikasi tidak menimpanya.');
        } elseif ($op === 'cek') {
            $db->prepare("UPDATE program SET hasil = '', rincian = '', dicek = 0 WHERE sha = ?")->execute([$sha]);
            flash('ok', 'Hasil pencocokan dikosongkan. Hash ini dicek ulang pada pencocokan harian berikutnya (sekitar 05.43 WIB).');
        } elseif ($op === 'sampel') {
            flash('ok', buronan_tambah($db, $sha));
        } elseif ($op === 'hapus') {
            $db->beginTransaction();
            $db->prepare('DELETE FROM terlihat WHERE sha = ?')->execute([$sha]);
            $db->prepare('DELETE FROM program WHERE sha = ?')->execute([$sha]);
            $db->commit();
            flash('ok', 'Catatan dihapus. Akan muncul lagi bila ada komputer yang mengirim hash ini lagi.');
        }
    } catch (DomainException $e) {
        flash('err', $e->getMessage());
    } catch (PDOException $e) {
        error_log('admin program: ' . $e->getMessage());
        flash('err', 'Basis data sedang sibuk. Coba lagi.');
    }
    redirect($alamat());
}

$galat = '';
$baris = $ringkas = [];
$total = 0;
$halAkhir = 1;
try {
    $db = buronan_db();
    $ringkas = $db->query("SELECT COUNT(*) AS program, (SELECT COUNT(DISTINCT pemasang) FROM terlihat) AS komputer,
        SUM(tingkat = 'Berbahaya') AS berbahaya, SUM(tingkat = 'Mencurigakan') AS curiga,
        SUM(hasil IN ('berbahaya', 'mencurigakan')) AS temuan, SUM(hasil = '') AS belum FROM program")->fetch();

    $di = [];
    $isi = [];
    if ($f['q'] !== '') {
        // Awal hash dicari hanya bila teksnya seluruhnya heksadesimal (min. 4 karakter)
        $hex = preg_match('/^[0-9a-f]{4,64}$/iD', $f['q']) ? strtolower($f['q']) . '%' : '-';
        $di[] = "(p.nama LIKE ? ESCAPE '\\' OR p.rincian LIKE ? ESCAPE '\\' OR p.sha LIKE ?)";
        $suka = '%' . addcslashes($f['q'], '%_\\') . '%';
        array_push($isi, $suka, $suka, $hex);
    }
    if ($f['tingkat'] !== '') { $di[] = 'p.tingkat = ?'; $isi[] = $f['tingkat']; }
    if ($f['hasil'] !== '') { $di[] = 'p.hasil = ?'; $isi[] = $f['hasil'] === 'belum' ? '' : $f['hasil']; }
    if ($f['pc'] !== '') { $di[] = 'p.sha IN (SELECT sha FROM terlihat WHERE pemasang LIKE ?)'; $isi[] = $f['pc'] . '%'; }
    $where = $di ? 'WHERE ' . implode(' AND ', $di) : '';

    $s = $db->prepare("SELECT COUNT(*) FROM program p $where");
    $s->execute($isi);
    $total = (int) $s->fetchColumn();
    $s->closeCursor();
    $halAkhir = max(1, (int) ceil($total / $f['per']));
    $hal = min($hal, $halAkhir);

    $s = $db->prepare("SELECT p.*, (SELECT COUNT(*) FROM terlihat t WHERE t.sha = p.sha) AS n, (SELECT MAX(waktu) FROM terlihat t WHERE t.sha = p.sha) AS baru,
        (SELECT nama FROM tanda d WHERE d.sha = p.sha) AS virus, (SELECT terkirim FROM buronan b WHERE b.sha = p.sha) AS buron
        FROM program p $where ORDER BY {$URUT[$f['urut']][1]} LIMIT {$f['per']} OFFSET " . (($hal - 1) * $f['per']));
    $s->execute($isi);
    $baris = $s->fetchAll();
    $s = $db->prepare('SELECT k.pemasang, k.ip FROM terlihat t JOIN komputer k ON k.pemasang = t.pemasang WHERE t.sha = ? ORDER BY k.terakhir DESC LIMIT 3');
    foreach ($baris as $i => $r) {
        $baris[$i]['os'] = buronan_os($db, 'sha = ?', [$r['sha']], true);
        $s->execute([$r['sha']]);
        $baris[$i]['pc'] = $s->fetchAll();
    }
} catch (DomainException $e) {
    $galat = $e->getMessage();
} catch (Throwable $e) {
    error_log('admin program: ' . $e->getMessage());
    $galat = 'Statistik sedang tidak bisa dibaca.';
}

$waktu = function ($t) { return $t ? tgl(date('Y-m-d H:i:s', (int) $t), true) : '-'; };
$kb = function ($b) { return $b >= 1048576 ? number_format($b / 1048576, 1, ',', '.') . ' MB' : number_format(ceil($b / 1024), 0, ',', '.') . ' KB'; };
$warna = ['Berbahaya' => 'var(--danger, #dc2626)', 'Mencurigakan' => '#d97706', 'berbahaya' => 'var(--danger, #dc2626)', 'mencurigakan' => '#d97706'];
$angka = function ($n) { return number_format((int) $n, 0, ',', '.'); };

// Nomor halaman: 1 … 4 5 [6] 7 8 … 20
$nomor = [];
foreach (range(1, $halAkhir) as $h) {
    if ($h === 1 || $h === $halAkhir || abs($h - $hal) <= 2) $nomor[] = $h;
    elseif (end($nomor) !== '…') $nomor[] = '…';
}
admin_header('Statistik Antivirus', 'program');
?>
<style>
.pg-saring { display: flex; flex-wrap: wrap; gap: 10px; align-items: flex-end; padding: 16px 20px; }
.pg-saring label { display: grid; gap: 4px; font-size: .8rem; color: var(--muted); }
.pg-saring input, .pg-saring select { padding: 9px 11px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); color: var(--text); font: inherit; font-size: 15px; }
.pg-saring input[type=search] { min-width: 240px; }
.pg-kecil { font-size: .78rem; color: var(--muted); overflow-wrap: anywhere; }
.pg-sha { font-family: ui-monospace, monospace; font-size: .74rem; color: var(--muted); overflow-wrap: anywhere; max-width: 300px; }
.pg-hal { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; justify-content: center; margin: 16px 0; }
.pg-hal a, .pg-hal span { min-width: 38px; padding: 8px 12px; border: 1px solid var(--border); border-radius: 10px; text-align: center; text-decoration: none; color: var(--text); background: var(--surface); }
.pg-hal a:hover { border-color: var(--primary); }
.pg-hal .aktif { background: var(--primary); border-color: var(--primary); color: #fff; font-weight: 700; }
.pg-hal .mati { opacity: .4; }
.pg-hal .kosong { border: 0; background: none; min-width: 0; padding: 8px 2px; }
.pg-aksi summary { cursor: pointer; color: var(--primary); font-weight: 600; white-space: nowrap; }
.pg-aksi[open] { min-width: 230px; }
.pg-aksi form { display: flex; gap: 6px; margin-top: 8px; flex-wrap: wrap; }
.pg-aksi select { padding: 6px 8px; border: 1px solid var(--border); border-radius: 8px; background: var(--surface); color: var(--text); font: inherit; }
.pg-aksi .btn { padding: 6px 10px; font-size: .85rem; }
</style>
<?php if ($galat): ?><div class="alert err"><?= e($galat) ?></div><?php endif; ?>

<?php if ($ringkas): ?>
<div class="stat-grid">
  <a class="panel stat" href="<?= e(url('admin/program.php')) ?>"><span class="stat-icon"><?= icon('file', 'icon', 20) ?></span><span><b><?= $angka($ringkas['program']) ?></b><small>Program tercatat</small></span></a>
  <a class="panel stat" href="<?= e(url('admin/program-komputer.php')) ?>"><span class="stat-icon"><?= icon('server', 'icon', 20) ?></span><span><b><?= $angka($ringkas['komputer']) ?></b><small>Komputer mengirim · lihat IP</small></span></a>
  <a class="panel stat <?= $ringkas['berbahaya'] + $ringkas['curiga'] ? 'warn' : '' ?>" href="<?= e(url('admin/program.php?tingkat=Berbahaya')) ?>"><span class="stat-icon"><?= icon('shield', 'icon', 20) ?></span><span><b><?= $angka($ringkas['berbahaya']) ?> <i>+ <?= $angka($ringkas['curiga']) ?> curiga</i></b><small>Dinilai berbahaya oleh aplikasi</small></span></a>
  <a class="panel stat <?= $ringkas['temuan'] ? 'warn' : '' ?>" href="<?= e(url('admin/program.php?hasil=berbahaya')) ?>"><span class="stat-icon"><?= icon('shield', 'icon', 20) ?></span><span><b><?= $angka($ringkas['temuan']) ?> <i>· <?= $angka($ringkas['belum']) ?> belum dicek</i></b><small>Temuan pencocokan server</small></span></a>
</div>
<?php endif; ?>

<form class="panel pg-saring" method="get">
  <?php if ($f['pc'] !== ''): ?><input type="hidden" name="pc" value="<?= e($f['pc']) ?>"><?php endif; ?>
  <label>Cari<input type="search" name="q" value="<?= e($f['q']) ?>" placeholder="Nama berkas, awal hash, atau nama ancaman"></label>
  <label>Tingkat (aplikasi)<select name="tingkat"><option value="">Semua</option><?php foreach ($TINGKAT as $t): ?><option<?= $f['tingkat'] === $t ? ' selected' : '' ?>><?= e($t) ?></option><?php endforeach; ?></select></label>
  <label>Hasil pencocokan server<select name="hasil"><option value="">Semua</option><?php foreach ($HASIL as $k => $v): ?><option value="<?= e($k) ?>"<?= $f['hasil'] === $k ? ' selected' : '' ?>><?= e($v) ?></option><?php endforeach; ?></select></label>
  <label>Urutkan<select name="urut"><?php foreach ($URUT as $k => $v): ?><option value="<?= e($k) ?>"<?= $f['urut'] === $k ? ' selected' : '' ?>><?= e($v[0]) ?></option><?php endforeach; ?></select></label>
  <label>Per halaman<select name="per"><?php foreach ($PER as $p): ?><option<?= $f['per'] === $p ? ' selected' : '' ?>><?= $p ?></option><?php endforeach; ?></select></label>
  <button class="btn btn-primary" type="submit">Terapkan</button>
  <?php if ($f['q'] !== '' || $f['tingkat'] !== '' || $f['hasil'] !== '' || $f['pc'] !== ''): ?><a class="btn" href="<?= e(url('admin/program.php')) ?>">Hapus saringan</a><?php endif; ?>
</form>

<p class="muted" style="margin:14px 0 8px"><?= $total ? 'Menampilkan ' . $angka(($hal - 1) * $f['per'] + 1) . '–' . $angka(($hal - 1) * $f['per'] + count($baris)) . ' dari ' . $angka($total) . ' program' : 'Tidak ada program yang cocok.' ?><?= $f['pc'] !== '' ? ' dari komputer <b>' . e(substr($f['pc'], 0, 8)) . '</b>' : '' ?></p>

<div class="panel table-wrap">
  <table class="table">
    <thead><tr><th>Program</th><th>Komputer & IP</th><th>Pertama terlihat</th><th>Tingkat (aplikasi)</th><th>Pencocokan server</th><th></th></tr></thead>
    <tbody>
    <?php foreach ($baris as $r): ?>
      <tr>
        <td><b><?= e($r['nama'] ?: '(tanpa nama)') ?></b> <span class="pg-kecil">· <?= e($kb($r['ukuran'])) ?></span>
          <div class="pg-sha"><?= e($r['sha']) ?></div>
          <?php if ($r['virus'] !== null): ?><div class="pg-kecil" style="color:var(--danger, #dc2626)">Di database virus: <?= e($r['virus']) ?></div><?php endif; ?>
          <?php if ($r['buron'] !== null): ?><div class="pg-kecil">Buronan: <?= (int) $r['buron'] > 0 ? 'sampel sudah diterima' : 'sampel sedang dicari' ?></div><?php endif; ?></td>
        <td><b><?= (int) $r['n'] ?></b><div class="pg-kecil"><?= nl2br(e($r['os'])) ?></div>
          <?php if (!empty($r['tanpa_pc'])): ?><div class="pg-kecil">Persetujuan dicabut <?= e($waktu($r['tanpa_pc'])) ?>; catatan dihapus otomatis setelah <?= e($waktu($r['tanpa_pc'] + 90 * 86400)) ?></div><?php endif; ?>
          <?php foreach ($r['pc'] as $k): ?><div class="pg-kecil"><a href="<?= e(url('admin/program-komputer.php?q=' . substr($k['pemasang'], 0, 12))) ?>" style="color:var(--primary)"><?= e($k['ip'] ?: 'PC ' . substr($k['pemasang'], 0, 8) . ' (tanpa IP)') ?></a><?php if ($k['ip'] !== '' && ($asal = asal_ip($k['ip']))): ?><br><?= e(trim(ipp_bendera($asal['kode']) . ' ' . $asal['negara'] . ($asal['provider'] !== '' ? ' · ' . $asal['provider'] : ''))) ?><?php endif; ?></div><?php endforeach; ?>
          <?php if ($r['n'] > count($r['pc'])): ?><div class="pg-kecil">… dan <?= $r['n'] - count($r['pc']) ?> lagi</div><?php endif; ?></td>
        <td class="pg-kecil"><?= e($waktu($r['pertama'])) ?><?= $r['baru'] > $r['pertama'] ? '<br>komputer terbaru ' . e($waktu($r['baru'])) : '' ?></td>
        <td><b style="color:<?= $warna[$r['tingkat']] ?? 'inherit' ?>"><?= e($r['tingkat']) ?></b></td>
        <td><?php if ($r['hasil'] === ''): ?><span class="pg-kecil">belum dicek</span><?php else: ?>
          <b style="color:<?= $warna[$r['hasil']] ?? 'inherit' ?>"><?= e($HASIL[$r['hasil']] ?? $r['hasil']) ?></b>
          <div class="pg-kecil"><?= e($r['rincian']) ?><?= $r['dicek'] ? ($r['rincian'] !== '' ? '<br>' : '') . 'dicek ' . e($waktu($r['dicek'])) : '' ?></div><?php endif; ?></td>
        <td><details class="pg-aksi"><summary>Kelola</summary>
          <form method="post"><?= csrf_field() ?><input type="hidden" name="op" value="tingkat"><input type="hidden" name="sha" value="<?= e($r['sha']) ?>">
            <select name="nilai" aria-label="Tingkat"><?php foreach ($TINGKAT as $t): ?><option<?= $r['tingkat'] === $t ? ' selected' : '' ?>><?= e($t) ?></option><?php endforeach; ?></select>
            <button class="btn" type="submit">Ubah tingkat</button></form>
          <form method="post"><?= csrf_field() ?><input type="hidden" name="op" value="cek"><input type="hidden" name="sha" value="<?= e($r['sha']) ?>"><button class="btn" type="submit">Cek ulang di server</button></form>
          <form method="get" action="<?= e(url('admin/tanda.php')) ?>"><input type="hidden" name="sha" value="<?= e($r['sha']) ?>"><button class="btn" type="submit">Masukkan ke database virus</button></form>
          <?php if ($r['buron'] === null && buronan_kendala($r['ukuran']) === ''): ?>
          <form method="post"><?= csrf_field() ?><input type="hidden" name="op" value="sampel"><input type="hidden" name="sha" value="<?= e($r['sha']) ?>"><button class="btn" type="submit">Minta sampel</button></form><?php endif; ?>
          <form method="post" data-confirm="Hapus catatan program ini dari statistik? Akan muncul lagi bila ada komputer yang mengirimnya lagi."><?= csrf_field() ?><input type="hidden" name="op" value="hapus"><input type="hidden" name="sha" value="<?= e($r['sha']) ?>"><button class="btn btn-danger" type="submit">Hapus catatan</button></form>
          <p class="pg-kecil" style="margin:8px 0 0"><a href="https://www.virustotal.com/gui/file/<?= e($r['sha']) ?>" target="_blank" rel="noopener noreferrer" style="color:var(--primary)">Lihat di VirusTotal</a></p>
        </details></td>
      </tr>
    <?php endforeach; ?>
    <?php if (!$baris && !$galat): ?><tr><td colspan="6" class="empty">Tidak ada program yang cocok dengan saringan ini.</td></tr><?php endif; ?>
    </tbody>
  </table>
</div>

<?php if ($halAkhir > 1): ?>
<nav class="pg-hal" aria-label="Halaman">
  <?= $hal > 1 ? '<a href="' . e($alamat(['hal' => $hal - 1])) . '">‹ Sebelumnya</a>' : '<span class="mati">‹ Sebelumnya</span>' ?>
  <?php foreach ($nomor as $h): ?>
    <?= $h === '…' ? '<span class="kosong">…</span>' : ($h === $hal ? '<span class="aktif" aria-current="page">' . $h . '</span>' : '<a href="' . e($alamat(['hal' => $h])) . '">' . $h . '</a>') ?>
  <?php endforeach; ?>
  <?= $hal < $halAkhir ? '<a href="' . e($alamat(['hal' => $hal + 1])) . '">Berikutnya ›</a>' : '<span class="mati">Berikutnya ›</span>' ?>
</nav>
<?php endif; ?>

<p class="muted small" style="margin-top:12px"><b>Tingkat (aplikasi)</b>: penilaian aplikasi saat hash pertama kali dikirim, termasuk dari Tanda Saya milik satu pengguna; mengubahnya di sini hanya mengubah catatan statistik, bukan deteksi di komputer pengguna. <b>Pencocokan server</b>: hasil MalwareBazaar, CIRCL, dan VirusTotal dari pencocokan harian. Data berisi hash, nama berkas, ukuran, versi Windows, dan alamat IP (hanya dari pengguna yang menyetujuinya, sejak aplikasi v0.6.1), tanpa nama pengguna atau lokasi folder. Bila pengguna mematikan statistik, datanya dihapus otomatis 90 hari kemudian. Bila pengguna meminta penghapusan, data komputernya langsung dihapus; catatan program yang tidak dimiliki komputer lain disimpan 90 hari tanpa hubungan ke komputer mana pun (aplikasi sejak v0.12.2). <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer" style="color:var(--primary)">IP Geolocation by DB-IP</a>.</p>
<?php admin_footer(); ?>
