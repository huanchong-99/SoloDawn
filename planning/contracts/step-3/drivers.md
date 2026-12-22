# Contract: more CLIs (step 3)

What a driver for a further CLI must have, the capability table it
declares, and what the node switches off where a capability is missing.
It refines `steps/step-2-3.md` 3.1. The two step 1 drivers are in
`contracts/drivers.md`; sessions in `sessions.md`; takeover in
`flows/takeover.md`; approvals in `flows/approval.md`.

This is a new file so that no step 1 contract has two writers while step 1
is built. It is folded into `contracts/drivers.md` afterwards; section 5
also into `contracts/commands.md` section 2 and `contracts/mcp-tools.md`
section 3, and section 6 into `contracts/datachannel.md` section 7 and
`contracts/rows.md` section 2. Sections 1 to 9 change the meaning of no
step 1 shape and of no step 1 driver; section 10 adds fields to step 1
shapes and passes a model at each start.

Markers: `[verified]`, `[documented]`, `[unverified]` as in
`contracts/drivers.md`.

**Five CLIs have drivers** (owner, 2026-12-10; R-1, R-166): Claude Code,
Codex, OpenCode, Qwen Code and DSH (section 8). Every further agent joins as
an external AI, through MCP and its own runner
(`contracts/step-3/external.md`). The five have drivers because a driver
adds what only a node that starts the CLI can do: takeover, approval
routing, levels, usage read from events, each as far as its declaration
(section 4) says. Sections 1 to 3 say how a CLI is chosen and what every
driver has.

## 1. When a driver is built

- Drivers are built one at a time, and only for a CLI that passed both
  checks of research unit T3-0: the terms (section 2) and the required
  capabilities (section 3). A CLI that fails one of them waits; nothing is
  built on a claim that was not checked.
- Each claim is recorded with its source and the version of the CLI it was
  read for. CLIs change monthly, so a claim is checked again when the work
  on that driver starts.
- Acceptance (section 7) covers only the CLIs that passed and were built.
- Among the CLIs that passed, one that passed for API keys comes first.

## 2. Terms

The question, per account type of R-50: do the vendor's terms allow its
official program, under the user's own sign-in or key, to be started by
another program?

- The answer is the list `accounts` of the declaration (section 4). A type
  is listed only when the terms allow it for every model the CLI can reach
  under that type. "API key only" is the list `["api_key"]`; R-54 is this
  case.
- An empty list means the CLI is not offered, and no driver is built.
- The node does not verify the account type and reads no credential (R-50).
  The list limits what the owner can declare, nothing else.
- A list of one type leaves nothing to ask: the node takes that type as
  declared when it finds the CLI (section 5).
- For DSH the question is not asked (owner, 2026-12-17): how it is signed in is
  its own matter (section 8, Terms).

## 3. What every driver has

None of these can be switched off: the product does not work without them,
and a step 1 acceptance test shows each. A CLI that lacks one waits.

