# Routing Email markasmain.web.id

Status 24 Des 2026: nameserver sudah Cloudflare, **MX masih kosong** —
routing email belum aktif. Mengaktifkannya tindakan pemilik akun di
dashboard Cloudflare (tidak bisa dari server, jangan kirim kata sandi
atau token ke chat).

## Alamat yang disiapkan

| Alamat | Kegunaan |
|---|---|
| `halo@markasmain.web.id` | Pendaftaran akun Threads/Instagram Markas Main + kontak umum |
| `developer@markasmain.web.id` | Kontak builder yang submit game |
| `kurasi@markasmain.web.id` | Urusan kurasi submit (internal) |

Semua diteruskan ke satu kotak pribadi yang tidak ditampilkan publik.
Catch-all boleh dinyalakan supaya alamat lain tetap sampai, atau
dimatikan supaya hanya tiga alamat di atas yang menerima — pilihan
pemilik; catch-all lebih praktis, risikonya spam ke alamat acak.

## Langkah di Cloudflare (pemilik akun)

1. Buka Cloudflare → situs `markasmain.web.id` → **Email** →
   **Email Routing** → **Get started / Enable**.
2. Cloudflare menambahkan record MX + TXT (SPF) otomatis — setujui
   penambahan record DNS itu. Jangan buat MX manual.
3. **Destination addresses** → tambah alamat email pribadi tujuan →
   buka email verifikasi yang masuk ke kotak pribadi itu → klik
   verifikasi. Tanpa verifikasi ini routing tidak jalan.
4. **Routing rules** → buat aturan untuk `halo@`, `developer@`,
   `kurasi@` → kirim ke alamat tujuan terverifikasi. Atau nyalakan
   **Catch-all** ke tujuan yang sama.
5. Kabari sesudah status Email Routing **Enabled**; verifikasi dari
   luar: MX terisi `route1/2/3.mx.cloudflare.net` dan kirim email uji
   ke `halo@markasmain.web.id` sampai ke kotak tujuan.

## Batas jujur

- Email Routing Cloudflare hanya **menerima/meneruskan**, tidak bisa
  **mengirim** sebagai `halo@markasmain.web.id`. Untuk pendaftaran
  Threads itu cukup: kode verifikasi masuk ke kotak pribadi.
- Balas email builder dari alamat domain perlu layanan kirim terpisah
  (mis. SMTP/provider email) — belum dipasang, jangan dijanjikan.
- Jangan pakai email pribadi yang sama untuk akun publik lain bila
  ingin anonim; alamat tujuan tidak tampil ke pengirim, tetapi
  pendaftaran Threads tetap mencatat email domainnya saja.
