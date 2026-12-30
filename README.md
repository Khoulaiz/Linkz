# Linkz

Linkz is a small bookmark server that runs on your own computer. It shows your bookmarks as a web page, made to be the page you see in every new browser tab, in all of your browsers.

## Why Linkz?

Browsers keep bookmarks to themselves. If you use more than one browser or more than one computer, your bookmarks end up in several places, or in the account of a browser vendor.

Linkz keeps them in a single file that belongs to you. Every computer runs its own Linkz server, and they share that one file. There is no central server and no account. You can share the same Linkz server for different browser vendors on your machine. I, for example, need this for development purposes.

## Goals

- **One file, shared your way.** All bookmarks are in one JSON file. Put it into a folder that your computers share, for example with a file sharing service or on a network drive. When the file changes, Linkz reads it again and updates the open pages.
- **Safe to store online.** Linkz can encrypt the file with a password (AES-256), so the file sharing service can't read your bookmarks.
- **Find bookmarks fast.** The search field is ready to type in as soon as the page opens, and Return opens what you found. You can also search by tag.
- **Add bookmarks easily.** Click a button in your browser's bookmarks bar (a bookmarklet) to save the page you are on, or drag a link onto Linkz.
- **The same new tab page everywhere.** Linkz is a normal web page, so it works in any modern browser.
- **Profiles through folders.** Every folder has its own URL, so you can choose a different start folder for each browser or each profile in the same browser. Set your work profile to open the "Work" folder and your personal profile to open "Private". This keeps work and personal bookmarks separate on your start pages while every profile can still access all your bookmarks.

## Getting started

### Install with Homebrew (macOS and Linux)

```bash
brew install --cask khoulaiz/tap/linkz
```

