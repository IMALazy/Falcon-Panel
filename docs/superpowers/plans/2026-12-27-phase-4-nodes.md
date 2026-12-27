# Fase 4 (Multi-mesin, Bedrock, SFTP, MySQL) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Mesin tambahan lewat satu perintah, server Bedrock, akses SFTP, dan database MySQL per server.

**Architecture:** Node membuka TLS ke port panel yang sama; panel mengenalinya dari byte pertama dan ALPN `falcon-node/1`. Setelah jabat tangan, sambungan itu dipakai `yamux` seperti node lokal. SFTP berhenti di panel (login, izin), lalu byte-nya diteruskan ke node.

**Spec:** `docs/superpowers/specs/2026-12-27-falcon-panel-design.md`

## Global Constraints

Sama dengan fase sebelumnya, ditambah:
- Kode gabung: sekali pakai, 1 jam, memuat alamat, token, dan sidik jari sertifikat. Node menolak panel dengan sertifikat lain.
- Yang disimpan panel hanya hash dari token dan rahasia node.
- Jawaban node tidak dipercaya: tanpa `Set-Cookie`, dan selalu JSON atau unduhan.
- Node tetap menjalankan server saat panel mati atau aksesnya dicabut.
- MySQL: `_` di `GRANT` adalah wildcard, jadi harus di-escape.
- Bedrock: hanya x86_64; dunia, `server.properties`, `allowlist.json`, `permissions.json` tidak ditimpa saat update.

## Review Focus

- Koneksi node putus-sambung cepat: sambungan baru menggantikan yang lama, bukan ditolak.
- Satu node lambat atau mati tidak memperlambat daftar server.
- Nama database milik server lain tidak bisa dijangkau lewat nama yang mirip.
- Password diganti atau izin dicabut: sesi SFTP yang terbuka ikut putus.
- Backup Bedrock saat berjalan memotong file sesuai ukuran dari `save query`.

## Tasks

- [x] **Task 1: tunnel TLS.** `internal/tunnel/{identity,join,listener}.go`, `internal/store/nodes.go`.
- [x] **Task 2: node di panel dan CLI.** `internal/panel/nodes.go`, `cmd/falcon/node.go`.
- [x] **Task 3: Bedrock.** `internal/software/bedrock.go`, `internal/node/bedrock.go`.
- [x] **Task 4: SFTP.** `internal/panel/sftp.go`, `internal/node/sftp.go`.
- [x] **Task 5: MySQL.** `internal/panel/databases.go`, `internal/store/databases.go`.
- [x] **Task 6: UI.** Halaman Mesin, pilihan mesin saat membuat server, Bedrock, kartu SFTP, tab Database.
- [x] **Task 7: uji nyata.** Panel di Alpine WSL dan node di Windows; Bedrock di Windows; klien SFTP; MySQL dari Laragon dengan folder data sementara.

## Hasil

- Dua mesin nyata: panel di Alpine (WSL), node di Windows. Gabung, buat Bedrock di node, SFTP 20 MB, panel dibunuh (server tetap hidup), tersambung lagi, cabut akses.
- Bedrock 1.26.71.1 di Windows: pasang, jalan, backup saat hidup, restore.
- Bedrock sudah meninggalkan RakNet: satu port TCP + UDP, `server-portv6` diabaikan, tidak ada ping status. Jumlah pemain dihitung dari konsol. `server-public-ip` wajib di balik NAT.
- `allow-list` bawaan menyala dan kosong; Falcon mematikannya untuk server baru.
- Database diuji di MySQL 8.4.3 dan MariaDB 10.4.32 (`FALCON_TEST_MYSQL=127.0.0.1:PORT go test ./internal/panel`).
- Belum diuji: pemain sungguhan masuk ke Bedrock, Bedrock di Linux (Alpine tidak didukung), node lewat internet, arm64.
