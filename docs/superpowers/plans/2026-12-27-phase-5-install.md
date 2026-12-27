# Fase 5 (Pemasangan untuk orang awam) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Satu langkah untuk memasang Falcon sebagai service di Windows dan Linux, HTTPS otomatis lewat domain, dan paket rilis.

**Architecture:** Installer adalah bagian dari `falcon` sendiri (`install`, `uninstall`), jadi skrip unduh hanya mengunduh, memeriksa checksum, lalu memanggilnya. HTTPS memakai certmagic di port 80/443, di samping port 8080 yang tetap ada.

**Spec:** `docs/superpowers/specs/2026-12-27-falcon-panel-design.md`

## Global Constraints

Sama dengan fase sebelumnya, ditambah:
- Service tidak berjalan sebagai root atau SYSTEM: user `falcon` di Linux, `NT SERVICE\FalconPanel` di Windows. Folder data tidak bisa dibaca pengguna lain.
- Menghentikan service menunggu dunia tersimpan (sampai 5 menit).
- Memasang ulang = memperbarui. Database disalin sebelum migrasi.
- Uninstall menyimpan data kecuali pengguna mengetik persetujuan.
- Firewall hanya diubah setelah pengguna menyetujui.
- Tidak ada publikasi tanpa repo dan izin pemilik.

## Review Focus

- Port 80/443 dipakai program lain: panel tetap jalan di 8080, alasannya terlihat.
- Domain salah atau belum mengarah ke mesin ini: pesan jelas, tidak mencoba terus-menerus sampai dibatasi Let's Encrypt.
- Memasang ulang saat server Minecraft sedang berjalan: dunia tersimpan dulu.
- `reset-password` dari terminal menemukan data service, bukan folder kosong.
- Installer dibatalkan di tengah: bisa diulang.

## Tasks

- [x] **Task 1: HTTPS.** `internal/https/`, rute `/api/https`. Uji dengan server ACME lokal (Pebble).
- [x] **Task 2: Linux.** `internal/service/linux.go`, unit systemd.
- [x] **Task 3: Windows.** `internal/service/windows.go`, klik dua kali.
- [x] **Task 4: rilis.** `scripts/`, `.github/workflows/`, README dua bahasa.
- [x] **Task 5: UI.** Domain, perintah gabung satu baris.
- [x] **Task 6: uji nyata** service di Windows dan distro ber-systemd, setelah ada izin.

## Hasil

- HTTPS diuji dengan server ACME lokal (Pebble): terbit, redirect dari HTTP, sertifikat dipakai lagi setelah restart, domain yang ditolak dilaporkan. Belum diuji dengan domain sungguhan dan Let's Encrypt.
- Linux di Debian 13 (WSL, systemd): pasang, Vanilla dan Bedrock berjalan di bawah service, perbarui saat server hidup (14 detik, dunia tersimpan, server menyala lagi), `kill -9` (systemd menyalakan lagi, tidak ada proses yatim), reset password, hapus dengan data disimpan, pasang ulang, hapus total, dan pasang sebagai node dengan kode gabung.
- Windows 11: pasang sebagai service dengan akun virtual, izin folder data (pengguna biasa ditolak), firewall, PATH, menu Start, entri uninstall, server Java di bawah service, dan pembaruan 0.9.1 ke 0.9.2 (akun dan port tetap). Server yang menyala lagi setelah Falcon dimulai ulang diuji di luar service.
- Uninstall di Windows dengan hapus data dijalankan pemilik PC: service, program, PATH, menu Start, aturan firewall, dan data hilang semua.
- Skrip unduh menolak file yang checksum-nya tidak cocok, di Linux dan Windows.
- Bila 8080 atau 2022 terpakai (di PC uji: Steam dan panel lain), installer memilih port bebas berikutnya dan mengingatnya di `ports.json`.
- RAM saat diam: 28 MB di Windows (memori privat 56 MB), 25 MB di Debian. Binary 18 MB.
- Akun sistem `falcon` di Linux tetap ada setelah hapus total.
- Belum diuji: pembaruan service Windows saat server hidup, PC dimatikan saat server hidup, arm64, firewall ufw/firewalld, workflow GitHub.
