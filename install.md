# Install and pair SoloDawn

From the [SoloDawn releases](https://github.com/huanchong-99/SoloDawn/releases),
download `SHA256SUMS` and the release file for your computer **from the same release**.
Save both in an empty directory. Each file is named
`solodawn_<version>_<os>_<arch>`, with an extra `.exe` on Windows, and `.zip` on macOS,
which holds the app.
`<version>` is the release's tag as the releases page shows it, including its
leading `v`. A tag ending in `-rc.N` is a release candidate, a pre-release for testing.
When a prompt names a release tag, download that exact release, because the
releases page marks an older version as Latest (if the prompt says `dev`, the
server runs an untagged build — ask the person which release or build to use).
For example, a Linux x86-64 binary for `v1.10.2` is named
`solodawn_v1.10.2_linux_amd64`, and an Apple silicon macOS app archive is named
`solodawn_v1.10.2_darwin_arm64.zip`.

| System | `<os>` | `<arch>` |
| --- | --- | --- |
| Linux | `linux` | `amd64` for x86-64, `arm64` for AArch64 |
| macOS | `darwin` | `amd64` for Intel, `arm64` for Apple silicon |
| Windows | `windows` | `amd64` for x64, `arm64` for ARM64 |

## Verify and install

In the download directory, set `asset` to the downloaded file's name.
The commands below check the SHA-256 digest and filename against the manifest
before installing.

**Linux** (Bash or Zsh)

```sh
asset='REPLACE_WITH_BINARY_FILENAME'
sha256sum "$asset" | grep -Fxf SHA256SUMS &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 755 "$asset" "$HOME/.local/bin/solodawn"
```

On success the matching line appears. Add `$HOME/.local/bin` to your `PATH` if
needed.

**macOS** (Zsh or Bash)

```sh
asset='REPLACE_WITH_ZIP_FILENAME'
shasum -a 256 "$asset" | grep -Fxf SHA256SUMS &&
  mkdir -p "$HOME/Applications" "$HOME/.local/bin" &&
  rm -rf "$HOME/Applications/SoloDawn.app" &&
  ditto -x -k "$asset" "$HOME/Applications" &&
  { xattr -dr com.apple.quarantine "$HOME/Applications/SoloDawn.app" 2>/dev/null || true; } &&
  ln -sf "$HOME/Applications/SoloDawn.app/Contents/MacOS/solodawn" "$HOME/.local/bin/solodawn"
```

On success the matching line appears. This unpacks `SoloDawn.app` into
`$HOME/Applications`, clears the quarantine mark that a browser download carries
(which runs only after the checksum matches, and would otherwise stop the
ad-hoc-signed app from running), and links `$HOME/.local/bin/solodawn` to the
app's executable. Add `$HOME/.local/bin` to your `PATH` if needed.

**Opening a manually downloaded app on macOS.** If you download the macOS `.zip` in a
browser and unzip `SoloDawn.app` yourself instead of running the commands above, verify the
downloaded `.zip` against `SHA256SUMS` from the same release first (in the download folder,
with `asset` set to the `.zip` filename):

```sh
shasum -a 256 "$asset" | grep -Fxf SHA256SUMS
```

Because `SoloDawn.app` is ad-hoc signed and not notarized by Apple, macOS may block the first
open with a warning dialog. After the checksum matches:

1. Move `SoloDawn.app` into `~/Applications` with Finder before opening it (so macOS does not
   run it from a translocated temporary path and the commands below find it).
2. Double-click `SoloDawn.app` in `~/Applications`. If macOS blocks it, choose Apple menu >
   **System Settings**, click **Privacy & Security** in the sidebar, scroll down to **Security**,
   and click **Open Anyway** (available for about an hour after you try to open the app).
3. Confirm in the dialog that reappears, and authenticate as the system asks.

macOS saves the app as an exception so you can open it by double-clicking afterwards. As an
alternative after verifying the checksum and moving the app to `~/Applications`, clear the
quarantine mark in Terminal (the same command the scripted install runs above):

```sh
xattr -dr com.apple.quarantine "$HOME/Applications/SoloDawn.app"
```

Commands later in this guide (`solodawn version`, `solodawn pair`) use the command-line link
created by the scripted install; if you installed manually, create it too (with
`$HOME/.local/bin` on your `PATH`):

```sh
mkdir -p "$HOME/.local/bin" && ln -sf "$HOME/Applications/SoloDawn.app/Contents/MacOS/solodawn" "$HOME/.local/bin/solodawn"
```

**What macOS asks.** When the login agent is registered and started,
macOS shows a "Background Items Added" notice for SoloDawn (nothing to do), and
then may ask up to two questions: if the Application Firewall is on,
"Do you want the application "solodawn" to accept incoming network connections?"
(naming the executable `solodawn`), and, in SoloDawn's name, "Allow "SoloDawn"
to find devices on local networks?". Tell the person to click **Allow** on
both — otherwise direct connections fail and only the relay works. If either was
refused or no window appeared, repair it from the Computers page in the browser
(which opens the right place in System Settings; the firewall lists the
executable `solodawn`). Because `SoloDawn.app` is signed ad hoc, macOS asks
again after an update: allow it again. If macOS also says "SoloDawn.app" was
prevented from modifying apps on your Mac, a program an AI started (for example
a browser it opened to test a page) tried to change an app and macOS stopped it: this does
not affect SoloDawn, nothing to do, and no need to allow it in System Settings.

**Windows** (PowerShell)

```powershell
$asset = 'REPLACE_WITH_BINARY_FILENAME.exe'
$digest = (Get-FileHash -Algorithm SHA256 -LiteralPath $asset -ErrorAction Stop).Hash
if ((Get-Content -LiteralPath SHA256SUMS -ErrorAction Stop) -notcontains "$digest  $asset") {
    throw "SHA256SUMS has no matching digest and filename"
}
$bin = Join-Path $env:LOCALAPPDATA 'Programs\SoloDawn'
New-Item -ItemType Directory -Force -Path $bin | Out-Null
Copy-Item -LiteralPath $asset -Destination (Join-Path $bin 'solodawn.exe')
```

Add the installation directory to your user `Path` or run the executable
by its full path. On Windows, a "Windows Security" window about the firewall
may appear: tell the person to tick **Private networks**, then click **Allow
access** (if it asks for an administrator password they do not have, click
**Cancel** so SoloDawn uses the relay; no firewall rule is registered at
install time because that needs an administrator).

## What the node needs

SoloDawn runs no Git program itself: it needs neither `git` nor `gh`, and it
makes no clone, branch, merge or pull request. What it needs on a computer is
the AI command-line tools you want to use (`claude`, `codex`, `opencode`,
`qwen`), found on your `PATH` and signed in. Other AIs, such as Antigravity
or Cursor, can join a group too, as working AIs; see "Bringing in other AIs"
below.

The AIs of a group work in folders you choose, on your own computer, at full
permission: an AI can read and change everything in its folder. The folder
is not a copy. If your project uses Git, commit or set aside your own
changes before you give the folder to an AI. If the AI uses Git, it does so
by the project's own rules, so `git` must be installed for that.

## Start the node

If you are following an onboarding prompt from a browser page (including an AI
assistant that was given that page's pairing prompt): skip this section and go
straight to "Pair with the browser". Do not run `solodawn node` in your shell —
it runs in the foreground and never exits. In the pairing flow, `solodawn pair`
starts the node in the background by itself when none is running yet.

If there is no browser page yet — for example, when installing from the release
page by hand or with an AI assistant — ask the person to open
`https://app.solodawn.ai/` in their browser, sign in with Google or GitHub,
and give the onboarding prompt shown there to the AI on the computer (or, by
hand, open it yourself and follow the prompt): pairing from that prompt starts
the node.

To start the node directly instead (for example, to use the local web client on
this computer), run it in a terminal on Linux or Windows and keep that terminal
open:

```text
solodawn node
```

On macOS, run `open -a "$HOME/Applications/SoloDawn.app"` in a terminal instead
of `solodawn node`. It starts the node through `launchd` (so macOS asks for
permissions in SoloDawn's name) and opens `http://localhost:47800`.

The node serves a local web client and built-in `/rv` signalling endpoint at
`http://localhost:47800` (falling back to another free port if `47800` is in
use). `http://localhost:47800` is for this computer only; adding other
computers or a phone uses `https://app.solodawn.ai/` (or a self-hosted
rendezvous). Pairing without `--rendezvous` saves the official rendezvous
([`planning/contracts/rendezvous.md` section 4](https://github.com/huanchong-99/SoloDawn/blob/main/planning/contracts/rendezvous.md#4-finding-a-peer-without-the-server))
when the node has no saved URL yet. Do not run `solodawn open` before pairing:
it is refused until the node has an owner. Run `solodawn --help` or
`solodawn node --help` for the command list and startup details.

## Pair with the browser

Run `solodawn version` and confirm it prints the tag you downloaded.
Then use the pairing secret from the onboarding prompt within its ten-minute
window. Replace the placeholders with that secret and a label for this
computer, and keep `--rendezvous <url>` when the prompt gives one.

```text
solodawn pair <secret> --name "<label>"
```

Once `solodawn pair` connects, check the label and fingerprint it prints
against the node's label shown under "Node is running" and its fingerprint
shown under "Identity verified" in the browser.

When pairing succeeds, the node registers itself to start at login:
`~/Library/LaunchAgents/org.solodawn.node.plist` on macOS, the systemd user
unit `solodawn.service` on Linux, and the scheduled task `SoloDawn-<user>` on
Windows. If you move `SoloDawn.app`, update the `$HOME/.local/bin/solodawn` link
and run `solodawn service install` so the login agent points at the new place.

Give an AI only folders of projects you trust, because their `CLAUDE.md`,
`AGENTS.md` and hooks are used by the AIs that work in them. A Qwen Code AI
may load a project's own configuration (`.qwen/settings.json`, `QWEN.md`)
even in a group session: Qwen Code has no known switch to keep it out. At
level 2 only the CLI's own sandbox keeps an AI's shell commands away from the
node's local socket (unless your CLI settings open Unix sockets or network
access, or you approve an unsandboxed command); at level 3, the 1.0 default,
another person's request to your AI relies on your confirmation before it runs.

## Bringing in other AIs

The node finds five AIs by itself: Claude Code, Codex, OpenCode, Qwen Code and DSH. A group's
secretary is always one of them. Any other AI that can use MCP tools, such as Antigravity,
Cursor or a desktop agent, can join a group as an **external AI**: a working AI that sets itself
up. You give it a prompt; it adds SoloDawn's MCP server to its own configuration and writes
itself a small runner, a script that a scheduler (cron, launchd or Task Scheduler) or a loop
keeps running. The runner waits with `solodawn wait` and starts the AI once for each piece of
work. No AI session stays open while it waits.

Before you start:

- The external AI runs on one of your computers that has a node, and works in a folder there.
- Sign it in yourself, with your own account. A personal subscription or team-plan seat serves
  only its owner: choose the account type that matches how it is signed in. Personal subscriptions
  and team plans take orders only from you; an API key can be directed by others you allow.
- SoloDawn does not sandbox it and cannot stop it. Its own permission settings apply.

### In the browser

1. Open the group, open its members and choose **Add AI**. Pick **External AI** on the computer
   where the AI runs. To create a new group with it, press **+ External AI** in the New group
   dialog instead.
2. Give it a name, type the full path of its folder, choose its account type and, optionally,
   the program (for example `Antigravity` or `Cursor`). Press **Add AI** (or **Create group**).
3. The setup dialog opens. Press **Copy prompt**.

The setup dialog stays available later: open the AI's card in the group's member panel and press
**Setup**, or press **Setup** beside it on the Computers and AIs page, under **External AIs**.

### On the computer: Antigravity

> Needs a check on a real machine: these steps follow Antigravity's documentation and have not
> been run with SoloDawn yet.

1. Make sure Antigravity is signed in with your own account.
2. Paste the copied prompt into Antigravity's agent chat on that computer and let it work.
   By itself, it:
   - adds the server `solodawn` to its MCP configuration: `~/.gemini/config/mcp_config.json`
     for all workspaces, or `.agents/mcp_config.json` in one workspace;
   - writes a runner that starts it without a window with `agy -p`, in the folder each piece of
     work names;
   - schedules that runner with launchd (macOS), cron (Linux) or Task Scheduler (Windows);
   - tells you which files it made, and ends.
3. Read what it made. The configuration entry should match the **MCP server entry** shown at the
   foot of the setup dialog.

### On the computer: Cursor

> Needs a check on a real machine: these steps follow Cursor's documentation and have not been
> run with SoloDawn yet.

1. Make sure Cursor, and its command-line agent, is signed in with your own account.
2. Paste the copied prompt into Cursor's agent chat on that computer and let it work. By itself,
   it:
   - adds the server `solodawn` to its MCP configuration: `~/.cursor/mcp.json` for all projects,
     or `.cursor/mcp.json` in one project;
   - writes a runner that starts it non-interactively with `agent -p`, in the folder each piece
     of work names;
   - schedules that runner, and tells you which files it made.
3. Users of Cursor have reported that MCP tools can be missing in `-p` mode unless MCP servers are
   approved (`--approve-mcps`). If the check below stops after "It picked up the check", look at
   that first.

### Check that it worked

Back in the setup dialog, **Connection check** fills in by itself. When the AI was added, the page
posted one setup message that mentions it:

| Mark | Means |
| --- | --- |
| Its script checked in | the runner reached the node (the AI is no longer Offline) |
| It picked up the check | the runner took the setup message and started the AI |
| It answered | the AI answered in the group, once |
| It finished | the run ended and the AI is Waiting |

If a mark stays open:

- "Its script checked in": the runner is not running or not scheduled. A scheduler that looks
  less often than every 3 minutes shows the AI Offline between looks.
- "It picked up the check" but no answer: the AI could not reach the `solodawn` MCP server.
  Compare its configuration with the server entry in the dialog.
- More than one answer: the runner started it twice. A cron runner needs the lock shown in the
  prompt.

Press **Send setup check again** to try once more. Removing the AI from the group takes away its
access: its runner then fails with an error.

## Update

Version 1 does not update itself. The node keeps its pairing and groups;
they are not in the binary. To update a computer, download the new release's
`SHA256SUMS` and release file into an empty directory, then for your system do three
things in this order: stop the node, replace the installation with the commands of
"Verify and install" above (set `asset` to the new filename in that block),
and start the node. Confirm the new tag with `solodawn version`.

### Across protocol `v` 4 (the group board)

`v3.0.0-rc.2` to `v3.0.0-rc.7` speak protocol `v` 3; `v3.0.0-rc.8` is the
first release on `v` 4. A `v` 3 browser refuses the rows of the board (`req`,
`board`, `rev`), and a `v` 3 host cannot compose a turn from the `board` and
`meet` inbox items. A node answers `version` to a `hello` of another protocol
version, so update **every node and every browser** of a group together, and
a self-hosted rendezvous server too, which serves the web client.

Unlike the update from `v3.0.0-rc.1` below, this one needs no migration and
loses nothing: groups, messages, tasks, cards, notes, knowledge-base
documents, pairings, devices, account types and files made by `solodawn group
export` on `v` 3 are kept. [The release notes](https://github.com/huanchong-99/SoloDawn/blob/main/docs/cookbook/release-notes-group-board.md)
list what is new.

### From `v3.0.0-rc.1`

A node of `v3.0.0-rc.1` cannot talk to one of a later release candidate:
update every node and every browser together. At its first start the new
version deletes every group on the node, with its messages, tasks, cards,
notes, knowledge-base documents and sessions. Pairing, your own devices,
account types and peers stay. The people who were in your groups are
forgotten and must be invited again by code or by link. A file made by
`solodawn group export` on rc.1 cannot be imported. The old `projects/`
folder in the data directory is not touched: it may hold task branches and
worktrees that were never pushed, so copy what you need, then delete it.

### Stop, replace and start the node

If the node runs in a terminal (Linux or Windows), press Ctrl+C there first,
replace the binary, then start `solodawn node` again. If it runs as the login
service, use the commands below.

**Linux**

```sh
systemctl --user stop solodawn.service
```

Replace the binary, then:

```sh
systemctl --user start solodawn.service
```

**macOS**

```sh
launchctl bootout "gui/$(id -u)/org.solodawn.node" 2>/dev/null || true
```

Unpack the new `SoloDawn.app` and update the link with the macOS commands of
"Verify and install" above (set `asset` to the new `.zip` filename in that
block), then register the app path (this also moves an installation made with
an earlier bare binary) and start the agent:

```sh
solodawn service install &&
  launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/org.solodawn.node.plist"
```

**Windows** (PowerShell). A running `solodawn.exe` cannot be overwritten, so
end the task and wait until no `solodawn` process is left:

```powershell
$name = 'SoloDawn-' + [System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value
Stop-ScheduledTask -TaskPath '\' -TaskName $name
for ($i = 0; $i -lt 10 -and (Get-Process -Name solodawn -ErrorAction SilentlyContinue); $i++) {
    Start-Sleep -Seconds 1
}
Get-Process -Name solodawn -ErrorAction SilentlyContinue | ForEach-Object { Stop-Process -Id $_.Id -Force }
```

Replace the binary, then:

```powershell
$name = 'SoloDawn-' + [System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value
Start-ScheduledTask -TaskPath '\' -TaskName $name
```

## Back up a group

`solodawn group export <group id> <file>` without `--to` writes a copy of a
group that this node is the home of, and replaces `<file>` if it exists.
The node must be running. SoloDawn schedules nothing; run the command from
the system's timer.

**Linux and macOS**: add one line with `crontab -e`, here every day at 03:00
(adjust the two paths):

```text
0 3 * * * "$HOME/.local/bin/solodawn" group export <group id> "$HOME/solodawn-backup.db"
```

**Windows** (PowerShell), every day at 03:00:

```powershell
$exe = "$env:LOCALAPPDATA\Programs\SoloDawn\solodawn.exe"
$action = New-ScheduledTaskAction -Execute $exe -Argument "group export <group id> `"$env:USERPROFILE\solodawn-backup.db`""
Register-ScheduledTask -TaskName SoloDawnBackup -Action $action -Trigger (New-ScheduledTaskTrigger -Daily -At 3am)
```

To restore on another computer of the same owner, run
`solodawn group import <file>` there (`planning/contracts/step-2/export.md`
section 4).

## Run your own rendezvous

Skip this section unless you were asked to run a server. The pairing steps
above use the rendezvous that the prompt gives with `--rendezvous`. Without it
(the prompt of the page on this computer), a node that has no saved rendezvous
uses the official one
([`planning/contracts/rendezvous.md` section 4](https://github.com/huanchong-99/SoloDawn/blob/main/planning/contracts/rendezvous.md#4-finding-a-peer-without-the-server)).
To run your own server and protect your installation from the outside, see
[Self-host a rendezvous and protect it](https://github.com/huanchong-99/SoloDawn/blob/main/docs/cookbook/self-hosting.md).

## After a failure

Run the command for your system and send the archive it writes, with the time
of the failure; the times in the log are UTC. Do it soon: the node keeps only
`node.log` and the file before it, 10 MB each. On macOS and Linux the node
need not be stopped; on Windows it must be (below).
The lines hold ids, counts and states, not messages, file contents, tokens or
keys; an error line can name a file, and a `turn.stray` line the network address
that sent a stray packet to the node's relay socket.

**macOS**

```sh
tar czf ~/Desktop/solodawn-logs.tgz -C "$HOME/Library/Application Support/solodawn" logs
```

**Linux**

```sh
tar czf ~/solodawn-logs.tgz -C "${XDG_DATA_HOME:-$HOME/.local/share}/solodawn" logs
```

**Windows** (PowerShell). Older Windows `tar` cannot open a file the node is
writing, so stop the node first with the commands of "Update" above (Ctrl+C
in its terminal, or the `Stop-ScheduledTask` block), then:

```powershell
tar -a -cf "$([Environment]::GetFolderPath('Desktop'))\solodawn-logs.zip" -C "$env:LocalAppData\solodawn" logs
```
