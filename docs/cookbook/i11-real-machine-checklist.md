---
description: "Real-machine acceptance checklist (I-11) for release candidate <rc> on https://app.solodawn.ai/: the two-computer test, the three-computer test, and the network, browser and CLI checks, with what to do, what to see and what to write."
kind: tutorial
---
# Real-Machine Acceptance Checklist (I-11)

## Summary

The owner runs these steps on his own computers, CLI accounts and networks against the official service at `https://app.solodawn.ai/` with release `<rc>` before version 1 is called done. Each step says what to do, what to see and what to write. CI runs everything else.

The checklist is ordered for the owner's test sequence:

- **Part 1 (steps 1 to 10): two-computer test** — one owner `P` on `P1` and `P2` at `https://app.solodawn.ai/`. Covers install and pairing from the official page's prompt, macOS permissions, **Computers** defaults and **External AIs** onboarding (including **`+ External AI`** in **New group** and the setup dialog's four **Connection check** marks), folder rules, the **Board** (**Design meeting**, **Task brief**, five written entry kinds, history, wake-ups, **Shared repository**, whole **Acceptance**, and **Archive**), shared-folder queueing, pausing/reassignment/**Stop AIs**, and terminal takeover.
- **Part 2 (steps 11 to 16): three-computer test** — adds a second person `Q` on `Q1` at `https://app.solodawn.ai/`. Covers invitations by one-time link and by 28-character **Invitation code**, **In your other groups here**, **Confirmation** cards when another person asks your AI (direct mention, **Design meeting**, **Task brief**, admin **Reassign**, cross-owner `ask`, and terminal watch), **Allow list** and **Approval delegates**, watching a terminal and relay switches, and moving or restoring a group.
- **Part 3 (steps 17 to 21): networks, browsers, logs, live CLIs, and updates** — macOS Application Firewall, logs and Windows archive, browser pairing (`#pair=` with **Trust this computer**) and per-home Web Push on desktop Chrome and Safari (phones are optional), live CLI models/hooks/questions/sign-in expiry/footprint, and node updates.

Do Part 1 first, then Part 2, in order: each step uses what the one before it made.

Words used below:

- **AI**: either a managed command-line AI tool (`claude`, `codex`, `opencode`, `qwen`) found on one of your computers with an **Account type** chosen on **Computers**, or an **External AI** (such as Antigravity, Cursor or a desktop agent) that connects itself via MCP and a small runner script from a prompt. An external AI joins as a working AI, never as the secretary.
- **Folder**: the folder on that computer that the AI works in. It is your own folder, not a copy. SoloDawn clones nothing and merges nothing; if a group uses Git across computers, set **Shared repository** in **Group info** and the AIs push and fetch branches by the project's rules.
- **Group**: the room where people and AIs talk and coordinate. Each group has **Chat** and **Board** views at the top. A group with people and no AI is an ordinary people-only chat.
- **Requirement (`REQ-n`) and the Board**: sending a request to the secretary opens `REQ-n` on **Board** and moves it through five steps — **Meeting**, **Plan**, **Work**, **Acceptance**, **Archive** — alongside six entry groups (**Blocked**, **Questions**, **Decisions**, **Claims**, **Agreements**, **Done**).
- **Task (`T-n`)**: goes through **Work**, **Review** and **Done**. The AI that does the work sends a report; another AI reviews it. A requirement with two or more tasks also ends with a whole **Acceptance** task. One folder holds one task at a time.

Do not record personal user names, host names, company network names or private paths in public places. Write `<rc>`, `<label>`, `<secret>` and `<exe>` instead.

## Prerequisites

- **Release `<rc>` and the official service.** A published GitHub pre-release `<rc>` of this repository with the six release archives (`solodawn_<rc>_darwin_<arch>.zip` containing `SoloDawn.app` on macOS, `solodawn_<rc>_linux_<arch>.tar.gz` on Linux, `solodawn_<rc>_windows_<arch>.zip` on Windows) and `SHA256SUMS` attached. Open `https://app.solodawn.ai/` in the browser; no rendezvous setup is needed. People who host their own rendezvous instead follow [self-hosting.md](self-hosting.md) (that guide is the `A8.4` run).
- **Computers.** For Part 1, two computers owned by `P`: `P1` (the home of the groups) and `P2`. For Part 2, a third computer `Q1` owned by a second person `Q` with their own browser. Across the run, cover macOS, Linux and Windows on clean user accounts (except the machine used for an update check in step 21).
- **Folders** (created before step 3, one per AI, each on the computer the AI runs on):
  - `F1`: a plain folder on `P1` with a few files and **no Git**.
  - `F2`: on `P2`, a Git project cloned from a scratch repository you own on a code host, with an `origin` remote.
  - `F3`: another plain folder on `P1`.
  - `F4`: on `P1`, a second clone of the **same** scratch Git repository as `F2` (used in step 7 for multi-computer **Shared repository** requirements and cross-computer reviews).
  Commit or set aside anything of your own in a folder you use for real: the AIs work in it at full permission.
- **Browsers** ([baseline](../decisions/implemented/architecture/2026-11-20-browser-baseline.md)): macOS Safari 17.5+ and Chrome 137+; Windows Chrome 137+ (and Edge 137+ for one look, step 19); Linux Chrome 137+; Firefox is covered by CI (decision of 2026-11-22). Optional (phone), not part of the owner's run: iOS Safari 17.5+ (a tab, and added to the Home Screen) and Android Chrome 137+.
- **AIs signed in:** `claude` and `codex`; `opencode` and `qwen` if you hold an API key; at least one external MCP agent (such as Antigravity or Cursor) for steps 3 and 4.
- **Two networks.** A home or open LAN where direct UDP and ICE-TCP (`47801`) work, and a restricted or company network (or a host firewall that blocks them) that forces the encrypted relay on port `443`.
- **The permission level.** Version 1 has no control for it; the level is 3. The checks that need level 1 or 2 are in the [last table](#sentences-with-no-real-machine-step).
- **Where to write.** Each step ends with **Write**. Collect the lines in one release verification report: a line per id, pass or fail, with the OS, browser, CLI and `<rc>` release versions. The report holds no personal accounts, tokens, machine names or paths.

## Part 1: two-computer test

Cast: `P` owns `P1` and `P2`, both paired at `https://app.solodawn.ai/`.

### 1. Install from the official page, pair two computers, macOS permissions, reboot (`A1.1`, `A1.2`, `A8.1`, `A11.1` to `A11.7`)

Run fresh on clean user accounts across macOS, Linux and Windows (`P1` and `P2` here; `Q1` repeats the same flow in step 11).

- **Do:**
  1. On a fresh browser at `https://app.solodawn.ai/`, read **Connect a computer**, press **Copy prompt** under **Prompt for your AI**, and paste it into Claude Code or Codex on `P1`. Install nothing by hand.
  2. Watch the right-hand **Connection status** panel on the browser page while the AI installs and pairs `P1`. When it finishes, run `solodawn version` and `solodawn status` on `P1` and compare the fingerprint with **Fingerprint** on the page.
  3. Open **Computers**, press **Add a computer**, press **Copy prompt**, and paste it into an AI CLI on `P2` to install and pair `P2`.
  4. Verify the installed files and login service on each OS:
     - macOS: `~/Applications/SoloDawn.app` (`codesign -dv "$(command -v solodawn)"` shows `Identifier=org.solodawn.node`), symlink `~/.local/bin/solodawn`, login agent `~/Library/LaunchAgents/org.solodawn.node.plist`.
     - Linux: `~/.local/bin/solodawn`, user unit `~/.config/systemd/user/solodawn.service`.
     - Windows: `%LOCALAPPDATA%\Programs\SoloDawn\solodawn.exe`, scheduled task `\SoloDawn-<SID>` running `conhost.exe --headless "<exe>" node`.
  5. On macOS, open **Computers** and check **Permissions on this Mac**:
     - **Local network**: press **Allow** (or **No window? Open System Settings**) and allow SoloDawn on the Mac.
     - **Incoming connections**: if the Mac firewall blocks it, press **Open System Settings** and allow `solodawn` under Network › Firewall › Options.
     - **Files**: before allowing all folders, try picking a macOS-protected folder (e.g. under Documents or Desktop) in step 3 and deny macOS's prompt once to observe the refusal; then under **Files** press **Allow all folders…** (which opens the small drag helper under System Settings › Full Disk Access), drag SoloDawn into the list (or use `+` and `~/Applications`), and press **Check again**.
  6. Log out and in again on both computers, then reboot both. Wait 30 seconds after login.
- **See:** the AI downloads the `<rc>` archive and `SHA256SUMS`, verifies the SHA-256 checksum (clearing quarantine on macOS only after it matches), installs the node and login service, and runs `solodawn pair`, printing `<label> (<fingerprint>) direct` or `relay`. The browser steps complete through **Node is running**, **Identity verified** (matching **Fingerprint**), **Direct connection established** (or **Connected through encrypted relay**), **Enrolled as your device**, and **Register the AIs on this computer** (**Found: …**). `solodawn version` is `<rc>`. On macOS, **Permissions on this Mac** updates each item as allowed (`Ready` once done), and a denied protected folder shows **macOS has not allowed SoloDawn to use this folder. Press Change, choose it again and answer macOS's question.** After re-login and reboot, both nodes run with no terminal window, `solodawn status` answers, and **Computers** shows both **Online** and **Direct** on LAN.
- **Write:** `A1.1`, `A1.2`, `A8.1` per system (`<rc>`, OS version, anything the AI had to ask); `A11.1` to `A11.7` on macOS.

### 2. Computers page: account types, defaults, and the External AIs block (`A10.2`, `A10.29` to `A10.34`)

- **Do:**
  1. Open **Computers**. Under `P1` and `P2`, check every discovered CLI (`claude`, `codex`, and `opencode` / `qwen` if installed).
  2. For each AI you will use, press **Account type** (**How does `<AI>` sign in?**) and pick **Personal subscription**, **Team plan**, or **API key**. `opencode`, `qwen` and `dsh` ask nothing: the first two read **API key** and `dsh` reads **DSH's own sign-in**. Leave one unused AI without an account type.
  3. Under one AI's **Defaults** section, press **Set defaults** (after saving, the button reads **Edit**), set **Model**, **Thinking level**, **Work share** (**Less**, **Normal**, **More**) and **Skills**, and press **Save**.
  4. Under each computer, read the **External AIs** block.
- **See:** each signed-in CLI shows **No sign-in problem seen** (not `Signed in`) and its chosen account type; the unconfigured one shows **Account type not set** and cannot be chosen when creating a group (step 3). **Defaults** saves and shows the chosen summary (**Model: …**, **Thinking: …**). **External AIs** shows the short explanation, the **Step-by-step guide** link, and **None added on this computer yet.**
- **Write:** `A10.2`, `A10.29`, `A10.30`; the list of AIs per computer, and whether the unset AI was refused in step 3.

### 3. Create group `Alpha` with `+ External AI` and pass the four setup checks (`A2.1`, `A2.8`, `A3.11`, `A10.17` to `A10.28`)

- **Do:**
  1. Open **Chats** and press **New group**. Fill **Group name** (`Alpha`), **Your name in the group**, and **Home computer** (`P1`). Look under **People** and at the unset AI under **AIs**.
  2. Before ticking any managed AI, press **`+ External AI on <P1>`** (when only one computer is connected the button reads **`+ External AI`**). Read the warning above the submit button.
  3. **New group** lists each installed CLI (**Claude Code**, **Codex**, **OpenCode**, **Qwen Code**, **DSH**) once per computer. Tick two different managed CLIs on `P1` — for example **Claude Code** with **Make Claude Code the secretary** (`F1` via **Choose** / **Choose a folder**) and **Codex** as a working AI on `P1` (`F1` or `F3`; if `P1` has only one CLI installed, add the second member of that CLI after creation via **Members** › **Add AI**) — plus one managed working AI on `P2` (type `F2` under **Another folder**). Note the **Use this computer's defaults** switch on the AI whose defaults you set in step 2.
  4. On the external AI row added in item 2, choose `F3` as its folder, fill **Name of External AI in the group**, leave **Account** on **Choose an account type** first to verify **Create group** is disabled with the reason, then pick an account type (e.g. **Personal subscription**) and fill **Program (optional)** (for example `Antigravity` or `Cursor`).
  5. Press **Create group**.
  6. When `Alpha` opens with the **External AI setup · `<name>`** dialog already on screen, read **Prompt for the AI**, **To set it up by hand: the MCP server entry**, and the four rows under **Connection check**. Press **Copy prompt**, paste it unedited into your external AI on `P1`, and watch the four rows.
  7. Once all four turn **Complete**, press **Send setup check again** once and watch a second check finish; then press **Close setup**.
  8. Open **Computers** and read **External AIs** under `P1`.
  9. Return to `Alpha`, open **Members**, and press **Add AI** (**Add an AI**): verify **External AI** is offered there too, then test a non-existent folder path and a relative path such as `project` (do not submit a real extra AI yet; cancel after seeing both refusals).
- **See:**
  - In **New group**, **People** says **Nobody else is in your groups on this computer yet.** The unset AI from step 2 is disabled with **Choose an account type on the Computers page first**.
  - With only an external AI added, the dialog shows **The secretary must be Claude Code, Codex, OpenCode, Qwen Code or DSH: tick one of them.** Until an account type is picked on the external AI, **Create group** stays disabled with **Choose an account type for `<AI>` first**.
  - On **Create group**, `Alpha` opens directly into **External AI setup · `<name>`** and posts `Setup check: answer here in one line, then finish.` All four **Connection check** rows start **Pending**:
    1. **Its script checked in**
    2. **It picked up the check**
    3. **It answered**
    4. **It finished**
  - Pressing **Copy prompt** says **Prompt copied.** With no manual edits, the external AI adds the `solodawn` stdio MCP server (`command: <exe>`, `args: ["mcp", "--member", "<member-id>"]`), writes and starts its runner script, answers the check once, and calls `solodawn done`; all four marks turn **Complete**, the member becomes **Waiting**, and no AI process stays running while idle. (Answering more than once shows **It answered more than once. The check expects one answer.**) **Send setup check again** passes a second time.
  - On **Computers**, **External AIs** under `P1` now lists `Alpha · <name> · <program>` with state **Waiting**, its folder, and a **Setup** button that reopens the setup dialog.
  - Under **Members** › **Add AI**, a non-existent folder is refused (**There is no such folder on that computer.**) and a relative path is refused (**Give the whole path of the folder, such as /Users/you/project.**). Nothing is cloned and no branch is made.
- **Write:** `A2.1`, `A2.8`, `A3.11` per CLI and version; `A10.17` to `A10.28` (self-setup) with the external AI program and version.

### 4. External AI scheduled runners (`A10.28`, [external.md](../../planning/contracts/step-3/external.md))

Run each scheduler on whichever computer in the cast (`P1`, `P2`, or `Q1` once paired in step 11) runs that operating system — `cron` on the Linux computer, `launchd` on the macOS computer, and `schtasks` on the Windows computer (run the OSes of `P1` and `P2` here, and the third OS on `Q1` in Part 2 if your three computers span all three OSes) — polling `solodawn wait --member <id> --timeout 0` once a minute.

- **Do:** For each scheduler, exercise four cases: an idle tick (exit `3`), a normal mention answered via MCP `post` followed by `solodawn done --member <id> --run <run>`, a turn longer than 65 seconds, and a failed exit (`solodawn done ... --failed "exit <code>"`).
  - **Linux (`cron` with `flock`):** `* * * * * flock -n /tmp/solodawn-<member>.lock /bin/sh /path/to/runner.sh` with absolute paths (cron's `PATH` is minimal).
  - **macOS (`launchd`):** `~/Library/LaunchAgents/solodawn.<member>.plist` with `Label`, `ProgramArguments` `["/bin/sh", "/path/to/runner.sh"]`, `StartInterval` `60`, and a `PATH`; load with `launchctl bootstrap "gui/$(id -u)" <plist>`; unload at the end with `launchctl bootout "gui/$(id -u)/solodawn.<member>"`.
  - **Windows (`schtasks`):** `runner.ps1` sets UTF-8 output, runs `solodawn.exe wait`, exits when `$LASTEXITCODE -ne 0`, parses the JSON, `Push-Location $i.folder`, and finishes with `solodawn.exe done`; register with `schtasks /Create /TN "SoloDawn <member>" /SC MINUTE /MO 1 /TR "powershell -NoProfile -ExecutionPolicy Bypass -File C:\path\to\runner.ps1"` and delete at the end with `schtasks /Delete /TN "SoloDawn <member>" /F`. Send a test mention containing non-ASCII text.
- **See:** `jq` and `<exe>` are found under the scheduler; an idle tick spawns no AI; the next minute does not overlap the long turn; the member never goes **Offline** during the run (presence holds 180 seconds); a failed exit records `turn_interrupted` (`crash`); on Windows the non-ASCII text arrives without mojibake or a BOM and `done` returns the member to **Waiting**.
- **Write:** `A10.28` per scheduler and OS.

### 5. Folder list, shared folder, one-group rule, and defaults propagation (`A2.9`, `A2.10`, `A3.12`, `A3.13`, `A10.31` to `A10.34`)

- **Do:**
  1. Press **New group**, tick the managed AI on `P1` that is in `Alpha`, press **Choose**, and look at `F1`. Type `F1` in **Another folder** and try to use it; then press **Cancel** without creating a group.
  2. In `Alpha`, press **Add AI** to add a second working AI on `P1`, press **Choose**, and select `F1` so two AIs in `Alpha` share `F1`.
  3. Temporarily rename or move `F1` on `P1`, mention the AI in `Alpha`, then move `F1` back and mention it again.
  4. On a member that shows **Follows defaults**, open **Edit profile**, change **Work share** or **Skills**, press **Save**, check the badge, then press **Restore defaults**.
  5. Open **Computers**, edit **Defaults** on that AI, read the follower count before pressing **Save**, and check the member in `Alpha`.
- **See:**
  - In item 1, `F1` reads **Taken by the group Alpha** and cannot be chosen; typing `F1` is refused (**This folder belongs to the group Alpha. Choose another one.**).
  - In item 2, `F1` reads **`<AI>` works here too** and, once chosen, **Shared with `<AI>`: the folder takes one task at a time.**
  - In item 3, the first mention ends as `turn_interrupted` naming the folder; after `F1` is restored, the next mention succeeds.
  - In item 4, saving switches the member to **Own setting in this group**, and **Restore defaults** returns it to **Follows defaults**. In item 5, **Defaults** displays **Saving also updates *n* group members that follow these** and updates the following member in `Alpha` without touching any member that has its own setting.
- **Write:** `A2.9`, `A2.10`, `A3.12`, `A3.13`, `A10.31` to `A10.34`.

### 6. The board on one computer: meeting, brief, entries, history, and wake-ups (`A5.1`, `A5.4`, `A12.1`, `A12.4`, `A12.6` to `A12.13`, `A12.16` to `A12.21`, `A12.23` to `A12.28`, `A12.44` to `A12.46`, `A12.66`, `A12.67`, `A12.69` to `A12.78`)

Use working AIs on `P1` (never the secretary) so this step exercises the board on one computer before adding **Shared repository** across two computers in step 7.

- **Do:**
  1. Look at the top of `Alpha`: switch between **Chat** and **Board**.
  2. In **Chat**, send the secretary a small request for two tasks on `P1` (for example creating `hello-a.txt` and `hello-b.txt` with one line each, each reviewed by another working AI on `P1`).
  3. On the **Design meeting** card (**Waiting for you**), review the ticked **Attendees** (1 to 4 working AIs), and press **Start the meeting**. Watch the rounds (**Round 1 of 3**, **Speaking: `<name>`**), and press **End the meeting** (or let it conclude).
  4. Send a second small request in **Chat** (`REQ-2`) while `REQ-1` is open; switch to **Board** to inspect the **Requirements** overview at the top, and on `REQ-2`'s **Design meeting** card press **No meeting, go to the plan**.
  5. When the secretary posts the **Task brief** for `REQ-1`, read **Goal**, **Acceptance**, **Agreements**, and **Split** (`after T-n`, `reviewed by <name>`, and the **Acceptance** badge on a multi-task brief). Press **Change it**, enter a small tweak under **What to change**, and press **Send changes**. On the revised brief, press **Confirm & start**.
  6. Look at **Chat** and then switch to **Board** (or press **Open board** on a task row).
  7. On **Board**, press **Write on the board** and test all five kinds (note: entry IDs are shown as `E-n`, and open issue `F-3` in [issues.md](../../issues.md) means a new group may start above `E-1` and skip numbers):
     - **Claim**: fill **What** (a module or path) and press **Write**; write or have an AI write a second overlapping claim to observe the collision state.
     - **Agreement**: write one as a person (and inspect any agreement written by an AI).
     - **Blocked**: select an open task or entry under **Waiting on** and press **Write**; let that target settle.
     - **Question**: choose an AI (or the secretary) under **Ask whom** and press **Write**; then write an **Agreement** or **Decision** that references that question.
     - **Decision**: write one and press **Write**.
  8. Open the entry menu (**Actions on `E-n`**) on entries of `REQ-1` and test: **Edit** › **Save**; **History** (**History of `E-n`**) › **Restore this version**; **Approve** (on an AI-written entry); **Veto** (**Veto `E-n`**, enter **Reason (optional)** › **Veto**); **Add to project memory**; and **Close**.
  9. Click the wake-up counter (`<n> wake-ups`) on `REQ-1` to open **Wake-ups of `REQ-1`**, read **Meeting**, **Work**, **Sum**, **Total**, and press **Change the reminder** to adjust **Remind at (0 for none)** › **Save**; also open **Actions on `REQ-1`** (`⋯`) and check **Rename**, **Remind at**, and **Archive** (leave `REQ-1` unarchived until done, or archive `REQ-2` here).
- **See:**
  - **Board** opens beside **Chat** with `{n} needs you` when a meeting, brief, or card awaits you. There is no task strip above **Chat**: each task in **Chat** is a single line with **Open board**.
  - Each requirement shows the five-step stage track: **Meeting**, **Plan**, **Work**, **Acceptance**, **Archive**. On `REQ-1`, **Start the meeting** runs up to 3 rounds with AIs reading code and changing nothing, ending with **`<n>` rounds · the plan follows**. On `REQ-2`, **No meeting, go to the plan** marks the card **Not held** and leaves the **Meeting** step on the stage track hollow (**Meeting · not held** under the segment on wide screens). While both are open, **Requirements** appears at the top of **Board**.
  - Revising the brief marks the first brief **Superseded**; confirming folds the plan on **Board** to **`Plan · confirmed by <who> · …`**.
  - The six entry groups appear on **Board**: **Blocked**, **Questions**, **Decisions**, **Claims**, **Agreements**, **Done** (plus folded **Closed (*n*)**, and **General** for any task outside a requirement).
  - Overlapping **Claim** shows **Waiting · `<who>` has it**. Person-written or approved **Agreement** / **Decision** shows **Approved by `<who>`**; AI-written shows **By `<who>` · no person yet** until approved. **Blocked** closes automatically and wakes its author when what it waits on settles. **Question** moves to **Closed (*n*)** when an **Agreement** or **Decision** references it.
  - **History of `E-n`** shows a word diff (`added` / `removed`) and **Restore this version** restores the earlier text as a new version. **Veto** marks the entry **Vetoed by `<who>`**. **Add to project memory** says **Added to project memory** and adds a `REQ-1: …` note in **Group info** › **Project memory**.
  - **Wake-ups of `REQ-1`** breaks counts down by AI across **Meeting**, **Work**, **Sum**, and **Total**, and shows **Remind at `<cap>`**.
  - Tasks pass review (`Done · <score>`) and no `solodawn/…` branch or worktree is created by SoloDawn.
- **Write:** `A5.1`, `A5.4` (if a review sent a task back; otherwise note none occurred and CI covers it), `A12.1`, `A12.4`, `A12.6` to `A12.13`, `A12.16` to `A12.21`, `A12.23` to `A12.28`, `A12.44` to `A12.46`, `A12.66`, `A12.67`, `A12.69` to `A12.78`.

### 7. Shared repository across two computers, whole acceptance, rework, and archive (`A5.21`, `A10.5` to `A10.7`, `A12.2`, `A12.29`, `A12.31` to `A12.36`, `A12.47`, `A12.48`, `A12.63` to `A12.65`, `A12.68`)

- **Do:**
  1. In `Alpha`, press **Add AI** to add a working AI on `P1` with folder `F4` (the second clone of the scratch Git repository in `F2` on `P2`).
  2. Before setting **Shared repository**, ask the secretary for a requirement whose tasks or reviews span `P1` (`F4`) and `P2` (`F2`).
  3. Open **Group info** (via **People and details** › **Group info**):
     - Under **Group details**, see **Shared repository** is **Not set**; press **Change shared repository**, enter the scratch repository URL, and **Save**.
     - Under **Style presets**, press **New preset**, create one preset, and save.
     - Under **Knowledge base**, press **New document**, create one document, save, and test **Search**.
  4. Now ask the secretary for a 2-task requirement across `F4` (`P1`) and `F2` (`P2`) referencing the new style preset, with cross-computer review (`P1` reviews `P2` and vice versa) and an **Acceptance** task. Confirm the brief (**Confirm & start**).
  5. Watch both tasks work, push branches, submit reports, and pass review, then watch the **Acceptance** task run automatically. (If you want to exercise whole-acceptance failure and rework live, intentionally leave one criterion unmet in the first attempt so acceptance scores below pass, then let the secretary's rework task and second acceptance pass finish.)
  6. Once accepted, ask the secretary to archive the requirement (keeping one chosen board entry in project memory), or press **Actions on `REQ-n`** › **Archive**. Expand **Archived (*n*)** at the bottom of **Board**, and inspect **Group info** › **Project memory**.
  7. Separately, in a new group `Epsilon` with **no** **Shared repository** (home `P1`), add a secretary (any managed AI) and a working AI on `P1` with `F1`, and a working AI on `P2` with a plain folder, and ask the secretary for a single task reviewed by the AI on the other computer, with no requirement (a brief without a requirement makes tasks without one, `A12.27`), to check `A5.21`'s no-remote behavior.
- **See:**
  - In item 2, a requirement that puts assignees or reviewers on more than one computer while **Shared repository** is **Not set** is refused (`conflict`).
  - In item 3, the preset and knowledge-base document save and **Search** finds the document; the confirmed brief expands the named **Style preset**.
  - In item 4–5, because **Shared repository** is set, each task submission includes `branch` and a 7–40 hex `commit` (shown on its **Done** line on **Board**). Reviewers fetch the branch from the remote and score without altering their own working tree. Once both tasks pass, the **Acceptance** task (which showed **waits for the other tasks**) runs, checks the branches together against every criterion, and ends as **`REQ-n` accepted** (stage **Accepted**). On a failed acceptance (`not passed, <score> of <pass>`), the secretary adds **`Rework of T-n`** and a new **Acceptance** task (stopping after a third failure). SoloDawn merges nothing itself.
  - In item 6, archiving moves `REQ-n` into folded **Archived (*n*)** where its entries stay readable (read-only), and kept entries appear as `REQ-n: …` notes in **Project memory**.
  - In item 7 (`Epsilon`: plain folders, no **Shared repository**, no requirement), the reviewer reports it cannot see the work and asks the assignee instead of scoring what it has not read ([issues.md](../../issues.md)).
- **Write:** `A5.21` (shared-repo case in `Alpha`, no-remote case in `Epsilon`), `A10.5` to `A10.7`, `A12.2`, `A12.29`, `A12.31` to `A12.36`, `A12.47`, `A12.48`, `A12.63` to `A12.65`, `A12.68`.

### 8. A second task waits for its folder (`A5.20`, `A5.24`)

- **Do:**
  1. Ask the secretary for two independent tasks for the AIs sharing `F1` on `P1` (or two tasks for the same AI in `F1`), plus a third task for the AI in `F2` on `P2`, and confirm the brief.
  2. Inspect the second `F1` task while the first is working, and check the `F2` task at the same time.
  3. Let the first `F1` task finish and pass review.
- **See:** the second `F1` task shows **Queued** and **Waits for its folder, which `T-n` is using.** (on **Board**: **waits for the folder: `T-n`**); no AI starts it while the first turn is still running. When the first task completes, the second starts on its own in `F1` (with three tasks, only one releases at a time). The `F2` task starts at once.
- **Write:** `A5.20`; for `A5.24`, whether the second task waited until the first AI's turn ended.

### 9. Pause, reassign, and Stop AIs (`A4.7`, `A4.8`, `A5.23`, `A12.72`)

- **Do:**
  1. Start a task that takes a minute or two. While it is **In progress**, open its menu (**Actions on `T-n`** on **Chat** or **Board**) and press **Pause**. Read the hold line on both **Chat** and **Board**, then press **Resume**.
  2. Ask the secretary in **Chat** to pause the task, read who is named, then resume it.
  3. Open **Actions on `T-n`**, press **Reassign**, pick an AI in another folder under **Who does it**, read the warning, and confirm. Inspect the old AI's folder.
  4. Press **Stop AIs** in the group header, then under **Pause this group** press **Pause**. Check both **Chat** and **Board**, then press **Resume**.
  5. Press **Stop AIs** again and under **Take all my AIs offline** press **Take offline** (and also check **All AIs on this computer** on **Computers**); verify AIs show offline and then press **Bring back online**.
- **See:**
  - After item 1, the task shows **`<your name>` paused the task. Its AIs stay stopped until it is resumed.** (on **Board**: **`paused by "<your name>"`**). After item 2, it names the secretary.
  - In item 3, the dialog warns **`<AI>` stops here. What it changed stays in its folder.**; the task moves to the new AI's folder and whatever the old AI changed stays untouched in the old folder ([issues.md](../../issues.md)).
  - In item 4, **You paused this group** and the **Resume** button appear on both **Chat** and **Board** while every AI in the group stays stopped. In item 5, **Your AIs on `<names>` are offline. Messages to them wait.** appears across groups and **Bring back online** restores them.
- **Write:** `A4.7`, `A4.8`, `A5.23`, `A12.72`, and what remained in the old folder.

### 10. Take over an AI (`A7.1`, `A7.2`, `A7.3`, `A7.7`, `A7.8`)

Use real `claude` and `codex` members on the home LAN (direct). Relay and watching are step 15.

- **Do:**
  1. On a Claude Code AI that has an active task, press **Open terminal** (from **Members** or **Actions on `T-n`**). Ask it to edit a file in its folder, resize the window, then press **Hand back**. Mention the AI in the task thread afterwards.
  2. Repeat with Codex. On Windows, exit the CLI inside the terminal and watch the last output lines.
  3. Open a terminal on an AI that has **no** task.
  4. While a terminal is open, mention that AI from another browser tab.
  5. Open the secretary's terminal and ask it to edit a project file.
- **See:** the terminal opens in the AI's folder showing **Owner is driving**, notes that changes stay in its folder and that on hand-back the AI posts its own account, resizes cleanly, and ends with **Handed back**. The AI posts its **Hand-back** summary and remembers the takeover in the thread. With no task, it opens the group session and posts in the main line without creating a task card. Mentions sent during takeover queue and deliver in order after hand-back. For the secretary, record whether a file changed: its session runs at level 3 and relies on its instructions ([issues.md](../../issues.md), "Group and review sessions default to permission level 3").
- **Write:** `A7.1`, `A7.2`, `A7.3`, `A7.7`, `A7.8` (changed or not).

## Part 2: three-computer test

Cast: `P` owns `P1` (the group home) and `P2`; `Q` owns `Q1` with their own browser, both on `https://app.solodawn.ai/`.

### 11. Invite `Q` by one-time link (`A9.1`, `A9.2`)

- **Do:**
  1. On `Q1`, `Q` installs and pairs `Q1` from `https://app.solodawn.ai/` using step 1.
  2. In `Alpha`, `P` opens **Members**, presses **Invite** (**Invite a person**), presses **Create link**, and presses **Copy link**.
  3. `Q` opens the link in `Q`'s browser, enters **Your name in this group**, and presses **Join group**.
  4. On `Q`'s browser, open **Members** in `Alpha` and inspect `P`'s external AI from step 3.
  5. Open the same link a second time; create another link, let its 10-minute timer expire, and open it.
- **See:** `Q` joins `Alpha` as a member and both browsers show the group and its history with no reload. `Q` sees the same `External AI · <program>` on `P`'s external AI member card as every member does; only `P` can change it. A used or expired link is refused (**This invitation is no longer open: it has expired, has been used or is for another group. Ask for a new link.**).
- **Write:** `A9.1`, `A9.2`.

### 12. Invite by 28-character invitation code (`A9.47` to `A9.52`, `A9.54`)

Every computer must run `<rc>`. Because joining a group requires the joiner to have their own paired computer (**Connect a computer before joining. Then return to this invitation.**), the offline-home and post-**Leave** joins below reuse `Q` on `Q1` after `P` removes `Q` / `Q` leaves (the default: no extra computer is needed). A second guest `R` with their own node `R1` is only needed if you want two guests at once.

- **Do:**
  1. `P` opens **Chats**, presses **New group**, names it `Delta`, ticks **Also make an invitation code**, and presses **Create group**. Read the code before pressing **Open the group**.
  2. `Q` opens **Chats** and presses **Join a group**. First type the code with the letter `O` in place of its first character and press **Join group**. Then paste the real code in lower case, with spaces and no hyphens, fill **Your name in this group**, and press **Join group**.
  3. Open **Invite** in `Delta`: inspect **Invitation code** (showing the code and **Valid until …**). Press **Create link** while the code is open, and have `Q` enter `Delta`'s code a second time to verify duplicate handling.
  4. Press **New code**, confirm **New code** under **The current code stops working at once.**, and try the first code on a browser. Press **Turn off** and try the second code. Create a new code (**Create code**).
  5. Press **Remove** on `Q` (read the confirmation line about open codes), confirm, reopen **Invite**, and try the old code. Create a new code; stop `P1`'s node (`install.md`, "Update"); have `Q` (or `R`) enter the new code and press **Join group**; wait 1 minute, then restart `P1` within 10 minutes. Also enter a code with one character changed on another browser and leave it waiting.
  6. Once `Q` (or `R`) is back in `Delta`, have them press **Leave** (**Confirm leaving**), then verify the open code still works.
  7. Create a code with **Valid for** set to **1 hour**; after an hour, try entering it.
- **See:**
  - In item 1, the code has **28 characters in seven groups of four** (never `I`, `L`, `O` or `U`) and appears before the dialog closes.
  - In item 2, the `O` variant is refused on the page (**This is not an invitation code: a code has 28 characters and never the letters I, L, O or U.**) without sending anything; the lower-case space-separated paste joins `Delta` with history and no reload, posting `<name> joined, invited by <your name>.`
  - In item 3, one-time links work while a code is open, and `Q` re-entering the code opens `Delta` with no duplicate row.
  - In item 4, the replaced code and turned-off code get no answer (the joiner stays on **Looking for the group's home…**).
  - In item 5, the removal dialog says **If the group has an invitation code open, it is ended as well.** and ends the code. While `P1` is stopped, the join page shows **Looking for the group's home…** and completes automatically once `P1` restarts; the single-character typo keeps waiting and never gets an answer.
  - In item 6, **Leave** does **not** end the open code. In item 7, the expired 1-hour code gets no answer.
- **Write:** `A9.47` to `A9.52`, `A9.54` (note whether reused `Q1` or a second guest node `R1` was used).

### 13. People you already know, and a people-only group (`A9.22`, `A9.46`)

- **Do:**
  1. `P` presses **New group**, names it `Beta` with home `P1`, sees `Q` listed under **People** and ticked, ticks one AI with folder `F3`, and presses **Create group**.
  2. `P` creates a third group `Gamma` with no people ticked and no AI, opens **Invite**, looks under **In your other groups here**, and presses **Add** next to `Q`. Try adding `Q` (or the same name) a second time.
  3. Post in `Gamma`'s main line as `P`; read it as `Q` (`A9.22`).
  4. In `Beta`, have `Q` press **Add AI** to add an AI from `Q1` with its own folder on `Q1`.
- **See:** `Q`'s browser shows `Beta` and then `Gamma` at once with no link and no reload. Anyone not in another group of `P`'s on `P1` is not listed (they must be invited by code or link). Adding someone already in the group or reusing a name says **Already in the group, or the name is taken.** `Gamma` works as a people-only group with no AI. `Q`'s AI joins `Beta` from `Q`'s browser with its folder on `Q1`.
- **Write:** `A9.22`, `A9.46`.

### 14. Confirmation cards when another person asks your AI, allow lists, delegates, and roles (`A9.3` to `A9.5`, `A9.8` to `A9.19`, `A9.39`, `A9.43`, `A9.44`, `A12.25`, `A12.30`, `A12.61`)

Use real CLIs in `Alpha`. `Q` owns `Q1` and configures two AIs on it: `Q-personal` (**Personal subscription** or **Team plan**) and `Q-api` (**API key**, on a second CLI).

- **Do:**
  1. `P` presses **Make admin** on `Q`; `Q` edits a group setting in **Group info**. `P` presses **Make member** on `Q`; `Q` tries editing again (`A9.3`).
  2. `Q` opens **Members** in `Alpha` and presses **Add AI** for `Q-personal` and `Q-api`, each with a folder on `Q1` (`A9.5`).
  3. **Direct mention (`A9.8`, `A9.9`):** `P` mentions `Q-personal`, then `Q` mentions `Q-personal`. `Q` presses **Deny** on one confirmation card from `P`, ignores another, and presses **Confirm** on a third (also try confirming from a second paired browser of `Q`). Then `P` mentions `Q-api`.
  4. **Design meeting (`A12.25`):** `P` sends a request to the secretary, ticks `Q-personal` (or unallowed `Q-api`) in the **Design meeting** card, and presses **Start the meeting**. Watch the **Confirmation** card appear for `Q` before the meeting starts; confirm or deny it.
  5. **Task brief (`A9.11`, `A9.13`, `A12.30`):** `P` confirms a brief that assigns `Q-personal` one task and the review of another. Then `P` cancels the task and confirms a fresh brief naming `Q-personal`.
  6. **Cross-owner `ask` call (`A9.18`):** Have `P`'s AI on `P2` call `Q-personal` via its `ask` tool; `Q` presses **Deny** once and **Confirm** on a second call; repeat against `Q-api`.
  7. **Allow list (`A9.14`):** `Q` presses **Edit access** on `Q-api`, adds `P` under **Allow list**, and presses **Save access**. `P` mentions `Q-api`, includes it in a meeting, and confirms a brief for it. Then `Q` removes `P` from **Allow list** and `P` mentions `Q-api` again. Repeat **Edit access** on `Q-personal` to check its note.
  8. **Approval delegates (`A9.19`):** `Q` adds `P` under **Approval delegates** of `Q-api` and saves; trigger an **Approval** card on `Q-api` and have `P` press **Approve**. Then `Q` removes `P` and `P` tries answering an older card.
  9. **Admin reassign (`A9.43`):** `P` makes `Q` admin and confirms a brief naming `Q`'s AIs; `Q` presses **Reassign** on a task to move it to `P`'s AI on `P2`.
  10. **Secretary & warning (`A9.39`, `A9.44`):** In **Group info**, press **Change secretary** and switch to `Q-personal` (read the warning with 2 people vs a 1-person group), then switch to `Q-api` and ask it for a brief.
  11. **Board authority (`A12.61`):** On **Board**, write a **Question** or **Agreement** as `P` directed to `Q-personal` and confirm `Q-personal` treats it as information rather than an unconfirmed instruction.
  12. **Removal while busy (`A9.4`):** `P` presses **Remove** on `Q` while one of `Q`'s AIs holds an unfinished task, then again once the task is done.
- **See:**
  - Admin `Q` can edit settings and invite; as member `Q` is refused.
  - Every cross-owner request to an unallowed AI posts a **Confirmation** card (**Needs you** for its owner, **Waiting for `<who>`** for the requester, buttons **Confirm** and **Deny**) with the matching text:
    - Direct mention or **Design meeting** attendance: **Let `<AI>` act on the request from `<P>`.**
    - **Task brief** role or admin **Reassign**: **Let `<AI>` take part in `T-n` “`<title>`”.** (and the reassign dialog notes **`<P>` is asked first: `<AI>` is theirs.**)
    - Cross-owner `ask` call: **Let `<AI>` answer the call from `<AI>`.**
  - Nothing runs before the AI's owner confirms; **Deny** or silence runs nothing and updates the card for `P`.
  - Adding `P` to `Q-api`'s **Allow list** skips confirmation cards; removing `P` brings them back. On `Q-personal` (or a **Team plan** AI), **Edit access** states **The allow list is saved but has no effect on a personal or team-plan account.**
  - As **Approval delegate**, `P`'s **Approve** runs the command; after removal, `P` is refused.
  - Under **Secretary**, the warning appears only with two or more people and a personal-subscription or team-plan secretary.
  - **Remove** is refused while `Q`'s AI holds an unfinished task (**A person cannot leave or be removed while one of their AIs is assigned to an unfinished task.**) and succeeds once the task finishes, removing `Alpha` from `Q`'s **Chats**.
- **Write:** `A9.3` to `A9.5`, `A9.8`, `A9.9`, `A9.11`, `A9.13`, `A9.14`, `A9.18`, `A9.19`, `A9.39`, `A9.43`, `A9.44`, `A12.25`, `A12.30`, `A12.61`.

### 15. Watching a terminal and switching to the relay (`A7.5`, `A7.9`, `A9.20`, `A9.21`)

Use real `claude` and `codex` members. `O` is `P`'s browser (owner); `W` is `Q`'s browser (teammate in `Alpha` or `Beta`).

- **Do:**
  1. **Home network (direct):** While `O` has a terminal open, `W` presses **Ask to watch**. On `O`'s terminal page, read the **Confirmation** card (**Let `<Q>` watch `<AI>`’s terminal.**) and press **Confirm**. Once `W` is watching, test typing and resizing from `W`, then press **Stop watching** on `O`. Repeat once and end with **Hand back** (`A9.20`).
  2. **Restricted network (relay):** Put `O` or the AI's node behind the restricted/company network. Inspect **Computers**, send chat and answer a card, and look at **Open terminal** and **Watch**.
  3. **Mid-session switch:** Open a terminal and a watch on the home network, then switch to the restricted network mid-session (repeat on Windows, `A7.5`, `A7.9`, `A9.21`).
- **See:** `W` receives no output before consent, sees **Watching · receive only**, cannot type or resize, and loses the stream on **Stop watching** and on **Hand back**. On relay, chat, board and cards keep working, **Computers** shows **Relayed · limited**, **Open terminal** shows **Direct link only** (**Direct connection required**), and **Watch** shows **Watching requires a direct connection**. After switching mid-session, the terminal shows **Handed back · switched to relay** if the same connection migrated to relay, or plain **Handed back** if the drop forced a reconnect (record which); `W` sees **Watching ended**, and control messages continue with no re-pairing.
- **Write:** `A7.5`, `A7.9`, `A9.20`, `A9.21`; on failure, attach `ice.pair`, `ice.state`, `ctl.open`, and `conn.close` log lines plus `chrome://webrtc-internals`.

### 16. Moving and restoring a group (`A9.27`, `A9.28`, [export.md](../../planning/contracts/step-2/export.md))

Group `G1` is `Alpha` (`P1` is home, `P2` is `P`'s second computer, `Q` has joined with `Q1`). `G2` is a second scratch group hosted on `P1`.

- **Do:**
  1. Create `G2` on `P1`, add `Q`, and post a message.
  2. Back up `G2` on `P1` following `install.md` ("Back up a group"): `crontab` with `* * * * *` on macOS/Linux, or `Register-ScheduledTask` + `Start-ScheduledTask -TaskName SoloDawnBackup` on Windows. Wait for the backup file, then remove the backup schedule immediately.
  3. **Move `G1` (`A9.27`):** In `G1`'s **Group info**, open **Move group** › **Export and import**. On `P1`, run `solodawn group export <group id> <file> --to <P2 device id>` as shown (confirm `P1` stops being home immediately). Copy the file to `P2` and run `solodawn group import <file>`. Also try running the import on `Q1` and exporting `G1` from `P1` again.
  4. **Restore `G2` (`A9.28`):** Post one more message in `G2`, then stop `P1`'s node (`install.md`, "Update") and keep `P1` stopped until item 6. Copy the backup file to `P2` and run `solodawn group import <backup file>`.
  5. Invite `Q` to `G2` on `P2` (by link or code) and have `Q` join.
  6. Restart `P1`'s node. (From now on `P1`'s old copy and `P2`'s copy both exist; version 1 has no delete-group command, so treat `G2` as a spent scratch group; see [issues.md](../../issues.md), "Two homes that both hold a group".)
- **See:** after item 3, both browsers and `Q1` follow `P2` automatically with no reload; the next task/requirement in `G1` takes the next number; `Q1`'s import and `P1`'s second export fail; **Move group** commands appear to `P` only; AI folders stay on their own computers. After item 4, `P2` hosts `G2` up to the backup (without the last message). After item 5, `Q` is listed once under **People** and follows `P2`.
- **Write:** `A9.27`, `A9.28`.

## Part 3: networks, browsers, logs, live CLIs, and updates

### 17. macOS Application Firewall (`A1.3`, `A11.2`, `install.md`)

Run on macOS with Firewall enabled (System Settings › Network › Firewall) while the node runs as the login service.

- **Do:** Under System Settings › Network › Firewall › Options, remove `solodawn` and any `*.test` Go test binary if listed. Restart the node: `launchctl bootout "gui/$(id -u)/org.solodawn.node"`, then `launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/org.solodawn.node.plist"`.
  - **Pass 1:** When macOS asks whether to accept incoming connections, deny. Open `https://app.solodawn.ai/` from another computer on the LAN, read **Computers** (including **Permissions on this Mac** › **Incoming connections**), and run `solodawn status`.
  - **Pass 2:** Allow `solodawn` in Firewall Options (via **Open System Settings** or directly) and reload the browser page (record which browser).
- **See:** macOS prompts for `solodawn` by name (`Identifier=org.solodawn.node`). Pass 1: signalling succeeds via **Relayed · limited** (`relay`) and **Incoming connections** flags the block. Pass 2: after reload, the link is **Direct** (`direct`) and **Incoming connections** turns ready.
- **Write:** `A1.3`, `A11.2`, and the firewall note (times of both passes and browser).

### 18. Logs and the Windows archive ([diagnostics.md](../../planning/contracts/diagnostics.md), `install.md`)

- **Do:**
  1. Locate the log folder: macOS `~/Library/Application Support/solodawn/logs`; Linux `${XDG_DATA_HOME:-$HOME/.local/share}/solodawn/logs`; Windows `%LocalAppData%\solodawn\logs`.
  2. On macOS and Linux with the node running, run the failure archive command from `install.md` ("After a failure").
  3. On Windows, run the archive command once with the node **running** and record whether it succeeds, then stop the node (`install.md`, "Update") and run it again.
  4. Write `debug` into `logs/level`, restart the node, inspect the start line, then delete `logs/level`.
- **See:** each archive command exits `0` and contains `node.log` (and `node.log.1` after 10 MiB): UTF-8, UTC microsecond timestamps, `node=<8 characters>` per line, and no message text, file content, token, or key. After item 4, the first line is `node.start` with `level=debug`.
- **Write:** archive result per OS, including whether the running-node Windows archive passed or failed (with any error text).

### 19. Browser pairing (`#pair=`), Trust this computer, and Web Push (`A1.12`, `A8.3`, `A8.5`, `A9.40`, `A9.41`)

Pair each node OS with the browsers in the table:

Required pairs:

| Node OS | Browsers |
| --- | --- |
| macOS | macOS Safari and Chrome |
| Windows | Windows Chrome; macOS Safari |
| Linux | Linux Chrome |

Optional (phone), not part of the owner's run: iOS Safari (a tab, and added to the Home Screen) and Android Chrome against any node OS. Run them only if you choose to; skip every phone line below otherwise.

- **Do:**
  1. On a paired browser, open **Computers** and press **Add a browser** (**Add a browser or phone**). Choose the computer and press **Create pairing link** (or run `solodawn pair-browser`). Copy the **One-time pairing link** (`https://app.solodawn.ai/#pair=<secret>`) and note the **Computer fingerprint**.
  2. Open the link in the target browser (or, optionally, a phone). Read **Confirm this is your computer**, verify the computer name and fingerprint match the dialog, and press **Trust this computer**. Check **This browser** and **Browsers and phones** on **Computers**, check `solodawn status`, and reload to verify it signs in with its stored key.
  3. On Windows, also open the page once in Edge and confirm it loads and signs in.
  4. Open a second tab of the same browser and press **Use here** (`A1.12`).
  5. **One-person group (`A9.40`, `A9.41`):** in a group with only you, run a board brief, task, and review in **Light** and **Dark** themes and in **English** and **简体中文** (**Settings**), and verify live messages appear in both paired browsers with no reload.
  6. **Web Push (`A8.3`):** on desktop Chrome and desktop Safari (optionally also Android Chrome and iOS Safari added to the Home Screen), open **Settings** › **Notifications**, enable **Browser notifications**, and check all seven **Notify me when** items (**I am @mentioned**, **A decision is needed**, **An approval is needed**, **A brief awaits confirmation**, **Someone wants to use my AI**, **A task is done**, **Design meeting**). Close the page, leave the node running, trigger a mention (and a **Design meeting** or **Task brief**), read the notification, and tap it. On a browser connected to **two homes** (for example `P1` and `Q1` via `Alpha` and a group hosted on `Q1`), trigger a closed-page notification from each home to verify per-home push subscriptions do not overwrite one another.
- **See:** no upgrade notice on supported browsers; `#pair=` stops at **Confirm this is your computer** until **Trust this computer** is pressed; the second tab shows **SoloDawn is open in another tab.** and **Use here** moves the connection; no `confirm` card appears in the one-person group; no layout break in either theme or language. Closed-page notifications show `<group> · Mention` (or `Approval`, `Decision`, `Task brief`, `Request for your AI`, `Task done`, `Design meeting`, `Task stopped`, `Sign-in no longer valid`) with only who and the one-line title (never message body or commands), tapping opens the item, and both homes push independently to the same browser.
- **Write:** `A8.5` per required node/browser pair (OS, browser and version; phone pairs only if run); `A1.12`; `A8.3` per desktop browser (including the two-home push check; phones only if run); `A9.40`; `A9.41` per pair.

### 20. Live CLI models, repository hooks, questions, sign-in expiry, and footprint (`A1.4`, `A3.1`, `A3.4`, `A3.6`, `A3.8`, `A4.1`, `A4.11`, `A8.6`, `A10.4`, `A10.13` to `A10.16`)

- **Do:**
  1. **Models (`A10.13` to `A10.16`):** Check each CLI's real models (`claude`, `codex`, `opencode models --verbose`; `qwen` uses free-text fields). In **Add AI** and **Edit profile**, compare **Model**, **Thinking level**, **Work share**, and **Fast mode**. Run two members of one CLI on one computer with different **Model** and **Thinking level** and check the CLI's own session records (`A10.15`). Press **Refresh the models** and restart the node (`A10.14`, `A10.16`). Set an invalid model name (such as `invalid-model-check`), mention the member, then restore a valid model.
  2. **OpenCode and Qwen Code (`A3.1`, `A3.4`, `A3.6`, if you have API keys):** Two mentions (second remembers, one process), 15-minute idle then resume, and kill mid-turn then recover on the next mention. (No terminal takeover for either.)
  3. **Sign-in expiry:** Sign out of `claude` (then `codex`), mention that member, inspect the thread and **Computers**, then sign in again and press **Done — check**.
  4. **Repository hooks (`A3.8`, `A10.4`):** In `F2`, add a hook that writes a marker file. Run one group mention, one task turn, and one review turn per real CLI. For Qwen Code, record all four cells (group/task × unapproved/approved hook) and whether `QWEN.md` loaded ([issues.md](../../issues.md), "A Qwen Code group session may load the repository's configuration").
  5. **Questions (`A4.1`, `A4.11`):** Ask Claude Code to use `AskUserQuestion` and verify a **Your call** (`decision`) card reaches the browser and **Send answer** reaches the CLI. For Codex with `-c features.default_mode_request_user_input=true`, check whether it sends `item/tool/requestUserInput` or asks via `request_decision` ([drivers.md](../../planning/contracts/drivers.md) 1.2).
  6. **Direct link without rendezvous (`A1.4`) and footprint (`A8.6`):** With an open **Direct** connection on LAN answering `host.info`, block `app.solodawn.ai` for 10 minutes on both the node's computer and the browser's computer (host firewall or `/etc/hosts`; this is a stand-in for stopping the rendezvous, which applies only to a self-hosted rendezvous), keep the direct connection open, wait, confirm `host.info` still answers, then remove the block (and any `/etc/hosts` line). Record CLI versions, node binary size (target ≤ 30 MB), idle node memory (target ≤ 40 MB), and peak memory per open CLI session.
- **See:** pickers match each CLI; **Refresh the models** preserves **Work share**, **Skills**, **Model**, and **Thinking level** (removed models show **Not listed**); each member runs its chosen model; the invalid model ends as `turn_interrupted` (`crash`) without replacing the session; sign-in expiry posts **`<AI>`'s sign-in is no longer valid.** in the thread, marks the AI **No working sign-in or API key** on **Computers** (**Limited · sign-in expired** in **Members**), and clears after **Done — check**. Hooks fire in task and review sessions and not in group sessions for Claude Code and Codex. The direct connection survives 10 minutes without the rendezvous.
- **Write:** `A10.13` to `A10.16` per CLI and version; `A3.1`, `A3.4`, `A3.6`, `A3.8`, `A10.4`; `A4.1`, `A4.11`; `A1.4`; `A8.6`; and sanitized sign-in failure captures if any differed.

### 21. Updating a node (`A8.7`, `install.md`)

- **Do:**
  1. **Protocol `v` 4 in-place update (`v3.0.0-rc.8` or later to `<rc>`):** On a computer running an earlier `v` 4 release with at least one group, board entries, project memory, pairings, and defaults, follow "Update" in [install.md](../../install.md): download `<rc>` and `SHA256SUMS`, verify the digest, stop the node, replace the app/binary (on macOS: unpack `SoloDawn.app` into `~/Applications`, refresh `~/.local/bin/solodawn`, run `solodawn service install`, and bootstrap the LaunchAgent), start it again, run `solodawn version`, and reload the browser. Repeat once while running `solodawn node` in a terminal (stop with Ctrl+C before replacing).
  2. **Clean-break check from `v3.0.0-rc.1` (`A8.7`, conditional: not part of this two- and three-computer run; do it only if an `rc.1` node exists):** Before updating, note **Computers** (pairings and account types) and export one group with `solodawn group export <group id> <file>`. Update only `P1` to `<rc>` while a second node stays on `rc.1`; reload **Computers** and **Chats**; run `solodawn group import <file>` with the `rc.1` export; then update the second node.
- **See:**
  - In item 1, `solodawn version` is `<rc>`, the node is **Online**, and existing groups, messages, board entries, tasks, project memory, knowledge-base documents, pairings, devices, account types, and defaults remain intact. On Windows, the binary replaces cleanly after the stop block. (On macOS, note macOS may ask **Permissions on this Mac** again after an update.)
  - In item 2 (`A8.7`), pairings and account types stay, old `rc.1` groups are gone, the old `projects/` folder is left untouched, `solodawn group import` refuses the `rc.1` file in one line, the un-updated `rc.1` node gets `version` until updated, and both nodes work together after both are on `<rc>`.
- **Write:** `install.md` update result per OS (and `A8.7` if the `rc.1` clean-break pass was run).

## Verify

1. Every id tested above has a pass/fail line in the release verification report with OS, browser, CLI, and `<rc>` versions.
2. `logs/node.log` on every node has no unexplained error line.
3. Clean up what you made: `cron`, `launchd`, and `schtasks` jobs, scratch repositories, test hooks, `/etc/hosts` or firewall blocks from step 20, and folders `F1` to `F4` (scratch groups remain: version 1 has no delete-group command).

## Failure reports

Attach: the id, OS, browser, CLI and `<rc>` versions, UTC time, exact steps, `solodawn status`, the log archive from step 18 (`node.log` and `node.log.1`), the browser console, and for CLI failures the CLI version and sanitized output. Record or update the entry in [issues.md](../../issues.md) with no usernames, host names, or private paths.

If a direct path fails on macOS, check **Permissions on this Mac** on **Computers** and System Settings › Network › Firewall › Options first. If an external AI scheduled runner works by hand but fails under `cron`, `launchd`, or `schtasks`, check the scheduler's `PATH` (`jq`, `solodawn`, the AI's binary) and file permissions, and attach its stderr. If a CLI behaves differently from its fake CLI, attach its exact version and sanitized protocol exchange.

## Sentences with no real-machine step

| Sentence | Why |
| --- | --- |
| `A8.4` | Self-hosted rendezvous deployment; covered in [self-hosting.md](self-hosting.md) rather than the official `https://app.solodawn.ai/` run. |
| `A1.3` "after unblocking, direct within one probe interval plus 5 s"; `A1.13`; first sentence of `A2.7` | Removed: no relay-free probe and move. |
| `A1.4` server-daemon stop on `app.solodawn.ai`; second sentence of `A1.4` | Stopping `solodawn-rendezvous` applies only when self-hosting ([self-hosting.md](self-hosting.md)); step 20 exercises `A1.4` on the official service via a local block. Second sentence removed (no beacon, `PR-2` cancelled). |
| `A5.3`, `A5.9`, `A5.10`, `A5.13`, `A5.17`, `A9.23` to `A9.26` | Removed on 2026-11-26 with the Git, check, forge, and team-group parts: the node pushes, checks, and merges nothing. |
| `A9.7`, `A9.10`, `A9.15`, `A9.37`, `A9.38`, `A9.45`; `A9.16`, `A9.17`; `A9.29` to `A9.36` | Removed in the acceptance text. |
| `A4.6` | Removed by the owner's rule of 2026-11-21 (no defence in code). |
| `A4.5` | Contradicted by [drivers.md](../../planning/contracts/drivers.md) 1.1: at level 3 the CLIs still ask and it becomes a card; step 20 shows the question cards. |
| `A8.2` self-update | Not in version 1; step 21 is the update by hand. |
| `A8.5` on Firefox | CI, Firefox 136, every pull request. |
| `A8.3`, `A8.5` on phones (iOS Safari, Android Chrome), including the VAPID `sub` claim on iOS | Optional (phone): not part of the owner's run; step 19 lists them as optional. Desktop Chrome and Safari are the required pairs. |
| `A9.53`, `A9.55` | The rendezvous's hosted rooms and a node on a rendezvous that cannot host for it: CI runs them in `features/rendezvous.feature` and `features/node_pair.feature`. |
| `A4.1` at levels 1 and 2, `A4.4`, `A4.10`, the level 1 checks of OpenCode and Qwen Code | Need a permission level other than 3. Version 1 has no control for it (`perm.set` is postponed, [commands.md](../../planning/contracts/commands.md) section 2); only a row in the node's database sets it. |
| `A5.22`, `A5.24` exact timing, second half of `A2.9` (two joins at once) | Need a secret pattern in a summary or exact race timing of two turns/joins; CI runs them with fake CLIs. |
| `A12.3`, `A12.5`, `A12.14`, `A12.15`, `A12.22` | The 90-day retention timer, the 601-byte / 7-line / 9-reference limits, no board item for a meeting attendee, ten AI-to-AI rounds pausing a task, and 15 minutes of silence passing over an attendee: no step in this checklist exercises them; CI runs them in `features/home_retention.feature` (`A12.3`), `features/home_board.feature` (`A12.5`, `A12.14`, `A12.15`) and `features/home_meeting.feature` (`A12.22`). |
| `A12.37` to `A12.43`, `A12.49` to `A12.60`, `A12.62` | Exact wire schemas, 6 KB board-snapshot truncation, 24 h / 90-day retention timers, wake-cap edge timings, and concurrent entry-version conflicts; CI runs them in `features/home_req.feature`, `features/home_board_timers.feature`, `features/host_tools_board.feature`, `features/host_tools_sec.feature`, `features/host_tools_task.feature` and `features/host_turn_board.feature`, and in Go/web tests. |
| `A8.6`, rendezvous memory with 100 idle connections | The repository has no load generator for 100 live nodes; run with a dedicated load tool on a test rendezvous. |
| Exhausted usage limit of a CLI | Cannot be forced on demand; attach sanitized output when one happens ([issues.md](../../issues.md)). |
| `A9.12`, `A9.42`, header of `A9.13` | Header text written by the node; covered by fake CLI logs in CI. |
| `A10.1`, `A10.3` | Driver capability-table declarations and the step-1 fake-CLI suite (`M3`, `M4`, `M7`) run against the OpenCode and Qwen Code drivers: CI runs them in `features/host_caps.feature`, `features/s3_drivers.feature` and `features/web_driver.feature` (step 20 is the real-CLI `A10.4` counterpart). |
| `A10.4` for OpenCode and Qwen Code | No level 2 and no takeover: only `A3.8` (step 20) and level 1 apply. |
| Qwen Code and OpenCode MCP connection | Not asked, left as it is ([issues.md](../../issues.md), 2026-11-26). |
| Windows `AF_UNIX` shim EOF | Accepted limitation ([issues.md](../../issues.md), 2026-11-21). |

## References

- [install.md](../../install.md) — install, update, backup, failure archive
- [board.md](board.md) — user guide to the group board
- [self-hosting.md](self-hosting.md) — hosting your own rendezvous (`A8.4`)
- [issues.md](../../issues.md) — known limits and unverified items
- [2026-11-26-groups-workspaces.md](../decisions/implemented/feature/2026-11-26-groups-workspaces.md) — one kind of group, connected AIs and their folders
- [board.md](../../planning/contracts/board.md) — board contract
- [diagnostics.md](../../planning/contracts/diagnostics.md) — log paths, events, archive lines
- [drivers.md](../../planning/contracts/drivers.md) and [step-3/drivers.md](../../planning/contracts/step-3/drivers.md) — CLI drivers, levels, models
- [step-3/profiles.md](../../planning/contracts/step-3/profiles.md) and [step-3/external.md](../../planning/contracts/step-3/external.md) — profiles, defaults, external AI
- [step-2/watch-team.md](../../planning/contracts/step-2/watch-team.md) and [step-2/export.md](../../planning/contracts/step-2/export.md) — watching, export and import
- [step-1-acceptance.md](../../planning/steps/step-1-acceptance.md), [step-2-3-acceptance.md](../../planning/steps/step-2-3-acceptance.md), [step-3-acceptance.md](../../planning/steps/step-3-acceptance.md), and [board-acceptance.md](../../planning/steps/board-acceptance.md) — acceptance tests
- [parallel-plan-units.md](../../planning/steps/parallel-plan-units.md) — I-11
