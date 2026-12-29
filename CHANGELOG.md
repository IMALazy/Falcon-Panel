# Changelog

What changed in every version of Falcon Panel, the newest first. The [releases page](https://github.com/IMALazy/Falcon-Panel/releases) has the downloads and the same notes in Indonesian.

To update from 1.3.1 or newer, run `falcon update`. From an older version, run the installer once and choose **Update**. Worlds and accounts stay.

## [1.5.1] - 2026-12-29

### Added

- Bring a server you already have: upload its folder as a zip, tar.gz or tar.xz. Falcon finds out the type, the Minecraft version, the mod loader, the name and the port, and you can correct them before you go on.
- Pick the version of Fabric, Forge or NeoForge, when creating a server and later in its settings. The recommended one is the default.
- TPS and MSPT on the server page, for Paper, Purpur, Forge and NeoForge, and for Vanilla and Fabric from Minecraft 1.20.3 on.
- A limit on all the RAM a server uses, at least 512 MB above Java's share. Windows and Linux with systemd enforce it. Elsewhere, Falcon checks every few seconds and stops a server that goes over.

### Changed

- A server can only be created after the Minecraft EULA is accepted. The button stays off until then.
- With several machines, update all of them: older ones don't know imports and RAM limits yet.

## [1.5.0] - 2026-12-28

### Added

- Pick a theme from the icon next to your account: light, dark, OLED or match the device. The new theme crosses the page from left to right.
- An OLED theme with a pure black background.
- The account popup shows the version of Falcon. Admins can check there for a newer one.
- A thin line at the top of the page while something is loading.
- The installer asks for a language first, and the panel uses it until somebody picks another. `falcon install --lang id` answers in advance.
- A button to support Falcon on [Trakteer](https://trakteer.id/imalazy/support).

### Changed

- The dark theme is softer: a very dark grey with off-white text, instead of white on black.
- English is the default language, and the panel no longer guesses from the device. If yours changed, pick it again under **Account** or on the sign-in page.

## [1.4.3] - 2026-12-28

### Fixed

- Folders that you leave out of backups are no longer lost when restoring a backup fails halfway, or when Falcon or its machine stops during a restore. They are put back, and a failed restore leaves the world as it was.

## [1.4.2] - 2026-12-28

By [@Zivalez](https://github.com/Zivalez) in [#6](https://github.com/IMALazy/Falcon-Panel/pull/6).

### Added

- Two-step login with an authenticator app and recovery codes, and passkeys. Passkeys need HTTPS with a domain.
- A list of signed-in devices, with a button to sign them out.
- API keys for scripts and bots, read-only or with an end date if you like. See [how to use them](docs/api.md).
- Backups can go to S3 storage such as Amazon S3, Cloudflare R2, Backblaze B2 or MinIO.
- Leave folders out of backups, and make a new server from a backup.
- Duplicate a server, or move it to another machine with its backups, schedules and permissions.
- Java servers can sleep while nobody plays, and wake up when a player joins.
- CPU and disk limits for each server.
- Velocity, to join several servers behind one address.
- Server icons from any picture.
- Search files by name or content.
- Share a log through mclo.gs with IP addresses hidden.
- Alerts when a server goes on or off, and when a schedule fails.
- Spanish, French, Japanese and Simplified Chinese.

### Changed

- With two-step login on, SFTP takes an API key instead of the account's password.
- The console's buttons have a row of their own and no longer cover the output.

## [1.4.1] - 2026-12-27

By [@Zivalez](https://github.com/Zivalez) in [#4](https://github.com/IMALazy/Falcon-Panel/pull/4) and [#5](https://github.com/IMALazy/Falcon-Panel/pull/5).

### Added

- A page for every mod inside the panel, with its description, gallery and the versions that fit your server.
- Install any version of a mod, read what changed first, or hold a mod back from updates.
- Sort and filter mod search results, and hide what is installed already.
- Act on several mods at once. Files you added by hand show their name and icon.
- See who is playing, then message, op, kick or ban them from the console page.
- Console filters for chat, players who join or leave, and commands.
- Messages to Discord or another webhook when a server crashes.

### Changed

- The console folds long Java errors, joins repeated lines and makes links clickable.
- Menus opened with the mouse no longer mark their first item.

## [1.4.0] - 2026-12-27

### Added

- Falcon installs on Alpine Linux as an OpenRC service, with nothing but BusyBox's own commands. Bedrock servers do not run on Alpine; the other kinds do.

## [1.3.2] - 2026-12-27

By [@Zivalez](https://github.com/Zivalez) in [#3](https://github.com/IMALazy/Falcon-Panel/pull/3).

### Added

- A queue for uploads. Each file can be cancelled or tried again, one that fails does not stop the others, and uploads go on while you use another tab.
- Sort files by name, size or date.

### Changed

- A tidier command box in the console.

## [1.3.1] - 2026-12-27

Mostly by [@Zivalez](https://github.com/Zivalez) in [#2](https://github.com/IMALazy/Falcon-Panel/pull/2). There was no release 1.3.0.

### Added

- `falcon update` installs the newest version from a terminal, and `falcon update --check` only looks for one.
- The console suggests the commands your server knows, including those of plugins and mods.
- Open, search and edit Minecraft data files such as `level.dat` and player data.
- View pictures, `.log.gz` files and the contents of zip and jar files without downloading them.
- Undo, find and replace buttons in the text editor.
- Pages in the mod search, and a sign on the save button when it worked.

## [1.2.0] - 2026-12-27

Mostly by [@Zivalez](https://github.com/Zivalez) in [#1](https://github.com/IMALazy/Falcon-Panel/pull/1).

### Added

- Extracting an archive asks before it replaces files and lists them. Plain `.tar` files work too.
- If a file changed on the server while you edited it, the differences are shown line by line before you choose which one to keep.
- Updating mods shows a plan first: what changes, what is added, and what is skipped and why.
- Back up the current state before restoring an older backup.
- Search and filter the console, with a list of recent events beside it.
- Search the server list once there are 8 servers or more.

### Changed

- All choices, switches and fields share one black and white style.

## [1.1.0] - 2026-12-27

### Added

- The server button shows its state and opens start, restart, stop and kill. Kill always asks first.
- Right-click a file, or use its three dots, to see what you can do with it.
- Extract zip, tar.gz and tar.xz files.
- A menu in the installer to install, update, join another panel or remove Falcon.

### Changed

- Server settings, account and new server open as popups.

### Fixed

- Pages no longer shift sideways when you switch tabs.

## [1.0.0] - 2026-12-27

The first release, for Windows and Linux.

### Added

- Vanilla, Paper, Purpur, Fabric, Forge, NeoForge and Bedrock servers.
- Mods, plugins and modpacks from Modrinth and CurseForge.
- Console, file manager, backups, schedules, SFTP and MySQL databases.
- Accounts with permissions for each server, and several machines in one panel.
- Automatic HTTPS with your own domain.

[1.5.0]: https://github.com/IMALazy/Falcon-Panel/compare/v1.4.3...v1.5.0
[1.4.3]: https://github.com/IMALazy/Falcon-Panel/compare/v1.4.2...v1.4.3
[1.4.2]: https://github.com/IMALazy/Falcon-Panel/compare/v1.4.1...v1.4.2
[1.4.1]: https://github.com/IMALazy/Falcon-Panel/compare/v1.4.0...v1.4.1
[1.4.0]: https://github.com/IMALazy/Falcon-Panel/compare/v1.3.2...v1.4.0
[1.3.2]: https://github.com/IMALazy/Falcon-Panel/compare/v1.3.1...v1.3.2
[1.3.1]: https://github.com/IMALazy/Falcon-Panel/compare/v1.2.0...v1.3.1
[1.2.0]: https://github.com/IMALazy/Falcon-Panel/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/IMALazy/Falcon-Panel/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/IMALazy/Falcon-Panel/releases/tag/v1.0.0
