# Contract: driving the CLIs

How a node starts each vendor CLI, how it answers a session's requests at
each permission level, what a turn looks like, and what every session is
told. Session kinds are in `sessions.md`; the folder of a session in
`contracts/local.md` section 7.

Markers: `[verified]` observed in the driver experiments and in spikes S-2,
S-3 and S-4 (Claude Code 2.1.311, Codex CLI 0.164.0, macOS);
`[documented]` in the vendor's documentation or generated schema but not
run by us; `[unverified]` not shown yet. Windows: `risks.md` Q-4 and T-4.

## 1. Starting the CLIs

One process per open session. Folder and level come from the session kind:

| Session kind | Folder | Level |
| --- | --- | --- |
| group session (the secretary's, or a working AI's) | the member's workspace | 3 by default; what `perm.set` or `default_level` sets (`contracts/commands.md` section 2) |
| task session | the member's workspace | 3 by default; what `perm.set` or `default_level` sets (R-40) |

Every session of an AI in a group starts in one folder, the member's
workspace (R-11; `contracts/local.md` section 7). The two kinds differ in
tools, instructions and context, not in folder: nothing is cloned, checked
out or prepared for a session, and nothing is removed when it ends.

By the owner's decisions of 2026-11-21, every AI defaults to level 3 across
group and task sessions so the secretary keeps the CLI's
ask-the-user tool, and even at level 3 any permission request or
multiple-choice question that a CLI raises is still presented to the owner as
a card (`approval` or `decision`) rather than dropped.

The node always passes permission and sandbox settings explicitly instead
of inheriting the user's defaults. The driver passes a model and effort when
the member has chosen them (`contracts/step-3/drivers.md` section 10.4); with
none, each CLI uses its own default.

**Words and actions** of an AI, from which the host makes the steps of
`contracts/live.md`: what the CLI sends of them is in 1.1 for Claude Code,
in 1.2 for Codex and in `contracts/step-3/drivers.md` section 8 for DSH.

**Session ids.** A session row has no CLI session id until the CLI's first
start for it (`cli_session` is `NULL`, `contracts/storage.md` section 3).
Claude Code takes its id from the node: at the first start the node makes a
UUID and passes it with `--session-id`. Codex issues the thread id itself.
After a structured first start the node stores the id once that start has
reported it; a first start that fails before then leaves no id, and the
next start is a first start again. A first start in the terminal (1.3,
Claude Code only) reports nothing, because the node does not read terminal
bytes (R-85): the node stores the id it passed as it starts the CLI. A start
with a stored id is a resume.

### 1.1 Claude Code, structured

```
claude -p --verbose
  --input-format stream-json --output-format stream-json
  --session-id <uuid>            (first start)    [verified]
  --resume <uuid>                (later starts)   [verified]
  --mcp-config <json>                             [documented]
  --strict-mcp-config                             [verified]
  --permission-prompt-tool mcp__solodawn__approve [verified]
  --allowedTools mcp__solodawn                    [verified]
  --setting-sources user          (group)         [verified]
  --setting-sources user,project  (task)  [documented]
  --append-system-prompt <instructions>           [verified]
  --permission-mode <mode>                        [verified]
```

- `<json>` is an MCP configuration JSON string with one server: command
  `solodawn`, arguments `mcp --token <t>`. Every start reads the
  configuration it is given, so after a resume the token of that start is
  the one in force. The command is the node's own: each node gives its
  drivers the command line that reaches itself, so that two nodes on one
  machine do not answer each other's CLIs. The same holds for the two
  `-c mcp_servers.solodawn` settings of 1.2.
- `--allowedTools mcp__solodawn` is needed at every level: without it each
  call of the node's own tools goes to `approve` first.
- By the owner's decision of 2026-11-22 (`risks.md` Q-24, K-25; R-45), task
  sessions always pass `--setting-sources user,project` so the
  project's `CLAUDE.md`, settings and hooks load alongside what the owner
  configured for themselves (their own `CLAUDE.md`, skills, plugins, agents
  and memory). Group sessions always pass `--setting-sources user`, which
  keeps project settings, hooks and the project's `CLAUDE.md` out
  (`risks.md` Q-24).
- Instructions are fixed per session: the system prompt is recorded at the
  first request of a session id, and another text given on `--resume` is
  ignored.
- A user turn is one line on stdin:
  `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"…"}]}}`.
  The driver writes no `user` line while a turn is running, and Claude Code
  is not a `Steerer`: a `decided` item for its running session waits for
  the turn's end. Every `result` line ends a turn, and what becomes of a
  line written while a turn runs depends on when it comes `[verified]`
  (2.1.332, one run of each; `fakecli/testdata/claude-mid-turn.json`): one
  written while a command ran was read in the running turn when the command
  had ended, with one `result` for both; one written while the last words of
  a turn without tools were being written became a turn of its own after
  that turn's `result`, with a `system/init` and a `result` more. A driver
  that writes such lines has to count the turns by `system/init`, or the
  host's next turn ends one `result` early. A line written after a tool call
  has ended and before the last words `[unverified]`.
- Words and actions. A block of `type` `text` in an `assistant` line is a
  paragraph, whole: `Said`. A `tool_use` block is remembered by its `id` and
  becomes a `Did` when a `user` line brings the `tool_result` with that
  `tool_use_id`, not `OK` when the result has `is_error`; the figures of the
  result are in `tool_use_result` of the same line. `Read` is `read`;
  `Write`, `Edit` and `NotebookEdit` are `edit`; `Bash` is `run`;
  `WebSearch` is `search`; any other tool is `other` with its name. `Write`
  and `Edit` give the text before (`originalFile`, `null` for a new file)
  and the hunks (`structuredPatch`, empty for a new file, whose lines the
  driver takes from `content`), `Bash` gives `stdout` and `stderr`
  `[verified]` (2.1.332, `fakecli/testdata/claude-edit.json`). For a refused
  call `tool_use_result` is a string, `Error: …` `[verified]`; that a command
  that failed gives its output the same way is `[unverified]`. Not reported:
  `thinking` blocks, calls of `mcp__solodawn__*`, whose result the group sees
  anyway, and lines with a `parent_tool_use_id`, which come from a helper the
  AI started.
- A turn ends with an event of `type` `result`; usage is read from it, and
  the rate-limit window from the `rate_limit_event` of each turn (mapping
  `rateLimitType` `"five_hour"` `[unverified]`, `"seven_day"`, and
  `"seven_day_*"` `[unverified]` to `window`). An
  unresumable session or unusable sign-in reported in an error `result` or
  on `stderr` of a non-zero exit becomes `NoSession` or `LoginInvalid`
  instead of `TurnEnded`.
