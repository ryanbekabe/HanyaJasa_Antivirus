'use strict';
// Semua isi berasal dari komputer yang mungkin terinfeksi: selalu dipasang sebagai teks, tidak pernah sebagai HTML.
const $=s=>document.getElementById(s);
function buat(tag,kelas,...isi){const e=document.createElement(tag);if(kelas)e.className=kelas;e.append(...isi.filter(x=>x!==''&&x!=null));return e}
function tombol(teks,aksi){const b=buat('button','abu',teks);b.type='button';b.onclick=async()=>{b.disabled=true;try{await aksi()}catch(e){alert(e.message)}finally{b.disabled=false}};return b}
// Di layar sempit setiap baris tabel menjadi kartu; judul kolomnya ditulis di depan isinya.
function beriJudul(id){const j=[...$(id).closest('table').querySelectorAll('th')].map(x=>x.textContent);for(const r of $(id).rows)for(const c of r.cells)if(c.colSpan===1&&j[c.cellIndex])c.dataset.judul=j[c.cellIndex]}
const jam=t=>new Date(t).toLocaleString('id-ID',{dateStyle:'medium',timeStyle:'short'});
let data=null;

async function api(jalur,isi){
 const r=await fetch(jalur,isi===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(isi)});
 const j=await r.json().catch(()=>({}));
 if(r.status===401){tampilMasuk();throw new Error('Sesi berakhir. Silakan masuk lagi.')}
 if(!r.ok)throw new Error(j.galat||'Gagal (HTTP '+r.status+')');
 return j}

function tampilMasuk(){data=null;$('dasbor').hidden=true;$('masuk').hidden=false;$('hasilKode').hidden=true;$('kode').textContent='';$('tgToken').value='';document.title='HanyaJasa Pusat'}

function kosong(kolom,teks){const td=buat('td','redup',teks);td.colSpan=kolom;return buat('tr','',td)}

function tampilKomputer(){
 const q=$('cari').value.trim().toLowerCase();
 const d=data.komputer.filter(k=>!q||k.lapor.nama.toLowerCase().includes(q)||k.alamat.includes(q));
 $('komputer').replaceChildren(...d.map(k=>{
  const l=k.lapor,belum=k.terakhir.startsWith('0001');
  const alasan=k.alasan.length?buat('ul',k.gawat?'bahaya':'awas',...k.alasan.map(a=>buat('li','',a))):belum?buat('span','redup','Menunggu laporan pertama'):buat('span','aman','Tidak ada');
  return buat('tr','',buat('td','',buat('b','',l.nama),buat('span','redup',k.alamat)),
   buat('td','',k.daring?buat('span','aman','Daring'):buat('span','redup','Luring'),l.pantau_saja?buat('span','redup','Mode Pantau Saja'):'',!belum&&!l.service?buat('span','redup','Tanpa Service Windows'):''),
   buat('td','',alasan),buat('td','',l.versi,buat('span','redup',l.os)),buat('td','',belum?'-':jam(k.terakhir)),
   buat('td','',tombol('Hapus',async()=>{if(!confirm('Hapus '+l.nama+' dari daftar?\n\nKomputer itu tetap terlindungi, tetapi tidak bisa melapor lagi sampai didaftarkan ulang.'))return;await api('/api/komputer/hapus',{id:k.id});await muat()})))}));
 if(!d.length)$('komputer').append(kosong(6,data.komputer.length?'Tidak ada yang cocok.':'Belum ada komputer. Buat kode di bagian Tambah komputer.'));
 beriJudul('komputer')}

function tampil(){
 const k=data.komputer,gawat=k.filter(x=>x.gawat).length,awas=k.filter(x=>!x.gawat&&x.alasan.length).length;
 document.title=(gawat?'('+gawat+') ':'')+'HanyaJasa Pusat';
 $('ringkas').replaceChildren(...[[k.length,'Komputer terdaftar',''],[k.filter(x=>x.daring).length,'Daring',''],[gawat,'Ada ancaman',gawat?'bahaya':''],[awas,'Perlindungan kurang',awas?'awas':'']].map(([n,t,c])=>buat('div','',buat('b',c,String(n)),t)));
 tampilKomputer();
 $('kejadian').replaceChildren(...data.kejadian.map(e=>buat('tr','',buat('td','',jam(e.waktu)),buat('td','',e.nama_komputer),
  buat('td','',buat('b',e.tingkat==='Berbahaya'?'bahaya':'awas',e.nama),buat('span','redup',e.tingkat+' · '+e.sumber+(e.kali>1?' · '+e.kali+' kali':''))),buat('td','',e.tindakan),
  buat('td','',e.selesai?buat('span','redup','Sudah diperiksa'):tombol('Tandai sudah diperiksa',async()=>{await api('/api/kejadian/selesai',{komputer:e.komputer,id:e.id});await muat()})))));
 if(!data.kejadian.length)$('kejadian').append(kosong(5,'Belum ada ancaman yang dilaporkan.'));
 beriJudul('kejadian');
 $('daftarKode').replaceChildren(...data.kode.map(c=>buat('li','','Kode '+c.id+': sisa '+c.sisa+' komputer, sampai '+jam(c.berakhir)+' ',tombol('Batalkan',async()=>{await api('/api/kode/batal',{id:c.id});await muat()}))));
 $('catatan').replaceChildren(...data.catatan.map(c=>buat('tr','',buat('td','',jam(c.waktu)),buat('td','',c.dari),buat('td','',c.pesan))));
 tampilTg();
 $('segar').textContent='Diperbarui '+new Date(data.waktu).toLocaleTimeString('id-ID')}

