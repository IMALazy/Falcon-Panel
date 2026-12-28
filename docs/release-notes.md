**Akun dan keamanan**

- Login dua langkah dengan aplikasi autentikator dan kode pemulihan, serta passkey. Passkey butuh HTTPS dengan domain.
- Daftar perangkat yang sedang masuk, dengan tombol untuk mengeluarkannya.
- Kunci API untuk skrip dan bot, bisa dibuat hanya-baca atau dengan batas waktu. [Cara memakainya](https://github.com/IMALazy/Falcon-Panel/blob/main/docs/api.md) (dalam bahasa Inggris).

**Backup**

- Kirim setiap backup ke penyimpanan S3 seperti Amazon S3, Cloudflare R2, Backblaze B2, atau MinIO, atau simpan hanya di sana.
- Pilih folder yang tidak perlu ikut, misalnya peta web.
- Buat server baru dari sebuah backup, juga dari server yang sudah dihapus bila backup-nya ada di penyimpanan luar.

**Server**

- Gandakan server, atau pindahkan ke mesin lain bersama backup, jadwal, dan izinnya.
- Server Java bisa tidur saat tidak ada yang bermain, lalu bangun saat ada pemain masuk.
- Batas CPU dan disk untuk setiap server.
- Velocity sebagai jenis server, untuk menyatukan beberapa server di satu alamat.
- Ikon server dari gambar apa pun.

**Sehari-hari**

- Cari file menurut nama atau isinya.
- Bagikan log lewat mclo.gs dengan alamat IP disembunyikan. Nama pemain dan obrolan tetap terlihat.
- Pemberitahuan juga saat server menyala atau mati, dan saat jadwal gagal.
- Tombol konsol punya baris sendiri dan tidak lagi menutupi isinya.
- Bahasa baru: Spanyol, Prancis, Jepang, dan Mandarin sederhana.

**Perlu diketahui**

- Setelah login dua langkah dinyalakan, SFTP tidak lagi menerima kata sandi akun. Pakai kunci API sebagai kata sandinya.
- Database panel disalin dulu sebelum diubah ke bentuk yang baru. Dunia tidak ikut disalin, jadi buat backup dulu untuk dunia yang penting.
- Belum diuji dengan pemain atau layanan sungguhan: masuk ke Paper lewat Velocity, membangunkan server yang tidur dari Minecraft, penyimpanan S3 dari penyedia, passkey di perangkat asli, dan pengiriman log ke mclo.gs. Kalau ada yang tidak beres, [laporkan di sini](https://github.com/IMALazy/Falcon-Panel/issues).

Dibuat oleh [@Zivalez](https://github.com/Zivalez) di [#6](https://github.com/IMALazy/Falcon-Panel/pull/6). Terima kasih!

**Memperbarui:** dari v1.3.1 atau lebih baru, jalankan `falcon update` (di Linux sebagai root atau dengan `sudo`). Dari versi yang lebih lama, jalankan installer lalu pilih **Perbarui**. Dunia dan akun tetap ada. Bila Anda memakai beberapa mesin, perbarui semuanya.

**Memasang:** lihat [petunjuk di README](https://github.com/IMALazy/Falcon-Panel/blob/main/README.id.md#pasang).

[Semua perubahan sejak v1.4.1](https://github.com/IMALazy/Falcon-Panel/compare/v1.4.1...v1.4.2)

---

**New,** by @Zivalez: two-step login, passkeys, a list of signed-in devices and API keys. Send backups to S3 storage, leave folders out, or make a new server from a backup. Duplicate a server or move it to another machine. Servers can sleep until a player joins, have CPU and disk limits, and sit behind Velocity. Search files, share logs through mclo.gs, and get alerts for servers going on or off and for failed schedules. Now also in Spanish, French, Japanese and Simplified Chinese.

**Good to know:** with two-step login on, SFTP takes an API key instead of your password. Joining through Velocity, waking a server from Minecraft, real S3 providers, passkeys on real devices and uploads to mclo.gs have not been tested for real yet; please [report](https://github.com/IMALazy/Falcon-Panel/issues) what goes wrong. The panel's database is copied before it changes, but worlds are not, so back up the ones you care about. Update every machine with `falcon update`, or see [how to install](https://github.com/IMALazy/Falcon-Panel#install).