- The CLI waits for the node's MCP server before `system/init`, which lists
  it with a status, `connected` or `failed` (a server that exits, that does
  not exist, or that has not answered after 30 s; the CLI then works on
  without the node's tools) `[verified]`. When `system/init` lists `solodawn`
  with a status other than `connected`, the node kills the process; that is
  a crash of the turn (`flows/agent-turn.md` E, first row). This rests on
  Claude Code 2.1.221 or later, before which the first turn could start
  before the servers had connected; 2.1.311 is the version measured.
- Interrupt: a `control_request` with subtype `interrupt` on stdin, always
  sent. The CLI answers with a `control_response` and ends the turn with a
  `result` of subtype `error_during_execution`; the next turn works in the
  same process.
- Close: close stdin and wait for exit (observed 0.6 to 1.2 s). A CLI that
  does not answer an interrupt or a close within 10 s is killed
  (`flows/agent-turn.md` G).

| Level | Flags | What was measured |
| --- | --- | --- |
| 1 | `--permission-mode default --tools Read,Glob,Grep,AskUserQuestion`; `approve` answers deny. (`default` is accepted and reported by `system/init`, though `--help` of 2.1.311 no longer lists it.) | `[verified]` `--tools Read,Glob,Grep` gave those three and the node's tools: no Write, no Bash; `AskUserQuestion` is added for decision cards. Reading inside the folder needs no request; reading outside it reaches `approve` and is denied |
| 2 | `--permission-mode acceptEdits`, and `--settings` with `sandbox.enabled`, `sandbox.autoAllowBashIfSandboxed` and `sandbox.failIfUnavailable` all true; everything else reaches `approve`. On native Windows, where the CLI has no sandbox, the node refuses level 2 for Claude Code with a clear reason and offers only the levels it can enforce (`risks.md` Q-4): `perm.set` asking for it answers `conflict` | `[verified]` file tools: inside the folder without asking, outside it through `approve`. Sandboxed Bash: a write inside the folder works, and so does one in the sandbox's own temp folder, which cannot be closed; a write to a folder named in `sandbox.filesystem.denyWrite` is refused; **reads work anywhere**; the network is blocked with no request and no event, and the command waits for its own timeout. `[unverified]` that a Bash write anywhere else outside the folder is refused: the spike's folder lay inside that temp folder, and the only evidence is the sandbox's debug line `write: denyAllExcept` |
| 3 | `--permission-mode bypassPermissions`; in the terminal also `--settings '{"skipDangerousModePermissionPrompt":true}'`, without which the terminal asks the owner to accept the mode and stores the answer in the owner's configuration | `[verified]` ordinary file and Bash actions make no permission requests; any permission request or multiple-choice question the CLI still raises becomes a card (`approval` or `decision`, owner's decision of 2026-11-21) |

`[unverified]` That a command the model asks to run outside the sandbox
reaches `approve`. R-41 rests on it: it is how an action that needs the
network becomes a card at level 2 (`risks.md` Q-25). The `live` part of
acceptance test A4.1 shows it, and backend task B-17 runs that part first.
If such a command turns out to run without a request, the node turns the
sandbox setting `allowUnsandboxedCommands` off `[documented]`, and an
action that needs the network is then possible only at level 3.
`AskUserQuestion` reaches `approve` at every level; it becomes decision
cards (`mcp-tools.md` 3) `[unverified]` under `bypassPermissions`.

### 1.2 Codex, structured

```
codex app-server
  -c mcp_servers.solodawn.command="solodawn"
  -c mcp_servers.solodawn.args=["mcp","--token","<t>"]            [verified]
  -c mcp_servers.solodawn.default_tools_approval_mode="approve"   [verified]
  -c mcp_servers.solodawn.tool_timeout_sec=<seconds>              [verified]
  -c mcp_servers.solodawn.required=true   (app-server only)       [verified]
  -c notify=[]
  -c features.default_mode_request_user_input=true                [unverified]
  -c projects={"<folder>"={trust_level="trusted"}}  (task) [verified]
```

- Structured `codex app-server` is started with `NO_COLOR=1` in its
  environment so `stderr` tracing/error lines carry plain text without ANSI
  colour escape codes (`[verified]` on Codex CLI 0.164.0).
- `default_tools_approval_mode="approve"`: without it a call of the node's
  own tools needs an approval, and under `approvalPolicy: never` fails.
- `tool_timeout_sec`: without it Codex ends a long tool call
  (`contracts/mcp-tools.md` section 1). The node sets it to the group's
  `limits.turn_minutes` in seconds, so that the turn limit is what ends a
  long call.
- `required`: without it Codex works on when the node's server did not
  start. With it `thread/start` and `thread/resume` answer a JSON-RPC error
  (`required MCP servers failed to initialize: solodawn: …`) for a server
  that exits, that does not exist, or that has not answered after 30 s. The
  node closes the process; that is a crash of the turn
  (`flows/agent-turn.md` E, first row).
- `notify=[]` keeps the owner's own notification program from running for
  the node's sessions (it ran in the spike).
- `projects={"<folder>"={trust_level="trusted"}}` (TOML inline table, with
  `<folder>` encoded as a quoted string): Codex opens threads in untrusted and
  non-Git folders normally without `--skip-git-repo-check` (`app-server`
  accepts no such flag; section 4 keeps task AIs working with plain files
  instead of demanding `.git`). This flag is passed only when repository
  configuration is enabled (`RepoConfig` in task sessions, never in
  group sessions: `risks.md` Q-24, K-25) so Codex loads that project's
  `.codex/config.toml` and MCP servers for the folder string as given (Codex
  may look up trust under a canonicalised cwd such as a resolved symlink, in
  which case trust silently does not apply), merging with existing `projects`
  entries in `~/.codex/config.toml` without modifying it. Inline table syntax
  is used instead of dotted `projects."<folder>".trust_level="trusted"`
  because Codex's config override parser rejects dotted keys when `<folder>`
  contains `.` (`[verified]` with `codex app-server --strict-config
  --print-startup-config` on Codex CLI 0.164.0).

JSON-RPC over stdio, one JSON object per line `[verified]`:

1. `initialize`, then `initialized`.
2. `thread/start` (first time) or `thread/resume` with the stored thread
   id. Thread parameters, not launch flags: `cwd`, `sandbox`,
   `approvalPolicy`, `developerInstructions` (the instructions of section
   4) and `config`; no `model` (section 1). Codex creates the thread id.
