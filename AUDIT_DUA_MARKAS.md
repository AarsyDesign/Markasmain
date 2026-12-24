# Audit & Penyempurnaan Dua Markas — 24 Des 2026

Catatan ini merangkum apa yang diperiksa, apa yang disinkronkan dari
deployment resmi, perbaikan yang dibuat, dan hal yang sengaja dibiarkan /
disarankan untuk lanjutan.

## 1. Sinkronisasi update produksi yang belum masuk repo

Saat repo diperiksa, deployment resmi `markasmain.web.id` menjalankan versi
yang lebih baru daripada snapshot repo (`/health` menjawab
`"update":"fix-canvas-hitam"`, ukuran halaman lebih besar). Perbedaannya
diambil dari halaman resmi dan dimasukkan ke repo apa adanya:

- **`index.html`** — update peta pulau bergaya Tiny Swords:
  - `paintBg()` diganti: pulau rumput bertingkat di atas air teal, tebing
    batu hanya di muka bawah, teras kastel/desa/plaza, jalan setapak tipis,
    jembatan mengikuti arah jalan, minimap baru dengan air & jembatan.
  - `try{paintBg();}catch(e){}` supaya kegagalan gambar tidak membuat canvas
    hitam.
- **`detail.html`** — entri changelog baru "Map pulau bertingkat gaya Tiny
  Swords" (24 Des 2026) dan versi Inggrisnya.
- **`basecamp.html`** — kotak saran ringkas yang bisa dilipat
  (`details.saran-compact`), label kontak privat, plus terjemahan EN baru.
- **`preview-lembah.jpg` & `preview-delta.jpg`** — preview peta terbaru
  yang ikut diperbarui pada update tersebut.

## 2. Blocker build yang ditemukan dan diperbaiki

Clone bersih repo **tidak bisa di-build**: semua berkas yang di-`//go:embed`
(cover, preview, atlas, ikon, mode, logo, favicon, OG) dan `atlas.png.b64`
yang di-`COPY` Dockerfile tidak ada di Git. Akibatnya `go build`/`go test`
gagal sebelum kode sempat jalan.

Perbaikan:

- Semua aset disalin byte-for-byte dari situs resmi ke root repo:
  `atlas.png`, `cover-dua-markas.jpg`, `cover-delta-muara.jpg`,
  `cover-mini-bos.jpg`, `preview-lembah.jpg`, `preview-delta.jpg`,
  `skill-icons.webp`, `lb-icons.png`, `mode-solo.webp`,
  `mode-matchmaking.webp`, `mode-custom.webp`, `logo-markas-main.png`,
  `logo-markas-main-192.png`, `og-preview.jpg`, `favicon.ico`.
- `Dockerfile` sekarang menyalin `atlas.png` langsung (tidak lagi
  `base64 -d atlas.png.b64`), sehingga build lokal, CI, dan Docker sama-sama
  punya input lengkap.
- `README.md` (sebelumnya kosong) diisi cara jalan, tes, Docker, env, rute,
  struktur, dan batas jujur.

## 3. Temuan audit yang diperbaiki

