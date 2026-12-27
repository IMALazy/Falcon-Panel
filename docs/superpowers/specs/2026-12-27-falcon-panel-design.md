# Falcon Panel: rencana pembangunan

## Context

Anda ingin panel server Minecraft untuk Linux dan Windows dengan fitur setara Pterodactyl, tetapi ringan (Go) dan bisa dipasang orang awam. Panel harus punya mod manager Modrinth + CurseForge, dan login cukup username + password.

Pterodactyl sulit bagi pemula karena butuh PHP, MySQL, Redis, web server, Docker, dan setup Wings. Falcon menggantinya dengan **satu file program tanpa dependensi**.

Folder proyek masih kosong, hanya ada logo `brand/icon.jpeg` (elang hitam, monokrom). Go 1.27.4 dan Node 24 sudah terpasang. Docker tidak ada dan tidak dibutuhkan.

### Keputusan Anda

| Hal | Pilihan |
|---|---|
| Pengguna | Pemilik + teman/staf yang saling percaya. Server jalan sebagai proses biasa, tanpa Docker |
| Multi-mesin | Sejak awal. Node yang menghubungi panel |
| Jenis server | Vanilla, Paper, Purpur, Fabric, Forge, NeoForge, Bedrock |
| CurseForge | Admin mengisi API key sendiri. Modrinth langsung jalan |
| Tambahan v1 | Modpack, SFTP, database MySQL |
| Bahasa | Indonesia + Inggris |

**Tidak masuk v1:** Docker, Velocity, API key publik, email, 2FA, billing, batas CPU/disk yang dipaksakan (disk hanya ditampilkan; RAM server Java dibatasi lewat `-Xmx`).

### Batasan yang perlu Anda ketahui

1. **Plugin dan mod adalah kode.** Siapa pun yang boleh memasang mod atau mengunggah file bisa menjalankan kode sebagai user sistem `falcon`, termasuk membaca data panel di mesin yang sama. Ini wajar untuk orang yang dipercaya, tetapi panel ini **tidak aman untuk jualan hosting**. UI memberi peringatan saat izin itu diberikan.
2. **Tanpa domain, panel memakai HTTP biasa**, jadi password login tidak terenkripsi di jaringan. Panel menampilkan peringatan. Begitu domain diisi, HTTPS aktif otomatis.
3. **Restart/update Falcon ikut me-restart server Minecraft di mesin itu.** Server dihentikan dengan benar (dunia tersimpan), lalu yang tadinya hidup dinyalakan lagi.
4. **Jadwal dijalankan panel.** Jika panel mati atau node terputus, server tetap hidup, tetapi jadwal pada saat itu terlewat dan dicatat di log.

## Arsitektur

```
Browser ──HTTP/WS──┐
FileZilla ──SFTP───┤  PANEL (falcon) ── SQLite
                   │    ├── node lokal (otomatis ada)
                   │    └── tunnel TLS ◄── NODE lain: falcon node join <kode>
Pemain ───────────────────────────────► langsung ke mesin tempat server berjalan
```

- **Satu binary `falcon`**, CGO mati, UI ditanam lewat `embed`. Target: panel + node lokal saat idle di bawah 50 MB RAM, diukur tiap fase.
- **Tunnel node:** node membuka TLS ke port panel yang sama (8080). Panel membedakannya dari HTTP lewat byte pertama + ALPN `falcon-node/1`. Di atasnya `yamux`; node menjalankan `http.Server` di sesi itu dan panel memanggilnya dengan `http.Client` biasa. Node lokal memakai jalur yang sama lewat `net.Pipe`, jadi hanya ada satu jalur kode.
- **Kode gabung:** sekali pakai, berlaku 1 jam, berisi alamat panel, token, dan sidik jari sertifikat (pinning). Setelah bergabung node mendapat kredensial sendiri yang bisa dicabut. Node tersambung ulang otomatis; versi protokol diperiksa saat koneksi.
- **Frontend:** Svelte 5 + TypeScript + Vite (hasil build kecil). CodeMirror 6 untuk editor, dimuat saat dibutuhkan.
- **Library Go:** `modernc.org/sqlite`, `hashicorp/yamux`, `coder/websocket`, `pkg/sftp`, `x/crypto`, `x/sys`, `gopsutil/v4`, `robfig/cron/v3`, `go-sql-driver/mysql`, `caddyserver/certmagic`. Router memakai `net/http` bawaan.

### Struktur folder

