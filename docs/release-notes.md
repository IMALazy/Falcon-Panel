**Perbaikan pada pemulihan backup**

Rilis ini penting bila Anda mengisi **Tidak ikut di-backup**, yang baru ada sejak v1.4.2.

- Folder yang tidak ikut di-backup tidak lagi hilang bila pemulihan gagal di tengah jalan. Semuanya dikembalikan, dunia tidak berubah, dan panel mengatakan bahwa pemulihannya gagal.
- Folder itu juga dikembalikan bila Falcon atau mesinnya mati saat sedang memulihkan.

Baru memperbarui dari v1.4.1 atau yang lebih lama? Baca juga [semua yang baru di v1.4.2](https://github.com/IMALazy/Falcon-Panel/releases/tag/v1.4.2): login dua langkah, backup ke S3, pindah server, server yang tidur, Velocity, dan lainnya.

**Memperbarui:** dari v1.3.1 atau lebih baru, jalankan `falcon update` (di Linux sebagai root atau dengan `sudo`). Dari versi yang lebih lama, jalankan installer lalu pilih **Perbarui**. Dunia dan akun tetap ada. Bila Anda memakai beberapa mesin, perbarui semuanya.

**Memasang:** lihat [petunjuk di README](https://github.com/IMALazy/Falcon-Panel/blob/main/README.id.md#pasang).

[Semua perubahan sejak v1.4.2](https://github.com/IMALazy/Falcon-Panel/compare/v1.4.2...v1.4.3)

---

**Fixed:** folders that you leave out of backups, possible since v1.4.2, are no longer lost when restoring a backup fails halfway, or when Falcon or its machine stops during a restore. They are put back, and a failed restore leaves the world as it was. Coming from v1.4.1 or older? See [what is new in v1.4.2](https://github.com/IMALazy/Falcon-Panel/releases/tag/v1.4.2). Update every machine with `falcon update`, or see [how to install](https://github.com/IMALazy/Falcon-Panel#install).