function tampilTg(){
 const t=data.telegram,e=$('tgKeadaan');$('tgMati').hidden=!t.aktif;
 e.className=t.galat?'bahaya':t.aktif?'aman':'redup';
 e.textContent=!t.aktif?'Mati. Ancaman hanya terlihat di dasbor ini.':t.galat?'Kabar terakhir gagal dikirim dan akan dicoba lagi. '+t.galat:'Aktif, dikirim ke '+(t.judul||'penerima yang dipilih')+(t.terakhir.startsWith('0001')?'':'. Kabar terakhir '+jam(t.terakhir));
 $('tgToken').placeholder=t.aktif?'Kosongkan untuk memakai token yang tersimpan':''}
async function aksiTg(b,f){b.disabled=true;$('tgGalat').textContent='';try{await f()}catch(e){$('tgGalat').textContent=e.message}finally{b.disabled=false}}
$('tgCari').onclick=()=>aksiTg($('tgCari'),async()=>{$('tgPilih').hidden=true;
 const d=await api('/api/telegram/cari',{token:$('tgToken').value});
 if(!d.length)throw new Error('Belum ada grup. Kirim /start di grup yang berisi bot itu, lalu cari lagi.');
 $('tgChat').replaceChildren(...d.map(c=>{const o=buat('option','',c.judul||c.id);o.value=c.id;return o}));$('tgPilih').hidden=false});
$('formTg').onsubmit=e=>{e.preventDefault();if($('tgPilih').hidden){$('tgCari').click();return}
 const c=$('tgChat').selectedOptions[0];aksiTg($('tgPilih').querySelector('button'),async()=>{await api('/api/telegram/simpan',{token:$('tgToken').value,chat:c.value,judul:c.textContent});$('tgToken').value='';$('tgPilih').hidden=true;$('tgAtur').open=false;await muat()})};
$('tgMati').onclick=()=>aksiTg($('tgMati'),async()=>{if(!confirm('Matikan kabar Telegram? Token bot ikut dihapus dari Pusat.'))return;await api('/api/telegram/mati',{});await muat()});

async function muat(){
 try{data=await api('/api/data')}catch(e){
  if(data){$('putus').textContent='Data di bawah sudah lama: Pusat tidak menjawab ('+e.message+')';$('putus').hidden=false}
  return}
 $('putus').hidden=true;$('masuk').hidden=true;$('dasbor').hidden=false;tampil()}

$('formMasuk').onsubmit=async e=>{e.preventDefault();const b=e.submitter||$('formMasuk').querySelector('button');b.disabled=true;$('galatMasuk').textContent='';
 try{await api('/api/masuk',{sandi:$('sandi').value});$('sandi').value='';await muat()}catch(x){$('galatMasuk').textContent=x.message}finally{b.disabled=false}};
$('formKode').onsubmit=async e=>{e.preventDefault();
 try{const r=await api('/api/kode',{jumlah:+$('jumlah').value,jam:+$('jam').value});$('kode').textContent='hjav.exe pusat daftar '+r.kode;$('hasilKode').hidden=false;await muat()}catch(x){alert(x.message)}};
$('salin').onclick=async()=>{try{await navigator.clipboard.writeText($('kode').textContent);$('salin').textContent='Tersalin'}catch(e){$('salin').textContent='Salin manual'}setTimeout(()=>$('salin').textContent='Salin',2000)};
$('keluar').onclick=async()=>{try{await api('/api/keluar',{})}catch(e){}tampilMasuk()};
$('cari').oninput=tampilKomputer;
(async()=>{await muat();if(!data)tampilMasuk();setInterval(()=>{if(data)muat()},15000)})();
