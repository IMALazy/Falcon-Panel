package main

import "fmt"

// languages are the ones of the panel, in the order of the texts below. A
// terminal may lack the letters of the last two.
var languages = []struct{ code, name string }{
	{"en", "English"},
	{"id", "Bahasa Indonesia"},
	{"es", "Español"},
	{"fr", "Français"},
	{"ja", "日本語 (Japanese)"},
	{"zh", "简体中文 (Chinese)"},
}

// speaking is the code of the language in use: English until somebody chooses.
var speaking = "en"

func known(code string) bool {
	for _, l := range languages {
		if l.code == code {
			return true
		}
	}
	return false
}

// The installer talks to people who may never have used a terminal, so it
// does so in their language.
var texts = map[string][6]string{
	"language": {
		"Choose a language. The panel uses it too, and everybody can\npick another one there.",
		"Pilih bahasa. Panel juga memakainya, dan setiap orang bisa\nmemilih yang lain di sana.",
		"Elige un idioma. El panel también lo usa, y cada persona puede\nelegir otro allí.",
		"Choisissez une langue. Le panneau l’utilise aussi, et chacun peut\nen choisir une autre.",
		"言語を選んでください。パネルでも使われ、あとで各自が変更できます。",
		"请选择语言。面板也会使用它，每个人之后都可以自行更改。",
	},
	"keys": {
		"Up and down to choose, Enter to go on, Esc to cancel",
		"Panah atas dan bawah untuk memilih, Enter untuk lanjut, Esc untuk batal",
		"Arriba y abajo para elegir, Intro para seguir, Esc para cancelar",
		"Haut et bas pour choisir, Entrée pour continuer, Échap pour annuler",
		"上下キーで選択、Enter で決定、Esc で中止",
		"上下键选择，Enter 继续，Esc 取消",
	},
	"m_new": {
		"Falcon will be installed on this computer, and starts by\nitself whenever the computer does.",
		"Falcon akan dipasang di komputer ini dan menyala sendiri\nsetiap kali komputer hidup.",
		"Falcon se instalará en este ordenador y se iniciará solo\ncada vez que se encienda.",
		"Falcon sera installé sur cet ordinateur et se lancera tout seul\nà chaque démarrage.",
		"Falcon をこのコンピューターにインストールします。\n起動時に自動で立ち上がります。",
		"Falcon 将安装到这台电脑，并在每次开机时自动启动。",
	},
	"m_have": {
		"Falcon %s is installed on this computer.",
		"Falcon %s sudah terpasang di komputer ini.",
		"Falcon %s está instalado en este ordenador.",
		"Falcon %s est installé sur cet ordinateur.",
		"このコンピューターには Falcon %s がインストールされています。",
		"这台电脑已安装 Falcon %s。",
	},
	"m_install": {"Install Falcon", "Pasang Falcon", "Instalar Falcon", "Installer Falcon", "Falcon をインストール", "安装 Falcon"},
	"m_join": {
		"Add this computer to a panel you already have",
		"Gabungkan komputer ini ke panel yang sudah ada",
		"Añadir este ordenador a un panel que ya tienes",
		"Ajouter cet ordinateur à un panneau existant",
		"このコンピューターを既存のパネルに追加",
		"将这台电脑加入已有的面板",
	},
	"m_update": {"Update from %s to %s", "Perbarui dari %s ke %s", "Actualizar de %s a %s", "Mettre à jour de %s vers %s", "%s から %s に更新", "从 %s 更新到 %s"},
	"m_again":  {"Install again with version %s", "Pasang ulang dengan versi %s", "Instalar de nuevo con la versión %s", "Réinstaller avec la version %s", "バージョン %s で再インストール", "使用 %s 版本重新安装"},
	"m_remove": {"Remove Falcon", "Hapus Falcon", "Quitar Falcon", "Supprimer Falcon", "Falcon を削除", "移除 Falcon"},
	"m_quit":   {"Quit", "Keluar", "Salir", "Quitter", "終了", "退出"},
	"m_code": {
		"Join code from the Machines page:",
		"Kode gabung dari halaman Mesin:",
		"Código de unión de la página Máquinas:",
		"Code d’ajout de la page Machines :",
		"「マシン」ページの参加コード：",
		"“机器”页面中的加入码：",
	},
	"u_checking": {"Looking for a new version.", "Mencari versi terbaru.", "Buscando una versión nueva.", "Recherche d’une nouvelle version.", "新しいバージョンを確認しています。", "正在检查新版本。"},
	"u_failed":   {"could not look for a new version", "versi terbaru tidak bisa dicari", "no se pudo buscar una versión nueva", "impossible de chercher une nouvelle version", "新しいバージョンを確認できませんでした", "无法检查新版本"},
	"u_newest":   {"Falcon is up to date (%s).", "Falcon sudah versi terbaru (%s).", "Falcon está al día (%s).", "Falcon est à jour (%s).", "Falcon は最新です（%s）。", "Falcon 已是最新版本（%s）。"},
	"u_ready": {
		"Falcon %s is available. Version %s is installed.\nUpdate with: falcon update",
		"Falcon %s sudah tersedia. Yang terpasang versi %s.\nPerbarui dengan: falcon update",
		"Falcon %s está disponible. Está instalada la versión %s.\nActualiza con: falcon update",
		"Falcon %s est disponible. La version %s est installée.\nMettez à jour avec : falcon update",
		"Falcon %s が利用できます。現在のバージョンは %s です。\n更新するには：falcon update",
		"Falcon %s 已发布，当前安装的是 %s。\n更新命令：falcon update",
	},
	"u_ask": {
		"Update Falcon from %s to %s?\nThe Minecraft servers stop for a moment; their worlds are saved first.",
		"Perbarui Falcon dari %s ke %s?\nServer Minecraft berhenti sebentar, dan dunianya disimpan dulu.",
		"¿Actualizar Falcon de %s a %s?\nLos servidores de Minecraft se detienen un momento; antes se guardan sus mundos.",
		"Mettre à jour Falcon de %s vers %s ?\nLes serveurs Minecraft s’arrêtent un moment ; leurs mondes sont d’abord enregistrés.",
		"Falcon を %s から %s に更新しますか？\nMinecraft サーバーは少しの間停止します。ワールドは先に保存されます。",
		"要将 Falcon 从 %s 更新到 %s 吗？\nMinecraft 服务器会短暂停止，世界会先保存。",
	},
	"u_load": {"Downloading Falcon %s.", "Mengunduh Falcon %s.", "Descargando Falcon %s.", "Téléchargement de Falcon %s.", "Falcon %s をダウンロードしています。", "正在下载 Falcon %s。"},
	"u_none": {"the newest release has no %s", "rilis terbaru tidak punya %s", "la última versión no tiene %s", "la dernière version ne contient pas %s", "最新リリースに %s がありません", "最新版本中没有 %s"},
	"u_dev": {
		"this build does not know where to look for updates; use the installer from the releases page",
		"versi ini tidak tahu tempat mencari pembaruan; pakai installer dari halaman rilis",
		"esta versión no sabe dónde buscar actualizaciones; usa el instalador de la página de versiones",
		"cette version ne sait pas où chercher les mises à jour ; utilisez l’installateur de la page des versions",
		"このビルドは更新の確認先を持っていません。リリースページのインストーラーを使ってください",
		"此版本不知道去哪里检查更新；请使用发布页面的安装程序",
	},
	"yes":     {"Yes", "Ya", "Sí", "Oui", "はい", "是"},
	"no":      {"No", "Tidak", "No", "Non", "いいえ", "否"},
	"opening": {"Opening the firewall.", "Membuka firewall.", "Abriendo el cortafuegos.", "Ouverture du pare-feu.", "ファイアウォールを開いています。", "正在开放防火墙。"},
	"waiting": {"Waiting for the panel.", "Menunggu panel siap.", "Esperando al panel.", "En attente du panneau.", "パネルの起動を待っています。", "正在等待面板启动。"},
	"updated": {
		"Falcon was updated to version %s. Open one of these in your browser:",
		"Falcon diperbarui ke versi %s. Buka salah satu alamat ini di browser:",
		"Falcon se actualizó a la versión %s. Abre una de estas direcciones en el navegador:",
		"Falcon est passé à la version %s. Ouvrez l’une de ces adresses dans le navigateur :",
		"Falcon をバージョン %s に更新しました。ブラウザーで次のいずれかを開いてください：",
		"Falcon 已更新到 %s。请在浏览器中打开以下任一地址：",
	},
	"need_yes": {
		"add --yes to remove without asking",
		"tambahkan --yes untuk menghapus tanpa bertanya",
		"añade --yes para quitarlo sin preguntar",
		"ajoutez --yes pour supprimer sans confirmation",
		"確認なしで削除するには --yes を付けてください",
		"如需不询问直接移除，请加上 --yes",
	},
	"data_ask":  {"What about the worlds, backups and accounts?", "Dunia, backup, dan akun mau diapakan?", "¿Qué hacemos con los mundos, las copias y las cuentas?", "Que faire des mondes, des sauvegardes et des comptes ?", "ワールド、バックアップ、アカウントをどうしますか？", "世界、备份和账号要如何处理？"},
	"data_keep": {"Keep them", "Simpan", "Conservarlos", "Les garder", "残す", "保留"},
	"data_drop": {
		"Delete everything. This cannot be undone",
		"Hapus semuanya. Ini tidak bisa dibatalkan",
		"Borrarlo todo. No se puede deshacer",
		"Tout supprimer. C’est irréversible",
		"すべて削除する。元に戻せません",
		"全部删除。此操作无法撤销",
	},
	"data_type": {"Type DELETE to delete them:", "Ketik HAPUS untuk menghapus:", "Escribe BORRAR para borrarlo:", "Tapez SUPPRIMER pour tout supprimer :", "削除するには DELETE と入力：", "输入 DELETE 以删除："},
	"data_word": {"DELETE", "HAPUS", "BORRAR", "SUPPRIMER", "DELETE", "DELETE"},
	"enter":     {"Press Enter to close.", "Tekan Enter untuk menutup.", "Pulsa Intro para cerrar.", "Appuyez sur Entrée pour fermer.", "Enter キーで閉じます。", "按 Enter 关闭。"},
	"stopping": {
		"Stopping Falcon. Worlds are saved first, please wait.",
		"Menghentikan Falcon. Dunia disimpan dulu, mohon tunggu.",
		"Deteniendo Falcon. Primero se guardan los mundos, espera.",
		"Arrêt de Falcon. Les mondes sont d’abord enregistrés, patientez.",
		"Falcon を停止しています。先にワールドを保存します。お待ちください。",
		"正在停止 Falcon。会先保存世界，请稍候。",
	},
	"copying":  {"Copying the program.", "Menyalin program.", "Copiando el programa.", "Copie du programme.", "プログラムをコピーしています。", "正在复制程序。"},
	"starting": {"Starting Falcon.", "Menyalakan Falcon.", "Iniciando Falcon.", "Démarrage de Falcon.", "Falcon を起動しています。", "正在启动 Falcon。"},
	"rights":   {"Windows will ask for administrator permission.", "Windows akan meminta izin administrator.", "Windows pedirá permiso de administrador.", "Windows va demander l’autorisation de l’administrateur.", "Windows が管理者の許可を求めます。", "Windows 将请求管理员权限。"},
	"root":     {"This has to be run as root: %s", "Perintah ini perlu dijalankan sebagai root: %s", "Hay que ejecutarlo como root: %s", "À lancer en tant que root : %s", "root で実行してください：%s", "需要以 root 身份运行：%s"},
	"firewall": {
		"Open the firewall so that other computers can reach the panel and the Minecraft servers?",
		"Buka firewall supaya panel dan server Minecraft bisa dijangkau dari komputer lain?",
		"¿Abrir el cortafuegos para que otros ordenadores lleguen al panel y a los servidores de Minecraft?",
		"Ouvrir le pare-feu pour que d’autres ordinateurs accèdent au panneau et aux serveurs Minecraft ?",
		"ほかのコンピューターからパネルと Minecraft サーバーに接続できるよう、ファイアウォールを開きますか？",
		"要开放防火墙，让其他电脑可以访问面板和 Minecraft 服务器吗？",
	},
	"fw_failed": {"The firewall could not be changed:", "Firewall tidak bisa diubah:", "No se pudo cambiar el cortafuegos:", "Le pare-feu n’a pas pu être modifié :", "ファイアウォールを変更できませんでした：", "无法更改防火墙："},
	"done": {
		"Falcon %s is installed. Open one of these in your browser:",
		"Falcon %s terpasang. Buka salah satu alamat ini di browser:",
		"Falcon %s está instalado. Abre una de estas direcciones en el navegador:",
		"Falcon %s est installé. Ouvrez l’une de ces adresses dans le navigateur :",
		"Falcon %s をインストールしました。ブラウザーで次のいずれかを開いてください：",
		"Falcon %s 已安装。请在浏览器中打开以下任一地址：",
	},
	"done_node": {
		"This machine has joined. See the Machines page of your panel.",
		"Mesin ini sudah tergabung. Lihat halaman Mesin di panel Anda.",
		"Esta máquina ya forma parte del panel. Mira la página Máquinas.",
		"Cette machine a rejoint le panneau. Voyez la page Machines.",
		"このマシンが参加しました。パネルの「マシン」ページをご覧ください。",
		"这台机器已加入。请查看面板的“机器”页面。",
	},
	"code": {"Setup code:", "Kode setup:", "Código de configuración:", "Code d’installation :", "セットアップコード：", "设置码："},
	"silent": {
		"Falcon is installed but does not answer yet. See the log:",
		"Falcon terpasang tetapi belum menjawab. Lihat log:",
		"Falcon está instalado pero aún no responde. Mira el registro:",
		"Falcon est installé mais ne répond pas encore. Voyez le journal :",
		"Falcon はインストールされましたが、まだ応答しません。ログを確認してください：",
		"Falcon 已安装，但尚未响应。请查看日志：",
	},
	"is_panel": {
		"this machine is a panel already; remove it first with: falcon uninstall",
		"mesin ini sudah menjadi panel; hapus dulu dengan: falcon uninstall",
		"esta máquina ya es un panel; quítalo antes con: falcon uninstall",
		"cette machine est déjà un panneau ; supprimez-le d’abord avec : falcon uninstall",
		"このマシンはすでにパネルです。先に falcon uninstall で削除してください",
		"这台机器已经是面板；请先用 falcon uninstall 移除",
	},
	"gone": {"Falcon was removed.", "Falcon dihapus.", "Falcon se ha quitado.", "Falcon a été supprimé.", "Falcon を削除しました。", "Falcon 已移除。"},
	"not_there": {
		"Falcon is not installed as a service on this computer.",
		"Falcon tidak terpasang sebagai service di komputer ini.",
		"Falcon no está instalado como servicio en este ordenador.",
		"Falcon n’est pas installé comme service sur cet ordinateur.",
		"このコンピューターに Falcon はサービスとしてインストールされていません。",
		"这台电脑上没有以服务方式安装 Falcon。",
	},
	"remove": {
		"Remove Falcon from this computer? The Minecraft servers will be stopped.",
		"Hapus Falcon dari komputer ini? Server Minecraft akan dihentikan.",
		"¿Quitar Falcon de este ordenador? Los servidores de Minecraft se detendrán.",
		"Supprimer Falcon de cet ordinateur ? Les serveurs Minecraft seront arrêtés.",
		"このコンピューターから Falcon を削除しますか？Minecraft サーバーは停止します。",
		"要从这台电脑移除 Falcon 吗？Minecraft 服务器将会停止。",
	},
	"data_kept": {
		"Worlds, backups and accounts are still in %s",
		"Dunia, backup, dan akun tetap ada di %s",
		"Los mundos, las copias y las cuentas siguen en %s",
		"Les mondes, les sauvegardes et les comptes restent dans %s",
		"ワールド、バックアップ、アカウントは %s に残っています",
		"世界、备份和账号仍保留在 %s",
	},
	"data_gone": {"All data was deleted.", "Semua data dihapus.", "Se han borrado todos los datos.", "Toutes les données ont été supprimées.", "すべてのデータを削除しました。", "所有数据已删除。"},
	"cancelled": {
		"Cancelled. Nothing was changed.",
		"Dibatalkan. Tidak ada yang berubah.",
		"Cancelado. No se ha cambiado nada.",
		"Annulé. Rien n’a été modifié.",
		"中止しました。何も変更していません。",
		"已取消，没有任何更改。",
	},
}

func say(key string, args ...any) string {
	text := texts[key][0]
	for i, l := range languages {
		if l.code == speaking {
			text = texts[key][i]
		}
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}
