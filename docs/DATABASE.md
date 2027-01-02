# Database

SQLite berperan sebagai cache ([ADR-006](DECISIONS.md#adr-006-database-bisa-dibangun-ulang)). Schema ada di `internal/store/store.go`.

## ERD

```mermaid
erDiagram
    repositories ||--o{ runs : "name = repo"
    repositories {
        TEXT name PK
        INTEGER public
        TEXT data "JSON"
    }
    runs {
        INTEGER id PK
        TEXT repo
        INTEGER created
        TEXT data "JSON"
    }
    http_cache {
        TEXT url PK
        TEXT etag
        BLOB body
        TEXT next
        INTEGER used
    }
    outbox {
        TEXT key PK
        TEXT text
        INTEGER created
        INTEGER sent
        INTEGER attempts
        INTEGER next
    }
    meta {
        TEXT key PK
        TEXT value
    }
```

Relasi `repositories` dan `runs` dipakai lewat join. Tidak ada foreign key yang dideklarasikan.

## Tabel

| Tabel | Isi | Retensi |
|---|---|---|
| `repositories` | Nama, visibilitas, dan satu dokumen JSON berisi data lain repository itu ([ADR-011](DECISIONS.md#adr-011-satu-dokumen-per-repository-di-cache)) | Tidak dipangkas |
| `runs` | Workflow run beserta job dan step yang berjalan atau gagal | 90 hari |
| `http_cache` | `ETag` dan jawaban per URL | Dihapus jika tidak dipakai 7 hari |
| `outbox` | Notifikasi dengan key unik dan status pengiriman | 90 hari |
| `meta` | Tag `platform-workflows` dan catatan notifikasi per repository (`seen:<nama>`) | Tidak dipangkas |

Satu-satunya index tambahan adalah `runs_repo (repo, created)`.

## Migrasi

Tidak ada migrasi. Versi schema menjadi bagian nama file (`shipwatch-v1.db`) di folder `SHIPWATCH_DATA_DIR`. Schema baru memakai nama file baru dan dimuat ulang dari GitHub. Saat mengubah schema:

1. Naikkan versi di `fileName`.
2. Rilis lewat jalur normal, bukan flash ([DEPLOYMENT](DEPLOYMENT.md#flash-release)).
3. Perbarui dokumen ini.

Pemuatan pertama setelah itu lebih lama dan tidak mengirim notifikasi untuk kejadian lama.
