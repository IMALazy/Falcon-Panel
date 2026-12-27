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

- [ ] **Task 1: tunnel TLS.** `internal/tunnel/{identity,join,listener}.go`, `internal/store/nodes.go`.
- [ ] **Task 2: node di panel dan CLI.** `internal/panel/nodes.go`, `cmd/falcon/node.go`.
- [ ] **Task 3: Bedrock.** `internal/software/bedrock.go`, `internal/node/bedrock.go`.
- [ ] **Task 4: SFTP.** `internal/panel/sftp.go`, `internal/node/sftp.go`.
- [ ] **Task 5: MySQL.** `internal/panel/databases.go`, `internal/store/databases.go`.
- [ ] **Task 6: UI.** Halaman Mesin, pilihan mesin saat membuat server, Bedrock, kartu SFTP, tab Database.
- [ ] **Task 7: uji nyata.** Panel di Alpine WSL dan node di Windows; Bedrock di Windows; klien SFTP; MySQL dari Laragon dengan folder data sementara.