| Area | Temuan | Perbaikan |
|---|---|---|
| Zona aman (`main.go`) | `useSkillLocked` tidak memeriksa desa. Pemain di teras Balai bisa memperlambat musuh di luar elips dan mengenai monster/pasukan/bangunan di luar, padahal serangan biasa diblokir di desa. | `useSkillLocked` langsung kembali bila pemain di `inTown`. Uji: `TestAuditSkillDariZonaAmanTidakKeluarDesa`. |
| Sasaran di zona aman (`main.go`) | Serangan biasa dan auto-attack bisa memilih musuh yang sedang berdiri di desa (pukulan habis tanpa damage, tidak lanjut ke sasaran lain). | Musuh di `inTown` dilewati saat membidik, memilih target, dan memicu auto-attack; pukulan lanjut ke monster/pasukan/bangunan terdekat. |
| Akun guest (`account.go`) | Upgrade guest hanya mencari pemain di ruang publik; pemain yang sedang main di ruang solo/teman/matchmaking selalu ditolak "Sesi guest tidak sah". | Helper `findGuestPlayer` mencari di ruang utama lalu seluruh ruang aktif; penautan `accountID` memakai ruang tempat pemain itu berada. Uji: `TestAuditUpgradeGuestDariRuangTeman`. |
| Panel MARKAS (`index.html`) | Tombol bangun Barak/Lumbung memakai radius 270, padahal server menerima sampai 300 (`buyUpgradeLocked`). | `near` (270) untuk upgrade dan `nearBuild` (300) untuk bangunan, termasuk teks status dan cache signature. |
| Umpan balik error (`index.html`) | Pesan gagal upgrade/perintah ditulis ke `hud.msg` lalu tertimpa snapshot 20 Hz dalam ±50 ms (hampir tak terlihat). | Gagal/sukses perintah penting sekarang lewat `toast` (4,2 dtk), termasuk error jaringan. |
| Perintah `auto` (`main.go`) | Pesan server "Latih otomatis true/false". | Menjadi "Latih otomatis ON/OFF". |
| Prediksi klien (`index.html`) | Pelambatan 0,62× di arungan tengah saat event "Jembatan Rusak" hanya ada di server → karakter terasa ditarik balik. | Prediksi klien meniru pelambatan yang sama (event, jembatan ≤125 px, dekat tengah ≤220 px). |
| Tutorial (`index.html`) | Menekan `Q` menandai langkah tutorial "Serang" selesai (sisa dari pemetaan lama). | Baris `if(k==='q')tutDone('serang')` dihapus; langkah Serang hanya selesai dari tombol serang. |
| Reconnect (`index.html`) | Bila `/rejoin` gagal dan `/join` cadangan juga gagal (ruang sudah dibersihkan), tidak ada pesan apa pun. | Pesan server ditampilkan lewat toast. |
| Rate limit matchmaking (`main.go`) | `/match/join` memakai limiter pembuatan ruang (5/menit/IP); batal-antre beberapa kali cepat kena 429. | Limiter terpisah `matchJoinLimiter` 12/menit/IP; `/room/create` tetap 5/menit. |
| Cache PWA (`sw.js`) | Setelah preview map diperbarui, service worker lama tetap menyajikan gambar lama dari cache (cache-first). | Versi cache dinaikkan ke `markas-main-shell-v3` sehingga cache lama dibuang saat aktivasi. |
| Validasi HTML (`basecamp.html`) | Tombol filter "Semua" punya dua atribut `data-i18n` (`filterAll` dan `lbAll`). | Duplikat dihapus. |
| Penanda `/health` (`main.go`) | Masih menandai update lama `kotak-saran-kurasi`. | Menjadi `pulau-bertingkat-audit`. |
| Uji (`main_test.go`) | Perilaku baru belum terjaga. | Ditambah 3 uji: zona aman skill, upgrade guest lintas ruang, dan penjaga pembaruan pulau/klien/aset. |

## 4. Yang sudah benar dan dipertahankan

- Server otoritatif 30 Hz; klien hanya memprediksi gerak/animasi, input
  dibatasi laju 12 ms, magnitudo input dinormalisasi sehingga tidak bisa
  mempercepat.
- Bot tidak bertarung/farming saat server kosong; bot memakai tarif XP,
  emas, dan upgrade yang sama dengan manusia; AFK diambil bot tanpa
  membelanjakan emas pemain.
- Invariant keamanan & ekonomi: token guest constant-time, moderasi chat
  (rate limit, kata kasar, tautan, mute bertingkat, laporan 3 orang), kunci
  pemilik username hanya menyimpan hash, panel kurasi memakai cookie HMAC
  90 hari (bukan token) + tautan sekali pakai, rate limit per IP di belakang
  tunnel memakai `CF-Connecting-IP`.
- Data & keseimbangan: peta simetris putar 180°, stat peran & harga tetap
  sesuai uji, zona aman/pulih sesuai elips yang digambar, dan batas jujur di
  `MATCHMAKING.md` / `EMAIL_ROUTING_MARKASMAIN.md`.

## 5. Revisi peta (kedua map) — sinkronisasi tampilan & gameplay

Keluhan: jalan terlihat kekecilan dan tebing muncul di tengah jalan. Penyebab
dan perbaikan:

- **Lebar jalan**: server memberi bonus kecepatan sampai 52 px dari as jalan
  (koridor 104 px), tetapi klien menggambar jalan hanya 13–26 px. Jalan kini
  digambar sekali (bukan dua lapis berbeda lebar) dengan lapisan 108/100/88/70
  px — bagian tepi lunak 108 px = ±54 px, pas dengan koridor server; jalur
  gambar ulang lama dihapus supaya tidak ada lebar yang bertabrakan.
