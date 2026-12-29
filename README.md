<p align="center">
  <img src="docs/img/banner.png" alt="Falcon Panel" width="100%">
</p>

<p align="center">
  <b>Run Minecraft servers from your browser, without Docker or a web server to set up.</b><br>
  One small program for Windows and Linux. It uses about 30 MB of RAM when idle.
</p>

<p align="center">
  <a href="https://github.com/IMALazy/Falcon-Panel/releases/latest"><img src="https://img.shields.io/github/v/release/IMALazy/Falcon-Panel?style=flat-square&label=release&color=000000" alt="Latest release"></a>
  <a href="https://github.com/IMALazy/Falcon-Panel/actions/workflows/test.yml"><img src="https://img.shields.io/github/actions/workflow/status/IMALazy/Falcon-Panel/test.yml?branch=main&style=flat-square&label=tests" alt="Tests"></a>
  <img src="https://img.shields.io/badge/Windows%20%7C%20Linux%20%7C%20Alpine-000000?style=flat-square" alt="Windows, Linux, Alpine">
</p>

<p align="center">
  <a href="#install">Install</a> &nbsp;&nbsp; <a href="#features">Features</a> &nbsp;&nbsp; <a href="#update">Update</a> &nbsp;&nbsp; <a href="#security">Security</a> &nbsp;&nbsp; <a href="#reference">Reference</a> &nbsp;&nbsp; <a href="README.id.md">Bahasa Indonesia</a>
</p>

<p align="center">
  <img src="site/img/console-en.webp" alt="The console of a running Paper server" width="92%">
</p>

## Install

### Windows