```
cmd/falcon/          entry point: serve, node join, install, uninstall, reset-password
internal/panel/      HTTP API, auth, izin, jadwal, activity log, sftp, mysql
internal/store/      SQLite + migrasi
internal/tunnel/     TLS, kode gabung, yamux, reconnect
internal/node/       API node: proses, konsol, file, backup, statistik
internal/node/proc/  proc_linux.go (process group), proc_windows.go (Job Object)
internal/software/   satu file per jenis server + javaruntime.go
internal/addons/     interface Provider, modrinth.go, curseforge.go, modpack.go
internal/service/    systemd dan Windows Service
web/                 Svelte; teks di web/src/i18n/{id,en}.json
scripts/             install.sh, install.ps1
```

### Aturan keamanan yang mengikat semua fase

- Password argon2id; sesi acak di cookie HttpOnly + SameSite; login dibatasi lajunya; `http.CrossOriginProtection` untuk CSRF.
- Admin pertama dibuat dengan kode setup yang dicetak installer, supaya orang lain tidak bisa mendahului. Lupa password: `falcon reset-password <username>`.
- Semua operasi file, ekstrak arsip, dan SFTP memakai `os.Root`, sehingga `..` dan symlink tidak bisa keluar dari folder server.
- Unduhan mod hanya dari host yang diizinkan, wajib HTTPS, dan hash diverifikasi. API key CurseForge hanya dikirim ke host CurseForge dan dibuang saat redirect ke host lain.
- Service tidak berjalan sebagai root/SYSTEM: user `falcon` di Linux, akun virtual `NT SERVICE\FalconPanel` di Windows.
- Izin per server diperiksa di satu middleware: konsol lihat/kirim, power, file baca/tulis, mod, backup, jadwal, database, pengaturan.

## Fase pengerjaan

Tiap fase menghasilkan panel yang bisa dijalankan. Di akhir fase saya berhenti agar Anda bisa mencobanya sebelum lanjut.

**Langkah 0.** `git init`, simpan rencana ini ke `docs/superpowers/specs/2026-12-27-falcon-panel-design.md`, lalu tulis rencana detail per fase di `docs/superpowers/plans/`. Pengerjaan test-first, dengan commit lokal per bagian (tanpa push).

### Fase 1: Inti, satu mesin
- Setup admin, login, dan kerangka UI dua bahasa. Logo dijadikan SVG; tema terang/gelap mengikuti gaya monokromnya.
- Wizard buat server: nama, jenis, versi, RAM, centang EULA Mojang. Port kosong dipilih otomatis.
- Vanilla, Paper, Purpur. Java yang cocok diunduh otomatis dari Adoptium berdasarkan `javaVersion.majorVersion` milik Mojang (26.4.1 butuh Java 25; versi tanpa data itu memakai Java 8; Java 16 diganti 17).
- Start/stop/restart/kill, konsol langsung, deteksi crash dengan restart otomatis terbatas, grafik CPU/RAM, jumlah pemain.
- Tunnel dipakai sejak fase ini oleh node lokal, supaya fase 4 tidak menulis ulang.

### Fase 2: Pengelolaan harian
- File manager: jelajah, edit, upload/download, zip/unzip. Form `server.properties` yang ramah pemula.
- Backup dan restore. Server Java yang hidup: `save-off`, `save-all flush`, arsipkan, `save-on`. Ada retensi dan cek ruang disk. Restore mengekstrak ke folder sementara dulu, baru ditukar.
- Jadwal (perintah, power, backup) dengan pilihan sederhana dan mode cron.
- User, sub-user dengan izin per server, activity log.

### Fase 3: Server mod dan mod manager
- Fabric (jar server dari meta.fabricmc.net); Forge dan NeoForge (installer `--installServer`, dijalankan lewat `win_args.txt`/`unix_args.txt`; Forge lama lewat jar). Versi beta diberi label.
- Pencarian Modrinth dan CurseForge yang otomatis tersaring sesuai jenis dan versi server. Mod khusus client disembunyikan bila datanya ada.
- Install beserta dependensi wajib, aktif/nonaktif, hapus, cek update, update massal dengan backup lebih dulu. File yang dipasang manual dikenali lewat hash (Modrinth) dan fingerprint (CurseForge).
- Node mengunduh langsung dari CDN, tidak lewat panel.
- Jika CurseForge tidak memberi `downloadUrl`, UI menampilkan tautan halaman mod dan tombol upload manual, tanpa mengakali pembatasan.
- Modpack: `.mrpack` (lewati `env.server: unsupported`, terapkan `overrides` lalu `server-overrides`) dan CurseForge (utamakan server pack resmi). Untuk server baru atau yang sudah ada, dengan backup otomatis.

