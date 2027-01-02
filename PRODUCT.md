# Product

Untuk siapa Shipwatch dan bagaimana ia harus berperilaku. Persyaratan yang bisa diuji ada di [PRD](docs/PRD.md).

## Users

| Pengguna | Kebutuhan | Akses |
| --- | --- | --- |
| **Owner** (pemilik), yang menjalankan semua repository sendirian | Tahu dalam semenit apakah ada yang perlu perhatian, dari laptop atau ponsel | Login |
| **Visitor** (pengunjung), misalnya recruiter atau developer lain | Memahami bagaimana proyek-proyeknya dirilis dan melihat bahwa itu berjalan | Halaman publik |

Pemilik didahulukan. Jika keduanya bertentangan, alat harian menang atas etalase.

## Purpose

Menjawab tiga pertanyaan, sesuai urutan ini:

1. Apakah semua yang ada di `main` sudah berjalan di production?
2. Jika belum, apa yang menghentikannya?
3. Apa yang akan menghalangi release berikutnya?

## Positioning

Shipwatch menghubungkan informasi yang sudah ada. Ia tidak menggantikan alat yang memilikinya.

| Pertanyaan | Alat |
| --- | --- |
| Apa isi lognya? | GitHub Actions |
| Apakah server sehat? | Grafana |
| Apakah situsnya menjawab? | uptime-monitor |
| Apakah perubahanku sudah rilis, dan jika belum, kenapa? | **Shipwatch** |

## Principles

1. **Masalah lebih dulu.** Yang perlu tindakan ada di atas. Yang sehat tetap tenang.
2. **Katakan apa yang tidak diketahui.** Data lama atau hilang diberi label, tidak pernah ditampilkan sehat.
3. **Setiap masalah menaut ke tempat memperbaikinya**, biasanya run atau pull request di GitHub.
4. **Lihat, jangan sentuh.** Shipwatch tidak bisa deploy, rollback, merge, atau rerun.
5. **Private secara default.** Jika visibilitas sesuatu tidak pasti, pengunjung tidak melihatnya.
6. **Sedikit pesan.** Notifikasi hanya layak dikirim jika bisa mengubah tindakan pemilik berikutnya.

## Voice

Lugas dan spesifik. Sebut bendanya, state-nya, dan alasannya. Teks antarmuka memakai bahasa Inggris.

| Tulis | Hindari |
| --- | --- |
| Held: staging passed, production was not updated | Deployment error |
| Last updated 14 minutes ago | Data may be outdated |
| Failed at "Enforce vulnerability policy" | Something went wrong |

## Accessibility

- Status tidak pernah ditunjukkan dengan warna saja. Selalu ada teks.
- Semua halaman bisa dipakai dengan keyboard dan pada zoom 200%.
- Grafik punya padanan teks atau tabel.
- Gerak mengikuti pengaturan reduced motion.

## Visual design

Highway wayfinding bertema charcoal, dipilih pemilik. Sebuah release digambar sebagai rute yang menunjukkan di mana ia berhenti. Token dan komponen ada di [DESIGN.md](DESIGN.md).
