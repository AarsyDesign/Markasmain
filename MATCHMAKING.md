# Matchmaking Dua Markas — penilaian dan batas

Bisa, dan antreannya sudah disiapkan di staging (tombol 🎯 Cari Lawan).
Rank/MMR tidak diaktifkan; akun/guild/rank tetap nonaktif.

## Cara kerja
- Pemain antre sebagai guest dengan username unik Dua Markas + peran +
  pilihan map antrean: Lembah Dua Gerbang, Delta Muara Kembar, atau
  Acak. Dapat tiket acak.
- Pertandingan dibentuk bila: 10 manusia cocok map, atau >=2 manusia
  cocok map sesudah jendela kumpul 8 detik, atau 1 manusia sesudah
  menunggu 15 detik. Pilihan map spesifik dihormati (Delta tidak pernah
  masuk Lembah dan sebaliknya); pemain Acak mengisi map mana pun, dan
  grup yang semua Acak mapnya dipilih acak.
- Manusia dibagi bergantian Biru/Merah (seimbang jumlah), masuk satu
  ruang berkode acak; sisa slot 5v5 diisi bot seperti biasa.
- Poll status 1 detik; antrean tanpa poll 20 detik dibuang; bisa batal.
- MAIN biasa dan ruang teman tetap ada, tidak diganti matchmaking.

## Batas jujur
- Tanpa rank/MMR: lawan bisa jauh lebih kuat/lemah; pembagian hanya
  seimbang jumlah, bukan skill. Rank baru masuk akal sesudah akun aktif
  (HTTPS + data persisten) dan pemain manusia cukup banyak.
- Antrean di memori satu VPS: restart server = antrean hilang (pemain
  antre lagi). Belum multi-server/Redis; skala sekarang cukup
  (batas 40 ruang bersamaan, RAM container 256 MiB).
- Belum ada: antrean party/teman satu kubu, region/ping, penalti
  keluar antrean/pertandingan, deteksi AFK khusus matchmaking
  (AFK diganti bot yang sudah ada tetap jalan).
- Manusia yang tidak masuk ruang sesudah match (tutup tab) slotnya
  diisi bot; pertandingan tetap jalan.