### Fase 4: Multi-mesin, Bedrock, SFTP, MySQL
- Halaman Node: tambah mesin lewat satu perintah siap salin, status, cabut akses.
- Bedrock versi resmi terbaru, port UDP. Update mempertahankan dunia, `server.properties`, `allowlist.json`, `permissions.json`. Backup memakai `save hold/query/resume`. Di Linux hanya x86_64.
- SFTP di port 2022 panel, username `nama.idserver`. Panel memeriksa login dan izin, lalu meneruskan ke `pkg/sftp` di node lewat tunnel.
- MySQL: admin mendaftarkan host yang bisa dijangkau panel; panel membuat database + user dengan password acak per server.

### Fase 5: Instalasi untuk orang awam
- Linux: satu perintah `install.sh` (systemd, x64/arm64). Windows: klik dua kali `falcon.exe` lalu setujui UAC, atau `install.ps1`. Keduanya mencetak URL dan kode setup.
- Firewall: installer menawarkan membuka 8080, 2022, 25565-25665, dan UDP 19132-19232.
- Domain diisi di Pengaturan, HTTPS otomatis lewat certmagic (butuh port 80/443).
- Upgrade = jalankan installer lagi; database disalin sebelum migrasi. Uninstall tidak menghapus data server tanpa konfirmasi.
- Build rilis, checksum, README dua bahasa. **Publikasi ke GitHub hanya setelah Anda memberi repo dan izin.**

## Verifikasi

- **Unit/integrasi:** `go test -race ./...` (paket berjalan paralel; di Windows butuh gcc 64-bit, jika tidak cocok `-race` dijalankan di Linux). API luar diuji dengan server tiruan dan contoh respons tersimpan. Proses diuji dengan program Go palsu yang meniru konsol Minecraft.
- **Keamanan:** tiap route punya tes "tanpa izin ditolak"; tes path `..`, symlink, zip-slip, kode gabung kedaluwarsa/dipakai ulang, sertifikat salah, dan key CurseForge tidak bocor saat redirect.
- **End-to-end di browser:** setup admin, buat Paper, lihat "Done" di konsol, kirim perintah, backup, rusak dunia, restore; buat Fabric, pasang Lithium, cek termuat di konsol; pasang satu modpack.
- **Multi-node:** panel di Windows, node di WSL. Putuskan koneksi, pastikan server tetap hidup dan node tersambung lagi. Distro WSL belum dicek; bila tidak ada, saya tanya dulu sebelum memasangnya.
- **Ringan:** catat RAM/CPU idle dan ukuran binary tiap fase, bandingkan dengan target 50 MB.
- **Installer:** uji di Windows dan Linux bersih. Memasang service dan aturan firewall di PC ini hanya dengan izin Anda.

**Yang saya butuhkan dari Anda**
- Persetujuan rencana ini juga berarti Anda setuju server uji lokal dijalankan dengan `eula=true` (EULA Mojang).
- Fase 3: API key CurseForge yang Anda tempel sendiri di panel. Tanpa itu, CurseForge hanya teruji dengan server tiruan.
- Fase 4: MySQL/MariaDB untuk uji nyata.

## Fakta API yang sudah dicek (27 Des 2026)

- **PaperMC** v2 dilaporkan sudah ditutup, jadi pakai [Fill v3](https://docs.papermc.io/misc/downloads-service/) dengan `User-Agent` jelas dan URL unduhan dari respons. Sudah dicoba: berhasil.
- **[Modrinth](https://docs.modrinth.com/api/)** tanpa key, 300 permintaan/menit per IP, `User-Agent` unik wajib. Cek update: [`POST /version_files/update`](https://docs.modrinth.com/api/operations/getlatestversionsfromhashes/). Format modpack: [mrpack](https://support.modrinth.com/en/articles/8802351-modrinth-modpack-format-mrpack).
- **[CurseForge](https://docs.curseforge.com/rest-api/)** memakai header `x-api-key`; [unduhan CDN juga butuh key](https://blog.curseforge.com/introducing-api-key-authentication-for-curseforge-file-downloads/) sejak 16 Juli. Key [diterbitkan per pemohon](https://support.curseforge.com/support/solutions/articles/9000208346). ID kelas mod/plugin/modpack diambil dari API, tidak ditulis mati. **Belum terverifikasi tanpa key:** perilaku `downloadUrl` kosong dan pencocokan fingerprint.
- **Lainnya yang merespons normal:** Mojang manifest, Purpur, Fabric meta, Forge promotions, NeoForge maven (26.4.1 masih beta), Adoptium, Bedrock (hanya versi terbaru + preview).
- Penomoran Minecraft kini [26.x](https://minecraft.wiki/w/Java_Edition_26.1-snapshot-1), jadi kode tidak boleh menganggap versi selalu `1.x`.
