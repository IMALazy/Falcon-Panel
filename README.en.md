# Falcon Panel

[Bahasa Indonesia](README.md)

A light Minecraft server panel for Windows and Linux. One program, no Docker or separate web server, using about 30 MB of RAM when idle.

- **Servers:** Vanilla, Paper, Purpur, Fabric, Forge, NeoForge and Bedrock. Java is downloaded for you.
- **Mods, plugins and modpacks** from Modrinth and CurseForge, with the mods they need and their updates.
- **Day to day:** console, file manager, backups, schedules, SFTP, MySQL databases.
- **Teams:** sub-users with permissions per server, and an activity log.
- **Several machines** managed from one panel.
- Indonesian and English.

## Installing

**Windows** (64-bit): download `falcon-windows-amd64.exe` from the [releases page](https://github.com/IMALazy/Falcon-Panel/releases/latest), double-click it, and allow administrator rights. Your browser opens by itself to create the admin account.

Windows may show a SmartScreen warning because the program is not signed yet. Choose *More info*, then *Run anyway*.

**Linux** (with systemd: Ubuntu, Debian, Fedora and the like):

```
curl -fsSL https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sudo sh
```

**Alpine Linux** (with OpenRC), as root:

```
wget -qO- https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sh
```

On Alpine, Falcon runs as an OpenRC service:

```
rc-service falcon status      # also: start, stop, restart
rc-update del falcon          # do not start with the machine; add puts it back
```

The installer prints the panel's address and a setup code. It works on x64 and ARM64 processors.

Windows can also be installed from PowerShell: `irm https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.ps1 | iex`

**Updating:** run `falcon update` (with `sudo` on Linux). `falcon update --check` only says whether there is a new version. Or run the installer of the new version the same way and choose **Update** in its menu. Worlds are saved first, and the panel's database is copied before it is changed.

**Removing:** choose **Remove Falcon** in the same menu, run `falcon uninstall` (with `sudo` on Linux), or through Windows Settings. Worlds and backups stay unless you ask for them to be deleted.

| | Windows | Linux |
|---|---|---|
| Program | `C:\Program Files\Falcon` | `/usr/local/bin/falcon` |
| Worlds, backups, accounts | `C:\ProgramData\Falcon` | `/var/lib/falcon` |
| Log | `C:\ProgramData\Falcon\falcon.log` | `journalctl -u falcon`; Alpine: `/var/lib/falcon/falcon.log` |

Forgot a password: `falcon reset-password USERNAME` (Linux: `sudo`; Windows: a terminal as administrator).

## Ports

| Port | For |
|---|---|
| 8080 | The panel, and other machines that join |
| 80, 443 | HTTPS, if you use a domain |
| 2022 | SFTP |
| 25565-25665 TCP | Java servers |
| 19132-19232 TCP and UDP | Bedrock servers |

If another program uses 8080 or 2022, the installer picks the next free port. It also offers to open all of these in the computer's firewall. On a home network, the ports you use must also be forwarded in the router.

## HTTPS

On the **Machines** page, enter a domain that points to the panel's machine. A certificate from Let's Encrypt is installed and renewed automatically. Without it, passwords travel unencrypted, so do not open the panel to the internet yet.

## Several machines

On the **Machines** page, make a join code and run its command on the new machine. That machine contacts the panel over an encrypted connection, so no port has to be opened for the panel there. If the panel is off, servers on other machines keep running. Players connect straight to the machine their server is on.

## Mods, plugins and CurseForge

Modrinth works right away. CurseForge needs a free API key from https://console.curseforge.com, which an admin enters in the Mods tab. Some mod authors do not allow downloads outside CurseForge; Falcon shows the links so you can download those yourself.

## Bedrock

Needs an Intel or AMD processor; on Linux it does not run on Alpine. If the server is behind a router, fill in **Public IP address** in Settings, and forward its port for both TCP and UDP.

## Backups

A backup holds the whole server folder and can be made while the server runs. It is on the same disk as the server, so download one elsewhere now and then. MySQL databases are not included. Deleting a server deletes its backups and databases too.

## Security

- Mods and plugins are programs. The permissions "Install mods and plugins", "Change files" and "Change settings" in practice give control over Falcon's service account on that machine, including the panel's data. Give them only to people you trust. **Falcon is not suited for renting servers to strangers.**
- The service runs under an account of its own without administrator rights.

## Running without installing

```
falcon                              # panel on port 8080, data in ./falcon-data
falcon --data DIR --listen :9000
falcon --sftp off
falcon node join CODE               # make this machine a node, without a service
```

Stop it with Ctrl+C. All worlds are saved first.

## Developing

Needs Go 1.27+ and Node.js 22+.

```
cd web && npm ci && npm run build && cd ..
go test ./...
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/ ./cmd/falcon
sh scripts/release.sh 1.0.0 IMALazy/Falcon-Panel        # all release files into dist/, uploads nothing
```

Falcon is not affiliated with Mojang or Microsoft. Creating a server means accepting the [Minecraft EULA](https://aka.ms/MinecraftEULA).