- **Tebing/tebing ring markas di jalan**: tebing cincin markas (radius 252)
  digambar setelah jalan dan beberapa tepat berada di as jalan (contoh: peta 0
  jarak 2 px dari jalan). Sekarang tebing/batu ring dilewati bila pusatnya
  dekat jalan (≥116 px untuk tebing, ≥84 px untuk batu).
- **Jalan menutup tebing teras**: jalan (opaque, lebar) digambar setelah teras
  dan sebelum sungai/jembatan/kota/markas; plaza kota dan pad markas kini
  opaque sehingga jalan berhenti rapi di tepi plaza, bukan tembus di bawahnya.
  Zona pekerja, sarang mini-bos, dan bayangan pohon dipindah sebelum jalan.
- **Pulau**: siluet ISLE lama tidak simetri putar 180° (19 titik tanpa
  pasangan cermin) dan lebih sempit dari area jalan pemain. Diganti siluet
  simetris putar dengan tapak 30–2570 × 30–1570 (semua pohon, zona, monster,
  pos, dan markas di dalam darat), paparan dangkal di bibir pantai, dan semua
  teras/padang dipotong ke dalam pulau.
- **Persilangan jalan × sungai Delta**: peta 1 punya 4 titik jalan memotong
  sungai tanpa penyeberangan — (950,300), (1650,1300), (1706,313), (894,1287) —
  sehingga pemain melambat di sungai di tengah jalan dan gambar sungai
  memutus jalan. Ditambahkan 2 pasang penyeberangan simetri putar di
  `mapCrossings[1]` (total 7); klien menggambar jembatan kayu untuk indeks 0/2
  dan arungan batu untuk indeks 1 dan ≥3 (selebar jalan, sesuai radius
  `onBridge` 125 px).
- **Jembatan**: dek kayu diperlebar (220×140 px termasuk bayangan, papan 108 px) agar menutup koridor
  jalan; arah dek tetap mengikuti segmen jalan terdekat.
- **Pagar markas**: rotasi pagar di klien dulu tetap (0° / ±45°), padahal
  segmen tumbukan server tegak lurus arah markas (bervariasi 18°/25°). Kini
  rotasi dihitung dari arah markas server; bar HP pagar tidak ikut miring.
- **Dekorasi**: semak/batu/tunggul menjauh dari koridor jalan baru (roadDist
  <84, riverDist <96); rumah tambahan di pos dipindah ke sisi utara plaza
  supaya tidak menutupi jalan; label zona tetap di lapisan atas.
- **Uji**: `TestAuditPetaJalanSungaiSinkron` memeriksa (1) semua penyeberangan
  punya pasangan simetri putar, (2) setiap persilangan jalan × sungai di kedua
  map berada dalam radius `onBridge`, (3) Delta berisi 7 penyeberangan, dan
  (4) klien memakai jalan lebar, arungan tambahan, dan rotasi pagar baru.

## 6. Belum diubah — rekomendasi lanjutan

- **Ruang kosong & kuota 40**: ruang solo/teman tanpa manusia baru
  dibersihkan setelah 15 menit idle. Bila pemakaian naik, pertimbangkan
  pembersihan lebih cepat untuk ruang tanpa manusia (mis. 3–5 menit) atau
  kuota terpisah untuk solo.
- **Party antrean, region/ping, penalti keluar** belum ada (sudah dicatat
  di `MATCHMAKING.md`).
- **Data persisten** (`data/social.json`, `submissions.json`, `saran.json`,
  username) harus berada di volume yang tidak ikut terhapus saat container
  dibuat ulang.
- **Aset biner** sekarang ikut repo (±1 MB). Pertahankan kredit lisensi
  (Tiny Swords oleh Pixel Frog, Treasure Hunters, ikon GTORAVERSE) saat
  mengganti/menambah aset.

## 7. Cara verifikasi

```sh
go test ./...        # seluruh uji, termasuk uji audit & sinkronisasi peta
go run .             # lalu buka http://localhost:8105
curl -s localhost:8105/health
docker build -t markasmain . && docker run --rm -p 8105:8105 markasmain
```

Catatan: lingkungan chat ini tidak menyediakan shell, jadi `go test` belum
dijalankan di sini. Perubahan diperiksa secara statis (embed, tanda tangan
fungsi, jalur uji, dan string yang diuji) dan `go.mod` tetap tanpa
dependensi luar.
