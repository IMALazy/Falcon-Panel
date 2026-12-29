# Falcon Panel · Panduan desain

Panduan untuk menambah atau memperbaiki UI pada [IMALazy/Falcon-Panel](https://github.com/IMALazy/Falcon-Panel). Acuan berupa kode frontend yang ditinjau pada 27 Desember 2026. Gunakan panduan ini bersama komponen Svelte yang sedang dikerjakan. Jika nilainya berbeda setelah pembaruan, ikuti sumber di repo dan perbarui catatan ini.

## Batas perubahan

Pertahankan identitas hitam-putih Falcon, siluet burung, potongan diagonal, tipografi Figtree, navigasi atas, serta susunan halaman yang sudah dikenal pengguna. Pengguna yang kembali setelah pembaruan harus tetap bisa menemukan server, membuka konsol, dan menghentikan proses di tempat yang sama.

1. Mulai dari halaman serupa. Cari kelas global dan komponen yang sudah menyelesaikan kebutuhan tersebut.
2. Tambahkan kontrol di dekat objek yang dipengaruhi. Tempatkan fungsi sesekali di balik tindakan teks atau detail yang bisa dibuka.
3. Batasi CSS baru ke komponen terkait. Perubahan pada tema global, navigasi atau pola seluruh aplikasi perlu dibahas terpisah dari fitur.
4. Jangan menambahkan sidebar permanen, warna merek baru, kartu statistik di atas daftar, font eksternal, pustaka ikon kedua, efek kaca, glow, atau bayangan dekoratif.
5. Pertahankan ruang kosong saat data sedikit. Jangan mengisi halaman dengan statistik contoh atau tombol yang belum berfungsi.

## Karakter

Falcon adalah panel kerja untuk orang yang mengurus server game sendiri. Tampilannya tenang supaya keadaan server yang menonjol.

**Dial: ENERGY 1 / RHYTHM 1 / MOTION 2.** Halaman boleh seragam karena pengguna mencari hal yang sama di tempat yang sama. Gerak hanya dipakai untuk menjelaskan perubahan.

| Keputusan | Alasan |
|---|---|
| Hitam dan putih | Warna tinggal berarti satu hal, yaitu keadaan server. |
| Potongan diagonal | Bentuk sayap falcon. Dipakai untuk menandai pilihan dan keadaan, jadi selalu membawa arti. |
| Figtree | Jelas pada ukuran kecil dan punya angka dengan lebar tetap. |
| Baris, tanpa kartu | Nama, keadaan dan aksi mudah dibandingkan dari atas ke bawah. |

## Peta sumber

Semua jalur di tabel relatif terhadap `web/src/`.

| Sumber | Acuan saat mengembangkan |
|---|---|
| `main.ts`, `app.css` | Font lokal, tema, ukuran, kontrol, daftar dan dialog |
| `App.svelte`, `ui/Falcon.svelte` | Identitas, navigasi global, status awal dan toast |
| `views/Servers.svelte` | Daftar server, status, kontrol daya dan tampilan sempit |
| `views/Server.svelte`, `ui/power.ts` | Tab, izin, pemetaan status dan tindakan daya |
| `ui/Console.svelte`, `ui/Graph.svelte` | Log, perintah, riwayat dan grafik |
| `views/Files.svelte`, `views/Backups.svelte` | Pemilihan banyak item, konflik edit, pemulihan |
| `ui/Ask.svelte`, `lib/ask.svelte.ts` | Konfirmasi yang konsisten, dengan rincian (`facts`) dan pilihan kedua (`other`) bila perlu |
| `ui/Conflict.svelte`, `ui/UpdatePlan.svelte` | Dialog tinjauan sebelum menyimpan atau memperbarui |
| `ui/Field.svelte`, `lib/valid.ts` | Label, petunjuk dan pesan kesalahan untuk satu isian |
| `ui/Select.svelte`, `Segments`, `Choices`, `Check`, `Switch` | Semua jenis pilihan |
| `ui/Language.svelte` | Pilihan bahasa di halaman Akun dan halaman masuk |
| `ui/NumberInput.svelte`, `TimeInput`, `Password`, `Search`, `Memory` | Semua jenis isian khusus |
| `ui/PowerButton.svelte`, `ui/Menu.svelte`, `lib/menu.svelte.ts` | Tombol keadaan dan satu menu aksi untuk seluruh aplikasi |
| `ui/Popup.svelte`, `ui/Icon.svelte` | Popup berjudul untuk akun, pengaturan dan server baru, serta semua ikon |
| `ui/Dialog.svelte`, `Tabs`, `Disclosure`, `Progress`, `Toast`, `Empty`, `Loading`, `Tone` | Kerangka dan umpan balik |
| `lib/motion.ts`, `lib/marker.ts` | Seluruh gerak, di satu tempat |
| `ui/Submit.svelte`, `ui/Tip.svelte`, `ui/Count.svelte` | Tombol simpan, keterangan ikon, angka yang berganti |
| `ui/Pager.svelte`, `ui/Address.svelte`, `ui/Cover.svelte` | Nomor halaman, alamat satu baris, dan gambar mod atau huruf depannya bila tidak ada gambar |
| `views/ModPage.svelte`, `ui/Gallery.svelte` | Halaman satu mod: deskripsi, galeri, dan versi |
| `ui/Rich.svelte`, `lib/rich.ts`, `lib/links.ts` | Deskripsi dari situs mod yang sudah dibersihkan |
| `ui/VersionDialog.svelte`, `ui/Notes.svelte`, `lib/notes.ts` | Daftar versi satu mod, catatan perubahan, dan sakelar tahan versi |
| `ui/Players.svelte`, `lib/players.ts` | Pemain yang sedang bermain dan menu tindakannya, dipakai juga oleh nama di konsol |
| `ui/Alerts.svelte` | Pemberitahuan webhook per server dan pilihan kejadiannya, mati sampai diisi |
| `ui/TwoStep.svelte`, `ui/Passkeys.svelte`, `ui/Devices.svelte`, `ui/Keys.svelte`, `lib/passkey.ts`, `lib/device.ts` | Bagian keamanan di popup Akun |
| `views/Storage.svelte`, `ui/Leave.svelte` | Penyimpanan backup di luar, dan yang tidak ikut di-backup |
| `ui/CopyServer.svelte`, `ui/Move.svelte` | Server baru dari server atau backup lain, dan pindah mesin |
| `views/Proxy.svelte` | Server di balik sebuah proxy Velocity |
| `ui/ServerIcon.svelte`, `lib/shrink.ts` | Ikon server, diperkecil di browser menjadi 64 x 64 piksel |
| `ui/Suggest.svelte`, `lib/commands.ts`, `internal/node/help.go` | Saran perintah di konsol, langsung dari server yang berjalan |
| `lib/look.ts`, `views/DataFile.svelte`, `ui/NbtTree.svelte`, `ui/Picture.svelte`, `ui/Contents.svelte`, `ui/Editor.svelte` | Membuka file di panel |
| `ui/Hits.svelte` | Hasil pencarian file, menurut nama atau isi |
| `ui/ImportPicker.svelte`, `internal/node/import.go`, `detect.go` | Unggah arsip server dari tempat lain, dan mengenali isinya |
| `ui/Ticks.svelte`, `lib/ticks.ts`, `internal/node/ticks.go` | TPS dan MSPT, hanya diminta selama halamannya dibuka |
| `ui/RamLimit.svelte` | Batas RAM total, di pembuatan server dan pengaturan |
| `ui/About.svelte`, `internal/panel/update.go` | Versi Falcon, cek pembaruan dan tautan dukungan di popup Akun |
| `ui/ShareLog.svelte`, `lib/share.ts` | Berbagi log lewat mclo.gs, dengan alamat IP yang disembunyikan |
| `ui/Queue.svelte`, `lib/uploads.svelte.ts` | Antrean unggah, tetap berjalan saat tab lain dibuka |
| `lib/logs.ts`, `lib/diff.ts`, `lib/events.ts`, `lib/filter.ts`, `lib/nbt.ts`, `lib/pages.ts`, `lib/sort.ts` | Logika murni yang diuji di `web/tests/` |
| `lib/i18n.svelte.ts` | Terjemahan dan pemformatan angka, waktu serta ukuran |

## Warna dan kontras

Gunakan variabel CSS secara langsung. Nilai berikut mendokumentasikan `app.css` agar reviewer bisa membandingkan perubahan. Hindari menyalin nilai hex ke komponen. Pengecualiannya `ui/Console.svelte`: konsol selalu gelap di semua tema, jadi token di dalamnya diberi nilai sendiri. Kontrol baru di dalam konsol tetap memakai token yang sama.

Tema gelap sengaja tidak memakai hitam dan putih murni, supaya kontras teks sekitar 13:1 dan mata tidak cepat lelah. OLED memakai hitam murni untuk layar yang bisa mematikan pikselnya.

| Token | Terang | Gelap | OLED | Pemakaian |
|---|---|---|---|---|
| `--log` | #141413 | #141413 | #000 | Latar konsol dan log |
| `--bg` | #fff | #1b1b1a | #000 | Kanvas dan input |
| `--raised` | #f2f2f1 | #2a2a29 | #1a1a19 | Hover dan bidang sekunder |
| `--line` | #d9d9d7 | #3f3f3d | #333331 | Pemisah baris |
| `--field` | #8a8a87 | #868683 | #7c7c79 | Batas input |
| `--ink` | #000 | #e3e3e0 | #e3e3e0 | Teks, fokus dan tombol utama |
| `--soft` | #5b5b58 | #aeaeaa | #a5a5a1 | Metadata dan petunjuk |
| `--on-ink` | #fff | #1b1b1a | #000 | Isi tombol utama |
| `--run` | #0b7a41 | #4cd18a | #4cd18a | Berjalan |
| `--busy` | #8f5b00 | #f2bb3c | #f2bb3c | Proses atau peringatan |
| `--bad` | #c0221f | #ff8a82 | #ff8a82 | Gagal, error atau tindakan berbahaya |
| `--run-fill` | #17a45b | #17a45b | #17a45b | Bidang indikator berjalan |
| `--busy-fill` | #e5a100 | #e5a100 | #e5a100 | Bidang indikator proses |
| `--bad-fill` | #d9322e | #d9322e | #d9322e | Bidang indikator gagal |
| `--off-fill` | #b9b9b6 | #5f5f5c | #585856 | Bidang indikator nonaktif |

Tema sistem mengikuti `prefers-color-scheme`. Pilihan eksplisit `data-theme="light"`, `"dark"` atau `"oled"` harus tetap menang. Temanya dipilih lewat ikon di sebelah kiri ikon akun. Uji pemuatan awal dengan tema sistem berlawanan. Gunakan warna tema pada kanvas sejak awal agar pergantian halaman tidak menimbulkan kilatan putih.

**Monochrome di sini tetap mengizinkan warna semantik.** Status harus punya label yang terbaca dalam grayscale. Pertahankan warna log yang sudah bermakna. Tombol aktif, pilihan tab, tautan, dan grafik biasa tetap netral. Pakai token teks untuk tulisan dan token fill untuk bidang indikator. Perbedaan file memakai tanda + dan −, garis tepi serta coretan, tanpa hijau dan merah.

| Nilai dari server | Tone yang sudah ada | Contoh label |
|---|---|---|
| `running` | run | Berjalan |
| `installing`, `starting`, `stopping`, `restoring` | busy | Memasang, memulai, menghentikan, memulihkan |
| `crashed`, `install_failed` | bad | Server berhenti karena error, instalasi gagal |
| Lainnya | off | Ikuti status aktual dan terjemahannya |

Panggil `tone()` dari `ui/power.ts`. Saat koneksi putus, jelaskan bahwa data terakhir mungkin sudah berubah. Jangan menyimpulkan proses Minecraft berhenti hanya karena browser kehilangan koneksi.

## Tipografi dan ukuran

| Elemen | Aturan saat ini |
|---|---|
| Teks dasar | Figtree Variable, 1rem, bobot 400, line-height 1.5 |
| Judul halaman | 2rem, 800, 1.15, tracking −0.02em |
| Judul bagian | 1.25rem, 700, 1.3 |
| Label dan tombol | Bobot 650 |
| Metadata | `.small` 0.875rem, `.soft` untuk penekanan rendah |
| Alamat, perintah, path | `code` atau `.mono` memakai font monospace sistem |
| Angka yang berubah | `.num` untuk digit dengan lebar tetap |

Gunakan `.page` dengan lebar maksimum 76rem dan ruang horizontal 1rem di tiap sisi layar sempit. Pertahankan padding vertikal 2rem di atas dan 4rem di bawah. Formulir pendek dapat memakai `.narrow` hingga 34rem. Ruang scrollbar selalu disediakan (`scrollbar-gutter: stable` di `app.css`), jadi halaman pendek dan panjang tidak saling bergeser.

Pakai `.top` untuk judul dan aksi, `.stack` untuk jarak antarbagian 1.4rem, `.row` untuk grup kontrol dengan gap 0.6rem. Daftar berulang memakai `.rows` dengan garis 1px dan padding vertikal 0.9rem per baris. Jaga agar judul panjang bisa membungkus tanpa mendorong tombol keluar layar.

## Komponen dan interaksi

| Kebutuhan | Pola Falcon |
|---|---|
| Aksi utama | `.button.main`, isi kontras penuh. Pilih satu aksi dominan per kelompok tugas. |
| Aksi sekunder | `.button`, tinggi minimum 44px, radius 6px, garis 2px. Hover memakai `--raised`. |
| Aksi di baris padat | `.button.small-button`, tinggi minimum 36px, garis 1px. Pada layar sentuh dan lebar hingga 820px menjadi 44px. |
| Aksi teks | `.link` dengan garis bawah. Gunakan tombol untuk aksi dan tautan untuk navigasi. |
| Aksi berisiko | `.button.danger` dan konfirmasi lewat `ask()` jika tindakan sulit dibatalkan. |
| Isian | Permukaan `--raised` dengan potongan diagonal di kanan dan garis 2px di bawah, tanpa kotak keliling. Saat dipakai, garis tergambar dari kiri dan permukaannya sedikit lebih menonjol, tanpa garis tepi tambahan. `<input>` mendapatkannya otomatis, kontrol lain memakai kelas `.control`. |
| Tombol daya | `PowerButton` menyebut keadaan server dan membuka aksi yang mungkin saat itu. Tanpa izin daya, bentuknya menjadi label biasa. |
| Tombol ikon | `.icon` 44px dengan `aria-label`. `Tip` menampilkan nama itu saat ditunjuk atau difokus, jadi jangan menambah `title`. Tambahkan gambar baru di `Icon`, jangan memasang pustaka ikon. |
| Popup | `Popup` untuk formulir yang dibuka sesekali. Judul dan tombol tutup tetap terlihat, isinya yang bergulir. Fokus awal ada di judul. Klik di luar tidak menutupnya supaya isian tidak hilang. |
| Menu aksi | Panggil `openMenu()` atau `toggleMenu()`. Di daftar file, menu terbuka lewat klik kanan, tekan lama, tombol menu keyboard, atau tombol ⋯ di baris. Klik kanan tidak boleh menjadi satu-satunya jalan. Shift dan klik kanan tetap membuka menu browser. |
| Daftar versi | Baris pilihan setinggi 44 px. Baris terpilih memakai warna tinta penuh dengan potongan di sisi kanannya, tanpa bingkai atau tanda tambahan. Catatan perubahan tampil sebagai teks biasa, tidak pernah sebagai HTML. |
| Halaman mod | Kepala halaman berupa satu bidang `--raised` dengan potongan falcon di kanan, berisi ikon, nama, dan satu aksi utama. `Segments` memilih Deskripsi, Galeri, atau Versi. Fakta dan tautan ada di kolom kanan, dan pindah ke bawah mulai lebar 900px. Kembali ke daftar mengembalikan pencarian dan posisi gulir. |
| Tulisan orang luar | Tampilkan lewat `Rich`. Isinya dibangun ulang dari daftar elemen yang diizinkan, tanpa gaya, kelas, atau skrip bawaan. Jangan pernah memakai `{@html}`. Gambar dari situs lain lewat `/api/picture`. |
| Galeri | Gambar 16:9 dalam kisi. Yang ditekan terbuka di `Dialog` `large` dengan latar hitam, dan panah kiri atau kanan berpindah gambar. |
| Mengirim ke luar Falcon | Sebutkan ke mana dan siapa yang bisa membacanya, tampilkan persis apa yang akan dikirim, lalu tunggu tombolnya ditekan. Sediakan cara menghapusnya lagi. |
| Rahasia sekali tampil | Kode pemulihan dan kunci API tampil di `.note` dengan `Copy`, dan hilang saat orang menekan tombol yang menyatakan sudah menyimpannya. Sebutkan bahwa isinya tidak tampil lagi. |
| Kode QR | Selalu hitam di atas putih, juga pada tema gelap, dengan teks yang bisa diketik di bawahnya. |
| Pilih banyak | Kotak centang hanya tampil saat tindakan bisa dijalankan. Tombol tindakan muncul di baris yang sama dengan *Pilih semua*. Kolom cari tampil bila isinya lebih dari delapan. |
| Salin | `Copy` mengganti tulisannya menjadi "Disalin" di tempat, tanpa pesan terpisah. Di samping sebuah nilai pakai `picture`: hanya ikon, yang berubah menjadi centang. |
| Simpan dan buat | `Submit`. Lebarnya tetap sementara tulisan berganti menjadi tanda proses lalu centang. Tombol yang sudah memberi tahu hasilnya tidak ditemani toast. |
| Alamat | `Address` memotong nama yang panjang dengan … dan selalu menyisakan port. |
| Banyak halaman | `Pager`. Lebar barisnya tetap, dan fokus pindah ke keterangan jumlah setelah halaman berganti. |
| Formulir | `Field` menghubungkan label, petunjuk dan kesalahan dengan satu isian. Tinggi input minimum 44px. Pesan bawaan browser diganti `lib/valid.ts`. |
| Satu dari sedikit pilihan | `Segments` untuk 2 sampai 3 pilihan pendek. Tandanya lurus di sisi yang menempel pada bingkai dan miring di sisi yang bertemu pilihan lain: kiri miring di kanan, tengah menjadi jajar genjang, kanan miring di kiri. Pakai `Choices` bila tiap pilihan butuh penjelasan. |
| Satu dari banyak pilihan | `Select`. Bisa dipakai dengan panah, Home, End, Enter, Escape dan dengan mengetik awal nama. |
| Hidup atau mati | `Switch`. Pakai `Check` hanya untuk memilih baris dan menyetujui sesuatu. |
| Belum ada isi | `Empty`: sebutkan apa yang kosong, lalu satu aksi untuk mengisinya. |
| Peringatan menetap | `.note` atau `.note.bad` untuk masalah yang perlu ditindaklanjuti. |
| Umpan balik singkat | Gunakan `notify()` yang ada untuk hasil seperti salin alamat. Jangan menyimpan satu-satunya penjelasan kegagalan di toast. |
| Dialog | Pakai `ask()` atau `Dialog`. Pada pertanyaan berbahaya fokus awal ada di Batal. Pertahankan lebar maksimum 30rem, padding 1.5rem, radius 8px dan batas 2px. Popup lebar boleh hingga 42rem, tinjauan perbedaan file hingga 56rem. Setelah tutup, kembalikan fokus ke pemicu. |

Jangan memakai kontrol bawaan browser secara langsung di halaman. Bungkus elemen aslinya (`<input>`, `<dialog>`) dalam komponen agar keyboard dan pembaca layar tetap bekerja.

Potongan diagonal tidak boleh menabrak bingkai lurus. Di dalam kotak, sisi yang menempel pada bingkai selalu lurus. Pilihan di daftar `Select` dan `Menu` karena itu berupa persegi penuh. Menu yang dibuka dengan penunjuk tidak menandai pilihan mana pun, dan dengan keyboard menandai yang pertama.

Potongan diagonal dipakai selektif pada penanda server, pilihan aktif, dialog dan konsol. Pertahankan bentuk lokal di daftar, variabel `--cut` pada detail, serta arah potongan masing-masing. Jaga teks dan garis fokus tetap di luar area yang terpotong.

## Gerak

| Gerak | Arti | Lama |
|---|---|---|
| Garis tab dan `Segments` bergeser | Pilihan berpindah dari sana ke sini | 0,2 detik |
| Warna keadaan menyapu miring (`Tone`) | Keadaan server baru saja berubah | 0,32 detik |
| Dialog dan pesan masuk lalu keluar (`pop`) | Muncul di atas halaman, lalu selesai | 0,17 detik |
| Baris pudar, baris lain bergeser (`row`, `shift`, dan `glide` untuk tabel) | Ada yang ditambah, dihapus, disaring atau diurutkan | 0,15 dan 0,2 detik |
| Garis bawah isian tergambar | Isian ini yang sedang dipakai | 0,2 detik |
| Teks pencarian larut (`dissolve`) | Pencarian dikosongkan | 0,2 detik |
| Jumlah pemain berganti (`Count`) | Ada yang masuk atau keluar | 0,2 detik |
| Isian bergeser sekali | Isian ini belum diterima | 0,28 detik |
| Centang tergambar | Pilihan atau salinan berhasil | 0,2 detik |
| Tema baru menyapu dari kiri ke kanan | Seluruh halaman berganti tema | 0,6 detik |
| Garis tipis di paling atas (`lib/loading.ts`) | Halaman atau data yang diminta sedang dimuat | Selama memuat |
| Bagian lipat terbuka (`unfold`) | Isi ini milik judul di atasnya | 0,17 detik |

Isi yang selesai dimuat langsung tampil tanpa gerak. `Loading` baru terlihat bila memuat terasa lama. Baris konsol, angka selain jumlah pemain, dan garis grafik tidak pernah dianimasikan. Permintaan yang dikirim halaman sendiri secara berkala dibungkus `quietly()` supaya garis di atas tidak muncul. Gerak berulang hanya untuk menunggu: `Progress` saat total belum diketahui dan `Submit` saat menyimpan. Semua gerak mati bila perangkat meminta gerak dikurangi, jadi gerak baru harus lewat `lib/motion.ts` atau transisi CSS.

## Bahasa

Bahasa disimpan di perangkat, bukan di alamat halaman. Sebelum seseorang memilih, panel memakai bahasa yang dipilih saat pemasangan (`falcon install --lang`), dan Inggris bila tidak ada. Atribut `lang` pada halaman ikut berubah. Alamat `/id/` dan `/en/` tidak dipakai karena panel berada di balik login dan tidak dicari lewat mesin pencari. Tautan yang dibagikan juga harus terbuka dalam bahasa penerimanya.

## Susunan halaman

### Daftar server

Pertahankan judul dan aksi pembuatan di atas daftar. Satu baris mewakili satu server. Nama, status dan aksi daya menjadi titik orientasi. Biarkan informasi mesin berada di bagian yang sudah disediakan. Untuk pencarian tambahan, gunakan satu input di area judul ketika dibutuhkan. Input itu baru muncul mulai 8 server. Bedakan daftar yang benar-benar kosong dari hasil filter kosong.

### Detail server

Nama dan status mengikuti server yang dipilih. Pertahankan urutan tab berdasarkan kode saat ini, yaitu Console, Addons, Proxy, Files, Backups, Schedules, Databases, Access. Pengaturan server dibuka lewat ikon roda gigi di samping tombol daya. Ikuti izin dan jenis server. Addons disembunyikan untuk Vanilla dan Bedrock, dan Proxy hanya ada pada Velocity. Keadaan tidur memakai warna netral seperti mati, karena bukan masalah. Bila sebuah tab tidak tersedia, pertahankan fallback ke Console beserta pembatasan akses log.

Pada desktop, area utama fleksibel dan kolom statistik 17rem. Pertahankan grafik CPU dan memori dengan skala tetap serta rentang 10 menit. Jangan mengisi bagian grafik yang belum memiliki sampel dengan angka nol.

### Konsol

Prioritaskan ruang baca log dan kolom perintah. Ketika pengguna menggulir ke atas, biarkan posisi baca tetap. Tombol menuju log terbaru mengaktifkan kembali mode mengikuti log. Riwayat perintah tetap bekerja saat input memiliki fokus. Jika pencarian ditambahkan, tampilkan secara lokal tanpa menggeser seluruh navigasi. Pisahkan tombol pencarian dari pengiriman perintah. Kotak perintah dan tombol Kirim terbaca sebagai satu bentuk: garis bawah dan permukaannya berlanjut sampai ke sisi miring tombol, tanpa kotak fokus.

Log tetap teks polos dari server, bukan Markdown. `lib/logs.ts` memecah tiap baris menjadi waktu, thread, tingkat dan isi, lalu waktu sampai tingkat ditampilkan redup. Pada layar sempit nama thread disembunyikan. Rincian error Java dilipat, dengan pesan dan penyebab terakhirnya tetap terlihat. Baris yang sama berturut-turut dihitung (`×48`), tetapi baris tanpa waktu tidak, karena sering berupa gambar. Saat mencari, baris tampil utuh dan lipatan yang berisi hasil terbuka.

Garis miring atau Tab membuka daftar perintah. Isinya jawaban server atas perintah `help`, jadi perintah mod dan plugin ikut tampil, dan jawaban itu tidak ditulis ke konsol. Jangan menulis daftar perintah sendiri di frontend. Pengecualiannya nama pemain, `@a` dan sejenisnya, serta mode permainan. Tab pada kotak kosong tetap memindahkan fokus.

Nama pemain dicetak tebal dan membuka menu tindakan. Alamat web bisa dibuka di tab baru. Satu tombol salin berpindah ke baris yang sedang ditunjuk atau disentuh. Nama di konsol tidak masuk urutan Tab, karena daftar pemain di sampingnya punya menu yang sama.

### File dan backup

Pertahankan path, nama file, status perubahan dan tombol simpan dalam satu konteks. Aksi massal mencantumkan jumlah pilihan. Ekstrak arsip (zip, tar, tar.gz, tar.xz) menyebut file yang akan tertimpa dan menunggu jawaban sebelum mengubah apa pun. Jika ada konflik, tawarkan cara melihat perbedaan sebelum menimpa. Dialog pemulihan menyebut server, backup, dan dampak terhadap data. Gunakan waktu lengkap agar dua backup pada hari yang sama dapat dibedakan.

Judul kolom mengurutkan daftar, dengan folder selalu di atas. Baris hanya bergeser bila daftarnya paling banyak 100 baris. Pada layar sempit urutan dipilih lewat `Select`, dan kolom yang tampil mengikuti urutan itu.

File yang diseret ditandai garis putus-putus dan satu pesan di bawah layar, tanpa menggeser daftar. Setiap unggahan punya barisnya sendiri di `Queue`. File yang gagal atau namanya sudah ada menunggu jawaban di baris itu, dan file lain tetap berjalan. Antrean yang selesai tanpa masalah menutup sendiri, tanpa toast.

File dikenali dari isinya, bukan hanya dari namanya. Teks dibuka di editor, data Minecraft (`.dat`, `.nbt`, `.schem`) sebagai pohon yang bisa diedit, gambar dan isi arsip untuk dilihat, dan `.log.gz` untuk dibaca. File lain menyebut alasannya di tempat dan menawarkan unduhan. Data Minecraft hanya boleh diedit bila hasil tulis ulangnya sama persis dengan aslinya.

## Responsif dan aksesibilitas

| Kondisi | Perilaku yang perlu dijaga |
|---|---|
| Lebar hingga 900px | Detail server kembali ke satu kolom. |
| Lebar hingga 820px | Daftar server memakai pola tiga kolom dengan penanda 34px, nama fleksibel dan aksi otomatis. |
| Lebar hingga 640px | Ikuti aturan lokal Files. Pertahankan akses ke path, pilihan dan aksi file. |
| 360px dan zoom 200% | Navigasi dan tombol dapat membungkus. Batasi scroll horizontal ke area teknis yang membutuhkannya. |

- Pertahankan `:focus-visible` 3px memakai `--ink` dengan offset 2px. Tab aktif tetap jelas melalui garis bawah dan atribut aksesibilitas yang sesuai.
- Pastikan tugas utama bisa dijalankan dengan keyboard. Jangan merebut shortcut browser atau input editor.
- Gunakan pengumuman status singkat. Hindari membacakan setiap baris konsol atau setiap sampel grafik ke pembaca layar.
- Hormati `prefers-reduced-motion`. Hindari animasi berulang pada metrik yang terus berubah.
- Semua teks baru masuk ke setiap file di `web/src/i18n`: Indonesia, Inggris, Spanyol, Prancis, Jepang dan Mandarin sederhana. Beri ruang untuk teks Prancis dan Spanyol yang lebih panjang. Gunakan helper format yang ada untuk durasi, memori dan ukuran file.

## Contoh penambahan kecil

Tombol konsol punya barisnya sendiri di atas log, supaya tidak ada yang menutupi teks. **Cari** ada di ujung kanan baris itu. Setelah dibuka, tampil input, tingkat log, jumlah hasil, Sebelumnya, Berikutnya dan Tutup. Gunakan garis bawah atau inversi monokrom untuk hasil terpilih. Escape menutup pencarian dan mengembalikan fokus. Saat ditutup, susunan awal konsol tetap sama.

Cari teks yang sudah ada di `web/src/i18n/` sebelum menulis yang baru. Teks berikut adalah yang dipakai aplikasi.

| Keadaan | Indonesia | English |
|---|---|---|
| Belum ada log (`console.empty`) | Keluaran server akan tampil di sini. | Server output appears here. |
| Tidak cocok (`console.no_match`) | Tidak ada hasil di log yang dimuat. | No matches in the loaded log. |
| Panel tidak terjangkau (`app.lost`) | Tidak terhubung ke Falcon. Mencoba lagi. | Not connected to Falcon. Trying again. |
| Mesin tidak terjangkau (`app.lost_node`) | Mesin {name} tidak terhubung ke Falcon. Mencoba lagi. | The machine {name} is not connected to Falcon. Trying again. |
| Konflik file (`files.changed_title`) | File ini sudah berubah di server | This file has changed on the server |

## Pemeriksaan sebelum merge

**Setiap perubahan UI**

- [ ] Jalankan `npm run build` dari direktori `web`. Perintah ini sudah mencakup pemeriksaan Svelte dan tes.
- [ ] Lihat hasilnya pada lebar 1440px dan 390px, tema terang, gelap dan OLED.
- [ ] Lewati alurnya dengan keyboard saja.

**Tambahan bila menyentuh tata letak bersama, izin, atau alur data**

- [ ] Bandingkan screenshot sebelum dan sesudah pada 1440px dan 390px menggunakan data yang sama. Jelaskan setiap perubahan di luar fitur.
- [ ] Uji kedua sisi breakpoint 900, 820 dan 640px, nama panjang, angka besar dan label terjemahan.
- [ ] Periksa tema terang, gelap, OLED, sistem, fokus keyboard dan pengurangan animasi.
- [ ] Coba admin dan sub-user dengan akses terbatas, proses berjalan, loading, kosong, error dan reconnect.
- [ ] Pastikan penutupan fitur opsional mengembalikan susunan sebelumnya tanpa kehilangan input.