Update Homebrew first, then upgrade Linkz with `brew update && brew upgrade --cask linkz`. `brew info --cask linkz` shows how to [start Linkz at login](#start-at-login).

Try it with the example bookmarks file:

```bash
Linkz -exampleLinkz > linkz.json
Linkz linkz.json
```

Then open <http://localhost:8888/>. To start with your own bookmarks, see [Bring your bookmarks](#bring-your-bookmarks).

### Install from GitHub

Run these steps on the computer that will serve your bookmarks, using the account that will run Linkz. You don't need administrator privileges.

#### 1. Download and unpack the release

Open [GitHub Releases](https://github.com/Khoulaiz/Linkz/releases/latest). Under **Assets**, download the archive for your operating system and processor. Skip the two **Source code** downloads.

| System | Archive |
| --- | --- |
| macOS, Apple silicon | `Linkz_Darwin_arm64.tar.gz` |
| macOS, Intel | `Linkz_Darwin_x86_64.tar.gz` |
| Linux | `Linkz_Linux_x86_64.tar.gz`, `Linkz_Linux_arm64.tar.gz` or `Linkz_Linux_i386.tar.gz` |
| FreeBSD | `Linkz_Freebsd_x86_64.tar.gz`, `Linkz_Freebsd_arm64.tar.gz` or `Linkz_Freebsd_i386.tar.gz` |
| Windows | `Linkz_Windows_x86_64.zip`, `Linkz_Windows_arm64.zip` or `Linkz_Windows_i386.zip` |

On Linux and FreeBSD, run `uname -m`. Choose `x86_64` for `amd64` or `x86_64`, `arm64` for `aarch64` or `arm64`, and `i386` for 32-bit x86. On Windows, check **Settings → System → About → System type**. Choose `x86_64` for x64, `arm64` for ARM64, or `i386` for 32-bit x86.

Extract the **whole archive** into its own folder. Keep the directory structure intact.

- **macOS** — Double-click the archive in Finder.
- **Linux and FreeBSD** — In an empty folder, run `tar -xzf` followed by the path to your archive, for example `tar -xzf ~/Downloads/Linkz_Linux_x86_64.tar.gz`.
- **Windows** — Right-click the ZIP and choose **Extract All**.

Open Terminal or PowerShell in the folder containing both the executable (`Linkz` or `Linkz.exe`) and the `install` directory. Run the remaining commands from there.

#### 2. If switching from Homebrew, uninstall the Linkz cask

**Skip this step for a fresh install or a standalone update.** Keep your config and bookmark files. If you stored either inside the Homebrew cask directory, move them out first and update `linkz_file` to point to the new location.

On **Linux only**, if you enabled automatic startup with Homebrew, remove its systemd service before uninstalling the cask.

```sh
sh install/linux/uninstall.sh
```

On **macOS and Linux**, uninstall the cask before running the standalone installer. On macOS this also removes the old LaunchAgent.

```sh
brew uninstall --cask linkz
```

#### 3. Set up your bookmarks

If you already have a working [config file](#configuration) with `linkz_file` set, skip to step 4. The installer uses your existing files.

For a **fresh start**, run the block for your platform. It creates an empty bookmark file and a minimal config in your home folder, leaving existing files untouched.

**macOS, Linux and FreeBSD** (in sh, Bash or zsh)

```sh
mkdir -p "$HOME/.config/linkz" "$HOME/bookmarks"
if [ ! -e "$HOME/bookmarks/linkz.json" ]; then
  printf '%s\n' '{"bookmarks":[]}' > "$HOME/bookmarks/linkz.json"
fi
if [ ! -e "$HOME/.config/linkz/config.toml" ]; then
  printf '%s\n' 'linkz_file = "~/bookmarks/linkz.json"' > "$HOME/.config/linkz/config.toml"
fi
```

**Windows** (in PowerShell)

```powershell
New-Item -ItemType Directory -Force -Path "$HOME\.config\linkz", "$HOME\bookmarks" | Out-Null
if (!(Test-Path "$HOME\bookmarks\linkz.json")) {
    Set-Content "$HOME\bookmarks\linkz.json" '{"bookmarks":[]}' -Encoding ASCII
}
if (!(Test-Path "$HOME\.config\linkz\config.toml")) {
    Set-Content "$HOME\.config\linkz\config.toml" 'linkz_file = "~/bookmarks/linkz.json"' -Encoding ASCII
}
```

If you already had a config file, check that it contains an active `linkz_file` setting. The example config has a leading `#` on that line. Remove it to enable the setting.

To use an **existing bookmark file** elsewhere, edit `~/.config/linkz/config.toml` (on Windows, `%USERPROFILE%\.config\linkz\config.toml`). Set `linkz_file` to the file's full path. Use forward slashes even on Windows, for example `linkz_file = "C:/Users/Alex/Documents/linkz.json"`. For an encrypted file, [generate the `linkz_password` line](#create-password-hashes) using the existing file and its current password.

#### 4. Install and start Linkz

If you started Linkz manually, stop it with Ctrl+C in its terminal. Run **one** command below from the unpacked folder. On macOS, use Terminal while logged in to the desktop. Linux needs a running systemd user session. FreeBSD needs access to your user crontab.

| Platform | Command | Installed program |
| --- | --- | --- |
| macOS | `sh install/macosx/install.sh` | `~/bin/Linkz` or `~/.local/bin/Linkz` |
| Linux | `sh install/linux/install.sh` | `~/.local/bin/Linkz` |
| FreeBSD | `sh install/freebsd/install.sh` | `~/bin/Linkz` |
| Windows (PowerShell) | `powershell -ExecutionPolicy Bypass -File install\windows\install.ps1` | `%LOCALAPPDATA%\Programs\Linkz\Linkz.exe` |

Only run installers from archives you trust. The macOS installer clears quarantine on the installed copy, and the Windows installer unblocks its copy. The macOS builds are not notarized.

The installer copies the executable, updates your shell profile or user PATH if needed, sets up [automatic startup](#start-at-login) and starts Linkz. Open a new login shell or terminal to use the `Linkz` command.

#### 5. Verify the installation

Open <http://localhost:8888/> on the server computer. If you set a different `port`, use that port instead. Check the version next to **Linkz** in the header.

If the page doesn't load, check that `linkz_file` points to an existing file and see the [log for your platform](#start-at-login). On macOS, if the file is on Proton Drive or another online drive, check the Mac's desktop for an access prompt and click **Allow**. This prompt won't appear in an SSH session.

To try Linkz without installing it, run `./Linkz` from the unpacked folder with a bookmarks file as shown above. You can also [build Linkz yourself](#building-from-source).

### Check for updates

Click the version beside **Linkz** from any browser. Each time you open the dialog, Linkz checks GitHub for the latest stable release. You can also enable daily checks in this browser. They are off by default, share the last check across tabs, and run only while Linkz is open. Checks send no bookmark data to GitHub.

When an update is available, the version shows **Update**. Checking for updates never installs anything.

For a Homebrew installation, click **Upgrade with Homebrew** to run `brew update` and then `brew upgrade --cask linkz` on the server. Linkz may briefly disconnect while it restarts. Once the dialog confirms the new version, click **Reload Linkz**. If you started Linkz manually, restart it yourself. You can also copy the command and run it in a terminal on the server.

For a **standalone installation**, log in to the server over SSH as the user running Linkz and run:

```sh
Linkz -update
```

Leave the server running. The command connects locally using the port and any read or write credentials in your config file. If you started Linkz with a custom `-config` or `-port`, pass the same options to `Linkz -update`. If Linkz is up to date, it keeps running. Otherwise, the command waits for the restarted server to report the new version.

You can also click **Upgrade to** followed by the version number in the browser. Both methods use the same updater. Linkz checks the latest stable release on GitHub, verifies the archive against GitHub’s SHA-256 digest and tests the new executable before replacing the running program. It restarts with the same arguments. Click **Reload Linkz** when the dialog confirms the new version. On macOS you may need to allow access to your online drive again.

The server needs permission to write to the program folder. Windows keeps the previous executable in that folder as `.linkz-update-*.exe.previous`. You can remove it after verifying the upgrade. For a manual update of a standalone installation made with the [GitHub installer](#install-from-github), unpack the new archive and rerun the installer. Keep your existing config and bookmark files.

#### Require an admin password for upgrades

To require an extra password before installing an update, run `Linkz -hash-password admin_password` and paste the printed line into the server's [config file](#configuration). Use a strong, unique password. Leave it empty or omit it to keep the existing behavior.

Writers enter this password in the update dialog for both standalone and Homebrew upgrades. `Linkz -update` prompts in an interactive terminal only when a newer release is available. Checking for updates never requires the admin password. The web settings cannot display or change it. This setting only applies to updates started through Linkz. It does not restrict direct use of Homebrew or manual installation. Use HTTPS for remote access, even on your intranet.

#### Upgrade from another computer or phone

By default, only writers using `localhost` can start an upgrade. To allow remote upgrades over your intranet or through [Pangolin](#mobile-access-over-https), add this line to the server's [config file](#configuration):

```toml
allow_remote_updates = true
```

Wait a few seconds for Linkz to reload the config, then refresh your browser and click the version number. Writers can now start a standalone or Homebrew upgrade remotely, subject to the [admin password](#require-an-admin-password-for-upgrades) if configured. **If no access or admin passwords are set, anyone who can reach Linkz can start an upgrade and restart the server.** Read-only users can still check for updates and read release notes.

This setting leaves network access unchanged. If you use an HTTPS reverse proxy, preserve the public host and forward the original scheme with `X-Forwarded-Proto: https`.

### Bring your bookmarks

Linkz cannot import browser bookmarks itself, but an AI chat can turn them into a Linkz file for you:

1. Export the bookmarks from your browser. In Chrome, Edge, Brave and other Chrome based browsers, open the bookmark manager (`chrome://bookmarks`), click the menu with the three dots and choose **Export bookmarks**. You get an HTML file. Firefox and Safari have an export too.
2. Save the schema of the Linkz file. It describes the format exactly:

   ```bash
   Linkz -schema > linkz-schema.json
   ```

3. Give both files to an AI chat, with the prompt below.
4. Save the answer as `linkz.json` and start Linkz with it. If the file does not match the schema, Linkz names the line and the problem; give that message back to the AI to fix it.

The export holds all your bookmarks. Check what you share before you upload it to an online AI.

A prompt that should work:

```text
Attached are two files: an export of my browser bookmarks (bookmarks.html)
and a JSON schema (linkz-schema.json). Convert the bookmarks into one JSON
file that is valid against that schema.

- Keep my folders and their order. A folder is a bookmark with "children";
  keep empty folders as "children": [].
- Copy each bookmark's title and URL exactly as they are.
- Convert ADD_DATE (seconds since 1970) to "created_at" as an RFC 3339 time
  in UTC, for example 2024-01-02T03:04:05Z. Leave it out if there is none.
- Leave out "guid"; Linkz adds it.
- Drop the browser's top folders like "Bookmarks bar" or "Other bookmarks"
  and put what they hold at the top level, unless I say otherwise.
- Optionally add a few short lowercase "tags" per bookmark that would help me
  find it by search; use the same tag for the same topic everywhere.

Answer with the JSON only, without explanations, so I can save it as
linkz.json.
```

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

- Choose **Bookmarklet** at the top of the page and drag the button you get into your bookmarks bar. Clicking it on any web page opens Linkz with the address and title filled in. If the title ends with a subtitle of at least 30 characters after a spaced dash, a spaced pipe (`|`) or a colon followed by a space, Linkz moves the subtitle to **Notes**. You can edit both fields before saving. If you open a folder first, the button saves to that folder.
- Drag a link onto **Add bookmark**.
- Choose **Add bookmark** and fill in the fields.

**Organize:** drag bookmarks onto folders to move them, add tags and notes, and pin the bookmarks you use most. A pinned bookmark is simply one with the tag `pin`: the pin on its card adds and removes that tag, and so does editing its tags. Pinned bookmarks are shown at the top of every folder as a small toolbar: the icon of the site, or the title if it has none. To always see the titles, turn on **Show titles of pinned bookmarks** in the settings; this applies only to the browser you use. To unpin one, use its card in its folder or under **Pinned**.

**Expiration:** for a bookmark you need only for some time, set in its dialog how many days to keep it, or until which date. An hourglass on its card marks it. From the day after, Linkz asks whether to delete the bookmark or keep it, with or without a new date. It asks only when you have not touched the page for a minute, and goes away when you continue to work; nothing happens to the bookmark until you answer. A folder can have a default: set in its dialog after how many days new bookmarks in it expire, for example 30 for a folder `tmp`. The folder then shows the hourglass too. The dialog for a new bookmark in that folder starts with this expiration, and you can still change it. The default does not apply to its subfolders, nor to bookmarks that already exist or are moved there.

## Configuration

Linkz reads `~/.config/linkz/config.toml` (Windows: `%USERPROFILE%\.config\linkz\config.toml`). Run `Linkz -exampleConfig` to see every setting. For [first-time setup](#3-set-up-your-bookmarks), create a bookmark file and point `linkz_file` to it. The example leaves this setting commented out.

To create a config from the example on macOS, Linux or FreeBSD, run the following in a new terminal after installation. Then uncomment and set `linkz_file`.

```bash
mkdir -p ~/.config/linkz
if [ ! -e ~/.config/linkz/config.toml ]; then
  Linkz -exampleConfig > ~/.config/linkz/config.toml
fi
```

| Setting | Meaning |
| --- | --- |
| `linkz_file` | The bookmarks file, if none is given on the command line |
| `linkz_password` | Encrypts the bookmarks file |
| `poll_interval` | How often to check the file for changes (default `5s`) |
| `favicons` | Fetches the icons of the bookmarked sites (default `true`) |
| `port` | Port of the web server (default `8888`) |
| `bindExtern` | Listen on all network interfaces (default `false`, localhost only) |
| `allow_remote_updates` | Allow writers to [upgrade from a remote browser](#upgrade-from-another-computer-or-phone) (default `false`, config file only) |
| `password` | Asks for a password to read and change bookmarks (user `read`) |
| `admin_password` | [Extra password for upgrades](#require-an-admin-password-for-upgrades) (optional, config file only) |
| `write_password` | Asks for a password to change bookmarks (user `write`) |

Linkz checks the config file every 5 seconds and restarts with the new settings when it changed. A config file with errors is ignored, and Linkz keeps running with the settings it has.

You can also change the settings in the web page: the gear button in the top right corner opens them, and it shows where the config file is. Only users who may change bookmarks see it. Saving writes the config file, so Linkz restarts with it. The port can only be changed in the file or with `-port`.

`Linkz -help` lists the command line flags.

### Create password hashes

Run the command for each password you want to set. The argument is the **setting name**. Linkz asks for the password twice in the terminal and hides your input.

| Purpose | Command |
| --- | --- |
| Read bookmarks as `read` | `Linkz -hash-password password` |
| Edit bookmarks as `write` | `Linkz -hash-password write_password` |
| Approve upgrades | `Linkz -hash-password admin_password` |
| Encrypt the bookmark file | `Linkz -hash-password linkz_password` |

Copy the **entire printed line** into `config.toml`, replacing any existing line for that setting. The command leaves both files untouched. Continue to enter your original password when prompted. Each value works only for its own setting.

**Migrating an existing config.** Upgrade Linkz before using the new format. Older versions treat these values as literal passwords. Existing plaintext entries still work, except for the reserved `$linkz$` prefix. Run the commands above with your current passwords to replace them. Saving web settings also converts the read, write and file passwords. The admin password is managed only in the config file.

**Encrypted bookmarks.** Set `linkz_file` first or pass the file explicitly, for example `Linkz -hash-password linkz_password ~/bookmarks/linkz.json`. Use the current password so Linkz can verify it and reuse the file's salt. For a custom config, run `Linkz -config /path/to/config.toml -hash-password linkz_password`. For a new file, generate the value once and use that same line on every computer sharing the file.

**Change the file password.** Enter a new **Linkz file password** in the settings of the web page. Linkz encrypts the bookmark file with it and updates the config file. Then set the same password in the settings on every other computer that shares the file. Until you do, a running Linkz there shows its last bookmarks but refuses changes, and it cannot start again. If it no longer runs, create a new `linkz_password` line there as described above. Backups and older versions of the file still open with the old password. Changing `linkz_password` only in the config file does not change the password of the bookmark file.

**Keep the output and config private.** The read and write values are [HTTP Digest hashes](https://www.rfc-editor.org/rfc/rfc7616.html#section-5.2). The admin and file values are salted PBKDF2 keys. These values still grant the corresponding access, including the ability to decrypt bookmarks. Use strong, unique passwords and keep the original file password in a password manager.

## Sharing the file between computers

1. Put the bookmarks file into a folder that all your computers share.
2. Install Linkz on each computer and set `linkz_file` to that file.
3. If the folder is online, use the same [generated `linkz_password` line](#create-password-hashes) on each computer. Linkz encrypts the file the next time it starts.

Good to know:

- **Upgrade Linkz on every computer.** The `minWriterVersion` field tells Linkz which file format it must support to save changes. Existing files without the field still work. Linkz adds it on the next save. If the file needs a newer writer, Linkz shows the bookmarks it can read and asks you to upgrade. It leaves the file untouched, even if you configured encryption. Releases from before this check ignore the field.
- **Keep the password safe.** If you lose both the original password and the generated file key, you cannot recover encrypted bookmarks. Keep `config.toml` outside the shared folder.
- **Read an encrypted file:** `Linkz -decrypt` prints it decrypted.
- **On a Mac, allow the access to the online drive.** If the file is in the folder of an online drive such as Proton Drive, macOS may ask whether Linkz may access it. The question only appears on the desktop of that Mac, not over ssh. Until you click "Allow", Linkz runs, but its web page does not load, and the log says that it is still waiting to open the file. So if Linkz does not answer after you installed it, log in to the desktop and look for this question. It may come again after an upgrade.
- **Simultaneous saves.** When several copies of Linkz open the same file, they take turns saving on filesystems that support shared file locking. Leave the empty lock file beside your bookmarks (for example, `.linkz.json.lock`). If Linkz cannot lock it, you can still read your bookmarks. Cloud services that sync separate local copies cannot share this lock.
- **Changes are merged.** Linkz keeps new bookmarks from both computers. If both edit the same bookmark, the newer edit wins. A bookmark deleted on one computer also goes on the others, even if they edited it before. If your file sharing service keeps a second copy instead, Linkz does not read it.
- **Deleted bookmarks can return.** This can happen if another computer edits the bookmark before it notices the deletion. It can also happen if you add a bookmark on one computer, let it sync, then delete it on another. The first computer may still treat it as a new addition and save it again.

## Resource use

With up to a few thousand bookmarks, Linkz uses about 10 to 25 MiB of memory and almost no CPU while idle, also with the new tab page open. [BENCHMARK.md](BENCHMARK.md) has the measurements for up to 50,000 bookmarks and shows how to run them yourself.

## Security

By default, Linkz listens only on localhost. Turning on **Allow access from other computers** (`bindExtern`) makes Linkz listen on all network interfaces. It does not change your router's firewall rules or set up port forwarding.

To show the icon of a site next to a bookmark, the Linkz server asks that site for it when the bookmark comes into view. So those sites see a request from the computer Linkz runs on. Linkz keeps the icons in memory only, not in the bookmarks file. Set `favicons = false` to turn this off.

### Mobile access over HTTPS

Keep Linkz running on a computer on your network. To access it from a phone or tablet, use HTTPS even on your intranet.

I recommend [Pangolin](https://pangolin.net). It offers a free plan, manages HTTPS certificates automatically and connects to your network through an outbound tunnel. Leave port 8888 closed on your router.

1. In Linkz, turn on **Allow access from other computers** (`bindExtern = true`) so Pangolin can reach Linkz at its local network address.
2. Set up a [Pangolin site connector](https://docs.pangolin.net/manage/sites/install-newt) on your network. Add Linkz as a [public HTTP/HTTPS resource](https://docs.pangolin.net/manage/resources/understanding-resources) with a local target such as `http://my-server:8888`.
3. Require Pangolin sign-in and grant access only to the people you choose.
4. Open the public HTTPS address in your mobile browser. Pangolin forwards requests to Linkz through the tunnel only after you sign in and Pangolin verifies your access.

**Direct access on your local network** uses plain HTTP. Devices that can reach `http://my-server:8888` directly do not go through Pangolin. Set a Linkz password to control who can sign in locally, or restrict the port to the Pangolin connector using the server's firewall.

For VPN-only access, add Linkz as a private resource instead and connect through the [Pangolin client](https://docs.pangolin.net/manage/clients/understanding-clients) on your phone or tablet.

## Start at login

The [GitHub installers](#install-from-github) set up automatic startup. To register an existing executable without copying it or changing your PATH, pass its path to the installer. Running it again replaces the earlier startup configuration. Linkz needs `linkz_file` in the [config file](#configuration) to start. If that file is not there yet, for example because a network drive is still connecting, Linkz waits for it.

### macOS

If you installed Linkz with Homebrew, run:

```bash
"$(brew --caskroom)/linkz/$(brew list --cask --versions linkz | cut -d' ' -f2)/install/macosx/install.sh" "$(brew --prefix)/bin/Linkz"
```

`brew info --cask linkz` shows this command too. `brew upgrade` restarts Linkz with the new version. `brew uninstall linkz` also removes the autostart.

For an existing executable in `~/bin`, run the following command.

```bash
./install/macosx/install.sh ~/bin/Linkz
```

It adds a LaunchAgent. After you replace the program with a newer version, run `./install/macosx/restart.sh`. The log is `~/Library/Logs/io.github.khoulaiz.linkz.log`.

### Linux (Ubuntu, Debian, Linux Mint)

```bash
sh install/linux/install.sh
```

For a Homebrew installation, use the startup command printed by `brew info --cask linkz` instead.

The installer adds the systemd user service `linkz.service`, which starts when you log in. This works on every distribution with systemd. After you replace the program, run `./install/linux/restart.sh`. The log is `~/.local/state/linkz/linkz.log`. To remove it, run `./install/linux/uninstall.sh`.

To start Linkz when the computer boots, before anyone logs in (for example on a server), run this once:

```bash
sudo loginctl enable-linger "$USER"
```

### FreeBSD

```bash
sh install/freebsd/install.sh
```

It adds an `@reboot` line to your crontab, so Linkz starts when the computer boots. `daemon(8)` runs it in the background and restarts it when it stops. After you replace the program, run `./install/freebsd/restart.sh`. The log is `~/.local/state/linkz/linkz.log`. To remove it, run `./install/freebsd/uninstall.sh`.

### Windows

In PowerShell, in the unpacked archive:

```powershell
powershell -ExecutionPolicy Bypass -File install\windows\install.ps1
```

It adds `Linkz` to the programs that start when you log in (the `Run` key in the registry; no administrator rights needed). Linkz runs without a window. After you replace the program, run `restart.ps1` from the same folder the same way. To remove it, run `uninstall.ps1`. The log is `%LOCALAPPDATA%\linkz\linkz.log`. Linkz reads its config from `%USERPROFILE%\.config\linkz\config.toml`.

## Building from source

You need [Go](https://go.dev) (the version in `go.mod` or newer), [Node.js](https://nodejs.org), [pnpm](https://pnpm.io) and [Task](https://taskfile.dev). With Homebrew: `brew install go node pnpm go-task`.

```bash
git clone https://github.com/Khoulaiz/Linkz.git
cd Linkz
task build
```

`task build` installs the frontend packages, builds the frontend and then the program at `bin/Linkz`. To install it, copy it to a folder in your `PATH`, for example:

```bash
mkdir -p ~/bin && cp bin/Linkz ~/bin/
```

To update, run `git pull` and `task build` in the same folder and copy the program again. If Linkz [starts at login](#start-at-login), run the restart script for your system afterwards.

The Go tools the tasks use (goimports, govulncheck, goreleaser) are tool dependencies of the project, so `go tool` fetches them with the pinned versions; you don't install them yourself. `task --list` shows the other tasks.

If you want to contribute, run `task hooks:install` once. It checks that your commit messages follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/). Before you open a pull request, run `task ci`.

## Written with AI

I used AI to write this application. I am a software developer and architect, and I have been developing software for a living for over 35 years. I review code, design and architecture, while AI is doing the tedious work for me.

## License

Copyright (C) 2026 Andreas Sahlbach

Linkz is licensed under the [GNU Affero General Public License, version 3](LICENSE).
