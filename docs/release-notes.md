**Impor server, batas RAM, TPS dan MSPT, dan pilihan versi mod loader**

**Membuat server**

- Sudah punya server? Pilih **Server yang sudah ada**, lalu unggah foldernya sebagai zip, tar.gz, atau tar.xz. Falcon mengenali jenis, versi Minecraft, mod loader, nama, dan port-nya, dan Anda bisa mengoreksinya sebelum lanjut. Dunia, mod, plugin, dan pengaturannya ikut.
- Versi Fabric, Forge, dan NeoForge sekarang bisa dipilih, saat membuat server maupun nanti di pengaturannya. Bawaannya versi yang disarankan.
- Server baru bisa dibuat setelah EULA Minecraft disetujui. Tombolnya mati sampai saat itu.

**Menjalankan server**

- Halaman server menampilkan TPS dan MSPT, dengan keterangan singkat apakah server berjalan lancar. Berlaku untuk Paper, Purpur, Forge, dan NeoForge, serta Vanilla dan Fabric mulai Minecraft 1.20.3.
- Admin bisa memberi batas RAM untuk seluruh pemakaian sebuah server, di samping batas CPU dan disk. Batasnya minimal 512 MB di atas RAM untuk Java, dan server yang melewatinya dihentikan. Windows dan Linux dengan systemd menjaganya langsung; di tempat lain, seperti Alpine, Falcon mengecek tiap beberapa detik.

**Memperbarui:** dari v1.3.1 atau lebih baru, jalankan `falcon update` (di Linux sebagai root atau dengan `sudo`). Dari versi yang lebih lama, jalankan installer lalu pilih **Perbarui**. Dunia dan akun tetap ada. **Bila Anda memakai beberapa mesin, perbarui semuanya:** mesin dengan versi lama belum mengenal impor dan batas RAM.

**Memasang:** lihat [petunjuk di README](https://github.com/IMALazy/Falcon-Panel/blob/main/README.id.md#pasang).

[Semua perubahan sejak v1.5.0](https://github.com/IMALazy/Falcon-Panel/compare/v1.5.0...v1.5.1)

---

**New:** bring a server you already have by uploading its folder as a zip, tar.gz or tar.xz; Falcon finds out the type, version, mod loader, name and port. Pick the version of Fabric, Forge or NeoForge. See TPS and MSPT on the server page. Admins can limit all the RAM a server uses. A server can only be created after the Minecraft EULA is accepted. Update every machine with `falcon update`, because older ones don't know imports and RAM limits yet, or see [how to install](https://github.com/IMALazy/Falcon-Panel#install).