Download [**falcon-windows-amd64.exe**](https://github.com/IMALazy/Falcon-Panel/releases/latest/download/falcon-windows-amd64.exe), double-click it, choose **Install Falcon**, and allow administrator rights. Your browser opens by itself.

<details>
<summary>Windows shows a warning</summary>

The program is not digitally signed yet, so SmartScreen may stop it. Choose *More info*, then *Run anyway*.

You can also install it from PowerShell:

```powershell
irm https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.ps1 | iex
```

</details>

### Ubuntu, Debian, Fedora

```bash
curl -fsSL https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sudo sh
```

### Alpine

As root. It needs nothing but BusyBox and OpenRC.

```bash
wget -qO- https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sh
```

The installer shows the panel's address and a setup code. Open the address, create your account, and make your first server.

## Features

Vanilla, Paper, Purpur, Fabric, Forge, NeoForge and Bedrock servers, and Velocity to join several into one, in English, Indonesian, Spanish, French, Japanese and Simplified Chinese.

<table>
<tr>
<td width="50%" valign="top"><img src="docs/img/icons/console.svg" width="28" alt=""><br><b>Live console</b><br>Commands are suggested as you type, mods and plugins included. Search and filter the output, and see players, TPS, CPU and RAM.</td>
<td width="50%" valign="top"><img src="docs/img/icons/mods.svg" width="28" alt=""><br><b>Mods, plugins and modpacks</b><br>From Modrinth and CurseForge, already matched to your server's version, with everything they need.</td>
</tr>
<tr>
<td width="50%" valign="top"><img src="docs/img/icons/files.svg" width="28" alt=""><br><b>Files</b><br>Search by name or contents, edit in the browser, upload in a queue, unpack zip and tar, open Minecraft's own data files, or connect over SFTP.</td>
<td width="50%" valign="top"><img src="docs/img/icons/backups.svg" width="28" alt=""><br><b>Backups</b><br>The whole server, made while people play, sent to S3 storage if you like, and restored with one button.</td>
</tr>
<tr>
<td width="50%" valign="top"><img src="docs/img/icons/schedules.svg" width="28" alt=""><br><b>Schedules</b><br>Restart, back up or send a command at the time you choose.</td>
<td width="50%" valign="top"><img src="docs/img/icons/people.svg" width="28" alt=""><br><b>Friends and staff</b><br>An account for everyone, with permissions per server, two-step login, passkeys, and a log of what was done.</td>
</tr>
<tr>
<td width="50%" valign="top"><img src="docs/img/icons/machines.svg" width="28" alt=""><br><b>Several machines</b><br>Servers on other computers or a VPS, all in one panel. Copy or move a server from one to another.</td>
<td width="50%" valign="top"><img src="docs/img/icons/update.svg" width="28" alt=""><br><b>Easy upkeep</b><br>Java is downloaded for you, HTTPS sets itself up with your domain, and <code>falcon update</code> keeps Falcon current.</td>
</tr>
</table>

<table>
<tr>
<td width="50%"><img src="site/img/addons-en.webp" alt="Searching for plugins"></td>
<td width="50%"><img src="site/img/files-en.webp" alt="The file manager"></td>
</tr>
<tr>
<td align="center">Search for plugins and mods</td>
<td align="center">Manage files</td>
</tr>
<tr>
<td><img src="site/img/backups-en.webp" alt="The list of backups"></td>
<td><img src="site/img/access-en.webp" alt="Permissions of one user"></td>
</tr>
<tr>
<td align="center">Back up and restore</td>
<td align="center">Decide what friends may do</td>
</tr>
</table>

## Update

| Command | What it does |
|---|---|
| `falcon update` | Installs the newest version, if there is one |
| `falcon update --check` | Only says whether there is one |
| `falcon reset-password USERNAME` | Gives a user a new password |
| `falcon uninstall` | Removes Falcon. Your worlds stay unless you ask for them to be deleted |

On Linux, put `sudo` in front. Worlds are saved before Falcon stops, and the panel's database is copied before it is changed. Versions before 1.3.1 do not know `falcon update` yet: run the installer once and choose **Update**.

Admins can also look for a new version in the panel, under **Account**. [CHANGELOG.md](CHANGELOG.md) lists what is new in each version.

## Security

> [!WARNING]
> Mods and plugins are programs. Whoever may install them, change files or change settings can control Falcon's account on that machine, including the panel's data. Give those permissions only to people you trust. **Falcon is not suited for renting servers to strangers.**

- Falcon runs under an account of its own, without administrator rights.
- Without a domain, passwords travel unencrypted. Before you open the panel to the internet, enter a domain that points to the machine on the **Machines** page. Falcon then gets a certificate from Let's Encrypt and renews it.
- Turn on two-step login or add a passkey under **Account**. The same page shows every signed-in device. Passkeys need HTTPS with a domain. If someone loses their phone, an admin can turn two-step login off for them on the **Users** page.
- The keys of an outside backup storage are kept on the panel's machine, and are passed to a machine each time it sends or fetches a backup. Make a key that can only reach that one bucket.

## Reference

<details>
<summary><b>Ports</b></summary>

| Port | For |
|---|---|
| 8080 | The panel, and other machines that join |
| 80, 443 | HTTPS, if you use a domain |
| 2022 | SFTP |
| 25565-25665 TCP | Java servers |
| 19132-19232 TCP and UDP | Bedrock servers |

If another program uses 8080 or 2022, the installer picks the next free port. It offers to open these in the computer's firewall. On a home network, forward the ports you use in the router; on a VPS, open them at your provider.

</details>

<details>
<summary><b>Where things are</b></summary>

| | Windows | Linux |
|---|---|---|
| Program | `C:\Program Files\Falcon` | `/usr/local/bin/falcon` |
| Worlds, backups, accounts | `C:\ProgramData\Falcon` | `/var/lib/falcon` |
| Log | `C:\ProgramData\Falcon\falcon.log` | `journalctl -u falcon` |

On Alpine the log is `/var/lib/falcon/falcon.log`.

</details>

<details>
<summary><b>The service on Linux</b></summary>

| | systemd | Alpine (OpenRC) |
|---|---|---|
| State | `systemctl status falcon` | `rc-service falcon status` |
| Restart | `systemctl restart falcon` | `rc-service falcon restart` |
| Do not start with the machine | `systemctl disable falcon` | `rc-update del falcon` |

</details>

<details>
<summary><b>Several machines</b></summary>

On the **Machines** page, make a join code and run its command on the new machine. That machine contacts the panel over an encrypted connection, so no port has to be opened for the panel there. If the panel is off, servers on other machines keep running. Players connect straight to the machine their server is on.

A stopped server can be moved to another machine in its settings. Worlds, backups, schedules and permissions go along; MySQL databases stay where they are, and the address for players changes. The old files are only removed once everything has arrived.

</details>

<details>
<summary><b>One address for several servers</b></summary>

Create a server of the type **Velocity**, then choose under **Servers** which ones players reach through it. They join the proxy's address and switch with `/server NAME`. Falcon sets up Paper and Purpur so that they accept players only through the proxy. Fabric, Forge and NeoForge need a mod for that, such as FabricProxy-Lite.

</details>

<details>
<summary><b>Sleeping servers</b></summary>

A Java server can sleep after some minutes without players, which frees its RAM. It still shows up in the server list. The first player who joins wakes it and has to join again about a minute later. A server behind a proxy wakes up the same way.

</details>

<details>
<summary><b>Moving a server to Falcon</b></summary>

Pack the whole server folder, the one with `server.properties`, into a zip, tar.gz or tar.xz. Choose **Create server**, then **A server you already have**, and upload it. Falcon finds out the type, the version and the mod loader, and you can correct them before you go on. Worlds, mods, plugins and settings stay as they are; Falcon only puts its own copy of the server program next to them. Backups of Falcon work too.

</details>

<details>
<summary><b>TPS and MSPT</b></summary>

The server page shows them for Paper and Purpur, for Forge and NeoForge, and for Vanilla and Fabric from Minecraft 1.20.3 on. 20 TPS is full speed, and MSPT is how many milliseconds a step takes; up to 50 is fine. Falcon asks the server only while someone has its page open, because every answer also ends up in the server's own log file.

</details>

<details>
<summary><b>Limits for CPU, RAM and disk</b></summary>

Admins set them in a server's settings. 100 percent CPU is one core. The RAM limit is for everything the server uses, while the RAM slider is only Java's share for the game, so the limit has to be at least 512 MB higher. Windows enforces both; Linux does so when Falcon runs as a systemd service that was installed or updated with this version's installer. Elsewhere, Java is only told to use fewer cores, Falcon checks the RAM every few seconds, and the settings page says so. A server that goes over its RAM or disk limit is stopped.

</details>

<details>
<summary><b>Mods and plugins</b></summary>

A mod's name opens its page inside Falcon: the description, pictures, and the versions that fit the server. The **Version** button of an installed mod lists every version with what changed in it, and can hold that mod so that **Update all** skips it.

</details>

<details>
<summary><b>CurseForge</b></summary>

Modrinth works right away. CurseForge needs a free API key from https://console.curseforge.com, which an admin enters in the Mods tab. Some authors do not allow downloads outside CurseForge; Falcon shows the links so you can download those yourself.

</details>

<details>
<summary><b>Bedrock</b></summary>

Needs an Intel or AMD processor, and does not run on Alpine. If the server is behind a router, fill in **Public IP address** in its settings, and forward its port for both TCP and UDP.

</details>

<details>
<summary><b>Sharing a log</b></summary>

**Share** above the console puts the log on [mclo.gs](https://mclo.gs), so that others can help you. You see what is sent before it is, and IP addresses are hidden. Player names and chat are not. The same window deletes the log again.

</details>

<details>
<summary><b>Alerts</b></summary>

Optional, and off until you fill in a webhook address in the server's settings. Falcon then sends a message there when that server stops unexpectedly, and if you want also when it goes on or off, or when a schedule fails. A Discord webhook works as it is; other services receive JSON with `event`, `server`, `text`, `reason`, `detail`, `restarting` and `at`. The address must use https and be on the public internet.

</details>

<details>
<summary><b>Backups</b></summary>

A backup holds the whole server folder. It is on the same disk as the server, so download one elsewhere now and then, or connect a **Storage for backups** on the **Machines** page. Any storage that speaks S3 works, such as Amazon S3, Cloudflare R2, Backblaze B2 or MinIO. Every backup is then sent there too, or kept only there.

Under **Leave out of backups** you name folders that do not need to be in them, such as web maps. **New server from this** makes a second server out of a backup. MySQL databases are not included. Deleting a server deletes its databases and the backups on its machine; those in the outside storage stay.

</details>

<details>
<summary><b>API</b></summary>

Scripts and bots can do what you can do in the panel. Create a key under **Account** and read [how to use it](docs/api.md).

</details>

<details>
<summary><b>Running without installing</b></summary>

```bash
falcon                              # panel on port 8080, data in ./falcon-data
falcon --data DIR --listen :9000
falcon --sftp off
falcon node join CODE               # make this machine part of another panel
```

Stop it with Ctrl+C. All worlds are saved first.

</details>

## Development

Needs Go 1.27 and Node.js 22 or newer.

```bash
cd web && npm ci && npm run build && cd ..
go test ./...
go build -o bin/ ./cmd/falcon
```

| Folder | What is in it |
|---|---|
| `cmd/falcon` | The program, its installer and updater |
| `internal/panel` | API, sign-in, permissions, schedules, SFTP, databases |
| `internal/node` | Server processes, files, backups |
| `internal/software`, `internal/addons` | Server versions; mods, plugins, modpacks |
| `internal/tunnel` | The connection between the panel and other machines |
| `internal/service`, `internal/https` | Windows, systemd and OpenRC services; certificates |
| `web` | The interface, in Svelte. Its rules are in [docs/design.md](docs/design.md), in Indonesian |
| `site` | The introduction website, plain HTML |

Found a bug or have an idea? [Open an issue](https://github.com/IMALazy/Falcon-Panel/issues). Pull requests are welcome.

See [CONTRIBUTING.md](CONTRIBUTING.md) for the people who make Falcon, and how to join them.

---

<sub>Falcon is not affiliated with Mojang or Microsoft. Creating a server means accepting the <a href="https://aka.ms/MinecraftEULA">Minecraft EULA</a>.</sub>
