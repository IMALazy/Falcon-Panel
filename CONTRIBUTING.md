# Contributors

Falcon Panel is made by these people. Thank you!

<table>
<tr>
<td align="center" width="180">
<a href="https://github.com/IMALazy"><img src="https://github.com/IMALazy.png?size=160" width="80" alt=""><br><b>IMALazy</b></a><br>
<sub>Creator and maintainer</sub>
</td>
<td>
Started Falcon Panel, decides where it goes, and publishes the releases.
</td>
</tr>
<tr>
<td align="center" width="180">
<a href="https://github.com/Zivalez"><img src="https://github.com/Zivalez.png?size=160" width="80" alt=""><br><b>Zivalez</b></a><br>
<sub>Interface</sub>
</td>
<td>
<a href="https://github.com/IMALazy/Falcon-Panel/pull/1">#1</a> Safer file changes, console search, and one style for every control<br>
<a href="https://github.com/IMALazy/Falcon-Panel/pull/2">#2</a> Command suggestions, the file viewer, and the editor for Minecraft's data files<br>
<a href="https://github.com/IMALazy/Falcon-Panel/pull/3">#3</a> The upload queue and sorting for the file list<br>
<a href="https://github.com/IMALazy/Falcon-Panel/pull/4">#4</a> A console that is easier to read<br>
<a href="https://github.com/IMALazy/Falcon-Panel/pull/5">#5</a> Mod pages, a choice of versions, player actions, and crash alerts<br>
<a href="https://github.com/IMALazy/Falcon-Panel/pull/6">#6</a> Two-step login, backups to outside storage, moving servers, sleep, limits, Velocity, and the API
</td>
</tr>
</table>

GitHub keeps the [full list of commits](https://github.com/IMALazy/Falcon-Panel/graphs/contributors).

## Join them

You do not have to write code. [Reporting a bug](https://github.com/IMALazy/Falcon-Panel/issues) with the steps that lead to it, the kind of server, and your system helps a lot. So does trying Falcon where it has not been tested yet, such as on an ARM64 machine.

To change the code:

1. Fork the repository and make a branch. For something big, open an issue first, so nobody works in vain.
2. Set it up as described under [Development](README.md#development).
3. Make the change. A few things to keep in mind:
   - Every text people see goes into every file in `web/src/i18n`, in the same order. The build fails when one is missing. A new language is one more file there, a line in `web/src/lib/i18n.svelte.ts`, its alert texts in `internal/panel/alerts.go`, and the installer's texts in `cmd/falcon/text.go`.
   - The interface follows [docs/design.md](docs/design.md), which is in Indonesian.
   - Add a test for what you fix or build.
4. Check it:

   ```bash
   cd web && npm run build && cd ..
   go vet ./...
   go test ./...
   ```

5. Open a pull request. Say what changes for the people who use Falcon, and what you could not test. GitHub then runs the tests, and installs Falcon for real on Windows, Ubuntu and Alpine.

Leave passwords, API keys and your own server's data out of commits and screenshots.

After your first merged pull request, add yourself to the list above.