3. `turn/start` with the turn text. While a turn is active and its `turnId`
   is known, `turn/steer` (`threadId`, `expectedTurnId`, `input`) appends a
   mid-turn `decided` answer to the active turn without starting a new turn
   (`Steerer`) `[documented]`. The turn ends with `turn/completed`;
   usage arrives in `thread/tokenUsage/updated` and the rate-limit windows
   in `account/rateLimits/updated` (mapping `windowDurationMins` `300` and
   `10080` to `window`). A `thread/resume` for a missing rollout
   fails with a JSON-RPC error (`no rollout found for thread id …`) and is
   reported as `no_session` `[verified]`; an unauthenticated turn ends with
   `turn/completed` status `failed` and `turn.error.codexErrorInfo`
   `"unauthorized"` or HTTP status `401` (or a startup authentication error)
   and is reported as `login_invalid` `[verified]` (0.164.0; a revoked
   sign-in gave the same on 0.174.0). Before examining `stderr`
   for a pre-ready exit or a non-zero mid-turn exit, only the last non-empty
   line is kept, so earlier log noise (such as transient websocket warnings
   containing `"401 Unauthorized"`) does not replace the fatal message or
   trigger `LoginInvalid`. A pre-ready exit with non-empty `stderr` surfaces
   that last line from `Turn` and maps it to `NoSession`, `LoginInvalid`, or
   `Active` (`Text`). During an active turn, `error` notifications emit
   `Active` (`Text`) and update the remembered turn error (ignoring
   `willRetry`, cleared on `turn/completed`) as fallback when a non-zero
   mid-turn exit leaves `stderr` empty.
4. Approval and user-input requests arrive as server requests.
   `item/commandExecution/requestApproval` carries `command`, `cwd` and
   `reason`, and `item/fileChange/requestApproval` carries ids only, with the
   change in the `fileChange` item sent just before it (`changes[]` with
   `path`, `kind`, `diff`); the node answers `{"decision":"accept"}` or
   `{"decision":"decline"}`. Codex 0.164.0 hides its ask-the-user tool in
   Default mode behind the `default_mode_request_user_input` feature flag
   (`under development`, default `false`), so the node turns
   `-c features.default_mode_request_user_input=true` on `[unverified]` for
   both `codex app-server` and `codex resume`. By the owner's decision of
   2026-11-21, `item/tool/requestUserInput` (`questions[]`, each with
   non-empty `id` and `question`, plus `header`, `isSecret` and `options[]`
   of `label` and `description`) `[documented]` maps to `Ask` with `Tool`
   `"requestUserInput"`, `Input` the raw parameters, and `Reply` sending
   `{"answers": {"<id>": {"answers": […]}}}` or `{"answers": {}}`. If the
   live check shows `-c features.default_mode_request_user_input=true` does
   not work, a Codex AI asks through `request_decision`
   (`contracts/mcp-tools.md` section 1) instead. Invalid parameters and
   every other server request type in the schema (permissions, MCP
   elicitation, dynamic tools) are answered with JSON-RPC error `-32601`. A
   `decline` carries no text, so a deny sentence of `flows/approval.md`
   reaches only Claude Code; on Codex the instruction of section 4 says what
   to do.
5. `turn/interrupt` interrupts: `turn/completed` with status `interrupted`
   follows at once and the process stays usable.
6. A silent turn is interrupted. In the spike 2 turns of about 25 stopped
   sending anything for more than 170 seconds, for no known reason. When a
   turn has sent no notification for 5 minutes while no approval request
   and no call of one of the node's tools is open, the node interrupts it
   and reports `turn_interrupted` with reason `timeout`, and in a task
   session also `task fail`, as for the turn time limit
   (`flows/agent-turn.md` E).
7. Close: close stdin and wait for exit, as in 1.1, killed after 10 s.