| Required | Why | Shown by |
| --- | --- | --- |
| a documented structured mode in which one process takes turn after turn and reports the end of each | R-1, R-120, R-124 | A3.1 |
| a session resumed by its id in that mode, with its history | R-121 | A3.4 |
| an MCP client that takes, at each start, one stdio server with its arguments, and calls that server's tools without a request for each call | the session token names the caller; `post` is the only way an AI speaks (`contracts/mcp-tools.md`) | A3.1, A3.7 |
| an approval channel that is not a terminal prompt: the CLI's own permission request reaches the node and waits for its answer (section 4, `approvals`) | R-42, R-43 | A4.1, A4.2 |
| level 1: settings under which the session changes no file | used when level 1 is configured; in 1.0 every session defaults to level 3 and relies on its instructions not to edit files (`contracts/drivers.md` section 1, `sessions.md`) | A4.4 |
| repository configuration loaded in task sessions and kept out in group sessions (owner's decision, 2026-11-22) | R-45, Q-24 | A3.8 |

The driver itself is what `steps/step-2-3.md` 3.1 lists, as for the two
step 1 drivers:

- five operations: start or resume, send a turn, events (turn end with
  usage, approval request, exit), interrupt, close. After an interrupt the
  session can take its next turn or be resumed;
- the instructions of `contracts/drivers.md` section 4 passed at session
  start, or `instructions_as_text` declared (section 4), and the turn text of
  its section 3, unchanged but for the one sentence that section 5 of this
  file replaces;
- model, permission and sandbox settings passed explicitly at every start;
- detection by the program's own version command and sign-in failure
  reported as `login_invalid`, as in `contracts/drivers.md` 1.4;
- the level mapping: the settings for each level the driver declares, with
  what was measured for each, written like the level tables of
  `contracts/drivers.md` 1.1 and 1.2;
- a fake CLI scripted from captures of the real one, as the two of step 1
  (`internal/host/fakecli/`).

**Listing folders is not a driver operation.** The folders a CLI was used
in, which the owner chooses a workspace from, are found by the package
`internal/host/workspaces`, one finder per CLI. Claude Code's and Qwen
Code's read the CLI's own session files and start no CLI. Codex's and
OpenCode's ask the CLI's server, the one the host already starts to list
models (section 10.1): Codex's finder is handed a function that sends a
`thread/list` request over the `codex app-server` connection, OpenCode's
one that fetches from `opencode serve`. Neither uses a driver. The sources, per CLI, and
what the node does not open are in `contracts/local.md` section 7. A CLI
whose history cannot be read lists nothing, and its owner types the folder:
no capability of section 4 depends on it.

## 4. The capability table

Each driver declares one value, fixed in its code. A field may differ by
operating system; the driver then declares the value of the system the
node was built for. The table holds only what a switch of section 5 reads.

| Field | Value | The capability | Without it |
| --- | --- | --- | --- |
| `accounts` | list of `personal`, `team`, `api_key`; at least one | the terms allow that account type (section 2) | a type not listed cannot be declared for this CLI |
| `levels` | list of `1`, `2`, `3`; always holds `1` | `2`: a sandbox of the CLI's own that lets it write inside the session's folder and stops writes outside it. `3`: a mode in which the CLI asks nothing | a level not listed is not offered. Without `2` and `3` the AI can be a secretary and answer questions, and can change no file for a task (`contracts/drivers.md` section 1) |
| `approvals` | `tool` or `conn` | how the required approval channel (section 3, R-43) reaches the node. `tool`: the CLI calls the node's MCP tool `approve`. `conn`: requests arrive on the driver's own connection | never missing: a CLI without a channel is not built |
| `takeover` | `new`, `resume` or `none` | an interactive command that resumes the same session in a terminal, with the level, the repository setting and the node's MCP server holding there as in structured mode. `new`: it can also start a session there with an id the node chose | `none`: no "open terminal" for this AI, and nothing to watch (step 2). `resume`: a session that has never run gets one structured turn first (`flows/takeover.md` A) |
| `instructions_as_text` | `true` or `false` | `false`: the CLI takes the instructions of a session in a place of its own at each start | `true`: they are a part of the first text the session is told |
| `usage` | list of `tokens`, `usd`, `window_pct`; may be empty | the CLI reports that figure in structured mode | a cap in a unit not listed cannot be set. `turns` always can: the node counts them |

Rules for a declaration:

- `levels` holds `2` only with a sandbox; permission rules without one do
  not stand for level 2. Decided for Claude Code on native Windows, where
  the vendor provides no sandbox (`risks.md` Q-4): the node refuses level 2
  there and says why. WSL2 is a later option.
- `takeover` is not `none` only if all of it holds. A terminal that drops
  the level or loads the repository's configuration in a group session is no
  takeover.
- A value is declared from what was run with the real CLI. A capability
  known only from documentation is declared as missing until a capture
  shows it.

What needs no field, because no switch reads it: a CLI that reports no
vendor rate limit never causes `rate_limited` or the state `limited` for
that reason; its turn fails as the CLI fails it (`flows/agent-turn.md` E).

## 5. The switches

The host enforces the declaration; the web client only stops offering what
would be refused. The home knows nothing of it, and no row changes.

| Where | What the declaration switches |
| --- | --- |
| `agent.set` | an `account` not in `accounts` is refused with `bad_request` |
| finding a CLI (`contracts/drivers.md` 1.4) | when `accounts` holds one type, the node stores it as the CLI's `account`, also over an earlier answer, so that nobody is asked (R-50) |
| the tool list of a session | `approve` is listed only to a structured session of a driver with `approvals` `tool` (`contracts/mcp-tools.md` section 3) |
| the first turn of a session, also of one that replaces a lost one | with `instructions_as_text` the host puts the instructions before its text. They are told again with it when nothing came back (`flows/agent-turn.md` step 7), so a driver never decides whether a session has them |
| `takeover.start` | refused with `conflict` when `takeover` is `none`, before the checks that answer `relay`, `busy` or `cli` |
| `takeover.start` for a session that has never run, which is the group session of a working AI without an unfinished task | `new`: the session starts in the terminal. `resume`: one structured turn comes first (`flows/takeover.md` A) |

- Each refusal names the field of the declaration in `msg`.
- No switch reads `levels` or `usage` in 1.0: `perm.set` and the caps of
  `settings.set` are postponed, and R-44 is not applied (coordinator,
  2026-11-22). They are declared all the same, for when those return.
- Nothing else in the node asks which CLI a session runs. A difference
  between CLIs that is not in this table lives inside the driver, behind
  the five operations.

## 6. On the wire

One addition: each entry of `agents` in `host.info`
(`contracts/datachannel.md` section 7) carries the declaration as the
always-present object `driver`, with the `accounts` and `takeover` of section 4.
The name is not `caps`: that field holds the owner's usage caps.

```json
{"agent":"codex","cli_version":"0.164.0","account":"team","login_ok":true,
 "caps":{},
 "driver":{"accounts":["personal","team","api_key"],"takeover":"resume"},
 "groups":[]}
```

| Field | Presence | The web client uses it for |
| --- | --- | --- |
| `accounts` | always, never `[]` | the account types offered when an AI is registered and later; with one type and an `account` there is no question. An older node leaves `account` `null`, and then the one type is offered |
| `takeover` | always | "open terminal" is absent when it is `none` |

- The other fields of section 4 stay in the host's own table and go on the
  wire when level control or caps return.
- `agent` in `host.info` and `cli` in a member row (`contracts/rows.md`
  section 2) take one new value per driver: the name the driver declares,
  made of `a` to `z`, `0` to `9` and `_` (`contracts/conventions.md`
  section 2), because it is a key of `caps` in `settings.set`.
- The web client shows no CLI-specific text beyond that name, but for one: the
  account type of a `dsh` AI is shown as DSH's own sign-in (section 8, Terms).
  What it offers follows `driver`, so a new driver needs no change in the client.
- Other members see nothing of the declaration. An AI that cannot do
  something says so in the group, like any member.
- `driver` is a wire shape, so lane PROTO freezes it in both languages in
  one pull request (`contracts/conventions.md` section 5): unit P-5, as
  the coordinator decided on 2026-11-20. The interface unit U3-3 shows it:
  the account choice and the terminal button (2026-11-22). The parallel plan lists both; T3-1 puts nothing on the
  wire, and T3-2 puts `driver` into `host.info` after P-5.

## 7. Acceptance

For each CLI that was built, the tests of M3, M4 and M7
(`steps/step-1-acceptance.md`) run with its fake CLI, and their `live`
parts once with the real one. A missing capability takes tests out, and
the test of the switch takes their place:

| Declaration | Step 1 tests that do not run for this CLI |
| --- | --- |
| no level 2 | A4.1, A4.2, A4.3, A4.6, A4.10, and the last sentence of A4.7: without level 2 no approval card can arise (`contracts/drivers.md` section 2) |
| no level 3 | A4.5 |
| `takeover` `none` | A7.1 to A7.9 |
| `takeover` `resume` | A7.7 runs with one structured turn first |

- Containment at level 2 is tested on every driver that declares it,
  through refusals: A4.2 and A4.10, where a refused request leaves no
  effect on disk.
- The switches of section 5 are tested once, with declarations made up in
  the test: no shipped CLI is needed to show a refusal. Those are the
  capability tests among A10.x of `steps/step-3-acceptance.md`.
- A `live` part needs the owner's key for that CLI. Until it has run, the
  driver's level tables carry `[unverified]` where step 1 carries
  `[verified]`.

## 8. The CLIs

The two step 1 drivers, from `contracts/drivers.md`
(`[verified]` on macOS with the versions named there):

| `agent` | `accounts` | `levels` | `approvals` | `takeover` | `usage` |
| --- | --- | --- | --- | --- | --- |
| `claude` | all three | `1`, `2`, `3`; on native Windows `1`, `3` (`risks.md` Q-4) | `tool` | `new` | `[unverified]` |
| `codex` | all three | `1`, `2`, `3` | `conn` | `resume` | `[unverified]` |

`usage` of both waits for what the usage unit of step 1 reads from the
events (`contracts/rows.md` section 2 marks the figures `[unverified]`).

**The step 3 candidates**, from research unit T3-0 (pull request 91; its
sources were read and spot-checked on 2026-11-20). The source of each claim
is in that description. `[documented]` means read there and not run.

| CLI, version read | Headless mode | Resume by session id | Takeover | MCP client | Approval request and answer | API key |
| --- | --- | --- | --- | --- | --- | --- |
| OpenCode 1.19.6 | `[documented]` `opencode serve`: a session HTTP API and an event stream | `[documented]` | documented, not measured: off | `[documented]` | `[documented]` a pending request on the event stream, answered by its id over HTTP | a direct provider key |
| Qwen Code 0.28.0 | `[documented]` `--output-format stream-json`; the daemon protocol | `[documented]` `--resume <id>` | documented, not measured: off | `[documented]` | `[documented]` the daemon's `permission_request` event, answered by a POST | a QwenCloud pay-as-you-go key |
| Amp | deferred | | | | none for an outside program, so it cannot meet R-43 | |

- Units: T3-2 builds the OpenCode driver and T3-3 the Qwen Code driver, one
  at a time. T3-4 (Amp) is not scheduled: Amp, like any agent without a
  driver, joins as an external AI (`contracts/step-3/external.md`).
- For both, `accounts` is `["api_key"]`: their other account types did not
  pass T3-0's terms check. `takeover` is `none` until a capture shows the
  same-id handoff. Every other value is declared from that unit's captures
  (section 4); until a capture exists, a value read only from T3-0's
  sources is `[unverified]`.

The step 3 drivers:

| `agent` | `accounts` | `levels` | `approvals` | `takeover` | `usage` |
| --- | --- | --- | --- | --- | --- |
| `opencode` (T3-2) | `api_key` | `1`, `3` `[unverified]` | `conn` `[unverified]` | `none` | none |
| `qwen` (T3-3) | `api_key` | `1`, `3` `[unverified]` | `conn` `[unverified]` | `none` | none |
| `dsh` | `api_key`, however its user signed in (below, Terms) | `1` (preset `read-only`), `3` (`danger-full-access`) `[verified on macOS]`; `2` not declared (below) | `conn` `[verified on macOS]` | `none` | none (`usage_update.used` is context in use and `[unverified]`) |

**The fifth driver: DSH** (owner, 2026-12-10; R-1, R-166), repository
`deepseek-ai/deepseek-harness`, MIT; `agent` is `dsh`. First tested with
`@deepseek-ai/dsh@0.2.2-rc.5` (source `0.2.3-alpha.4`), last with the desktop
app 0.3.0-rc.3. The node starts
`dsh --profile acp` and talks to it over newline-delimited JSON-RPC 2.0 on
standard input and output (logs on stderr). This is DSH's own interface,
not general ACP support: no other agent is connected that way.

Findings (2026-12-11):

- **Discovery:** the desktop app does not put `dsh` on `PATH` by itself.
  Discovery checks `PATH` first, then the app's own CLI:
  - macOS `[verified on macOS]`:
    `/Applications/DeepSeek Harness.app/Contents/Resources/runtime/cli/bin/dsh`,
    a shell wrapper that runs the app's own Node.js;
  - Windows `[verified on Windows]`: the app installs for one user, by default
    into `%LOCALAPPDATA%\Programs\DeepSeek Harness`, and the CLI is
    `resources\runtime\cli\bin\dsh.cmd` in it. Another folder chosen in the
    installer is not searched;
  - Linux `[documented]`: the app links `~/.local/bin/dsh`, which is found when
    that folder is on the node's `PATH`, as for every other CLI.

  `dsh.cmd` is a batch file, and both its path and the patch file's can hold a
  space. Go passes such a pair to `cmd.exe` in a form that it misreads
  (golang/go#17149), so the node adds the pair of quotes that `cmd.exe` takes
  off (`batchCommandLine`).
- **Node.js requirement:** the npm package `@deepseek-ai/dsh@0.3.0-rc.3`
  declares `node ^24.22.3 || >=26.13.1` (`0.2.2-rc.5`: `>=24.9.0`, run under
  24.22.3 `[verified in VM]`). The desktop app needs none: it brings 24.22.3
  (its `runtime/versions.json`).
- **Models:** `[verified on macOS]` `[verified on Windows]` the `model` option
  of a session lists the models by provider, and a provider's only with a
  credential for it: `deepseek-official` with an API key, `deepseek-account`
  with an account sign-in. Values are JSON arrays as text, such as
  `["deepseek-official","deepseek-flash"]`.
  - SoloDawn knows a model as `<provider>/<model>`
    (`deepseek-official/deepseek-flash`); the driver turns that into DSH's
    value. It takes the last part of the id alone too (`deepseek-flash`) when one
    provider has it; when more have it, the start fails and names them, because
    the provider is also the account that pays. From the secretary the home takes
    only the full id (`contracts/step-3/profiles.md` section 9), which is what its
    turn lists; a person may type either. The name carries the provider when two
    of them offer the same one. Every provider's models are offered, those of
    `deepseek-account` like the others.
  - `[verified on macOS]` (2026-12-17, 0.3.0-rc.3) The answer to `session/new` can
    lack the models of `deepseek-account`. DSH answers `initialize` before its
    account service is up and takes an account without that service for signed out:
    in 21 of 21 runs of a node that sent `session/new` at once, the answer named
    only the model in use. DSH sends no update by itself. The answer to a
    `session/set_config_option` sent next had them in 15 of 15 runs, also with
    every core busy. So the list is never read from the answer to `session/new` or
    `session/resume`: the node sets `model` to the value it has, and reads the
    list from that answer, which takes about 1.3 s because DSH asks DeepSeek.
  - DSH also lists the model in use when no provider has it. The default of its
    `acp` profile, `deepseek-v4-flash`, is such a one: it vanishes as soon as
    another is chosen. It is not offered.
  - A session keeps the model it was last given. So a choice left to DSH is sent
    too, in new and resumed sessions alike: the first model of the list. DSH
    lists the providers in the order in which their adapters register and
    promises none; in every run on 0.3.0-rc.3 DeepSeek came before a third-party
    provider of the user's own, whose first model is then the default only
    without a credential for DeepSeek. Setting a model sets that model's own thinking level,
    so an effort left to DSH needs nothing more.
  - No model but the one in use means no usable credential: the list is empty, so
    the home compares nothing a secretary names with it. The probe starts with
    a model that no provider has, so that this shows, and `login_ok` is then
    `false` before any turn; a start with a chosen model is then `login_invalid`.
    A key in the `.env` of a project folder is not seen by the probe
    (`issues/pending/2026-12-17-dsh-key-in-a-project-env-is-not-seen.md`).
- **MCP and permissions:** `[verified on macOS]` a stdio MCP server passed per
  session in `session/new.mcpServers` as `[{name, command, args, env:[]}]` mounts
  its tools as `mcp__<name>__<tool>` and produces no `session/request_permission`
  on calls to the node's own tools. A request offers `allow-once` and
  `reject-once`, answered with `{outcome:{outcome:"selected",optionId:"allow-once"}}`
  or `"reject-once"`.
- **Permission modes:** `[verified on macOS]` (2026-12-16, the CLI of the
  desktop app 0.3.0-rc.2 against a scripted model endpoint on the same
  computer; no real model turn). DSH does not ask before an action: its
  sandbox refuses it, and only when the model repeats the call and names a
  wider mode does DSH send one `session/request_permission`.

  | preset | writes and commands in the folder | writes outside it | a call that names a wider mode |
  | --- | --- | --- | --- |
  | `read-only` (level 1) | writes refused | refused | asks |
  | `workspace-write` (DSH's default) | run | refused | asks |
  | `danger-full-access` (level 3) | run | run | runs, asks nothing |

  With any other value the session starts without its file and command tools.
  At level 1 the host refuses the request without a card
  (`flows/approval.md` step 2). Level 3 needs no answer from the driver: the
  mode sends no request. Level 2 is not declared: `workspace-write` has a
  sandbox of DSH's own, but the containment tests of level 2 (section 7) have
  not run against it, and no session of 1.0 runs at level 2 (R-40).
- **How the level gets there:** `[verified on macOS]` in the `--patch` file of
  every session the driver starts, as `permission.defaultPreset` with the whole
  table of presets (an entry replaces all of the one below it). The file ranks
  above the user's own configuration (`~/.dsh/cordis.patch.yml`), which in its
  turn wins over the variable `DSH_PERMISSION_MODE`; the driver does not set
  the variable.
- **Limit of the level:** `[verified on macOS]` a session keeps the preset it was
  created with, whatever a resume passes, so a changed level holds for a
  member's next new session. Nothing in the ACP interface changes it.
- **Session lifecycle, cancel, resume, UTF-8:** `[verified on macOS]`
  `session/cancel` makes an in-flight `session/prompt` return
  `{stopReason:"cancelled"}` at once and leaves the session usable. One that
  comes before DSH has asked its model loses the prompt: DSH writes a prompt
  into the conversation at its first step, and a cancel 7 ms after the prompt
  came before that (2026-12-22; `flows/agent-turn.md` step 7).
  `session/close` returns `{}`; `session/load` returns `-32601` (unsupported);
  `session/resume` restores the session and its model across process restarts
  without history replay; `session/list` returns persisted sessions newest first
  (including desktop app sessions); UTF-8 Chinese text survives both ways.
  `[verified in VM]` keyless `session/prompt` fails with
  `llm-deepseek: no API key for provider route "deepseek-official"` (mapped to
  `login_invalid`); `--patch` disabling `agent-instructions` keeps repository
  configuration out of group sessions; `--patch` redirecting
  `session-persistence-jsonl.config.root` keeps model probes out of
  `~/.dsh/sessions`.
- **Words and actions:** `[verified on macOS]` (2026-12-22, the desktop app
  0.3.0-rc.4, two turns with a real model,
  `internal/host/testdata/dsh-work.json`) from `session/update`:
  - An `agent_message_chunk` is no piece: it holds the whole text of one model
    message, however long, or of the part before its tool calls. It comes when
    that message is finished, so nothing shows while the AI writes it. Each is
    one `Said`. An `agent_thought_chunk` is not reported.
  - A `tool_call` names the tool in `title` and its input in `rawInput`; `kind`
    is `other` for every tool, and neither a diff nor a list of files is given.
    One `tool_call_update` ends the call, with the `status` `completed` or
    `failed` and the text the model reads; it becomes the `Did`.
  - `read` is `read`; `write`, `edit` and `apply_patch` are `edit`; `bash` is
    `run`; `grep` is `search`. `[documented]`, by the published source:
    `read_image` is `read`, `pwsh` (Windows) is `run`, `glob` and `web_search`
    are `search`. Any other tool is `other` with its name; the node's own tools
    are not reported. A path may be relative to the session's folder. An
    `apply_patch` is one `edit` for each file that its text names, two for a
    file that it moves.
  - A command that fails is `completed` too. Only the last line of its text says
    so, `[exit code: <n>]` or `[killed by signal: <name>]` (the second
    `[documented]`), and the driver reads it there. What a command wrote to
    standard error follows `[stderr]`.
  - DSH never tells the text a file had. It makes its changes one at a time and
    names each just before: the file changed 7 to 8 ms after the line. So the
    driver reads the file when it reads that line, and again at the result, and
    works out the hunks itself (`internal/host/diff.go`). DSH puts a finished
    file in the place of the old one, so a driver that comes too late finds the
    new text whole; it then reports the edit without hunks and without the text
    before.
  - `session/cancel` ends the running call as `failed` with `Error: tool call
    aborted`: what the command had printed is lost. Of a helper that the AI
    starts, only the call itself is told `[documented]`.
- **Errors:** `[verified on macOS]` every failed turn is the JSON-RPC error
  `-32603` with the message `Internal error: turn failed: <text>` and nothing
  else; the driver takes the wrapper off. `<text>` is DeepSeek's own message
  where DeepSeek answered. A missing, blank or malformed key, a refused one
  (`Authentication Fails …`) and the texts of a signed-out account are
  `login_invalid`; every other
  failure (no balance, rate limit, overload, `DeepSeek Messages transport
  failed` for an unreachable network) is a failed turn with the text, as for
  `opencode` and `qwen`. DSH gives no reset time, so there is no
  `rate_limited`. A DSH that ends at its start is told by the last line of its
  error output that begins with `dsh: ` or names an `Error`: a stack, Node's
  version or the path of a report comes after the reason. Without such a line it
  is the last one. A session that cannot be opened is told by `data.details`
  where the message is only `Internal error`. The refused key was a scripted answer with the text that
  DeepSeek's users report; the account's texts were read in DSH's source.
- **Terms (`accounts`).** The owner decided on 2026-12-17 that how DSH is signed
  in (an API key, a DeepSeek account or another provider), and what that costs, is
  DSH's own matter: SoloDawn starts the program, and DSH can be used when it can
  run a turn (`docs/decisions/implemented/feature/2026-12-17-dsh-any-sign-in.md`).
  `accounts` is `["api_key"]` for what that type means in a group: its owner may
  let others direct the AI (R-53). It does not say that DSH uses a key, and no
  page says so. The terms as read on 2026-12-16; a reading, not legal advice:
  - An API key of the user's own is fine. The [Open Platform
    terms](https://cdn.deepseek.com/policies/en-US/deepseek-open-platform-terms-of-service.html)
    (effective 2026-04-29) allow the models in the user's own downstream systems
    (1.1) and forbid handing the key to others (2.2).
  - Account sign-in is unclear. The [DeepSeek Harness Terms of
    Use](https://deepseek.com/en/harness/terms-of-use/) (updated 2026-09-20), a
    document of its own, say nothing about automation or about which program may
    start DSH. The default model service under an account sign-in is paid from the
    balance on the Open Platform, under its terms (II.1(3)), and DSH's own README
    describes the `acp` interface as one for "trusted programs". Section 3.5(3) of the general [Terms of
    Use](https://cdn.deepseek.com/policies/en-US/deepseek-terms-of-use.html)
    (updated 2026-03-27) forbids "automatic setups" that capture or copy content,
    and whether it covers DSH is not said.
- **Side effects:** `[verified on macOS]` any `dsh --profile acp` run creates
  `~/.dsh/profiles/acp` (four small files). Under a sandboxed shell without
  network, model streaming fails with `turn failed: DeepSeek Messages stream
  ended before message_stop` and the next prompt hangs.
- **Windows:** `[verified on Windows]` (2026-12-16, the desktop app 0.3.0-rc.3
  installed by its own installer on GitHub's `windows-2025` runner, a scripted
  model on the same computer): discovery without `PATH`, the model list, a first
  and a resumed turn with Chinese both ways, an MCP call through the node's own
  program, a file and a command at level 3, a refused write at level 1,
  interrupt, a refused key. No window of DSH or of a program it starts was seen
  in the list of visible windows, read every 5 ms; a window that lives shorter
  than that can be missed. `TestDSHLive` repeats all this for a new version
  (`internal/host/README.md`).
- **With a real model:** `[verified on macOS]` (2026-12-17, the desktop app
  0.3.0-rc.3, a DeepSeek account sign-in, DeepSeek's own service), a secretary
  and two members, everything through the web page:
  - the secretary used the group's tools by itself: a meeting proposal and a brief
    with three tasks, naming `deepseek-account/deepseek-flash` and the level `low`
    exactly. The three tasks were done in about two minutes, with the right files;
  - a follow-up to one member became a task and was done;
  - pausing the group stopped every turn in 0.1 s and ended the shell command that
    was running; after the resume the same sessions went on and remembered;
  - a member changed to DeepSeek-V4-Pro answered with that model, and a waiting
    message could jump the queue.
- **Still `[unverified]`:** Linux with the desktop app; a turn with a real model
  on Windows; DeepSeek's own answer to a refused key; an expired account sign-in; MCP
  over HTTP; live `usage_update` token counts (`[documented]` in `updates.ts`).

## 9. Open points and what is not verified

1. Decided: P-5 freezes `driver` and U3-3 shows it (section 6).
2. `[unverified]` Every capability of OpenCode and Qwen Code: T3-0 read
   them, and nothing was run.
3. Decided: every driver has an approval channel (section 3);
   `approvals` `none` does not exist.
4. `[unverified]` The values on Windows, for the step 1 drivers too
   (spike S-5).
5. The capability tests are A10.1 to A10.4 of
   `steps/step-3-acceptance.md` (unit C2-0).
6. The answers of `steps/parallel-plan-step-2-3.md` section 1 that this
   file rests on: D-16 only. R-44 is not applied in 1.0.
7. Decided on 2026-11-20: the approval channel is required (point 3).

## 10. Models: discovery, suggestion and start

Added 2026-11-22 (R-165). The member fields and what the owner does with
them are in `contracts/step-3/profiles.md`; this section owns what the
host finds, what it suggests and what it passes to the CLI. It changes one
sentence of `contracts/drivers.md` section 1: a model is passed.

`[verified]` here means run by the reviewer of this contract on
2026-11-22, with Claude Code 2.1.311 and Codex 0.164.0.

### 10.1 A sixth operation: list models

Each driver lists the models its CLI offers under the signed-in account,
by the CLI's own listing and nothing else. The host adds no model, drops
none and keeps no list of its own, neither of models nor of levels, so a
new model appears without a release of SoloDawn.

| `agent` | How the list is read | Model id, name | Levels | Fast mode |
| --- | --- | --- | --- | --- |
| `claude` | start `claude -p --verbose --input-format stream-json --output-format stream-json --no-session-persistence --strict-mcp-config --settings '{"disableAllHooks":true}'`, write one `initialize` control request, read `models` of the `control_response`, close stdin. `[verified]`: it lists the models (14) and calls no model. The field names are `[documented]`, from `ModelInfo` of the Agent SDK | `value`, `displayName` | `supportedEffortLevels`, when `supportsEffort` | `supportsFastMode` |
| `codex` | `model/list` on `codex app-server`, after `initialize` `[verified]` (8 models); asked again with `cursor` = the answer's `nextCursor` until there is none; hidden entries are not asked for `[documented]` | `model` (not `id`, the name of the catalog entry), `displayName` | `supportedReasoningEfforts[].reasoningEffort`, in the order given | `serviceTiers` is not empty. `[unverified]` that every such tier is a faster one |
| `opencode` | `GET /api/model` of `opencode serve`; the same list as `opencode models --verbose` `[documented]`; the fields are `[unverified]` | `provider/model`, its name | the model's variants | — |
| `qwen` | not read. No listing is documented for headless mode, and its settings file can hold a credential, which the node never reads (`contracts/drivers.md` 1.4, R-50) | — | — | — |
| `dsh` | start `dsh --profile acp --patch <tmp>` (its sessions go to a temporary folder, and it starts with a model that no provider has), send `initialize` and `session/new`, set the model in use again and read the `model` option from that answer, without the model in use (section 8, Models), set each model once to read its `reasoning_effort` option, then `session/close` and close stdin `[verified on macOS]` `[verified on Windows]` | `<provider>/<model>`, its name | `reasoning_effort` option values (`off`, `low`, `high`, `max`) | — |

- **A CLI without a listing**, a listing that fails, and a list in a shape
  the driver does not know all give the empty list. The host guesses
  nothing: the owner types the model's id and the level
  (`contracts/step-3/profiles.md` section 2a).
- A claim not marked `[verified]` is captured from the real CLI by the
  unit that builds it; a driver whose listing does not work as written
  here declares the empty list until it does (section 4, last rule).
- **When.** With detection (`contracts/drivers.md` 1.4): at node start and
  on a `host.info` request, kept for the same 60 s. A `host.info` request
  with `"refresh":true` skips what was kept; that is the owner's refresh.
  Nothing is stored on disk.

### 10.2 The suggested tier

The host ships one table and suggests a tier per listed model. The
model's id, in lower case, is cut into words at every character that is
not a letter or a digit; the first row that holds one of those words
gives the tier; no row, `standard`. So `gemini-3-pro` has the words
`gemini`, `3`, `pro` and is not `mini`.

| A word of the id | Tier |
| --- | --- |
| `haiku`, `mini`, `nano`, `flash`, `lite` | `light` |
| `opus`, `fable` | `strong` |

- Claude Code's entries are matched on `resolvedModel`, not on `value`:
  its entry `default` then gets the tier of the model it stands for.
- The table is data in one file of the host. T3-9 completes it for the
  models the CLIs list on the day it is built, each row with its source;
  a wrong row costs one click, since the owner sees the suggestion before
  anything is stored.
- No `skills` are suggested.

### 10.3 On the wire (adds to section 6)

Each entry of `agents` in `host.info` carries `models`, always present.
`driver` does not change.

```json
{"agent":"claude", …,
 "models":[{"model":"opus","name":"Opus","efforts":["low","medium","high","xhigh","max"],
            "fast":true,"tier":"strong"},
           {"model":"haiku","name":"Haiku","efforts":[],"tier":"light"}]}
```

| Field | Presence | Meaning |
| --- | --- | --- |
| `models` | always; `[]` when nothing was listed | what 10.1 found, in the CLI's order |
| `models[].model` | always | what `member` `model` takes |
| `models[].name` | always | the CLI's display name; the id when it gives none |
| `models[].efforts` | always, may be `[]` | the levels of that model, in the CLI's order |
| `models[].fast` | only when `true` | the CLI says the model has a fast mode. Shown; it cannot be chosen |
| `models[].tier` | always | the suggestion of 10.2 |

`groups` of an agent may hold several entries of one `g`, one per member.

### 10.4 Starting with the choice

At every start of a CLI process the driver passes the member's `model`
and `effort`; an empty value passes nothing, as in step 1.

| `agent` | Model | Level | In the terminal (`contracts/drivers.md` 1.3) |
| --- | --- | --- | --- |
| `claude` | `--model <model>` `[verified]` | `--effort <effort>` `[verified]` | the same two flags |
| `codex` | `model` of `thread/start` and `thread/resume` `[verified]` against the generated schema of 0.164.0 | `config.model_reasoning_effort` of the same `[documented]` | `-m <model>` and `-c model_reasoning_effort="<effort>"` on `codex resume` `[documented]` |
| `opencode` | `POST /api/session/{id}/model` before the first prompt of a process `[documented]` | `variant` in the structured selection body `[documented]` | no takeover (section 8) |
| `qwen` | `startupConfig.modelServiceId` of `POST /session`, behind the capability `session_startup_config`; `--model` in stream-json mode `[documented]` | `startupConfig.reasoningEffort` `[documented]` | no takeover (section 8) |
| `dsh` | `session/set_config_option` with `configId: "model"` before the first prompt of a process `[verified in VM]` `[verified on macOS]` | `session/set_config_option` with `configId: "reasoning_effort"` `[verified in VM]` `[verified on macOS]` | no takeover (section 8) |

- **A changed model or level applies at the member's next turn**
  (2026-11-29; before, at the next start, so an open CLI kept the old
  choice until it went dormant). Before the host gives a turn to a session
  whose CLI is open and idle, it compares the member's `model` and `effort`
  with those that CLI was started with; when either differs it closes the
  CLI and starts it again with the new choice, a resume: the session and
  its history stay, and the session is `dormant` between the two. There is
  no fallback to a new session. A turn that is running is not interrupted,
  and saving a choice closes nothing by itself. No driver changes a model
  inside a running process: the restart is the same for every CLI.
- A changed model or level of a Qwen Code member applies only to its next
  new session. The serve protocol documents `startupConfig` only at creation;
  resume keeps the original choice and history. Its CLI is closed and
  resumed once like the others, with no effect on the model.
- OpenCode uses the [OpenAPI](https://opencode.ai/docs/openapi.json) structured
  body `{"model":{"providerID":"provider","id":"model","variant":"effort"}}`,
  not `provider/model#variant`. The public model id remains `provider/model`,
  split on its first `/`; an empty effort omits `variant`, and an empty model
  skips selection.
- **A value the CLI refuses.** Whether the CLI exits (Claude Code) or
  answers the start with an error and stays up (Codex's `thread/start`
  and `thread/resume` `[verified]` against the schema of 0.164.0;
  OpenCode's HTTP error `[documented]`), the driver handles it as row 1
  of `flows/agent-turn.md` E: `turn_interrupted` with `crash`, `task
  fail` in a task session, state `dormant`, and a CLI process that
  stayed up is closed. It is not "cannot resume the session id": the
  session is not replaced and keeps its history. The owner reads the
  notice and corrects the member.
- **A model refused only when the turn runs.** Seen on 2026-11-29 with
  Codex 0.164.0 and a model that came from the CLI's own configuration
  (the member's `model` was `""`): `thread/start` was answered, and the
  turn ended `failed` with the provider's error. That is row 2 of
  `flows/agent-turn.md` E: `turn_interrupted` with `crash`, the CLI stays
  open, no `task fail`. The owner chooses a model on the member card and
  mentions the AI again; that turn starts the CLI with it (first bullet).

### 10.5 What depends on a CLI exposing its list

Only the choice from a list and the suggested tier. With the empty list
(Qwen Code, always) the owner types model and level, sets tier and
skills, and everything of `contracts/step-3/profiles.md` section 3 works.
