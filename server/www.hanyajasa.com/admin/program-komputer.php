<?php
/** Admin: komputer pengirim statistik HanyaJasa Antivirus (alamat IP, versi, waktu). Sumber: repo HanyaJasa_Antivirus, dipasang server/pasang.sh. */
require dirname(__DIR__) . '/includes/bootstrap.php';
require dirname(__DIR__) . '/includes/ip_penyerang.php';
require __DIR__ . '/partials/layout.php';
require (getenv('HJ_ANTIVIRUS_INTI') ?: '/usr/local/lib/hanyajasa-antivirus') . '/buronan_inti.php';
require (getenv('HJ_ANTIVIRUS_INTI') ?: '/usr/local/lib/hanyajasa-antivirus') . '/asal_inti.php';
require_login();

const PER_HALAMAN = 50;
$cari = is_string($_GET['q'] ?? null) ? mb_substr(trim($_GET['q']), 0, 100) : '';
$hal = max(1, (int) (is_string($_GET['hal'] ?? null) ? $_GET['hal'] : 1));
$alamat = function (int $h) use ($cari): string {
    return url('admin/program-komputer.php') . '?' . http_build_query(array_filter(['q' => $cari, 'hal' => $h > 1 ? $h : '']));
};

$galat = '';
$baris = [];
$total = 0;
$halAkhir = 1;
try {
    $db = buronan_db();
    $where = '';
    $isi = [];
    if ($cari !== '') {
        $suka = addcslashes($cari, '%_\\') . '%';
        $where = "WHERE k.ip LIKE ? ESCAPE '\\' OR k.pemasang LIKE ? ESCAPE '\\' OR k.os LIKE ? ESCAPE '\\' OR k.versi LIKE ? ESCAPE '\\'";
        $isi = [$suka, $suka, '%' . $suka, $suka];
    }
    $s = $db->prepare("SELECT COUNT(*) FROM komputer k $where");
    $s->execute($isi);
    $total = (int) $s->fetchColumn();
    $s->closeCursor();
    $halAkhir = max(1, (int) ceil($total / PER_HALAMAN));
    $hal = min($hal, $halAkhir);
    $s = $db->prepare("SELECT k.*, (SELECT COUNT(*) FROM terlihat t WHERE t.pemasang = k.pemasang) AS n,
        (SELECT COUNT(*) FROM terlihat t JOIN program p ON p.sha = t.sha WHERE t.pemasang = k.pemasang
            AND (p.tingkat IN ('Berbahaya', 'Mencurigakan') OR p.hasil IN ('berbahaya', 'mencurigakan'))) AS bahaya,
        (SELECT COUNT(*) FROM komputer x WHERE x.ip = k.ip AND k.ip <> '') AS seip
        FROM komputer k $where ORDER BY k.terakhir DESC, k.pemasang LIMIT " . PER_HALAMAN . ' OFFSET ' . (($hal - 1) * PER_HALAMAN));
    $s->execute($isi);
    $baris = $s->fetchAll();
} catch (DomainException $e) {
    $galat = $e->getMessage();
} catch (Throwable $e) {
    error_log('admin program-komputer: ' . $e->getMessage());
    $galat = 'Statistik sedang tidak bisa dibaca.';
}
$waktu = function ($t) { return tgl(date('Y-m-d H:i:s', (int) $t), true); };
admin_header('Komputer Pengirim Statistik', 'program');
?>
<style>
.pk-saring { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; padding: 16px 20px; margin-bottom: 14px; }
.pk-saring input { min-width: 260px; padding: 9px 11px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); color: var(--text); font: inherit; font-size: 15px; }
.pk-kecil { font-size: .78rem; color: var(--muted); }
.pk-ip { font-family: ui-monospace, monospace; overflow-wrap: anywhere; }
.pk-merah { color: var(--danger, #dc2626); }
</style>
<?php if ($galat): ?><div class="alert err"><?= e($galat) ?></div><?php endif; ?>
<p style="margin:0 0 14px"><a href="<?= e(url('admin/program.php')) ?>" style="color:var(--primary)">‹ Statistik Antivirus</a></p>
<form class="panel pk-saring" method="get">
  <input type="search" name="q" value="<?= e($cari) ?>" placeholder="Awal IP, kode komputer, versi Windows/aplikasi" aria-label="Cari komputer">
  <button class="btn btn-primary" type="submit">Cari</button>
  <?php if ($cari !== ''): ?><a class="btn" href="<?= e(url('admin/program-komputer.php')) ?>">Tampilkan semua</a><?php endif; ?>
  <span class="muted"><?= number_format($total, 0, ',', '.') ?> komputer</span>
</form>

<div class="panel table-wrap">
  <table class="table">
    <thead><tr><th>Alamat IP</th><th>Asal</th><th>Kode komputer</th><th>Windows</th><th>Aplikasi</th><th>Program</th><th>Pertama mengirim</th><th>Kiriman terakhir</th></tr></thead>
    <tbody>
    <?php foreach ($baris as $r): $serang = $r['ip'] !== '' ? ipp_cari($r['ip']) : null; $asal = $r['ip'] !== '' ? asal_ip($r['ip']) : null; ?>
      <tr>
        <td><?php if ($r['ip'] === ''): ?><span class="pk-kecil">belum diizinkan pengguna<br>atau lebih dari 90 hari</span><?php else: ?>
          <b class="pk-ip"><?= e($r['ip']) ?></b>
          <?php if ($r['seip'] > 1): ?><div class="pk-kecil"><?= (int) $r['seip'] ?> komputer memakai IP ini</div><?php endif; ?>
          <?php if ($serang): ?><div class="pk-kecil pk-merah">Tercatat menyerang server HanyaJasa (<?= (int) $serang['jumlah'] ?>×)</div><?php endif; ?>
          <?php endif; ?></td>
        <td><?php if ($asal): ?><?= e(trim(ipp_bendera($asal['kode']) . ' ' . ($asal['negara'] ?: 'tidak diketahui'))) ?>
          <div class="pk-kecil"><?= e(trim($asal['asn'] . ' ' . $asal['provider'])) ?></div><?php else: ?><span class="pk-kecil"><?= $r['ip'] === '' ? '-' : 'tidak diketahui' ?></span><?php endif; ?></td>
        <td class="pk-ip"><?= e(substr($r['pemasang'], 0, 8)) ?></td>
        <td><?= e($r['os'] ?: 'tidak diketahui') ?></td>
        <td><?= e($r['versi'] !== '' ? 'v' . $r['versi'] : '-') ?></td>
        <td><a href="<?= e(url('admin/program.php?pc=' . substr($r['pemasang'], 0, 12))) ?>" style="color:var(--primary)"><b><?= (int) $r['n'] ?></b> program</a>
          <?php if ($r['bahaya']): ?><div class="pk-kecil pk-merah"><?= (int) $r['bahaya'] ?> berbahaya/curiga</div><?php endif; ?></td>
        <td class="pk-kecil"><?= e($waktu($r['pertama'])) ?></td>
        <td class="pk-kecil"><?= e($waktu($r['terakhir'])) ?><?php if (!empty($r['berhenti'])): ?><br><b>Statistik dimatikan <?= e($waktu($r['berhenti'])) ?></b><br>data dihapus otomatis setelah <?= e($waktu($r['berhenti'] + 90 * 86400)) ?><?php endif; ?></td>
      </tr>
    <?php endforeach; ?>
    <?php if (!$baris && !$galat): ?><tr><td colspan="8" class="empty">Tidak ada komputer yang cocok.</td></tr><?php endif; ?>
    </tbody>
  </table>
</div>
<?php if ($halAkhir > 1): ?>
<p style="display:flex;gap:12px;justify-content:center;align-items:center;margin:16px 0">
  <?php if ($hal > 1): ?><a class="btn" href="<?= e($alamat($hal - 1)) ?>">‹ Sebelumnya</a><?php endif; ?>
  <span class="muted">Halaman <?= $hal ?> dari <?= $halAkhir ?></span>
  <?php if ($hal < $halAkhir): ?><a class="btn" href="<?= e($alamat($hal + 1)) ?>">Berikutnya ›</a><?php endif; ?>
</p>
<?php endif; ?>
<p class="muted small" style="margin-top:12px">Alamat IP adalah IP internet saat kiriman terakhir: satu IP bisa dipakai banyak komputer (kantor, warnet, seluler) dan bisa berganti. Aplikasi hanya mengirim bila ada program baru, jadi kiriman terakhir bukan berarti terakhir menyala. IP hanya disimpan bila pengguna menyetujuinya (aplikasi v0.6.1 ke atas) dan dihapus 90 hari setelah kiriman terakhir. <b>Asal</b> dicari di basis data yang tersimpan di server ini, tanpa mengirim IP ke pihak lain, dan bisa meleset untuk VPN atau jaringan seluler. <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer" style="color:var(--primary)">IP Geolocation by DB-IP</a>.</p>
<?php admin_footer(); ?>