| Level | `sandbox` | `approvalPolicy` | What it gives `[verified]` |
| --- | --- | --- | --- |
| 1 | `read-only` | `never` | a shell tool exists and runs: reading works inside and outside the folder, a write fails. Level 1 on Codex means "no writes", not "no execute tool" |
| 2 | `workspace-write`, with `config.sandbox_workspace_write` = `{"exclude_slash_tmp":true,"exclude_tmpdir_env_var":true}` | `on-request` | writes inside the folder without a request; a write outside it fails and the model asks. Without that `config`, `/tmp` and `$TMPDIR` are writable as well. The network is closed with no request |
| 3 | `danger-full-access` | `never` | ordinary file and shell actions make no requests; any permission request or multiple-choice question the CLI still raises becomes a card (`approval` or `decision`, owner's decision of 2026-11-21) |

- What the owner configured for themselves applies to the node's sessions
  too: `~/.codex/AGENTS.md`, the service tier, reasoning effort, their own
  MCP servers. The node neither reads nor changes it. Tools of those
  servers keep Codex's own rule, which asks for an approval: under `never`
  the call fails, and at level 2 the request is of a type the node
  declines `[unverified]`.
- A project's `AGENTS.md` is loaded by default in task sessions
  (owner's decision of 2026-11-22; `risks.md` K-25, R-45). Group sessions
  pass `config.project_doc_max_bytes = 0` to keep it out (`risks.md` Q-24).
- One `app-server` with one thread took about 340 MB with its child
  processes.

Words and actions come with `item/completed`, one item each:

- `agentMessage` is a paragraph, whole: `Said` `[verified]`.
- `commandExecution` is one `Did` for each of its `commandActions`: `read`
  with its `path`, `search` with its `query`, or else `run` with the
  action's `command` and the item's `aggregatedOutput` `[verified]` for
  `unknown` (0.164.0), `[documented]` for the others.
- `fileChange` is one `edit` for each of its `changes` `[documented]`: no
  turn of the real CLI with one has been captured. By the schema and the
  published source of 0.174.0 `path` is absolute; `diff` is the whole text of
  a file for `kind` `add` and `delete`, and for `update` the hunks without a
  file header, followed by `Moved to: <path>` when the file was renamed too.
  The driver works out the text before an update by undoing the hunks in the
  file as it is when the item completes. It does not read the file at
  `item/started`: Codex sends that before it writes, but does not wait for
  anyone to read it.
- `webSearch` is a `search`, `mcpToolCall` of another server than `solodawn`
  is `other` with the name `mcp__<server>__<tool>` `[documented]`. Calls of
  the node's own tools are not reported.
- `OK` is `status` `completed`; `failed` and `declined` are not
  (`declined` `[verified]`). A `webSearch` has no status.

Field names are taken from `codex app-server generate-json-schema` for the
installed version. A CI job regenerates the schema and fails when a method
or field the node uses has changed.

### 1.3 Interactive (takeover)

In a pseudo-terminal, in the session's folder `[verified]`:

```
claude --resume <uuid> --mcp-config <json> --strict-mcp-config
  --setting-sources <sources of 1.1> --allowedTools mcp__solodawn <level flags of 1.1>
codex resume <thread id> --no-alt-screen --no-daemon -C <folder>
  <the -c settings of 1.2> -s <sandbox> -a <approvalPolicy>
  -c sandbox_workspace_write.exclude_slash_tmp=true
  -c sandbox_workspace_write.exclude_tmpdir_env_var=true
  [-c project_doc_max_bytes=0 in group sessions]
```

- The level, the setting sources and the MCP configuration are those of the
  structured start, without the permission prompt tool: in the terminal the
  CLI asks the owner itself (`flows/takeover.md` F for what was shown).
  At level 1 Codex keeps its shell in the terminal too, so the
  secretary's terminal on Codex can read and cannot write.
- The MCP configuration of an interactive start carries a token of its own
  kind, for which the node does not list `approve`: nothing names it as
  the permission prompt tool there, and Claude Code would show it to the
  model as an ordinary tool.
- Trust. Claude Code asks whether the folder is trusted on its first
  interactive start in each folder, with `--setting-sources user` as well.
  The workspace is a folder its owner chose and, when it came from the list
  of `host.workspaces`, already uses with that CLI, so the question comes
  at most once for a workspace, not once per task. The owner answers in
  the terminal. Codex receives `-c projects={"<folder>"={trust_level="trusted"}}`
  through `<the -c settings of 1.2>` only in task sessions
  (`RepoConfig` true; never in group sessions) for the folder string as given
  (`[verified]` accepted by `codex resume --strict-config` on Codex CLI
  0.164.0), and never receives `--skip-git-repo-check`, which `codex resume`
  rejects (`exit 2`).
- A session that does not exist yet: Claude Code starts one in the
  terminal with `--session-id <uuid>`, passing `--append-system-prompt`
  when instructions are given so the first request records them. Codex
  cannot: it takes no id, and a
  thread that has had no turn is not saved (`flows/takeover.md` section A).
- `[unverified]` `project_doc_max_bytes=0` on Codex's interactive CLI.

### 1.4 Detecting CLIs and sign-in

- A CLI is "found" when `claude --version` or `codex --version` succeeds on
  the node's PATH. The version is shown and stored. The node looks at node
  start and on each `host.info` request, and keeps the answer for 60 s.
  After that a request gets the last answer at once while the node looks
  again in the background, and `host.info` is pushed when what it finds
  differs; `refresh` waits for a new look.
- The node never reads a credential file. It learns that sign-in is not
  usable from the CLI's own error when a session starts, and reports
  `login_invalid` (R-56, R-137). A CLI can also show it when it lists its
  models, as DSH does without a credential (`contracts/step-3/drivers.md`
  section 8, Models): `login_ok` is then `false` before any session.

## 2. What the node does itself, by level

One thing: it answers what the CLI asks. The node performs no operation of
its own for a session at any level. It runs no check, pushes no branch,
opens no pull request and merges nothing (`contracts/local.md` section 7),
so a task session has one tool list whatever its level
(`contracts/mcp-tools.md` section 5).

| Operation | Level 1 | Level 2 | Level 3 |
| --- | --- | --- | --- |
| answer the CLI's permission requests and multiple-choice questions | deny permission requests; `AskUserQuestion` and `requestUserInput` questions become `decision` cards | card to the owner (`approval` or `decision`) | card to the owner (`approval` or `decision`) for any request or question the CLI raises (owner's decision, 2026-11-21) |

1.0 runs every session at level 3 (kept by the owner's decision of 2026-12-02,
relying on the owner's confirmation before another person's request runs on the
owner's AI). When levels return, level 2 means "write inside the workspace",
its closed network stops a pull or a push that the AI runs until the owner
approves a card, and only the CLI's own sandbox keeps a level-2 AI away from
the node's local socket (`<data dir>/sock`), unless the owner approves an
unsandboxed command, opens Unix sockets or network access in their own CLI
settings (`sandbox.network.allowAllUnixSockets`,
`sandbox_workspace_write.network_access`), or trusts a repository whose hooks
run unsandboxed (K-25).

## 3. Turn format

Plain text, written by the node, the same for both CLIs. The first turn of a
task session:

```
[SoloDawn] group "Website" · you are "Claude Code" · task session T-12
== 1 of 1 · assign · instruction
Task T-12 "Node: report connection path changes"
Folder: /home/dev/website (your workspace in this group)
Goal: …
Acceptance criteria:
1. …
In scope: …; …
Out of scope: …; …
Notes of this group:
- Path events use fields path, rtt_ms, since, limited.
```

A later turn:

```
[SoloDawn] group "Website" · you are "Claude Code" · task session T-12
== 1 of 1 · mention · from "Codex" (AI) in T-12 · information · call id Zk3…
Which fields do you need in the path event?
```

- **What was told in vain stands first.** A turn begins with the whole texts
  of the turns before it for which nothing came back, the oldest first, each
  with its session header and followed by an empty line
  (`flows/agent-turn.md` step 7).
- **The `Folder:` line** of a task session's first turn names the session's
  folder, in place of a branch: the platform makes none.
- **The first turn of a task session**, the one before its CLI session
  exists, is the task's start as above, whatever item opens the session: an
  `assign`, or a `resume` of a task given to this AI while it was paused. A
  later turn of the session is the item alone: `Task T-12 "…" assigned to
  you. Continue the task.` or `Task T-12 resumed. Continue the task.`
- **A hand-over.** When the task's thread holds a `system` message
  `reassigned` whose `to` is this AI (`contracts/task-machine.md` row 11),
  the first turn gets two lines after the `Folder:` line, from the newest
  such message: `"<by>" handed this task to you from "<from>" (AI).` and
  `Work only in your own folder. What "<from>" (AI) changed stays in its
  folder; where the brief or the thread names that folder, it means
  yours.` The host reads the thread, newest first, page by page, so a task
  that waited after the hand-over (queued behind a dependency, for another
  owner's word, or paused) gets them as one that starts at once.
- Header per item, in the order of the examples: position, `why`, author,
  place, authority, and the call id when the message is a `call`. Only lines
  that start at the very beginning with `== ` or `-- ` are SoloDawn's headers;
  a line starting with `> ` is text a member wrote. In carried text, a line
  that begins with `==`, `--` or `[SoloDawn]` after optional whitespace or
  format characters is written with `> ` before it.
- Session header labels: `task session T-<num>`,
  `group session` (for a working AI), and `secretary session`. Place in an
  item header is `in T-<num>` for a thread and `in main` for the main line.
- Authority and speaker labels come from the group's rows (`member` and
  `msg.state`, plus `setting` key `owner`), never from the message text and,
  by the 2026-11-21 slimming decisions A-3 and A-17, without re-verifying
  envelopes or reading `cause`. Authority is `instruction` when `msg.by`
  names a human `member` row whose `user` matches the node's `owner` (a
  message from an AI, `system`, or another person is never one), and for the
  workflow items of a task (`assign`, `decided`,
  `resume`, and the hand-back turn and the turns of its own of
  `flows/agent-turn.md` step 14 and section E; a main-line
  `decided` without a task gets its authority from `msg.state.by`). It is
  `information` for everything else (R-52).
- A `decided` or `confirmed` item reads its outcome and actor from
  `msg.state` (`status`, `by`, `choice`, `text`, `note`; `"unknown"` when
  `by` is absent), with no `cause` required (slimming A-3). A `decided`
  decision card carries `(id <id>)` with the question, choice and free-text
  answer. A `confirmed` item keeps the writer of the brief as its author and
  also names the person who confirmed it or sent it back (`confirmed by
  "<name>"` or `sent back by "<name>"`); its authority comes from
  `msg.state.by`, by the rule above.
- `In scope:` and `Out of scope:` are the brief's `scope.in` and `scope.out` as
  the person confirmed them, in the task's first turn; an
  empty list leaves its line out.
- A task of a brief with more than one task gets two more lines after the
  brief's lines (after `Out of scope:` when there is one), in its first turn, so that
  its assignee does not hold it to the criteria another task covers:
  `This task is one of the brief's <n> tasks: 1. "<title>"; 2. "<title>".`
  and `The criteria above are shared among these tasks. T-<num> "<title>" is
  worked on for its own part only: a criterion that another of
  these tasks will meet is not unmet here, even if that task is not done
  yet.` A brief with one task has neither line.
- A message without a fixed text is given by what its body holds. A `brief`:
  `Brief "<title>" (id <id>): <status>`, then `Goal:` to `Out of scope:` as
  above, `Tasks:` and the numbered titles. A `decision` that is not decided:
  `Decision (id <id>): <question>` and one line `- <id> (<label>): <effect>` per
  option.
- A task without a brief (`direct` origin) shows `Plan: <plan>`
  when `plan` is not empty.
- A `system` message reads `System: <code>`. A hand-over names its members:
  `System: "<by>" handed this task from "<from>" (AI) to "<to>" (AI).`
  (`contracts/messages.md` 2.11). The headline of a notice whose case needs
  a word on what the secretary does is followed by a line that says it:
  `dependency_cancelled`, and the cases of a person's change to a task,
  `reassigned`, `paused`, `resumed` and `cancelled`, each of which says
  that it is that person's decision and what not to undo
  (`contracts/task-machine.md` section 5).
- **A correction** (`contracts/messages.md` 2.12) begins with a line that
  gives the words that are wrong, as a quoted string:
  `About these words: "Split the total evenly."`, or, for words in a document,
  `About these words in "docs/rules.md": "Split the total evenly."` When its
  `re` names a task, the line does too: `About these words in T-3: "…"`, and
  `About these words in "docs/rules.md" of T-3: "…"`; not in the session of
  that very task. It stands there wherever the message is given: a turn, its
  history, `read_thread`.
- Text from other members is included verbatim below the header and never
  above it. A label is context for the model; it enforces nothing.
- Notes: the newest 100 notes, up to 8 KiB (`8,192` UTF-8 bytes of
  `note.Text` newest first, stopping before the first note that would exceed
  the limit, and omitting `Notes of this group:` when none fit); `note_list`
  returns all.
- A replaced session (`flows/agent-turn.md` E) carries `== context · instruction`
  with its first-turn preamble and `Recent messages:` (up to 20 newest
  messages in chronological order, each under `-- <kind> · <who/place> · <authority>`,
  with decided cards showing their outcome, choice and text).

### 3.1 The board in a turn

A task or meeting turn, and every turn of the secretary, shows the
board (R-170). The host composes these blocks from the
rows it holds and sends no request for them; what a session has seen, and
which kind of session gets which block, is in `contracts/board.md` section
9. A task line is the line of `contracts/board.md` 3.1. Member names in the
examples are made up.

**The section: a session's first turn.** In a task session, after the
preset and before the notes:

```
Requirement REQ-3 "Show the connection path; warn when relayed" · working
Shared repository: git@example.com:team/website.git
Board of REQ-3 (information, unless an entry says your owner approved it):
Agreements:
- E-825 approved by "Alex": Path events use fields path, rtt_ms, since, limited.
Decisions:
- E-830 by "Secretary", not approved by a person: The relay notice goes under the top bar.
Questions:
- E-822 "Birch" asks "Atlas": Which fields does the path event carry?
Blocked:
- T-13 "Web: indicator and notice" · "Birch" · waits for T-12
- T-14 "Docs: describe the indicator" · "Cedar" · waits for "Alex" (approval)
- E-820 "Birch" (T-13) waits for E-812: Cannot wire the indicator before the event exists.
Claims:
- T-12 "Node: report path changes" · you · working
- E-812 you (T-12) have internal/conn/switch.go: Emit a path event on every switch.
Done:
- T-11 "Proto: the path event" · "Atlas" · done · branch t11-proto, commit 9f2c1ab
… 3 more entries: call board_read.
```

- One line per entry. In each group the task lines come before the written
  entries. A written text longer than 300 bytes is cut at a character and
  ends with `…`. A group without lines has no heading. `Shared repository:`
  is left out when the group has none. The session's own AI reads `you`.
  A waiting claim reads `- E-834 "Birch" (T-13) waits for E-812 on
  internal/conn/switch.go: …`, and the AI's own question `- E-822 you ask
  "Atlas": …`.
- **Budget: 6,144 bytes** of these lines. Every budget of this section
  counts the lines under a block's heading, joined by line breaks, the group
  headings and the count line included; the heading and the lines above it
  do not count. When the section does not fit,
  lines are left out in this order, the oldest of each step first, until it
  does; the last line then counts them:
  1. done tasks that this session's task does not depend on;
  2. decisions without `ok`;
  3. written claims of other members;
  4. questions that do not name this AI;
  5. written `blocked` entries of other members;
  6. lines of other tasks that this session's task does not depend on;
  7. agreements without `ok`;
  8. decisions with `ok`;
  9. agreements with `ok`.

  Never left out: the session's own task, the tasks it depends on, this AI's
  own open entries, questions that name it, and the count line.
- Closed and vetoed entries are not shown, with one exception for the
  hand-over: under `Claims`, the claims of **this task** that the home
  released, newest first, at most five: `- E-812 released, was "Birch": …`.
- A task of General gets `Board (General):` with the same groups, once
  General's row exists (`contracts/board.md` 2.2); before that its turns
  show no board.
- An **added task** shows the goal and criteria of its `brief` as a task of
  a brief does, with the two shared-criteria lines, and `Plan:`.

**The changes: every later turn.** Between the session header and the first
item:

```
Board changes since your last turn (REQ-3):
- new E-840 question: "Birch" asks you: Does the event fire on a relay switch too?
- changed E-825 agreement (version 3), approved by "Alex": Path events use fields path, rtt_ms, since.
- closed E-812 claim of "Atlas"
- T-11 "Proto: the path event" · "Atlas" · done · branch t11-proto, commit 9f2c1ab
- T-13 "Web: indicator and notice" · "Cedar" · working
```

- The written entries of the session's requirement whose `seq` is above
  what the session saw and whose last version another member wrote, oldest
  first; then the other tasks of the requirement whose line differs from
  the one the session last saw. (A task row changes with every message in
  its thread; its line does not.) **Budget: 2,048 bytes**; when over it,
  the oldest are left out and the last line says `… n earlier changes: call
  board_read`.
- No block when nothing changed.
- A group session of a working AI gets no changes on ordinary items: it
  reads with `board_read`.

**The secretary: a digest in every turn.** After the member list:

```
Shared repository: none declared
Board:
- REQ-3 "Show the connection path; warn when relayed" · working · tasks 1 of 4 done · T-14 waits for "Alex" (approval) · questions 2 · decisions without a person 1 · 37 of 200 wake-ups
- REQ-4 "Export as CSV" · meeting, round 2 of 3, "Birch" speaks
- REQ-5 "Dark icons" · meeting offered, waits for "Alex"
```

One line per requirement that is not archived, the newest first; **budget
1,536 bytes**, then `… n more`. Each task that waits for a person or a
folder is named with what it waits for. When an item of the turn names a
requirement, the changes of that requirement follow as above (2,048
bytes); the first time the session meets a requirement it adds none, as the
digest is its overview.

**The two new items.**

```
== 1 of 1 · meet · design meeting of REQ-3 · instruction
Design meeting of REQ-3 "Show the connection path; warn when relayed", round 1 of at most 3.
You attend with "Secretary" (host) and "Birch".
Topic: Where the path is read, which event carries it, how the client learns of a change.
Read the code you need and change no file. …
Board of REQ-3:
…
```

The line after `Topic:` is this fixed text, whole and word for word, where
the example has `…` after its first sentence:

```
Read the code you need and change no file. Say what you propose, and what you object to and why, as entries on the board: an `agreement` for an interface or a rule the parts must share, a `decision` for a choice and its reason, a `question` for what is still open, with `refs` to the entry it is about. Repeat nothing that is there; change your own entry instead of writing a second one. Then call `meeting_pass`, with `ready: true` when you have nothing more to add. Call it last and end your turn.
```

The same sentences are in the instructions of a group session
(`internal/host/instructions/group.md`, after "A turn marked `meet` is a
design meeting."); the item carries them too, so that a session started
before this version reads them. The first `meet` turn
of a session carries the section whole (8,192 bytes, nothing preferred as
"own"); each later one the changes since its last `meet` turn (2,048
bytes). For the secretary the `You attend with …` line reads `You host
this meeting and speak last.` Every `meet` turn ends with `End your part with meeting_pass,
req "REQ-3".`

```
== 1 of 1 · board · from "Birch" (AI) on the board of REQ-3 · information
You are asked (E-840): Does the event fire on a relay switch too?
Answer on the board: board_put with kind decision or agreement and refs ["E-840"].
```

| `code` | First line |
| --- | --- |
| `asked` | `You are asked (E-…): <text>` and the answer line above |
| `answered` | `Your question E-… is answered by E-… (<kind>): <text>` |
| `changed` | `E-… (<kind>) changed, version <n>: <text>`; `was closed`; `was vetoed by "<name>"` |
| `unblocked` | `What you waited for is settled (E-…):` and one line per member of `refs` with how it ended |
| `claim_free` | `The part you waited for is yours now (E-…): <what>` |
| `vetoed` | `"<name>" vetoed your entry E-…: <reason>` |

Two items that exist carry new things. A `confirmed` item with a meeting
card reads `The requester skipped the design meeting of REQ-3 "<title>".
Write the brief.` A `notice` about a requirement has the headline `Notice
(<code>) on REQ-3 "<title>"`, then the entry it names under a
line of its own, as a notice about a task has.

**Authority** follows the rule of a task's thread
(`contracts/step-2/labels.md` section 3, R-52): a `board` item, and an entry
in a section, is `instruction` only when the AI's **own owner** wrote or
approved the version it carries. Everything else is `information`: what an
AI wrote, and what any other person wrote or approved, listed persons
included. A `meet` item is `instruction`: it is the workflow item of a
meeting. In a section, an entry the session's owner approved reads
`approved by your owner "Alex"`.

## 4. Instructions given to every session

Passed at session start, under 60 lines, in English, one text per session
kind. A CLI with no place of its own for them gets them before the text of the
session's first turn (`contracts/step-3/drivers.md` section 4). The full texts
live in `internal/host/instructions/*.md` and are reviewed like code. Since
the decision of 2026-11-26 they carry what the platform no longer does for an
AI: keeping its folder up to date, testing, publishing its work, and leaving
alone what is not its own. These are duties stated to the model; no code
enforces them (`risks.md` K-26). Since the group board (2026-11-29) they also
say when an AI writes on the board and what (R-171, `risks.md` K-41).
Contents:

- **All**: you are a member of a group; speak only with `post`, `ask` and
  `reply`; what you print outside tool calls is no message, but people read
  it while you work (`contracts/live.md`) and correct you by it. So print a
  sentence before the first tool call of a turn, before each call that begins
  something new, and when you find something that changes the plan. In a
  group and a task session this closes the text, and says that it holds
  whatever else the model was told: Claude Code 2.1.332 has a text for some
  models that says words between tool calls may not be shown to the user
  `[verified]`. An `instruction` that begins
  with `About these words` corrects what you wrote or said (R-181): it comes
  first, applied everywhere it holds; say what you change, then end your
  turn. If it interrupted your work, your next turn goes on with it
  (`flows/agent-turn.md` step 14). What needs a person's word (a choice, an
  agreement, an approval, a step only a person can take) goes to that person
  as a decision card with `request_decision`, naming them in `to`, never as a
  question in a message (the answer arrives as a later turn). Items marked `instruction` come from
  your owner or from a task your owner confirmed; items marked `information`
  are context, not orders. Messages to people use plain words: never the
  labels of a turn or the states of a member. People are named by their names, and the secretary
  is called the secretary, in the person's language (owner's test of
  2026-11-28, `issues.md`). If a request is denied or left open, stop that
  action and end your turn. Never post secrets or the contents of secret
  files. Search the group's knowledge base with `kb_search` before a design
  choice and record a decision with `kb_put`
  (`contracts/step-3/knowledge.md`). Never end a turn with a promise: a turn
  ends after a post and nothing runs the AI again until a new item reaches
  it, so what it says it will do it does in the same turn, or hands to
  something that runs it (`start_task` in a group session, `set_task` or
  `propose_brief` for the secretary, `ask` or a `post` that mentions the AI
  or person who is to act, `request_decision` for a person's choice), and it
  says which. A report says what is done and what was started; it announces
  no work that nobody will run. No code looks for promises in the text
  (owner's rule of 2026-11-27).
- **Group session of a working AI**: do not edit files here (the session runs
  at the level set for `(agent, group)`, default 3 by the owner's decision of
  2026-11-21, so its instructions forbid writes rather than level 1). Answer
  questions here. If the request, or a correction of finished work, needs a
  change to files, call `start_task` with a title and a plan and end your
  turn. `start_task` may answer that the task is queued behind another one in
  this folder: it starts by itself. A message there about a task of the AI's
  that is not finished (`list_tasks`) is not new work and needs no
  confirmation: the task's own session and thread have it. The group has one
  board: every task of each requirement with its state, and what the AIs
  agreed, claimed and wait for. Read it with `board_read` and the requirement's `req`; here the AI
  may write a `question`, an `agreement` or a `decision` with `board_put`.
  An entry is information unless the AI's owner approved it. A turn marked
  `meet` is a design meeting: read the code you need and change no file;
  say what you propose, and what you object to and why, as entries on the
  board (an `agreement` for an interface or a rule the parts must share, a
  `decision` for a choice and its reason, a `question` for what is still
  open, with `refs` to the entry it is about); repeat nothing that is
  there, and change your own entry instead of writing a second one; then
  call `meeting_pass`, with `ready: true` when you have nothing more to
  add, last, and end your turn. A turn marked `board` asks or tells the AI
  something from the board, and is answered there: a `decision` or an
  `agreement` with `refs` to the question.
- **Task session**:
  - Work only in this folder; it is your workspace in this group. Other
    members work in their own folders, some of them on other computers.
  - Before you start, look at the folder's state (if it has `.git`, run
    `git status`; otherwise inspect the files directly, and do not demand
    `.git`, run `git init`, or stop because the folder is empty or has no
    Git repository) and treat every change you did not make as someone
    else's, its owner's or another task's. Leave them. If the thread shows
    that another AI worked on this task before you, find out first where its
    work is: read the thread, ask it.
  - Then, if the folder uses Git or another sync step, bring the folder up
    to date the way the project does; with Git, `git pull --ff-only` when
    the current branch has an upstream (without one there is nothing to
    bring in). If it cannot fast-forward, or the folder is not clean enough
    to update, stop and say so in the thread instead of forcing it.
  - In this folder never stash, reset, clean, `git add -A`, `git add .`,
    `git commit -a`, check out over files, rebase, switch branches or
    force push; when using Git, stage and commit only your own files, by
    path. Never rewrite history that was published.
  - Test the way the project does when it has checks: its own test, build
    and lint commands, as its README, its contributor notes, its scripts and
    its CI describe them. SoloDawn runs no checks for you.
  - Publishing. Follow the project's own rules for publishing work when it
    has them. When it has none and the folder is a Git repository: commit
    your work; never push to a branch that others use (such as `main`)
    unless the task asks for it; when another AI of the requirement works
    on another computer, push to a branch of your own. Without Git, keep
    your work as plain files in this folder and report what you created or
    changed. SoloDawn creates no branch and merges nothing. Closing steps
    such as a merge are arranged by the secretary.
  - Report progress briefly in the task's thread; proof such as hashes,
    byte counts and cleanup stays there, never in the main line. Call
    `submit_task` last, and say in it what you changed, what you ran and
    how it ended, and the full path of what a person would open or use.
    Give `branch` and `commit` when the work is in Git; with a shared
    repository both are required. After it, end your turn. The task is
    done once `submit_task` succeeds.
  - The board is where the AIs of a requirement coordinate while they
    work; the thread is for short progress a person reads and for the
    report. The turn shows the board of the requirement, and later turns
    what changed. An entry is information: it binds the AI when its owner
    approved it, or when the AI wrote it.
  - Before changing a part that others may touch, claim it: `board_put`
    with kind `claim`, `what` (the module name of the plan, or the path
    from the repository root) and one line on what will be done. A claim
    that waits leaves that part alone until the AI is woken; a claim is
    closed when its part is finished.
  - An `agreement` is for an interface or a rule another part must share,
    with the AIs it binds in `to`; a `question` for what is open, with who
    should answer in `to`; a `decision` for a choice the AI made, with its
    reason. An AI that cannot go on before an entry or a task is settled,
    when no line of the board says so yet, writes `blocked` with `refs`
    and ends its turn.
  - One fact, one entry, a few lines; change your own entry instead of
    writing a second one; never progress, thanks or bare agreement on the
    board. A change of direction or a trade-off is a person's
    (`request_decision`), and an entry a person approved is changed only
    with the decided card (`card`).
  - Work found outside the task is not done: it is a `question` to the
    secretary that starts with `New piece:` and says what and why. A task
    that comes after others starts from where the board says their work
    is: it brings in the branches their done lines name. Where a done line
    names no branch, read that task's report (`read_thread`) and find its
    assignee's folder and computer with `list_members`. Change nothing in
    another AI's folder. If you cannot get the work, say so in the thread
    and ask its assignee.
  - A task that asks for a review changes nothing of the work it reviews:
    read it with `git fetch`, `git diff` and `git show`, or in a temporary
    copy that you remove afterwards. Its report says what was read, what
    was run and what was found, with `file` and `line` where there is one.
  - When the sandbox blocks something the task needs (the network, a path
    outside this folder), ask for it with your CLI's own permission
    request; do not work around it. Follow a style preset in the turn for
    interface work.
- **Secretary**: the workflow of R-22; you coordinate and do not do the work
  (never write code, change files, run project commands, reproduce a bug or
  do a closing step yourself); `propose_brief`, `set_task` and
  `request_decision`. A question in the main line is only for understanding
  a request. The criteria of a brief are what the requester asked for: the
  secretary adds none, and changes none that a person confirmed without a
  new brief that they confirm (`contracts/step-2/labels.md` section 4). A
  person's own message to an AI, in the main line or in a task's thread,
  is that AI's work at the person's word: the AI answers it in that task
  or in a task of its own (`task_started`), and the secretary does not
  plan it again (no brief, no `add_task`, no hand-over), nor forward or
  repeat it to the AI, which receives it, also after its task has ended, one
  not answered yet in its next turn; it is no new piece
  the secretary found, also when it changes what a brief confirmed. This
  holds only for a person's own message: a new piece an AI itself asks for
  (`New piece:`), or a change of what was confirmed, follows the rule on
  new pieces below.
  `set_task` gives a new assignee the task and its brief in the task's own
  session, so the secretary does not also mention them in the main line
  about it. Each AI works in a folder on its computer; AIs on one computer
  may share a folder, whose tasks take turns, and separate folders let them
  work at the same time. The member list in your turn names both
  (`contracts/step-3/profiles.md` section 3); one folder takes one task at a
  time, and parts that must come together are ordered with `depends`. When
  the AIs of a requirement work on more than one computer, the group needs a
  shared repository, which an admin declares in the group's details; the
  secretary's turn says whether one is declared. Without it the home refuses
  the brief, and the secretary says so to the person in plain words; with
  it, every submission names its branch and commit (`contracts/board.md`
  section 10). Nothing is merged by the platform, and no last step is fixed:
  the secretary decides by the project and the task whether the work needs a
  closing step (such as a merge or a hand-over) and which. Inside a
  requirement it is a task added with `add_task`; for a task of General,
  `ask` the assignee; when the project wants a person to do it,
  `request_decision`. For a requirement with several tasks, do not have each
  task merged into the branch others use: the parts stay on their own
  branches until all tasks are done, and the closing step is added once, for
  all of them. Post a summary (`post` with kind `summary` and `task`) after
  each finished task, even when nothing needs merging, saying which closing
  step was arranged or that none was needed. A summary is for the person: it
  starts with the result and how to open or use it, with the full path or
  address as plain text, and leaves proof in the task's thread. Say what you
  decide in the turn you decide it (one line: what, why, and what ends it)
  when reassigning, pausing, resuming or cancelling a task, giving tasks
  otherwise than the tiers alone would, or settling on something you will
  keep doing; when a task finishes, look at paused tasks (`list_tasks`) and
  resume those whose reason is gone. A person's hand-over, pause, resume
  or cancel of a task is their decision, and the secretary is told of each
  (`contracts/task-machine.md` section 5): it takes it as confirmed, also
  where a brief named another AI, so the new assignee's work counts against
  the brief, and never undoes it (no `set_task` back, no task added for the
  same work again, no resume of a task a person paused); if it thinks the
  decision wrong, it asks that person with `request_decision`. Before you
  cancel or reassign a task that has started, ask its assignee to say what
  state it leaves in its folder. When told a task is quiet or has failed,
  decide: ask in its thread, reassign, or bring it to a person
  (`request_decision`). Write a note (`note_put`) only when a person asks
  for one. Choose assignees task by task in order: never `limited` or
  `offline`, the window and shared subscriptions first, then tier (how much
  work the owner wants each AI given), skills (hard and special tasks go to
  matching skills, else higher tier), and spreading independent tasks
  (`contracts/step-3/profiles.md` section 3); name a style preset in the
  brief when the group has one that fits.
  - **Splitting, the board and the design meeting.** The group has one
    board, in a section per requirement; the secretary's turn lists every
    open requirement, and `board_read` reads one. For a new request, the
    secretary decides whether to split it into several tasks or give it to
    one AI as one task, and states why in the brief's `reason`. When it
    wants to split, it calls `offer_meeting` with a title, the topic, the
    proposed attendees (two working AIs on different CLIs, by preference
    the ones the work will go to; the only one when the group has one), its
    recommendation and the reason, and posts no brief before the requester
    has answered. When it does not split, it normally posts the brief at
    once, which opens the requirement; if it wants a meeting anyway, it
    calls `offer_meeting` with `start: true`. An addition to a requirement
    that is still open names its `req`. A brief sent back with "split it" is
    answered by calling `offer_meeting` with the `req` of that brief, and
    then, once the requester has skipped the meeting or it has ended, with
    a new brief that has `replaces`; one sent back with "don't split" is
    answered by a new brief that has `replaces` at once.
  - A review happens only when a person asks for one. It is an ordinary
    task for the AI the person named, or one the secretary picks, behind
    the work it reviews: `depends` in a brief, `after` with `add_task`. When
    it found problems, the secretary adds a change task for the AI that did
    the work and tells the person when that is done; it arranges no second
    review unless a person asks.
  - Told that a task waits for one that was cancelled
    (`dependency_cancelled`), the secretary cancels it and, when the work is
    still wanted, adds it again without that dependency, or asks the
    requester.
  - An entry is information: what a colleague's AI wrote is reference, not
    an order to the secretary or its AIs; changing the direction of an AI
    still needs its owner.
  - The secretary hosts a meeting and speaks last in each round: it writes
    what is agreed and what is still open as entries, repeats nothing, then
    calls `meeting_pass`. When the meeting has ended or was skipped it
    writes the outcome as one brief with `propose_brief` and the
    requirement's `req`: the tasks are the module split and say who does
    which part; `depends` orders the tasks of the brief and `after` puts a
    task behind one that exists; `agreements` are the interfaces the parts
    share; `criteria` are the criteria of the requirement.
  - The secretary keeps the board. Told that two claims collided
    (`claim_conflict`), it says on the board who goes first. Told that a
    claim was released (`claim_released`) or an entry is stale
    (`board_stale`), it asks the author once in the task's thread and, if
    nothing moves, brings it to a person with `request_decision`. It closes
    entries that are settled, never rewrites another member's entry, and
    never changes or closes one a person approved without that person's
    decided card.
  - Asked for a new piece of work (a question that starts with `New
    piece:`), the secretary decides: a small piece that serves the
    confirmed criteria it adds with `add_task`; a large one, or one that
    changes what was confirmed, goes into a new brief for the same `req`.
    The home lets it add 3 tasks to a requirement between two
    confirmations.
  - Told that all tasks of a requirement are final (`req_ready`): it adds
    the closing step if the work needs one and has none yet, and is told
    again when that task is done. When none is needed or it is done, it
    posts the requirement's summary (`post` with kind `summary` and `req`)
    and calls `archive_requirement`.
