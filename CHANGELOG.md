# Changelog

Proyek ini belum memakai nomor versi, sehingga perubahan dikelompokkan per tanggal.

## 2026-12-29

### Ditambahkan

- Jalur flash release lewat label `flash` pada pull request: langsung ke production tanpa smoke test dan staging.

## 2026-12-24

### Ditambahkan

- Pemuatan data GitHub, penentuan release state, dan perintah `status`.
- Halaman Overview, repository, Pull requests, Alerts, dan Staging.
- Login pemilik dengan password dan one-time code, serta health check `/healthz` dan `/healthz/data`.
- Webhook GitHub dan notifikasi Telegram.
- Perintah bot `/status`, `/prs`, dan `/alerts`.
- Halaman History dengan grafik durasi dan failure rate mingguan.
- Tampilan rambu jalan bertema charcoal, termasuk rute release dan dark mode.
- Shipwatch ikut memantau repository miliknya sendiri.
- Image container dan rilis otomatis ke staging dan production.

### Diubah

- Commit yang tidak memengaruhi aplikasi dianggap up to date, dan tidak dihitung di statistik History.
- Pesan Telegram memakai format dengan tombol link.
- Perubahan yang hanya menyentuh dokumen tidak lagi dirilis.

### Diperbaiki

- Proxy tidak lagi boleh menyisipkan script ke halaman.
