# Linkz

Linkz is a small bookmark server that runs on your own computer. It shows your bookmarks as a web page, made to be the page you see in every new browser tab, in all of your browsers.

## Why Linkz?

Browsers keep bookmarks to themselves. If you use more than one browser or more than one computer, your bookmarks end up in several places, or in the account of a browser vendor.

Linkz keeps them in a single file that belongs to you. Every computer runs its own Linkz server, and they share that one file. There is no central server and no account.

## Goals

- **One file, shared your way.** All bookmarks are in one JSON file. Put it into a folder that your computers share, for example with a file sharing service or on a network drive. When the file changes, Linkz reads it again and updates the open pages.
- **Safe to store online.** Linkz can encrypt the file with a password (AES-256), so the file sharing service can't read your bookmarks.
- **Find bookmarks fast.** The search field is ready to type in as soon as the page opens, and Return opens what you found. You can also search by tag.
- **Add bookmarks easily.** Click a button in your browser's bookmarks bar (a bookmarklet) to save the page you are on, or drag a link onto Linkz.
- **The same new tab page everywhere.** Linkz is a normal web page, so it works in any modern browser.
- **Profiles through folders.** Every folder has its own URL. Use the address of your "Work" folder in one browser and "Private" in another.

## Getting started

Download the archive for your system from the [releases page](https://github.com/Khoulaiz/Linkz/releases) and unpack it, or [build Linkz yourself](#building-from-source). There are builds for macOS, Linux, Windows and FreeBSD.

The macOS builds are not notarized by Apple. If macOS blocks the program, you can allow it in System Settings under Privacy & Security.

Create a bookmarks file and start Linkz with it:

```bash
./Linkz -exampleLinkz > linkz.json
./Linkz linkz.json
```

Then open <http://localhost:8888/ui/>.

### Make it your new tab page

Set `http://localhost:8888/ui/` as the home page of your browser. For new tabs, some browsers have a setting of their own, others need an extension that opens a custom address.

To use a folder as a profile, open it in Linkz and use its address instead.

The profiles only set where you start: all folders are still in the same file and can be reached from every page. They don't protect folders from each other.

## Using Linkz

**Search**

| Type or press | What happens |
| --- | --- |
| `word` | Shows the matching bookmarks in the current folder |
| `#word` | Searches the tags |
| Return | Opens the matches: a single one in this tab, several in new tabs |
| Shift+Return | Opens a single match in a new tab |
| Esc | Clears the search |

**Folders:** Alt+0 shows all bookmarks, Alt+1 the pinned ones, and Alt+2 to Alt+9 the first eight folders in the tree. On a Mac, use Option.

**Add bookmarks**

- Choose **Create button** at the top of the page and drag the button you get into your bookmarks bar. Clicking it on any web page opens Linkz with the address and title filled in. If you open a folder first, the button saves to that folder.
- Drag a link onto **Add bookmark**.
- Choose **Add bookmark** and fill in the fields.

**Organize:** drag bookmarks onto folders to move them, add tags and notes, and pin the bookmarks you use most. Pinned bookmarks are shown at the top of every folder.

## Configuration

Linkz reads `~/.config/linkz/config.toml`. Create it from the example, which explains every setting:

```bash
mkdir -p ~/.config/linkz
./Linkz -exampleConfig > ~/.config/linkz/config.toml
```

| Setting | Meaning |
| --- | --- |
| `linkz_file` | The bookmarks file, if none is given on the command line |
| `linkz_password` | Encrypts the bookmarks file |
| `poll_interval` | How often to check the file for changes (default `5s`) |
| `port` | Port of the web server (default `8888`) |
| `bindExtern` | Makes Linkz reachable from other computers (default `false`) |
| `password` | Asks for a password to read and change bookmarks (user `read`) |
| `write_password` | Asks for a password to change bookmarks (user `write`) |

`Linkz -help` lists the command line flags.

## Sharing the file between computers

1. Put the bookmarks file into a folder that all your computers share.
2. Install Linkz on each computer and set `linkz_file` to that file.
3. If the folder is online, set the same `linkz_password` on each computer. Linkz encrypts the file the next time it starts.

Good to know:

- **Keep the password safe.** Without it, nobody can open the file again. It is stored as plain text in `config.toml`, so don't share that file.
- **Read an encrypted file:** `Linkz -decrypt` prints it decrypted.
- **Changes are merged.** If two computers change the file before it has synced, Linkz merges the copy on disk with its own: new bookmarks from both sides are kept, the newer change of a bookmark wins, and deleted bookmarks stay deleted. A bookmark deleted on one computer comes back if the other one changed it in the meantime. If your file sharing service keeps a second copy instead, Linkz does not read it.

## Security

By default, only your own computer can reach Linkz. If you turn on `bindExtern`, set a `password` too. Linkz uses plain HTTP, so anyone who can read the network traffic can see your bookmarks. Only use it in a network you trust.

## Start at login

First set `linkz_file` in the [config file](#configuration). Each system has its own scripts in the `install` folder of the archive. Each `install` script takes the path to the program. Without a path, it uses the `Linkz` it finds on your PATH, or else `~/bin/Linkz` (on Windows: the `Linkz.exe` in the unpacked archive). Running it again replaces the earlier setup.

### macOS

If you installed Linkz with Homebrew, run:

```bash
"$(brew --caskroom)/linkz/$(brew list --cask --versions linkz | cut -d' ' -f2)/install/macosx/install.sh" "$(brew --prefix)/bin/Linkz"
```

`brew info --cask linkz` shows this command too. After `brew upgrade`, restart Linkz with `launchctl kickstart -k gui/$(id -u)/io.github.khoulaiz.linkz`. `brew uninstall linkz` also removes the autostart.

Otherwise, run the script from the archive or the repository:

```bash
./install/macosx/install.sh ~/bin/Linkz
```

It adds a LaunchAgent. After you replace the program with a newer version, run `./install/macosx/restart.sh`. The log is `~/Library/Logs/io.github.khoulaiz.linkz.log`.

### Linux (Ubuntu, Debian, Linux Mint)

```bash
./install/linux/install.sh ~/bin/Linkz
```

It adds the systemd user service `linkz.service`, which starts when you log in. This works on every distribution with systemd. After you replace the program, run `./install/linux/restart.sh`. The log is `~/.local/state/linkz/linkz.log`. To remove it, run `./install/linux/uninstall.sh`.

To start Linkz when the computer boots, before anyone logs in (for example on a server), run this once:

```bash
sudo loginctl enable-linger "$USER"
```

### FreeBSD

```bash
./install/freebsd/install.sh ~/bin/Linkz
```

It adds an `@reboot` line to your crontab, so Linkz starts when the computer boots. `daemon(8)` runs it in the background and restarts it when it stops. After you replace the program, run `./install/freebsd/restart.sh`. The log is `~/.local/state/linkz/linkz.log`. To remove it, run `./install/freebsd/uninstall.sh`.

### Windows

In PowerShell, in the unpacked archive:

```powershell
powershell -ExecutionPolicy Bypass -File install\windows\install.ps1
```

It adds `Linkz` to the programs that start when you log in (the `Run` key in the registry; no administrator rights needed). Linkz runs without a window. After you replace the program, run `restart.ps1` from the same folder the same way. To remove it, run `uninstall.ps1`. The log is `%LOCALAPPDATA%\linkz\linkz.log`. Linkz reads its config from `%USERPROFILE%\.config\linkz\config.toml`.

## Building from source

You need [Go](https://go.dev), [Node.js](https://nodejs.org), [pnpm](https://pnpm.io) and [Task](https://taskfile.dev).

```bash
git clone https://github.com/Khoulaiz/Linkz.git
cd Linkz
pnpm --dir frontend install
task build
```

The program is then at `bin/Linkz`. `task --list` shows the other tasks.

If you want to contribute, run `task hooks:install` once. It checks that your commit messages follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/). Before you open a pull request, run `task tools:install` once and then `task ci`.

## Written with AI

I used AI to write this application. I am a software developer and architect, and I have been developing software for a living for over 35 years. I review code, design and architecture, while AI is doing the tedious work for me.

## License

Copyright (C) 2026 Andreas Sahlbach

Linkz is licensed under the [GNU Affero General Public License, version 3](LICENSE).
