# Markas Main — Dua Markas

Basecamp game indie browser Markas Main (`markasmain.web.id`) dengan game
pertama **Dua Markas**: RTS santai 5 lawan 5 di browser, ronde 8 menit, dua
map organik, lima peran fisik, solo lawan bot, matchmaking antrean manusia
(guest, tanpa rank), dan ruang teman berkode.

Server dan klien ada dalam satu berkas Go tanpa dependensi luar (`go.mod`
hanya berisi modul `dua-markas`). Semua halaman HTML/aset ditanam ke biner
lewat `//go:embed`.

## Menjalankan

Butuh Go 1.21+. Semua aset yang di-embed sudah ada di root repo ini.

```sh
go run .                 # http://localhost:8105
PORT=9000 go run .       # port lain
go test ./...            # seluruh uji
```

Docker (Dockerfile di root, port 8105):

```sh
docker build -t markasmain .
docker run --rm -p 8105:8105 markasmain
```

## Rute utama

| Rute | Isi |
|---|---|
| `/` | Etalase/basecamp Markas Main (`basecamp.html`) |
| `/main`, `/dua-markas`, `/?ruang=KODE` | Game Dua Markas (`index.html`) |
| `/game/dua-markas` | Halaman detail Dua Markas (`detail.html`) |
| `/submit` | Halaman submit game builder (`submit-page.html`) |
| `/kurasi`, `/kurasi/masuk` | Panel kurasi manual + kotak saran (`submit.html`) |
| `/game/<id>` | Detail game builder yang sudah disetujui |
| `/health` | Status ringkas server (ukuran aset, jumlah ruang/username) |
| `/mapdata?map=0\|1` | Geometri map untuk klien (pohon, sungai, jalan, zona) |
| `/join`, `/rejoin`, `/input`, `/state`, `/events`, `/upgrade`, `/command`, `/ping`, `/chat`, `/report` | API permainan (SSE untuk state) |
| `/room/create`, `/match/join`, `/match/status`, `/match/cancel` | Ruang teman & matchmaking |
| `/username/claim`, `/username/guest`, `/username/check` | Username unik Dua Markas (kunci pemilik di perangkat) |
| `/api/games`, `/api/presence`, `/api/submit*`, `/api/saran`, `/api/admin/*` | Etalase builder, kehadiran online, submit, kurasi |

## Variabel lingkungan

Fitur akun/guild/rank dan submit/kurasi sengaja **nonaktif** bila env tidak
dipasang; tanpa env, gameplay guest berjalan penuh dan tidak ada berkas data
yang ditulis.

| Env | Fungsi |
|---|---|
| `PORT` | Port HTTP (bawaan `8105`) |
| `DM_SOCIAL_ENABLED=1` | Mengaktifkan akun, guild, dan rank musim |
| `DM_DATA_FILE` | Berkas data akun (bawaan `data/social.json`) |
| `DM_COOKIE_SECURE=1` | Cookie sesi akun hanya lewat HTTPS |
| `DM_SEASON` | Nama musim rank (bawaan `Musim 1`) |
| `DM_SUBMIT_ENABLED=1` | Membuka submit builder & kotak saran (wajib HTTPS) |
| `DM_SUBMIT_ALLOW_HTTP=1` | Uji tertutup submit lewat HTTP |
| `DM_SUBMIT_FILE` | Berkas data submit (bawaan `data/submissions.json`) |
| `DM_ADMIN_TOKEN` / `DM_ADMIN_TOKEN_FILE` | Token panel kurasi (minimal 24 karakter) |
| `DM_ADMIN_MAGIC_FILE` | Berkas tautan masuk kurasi sekali pakai |
| `DM_USERNAME_FILE` | Berkas registri username persisten |
| `DM_SARAN_FILE` | Berkas kotak saran (bawaan `data/saran.json`) |

## Struktur

| Berkas | Peran |
|---|---|
| `main.go` | Simulasi permainan otoritatif (30 Hz), map, bot, RTS pasukan, caravan, cuaca/event, SSE, HTTP API |
| `account.go` | Akun, guild, rank musim, sesi cookie (nonaktif secara bawaan) |
| `username.go` | Username unik Dua Markas + kunci pemilik perangkat |
| `submit.go` | Submit game builder, kurasi manual, kehadiran online, tautan masuk sekali pakai |
| `saran.go` | Kotak saran (antrean kurasi owner, anti-spam) |
| `index.html` | Klien game (canvas 2D, prediksi gerak, HUD, PWA) |
| `basecamp.html`, `detail.html`, `submit-page.html`, `submit.html`, `detail-builder.html` | Halaman situs Markas Main |
| `*_test.go` | Uji Go (simulasi ronde, keseimbangan, keamanan, kurasi, PWA) |
| `AUDIT_DUA_MARKAS.md` | Catatan audit & perbaikan terakhir |
| `MATCHMAKING.md`, `EMAIL_ROUTING_MARKASMAIN.md` | Catatan desain & batas jujur fitur terkait |

## Aset & kredit

Aset gambar (`atlas.png`, cover, preview map, ikon mode, ikon skill/leaderboard,
logo, OG) disajikan server sebagai berkas statis di root repo. Visual game
memakai **Tiny Swords by Pixel Frog** (unit & bangunan) dan **Treasure
Hunters** (monster), ikon pencapaian dari **Achievements Icon Pack by
GTORAVERSE**; rincian lisensi mengikuti kredit di dalam game.

## Batas jujur

- Akun publik, guild, dan rank musim nonaktif sampai `DM_SOCIAL_ENABLED=1`
  dipasang; pemain memakai username unik guest khusus Dua Markas.
- Submit builder & kotak saran hanya menerima lewat HTTPS di produksi.
- Antrean matchmaking ada di memori satu proses; restart server menghapus
  antrean. Lihat `MATCHMAKING.md` untuk batas lengkap.
- Routing email `markasmain.web.id` belum aktif (MX kosong); langkahnya ada di
  `EMAIL_ROUTING_MARKASMAIN.md`.
