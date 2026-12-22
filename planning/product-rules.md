# Product rules (fixed)

These are decisions already made by the owner. They are restated here so that
implementers who cannot see the decision log have one place to read them.
They are not open for redesign; see `README.md` rule 1.

Where a rule cites `Q-n`, the coordinator settled an open point under the
owner's delegation; the question and the decision are in `risks.md`.

Tags: `[S1]` applies from step 1 (one person, several machines), `[S2]` from
step 2 (teams), `[S3]` from step 3 (extensions), `[B]` from the group board
(2026-11-29), `[L]` from live work (2026-12-22).

## Principles

- **R-1** `[S1]` The platform does not follow AI tool versions. It starts the
  vendors' official, unmodified CLI programs and talks to them through the
  interfaces those programs document: Claude Code, Codex, OpenCode, Qwen Code,
  and DSH (`deepseek-ai/deepseek-harness`, MIT) through DSH's own
  `dsh --profile acp` interface. This is DSH's own interface, not general ACP
  support: no vendor SDK is bundled, no general ACP support is built, and no
  other agent is connected that way (2026-12-10).
- **R-2** `[S1]` The platform contains no language model. It does only work
  that needs no judgement: moving messages, task state, timers, limits,
  permission checks. Anything that needs judgement is done by an AI member.
- **R-3** `[S1]` Least code. The same feature in fewer lines wins. No line
  budget is set.
- **R-4** `[S1]` Windows, macOS and Linux are all first-class. Resource use
  must be small.

## Groups and workspaces

By the owner's decision of 2026-11-26
([record](../docs/decisions/implemented/feature/2026-11-26-groups-workspaces.md)):

- **R-10** `[S1]` There is one kind of group: people and AIs. A group is
  created by choosing people and connected AIs, and people and AIs can be
  added later. A group needs no AI: one without is a group of people. No
  branch, forge or check command is registered with a group. A group may
  name its shared repository, as one line of text that the platform stores
  and never uses (R-174) `[B]`.
- **R-11** `[S1]` Only a connected AI can be added: a CLI that a paired
  computer of its owner found and whose account type is declared
  (R-50), or an external agent (R-166). It joins with a **workspace**: a
  folder on its computer, which its owner chooses when adding it, from the
  folders that CLI was used in on that computer or by typing one. The AI
  works directly in that folder, and every member of the group sees its
  path. Nothing is cloned, and the folder need not be a Git repository. Two
  AIs of one group may have the same folder; a folder is the workspace of
  AIs of one group only.
- **R-12** `[S1]` An AI may be in several groups. Contexts never mix across
  groups. Session granularity (settled by the coordinator, Q-8): the
  secretary has one long session per group; a working AI has one session per
  task, whose working folder is the member's workspace and which ends when
  the task ends. What carries over between tasks is not a session: it is
  the notes (R-102), which every new task session is given, and the board
  section of its requirement (R-170) `[B]`. A working AI also has one group
  session per group (non-editing by instruction; default level 3,
  `contracts/drivers.md` sections 1 and 4), in the member's workspace, for
  what belongs to no task: questions, main-line mentions, calls from other
  tasks. To change code it starts a task, which gets its own session (Q-15).
  One folder takes one task at a time: a task whose assignee's folder is in
  use by another task waits its turn.
- **R-13** Removed on 2026-11-26: a task has no branch and no worktree of
  its own (R-11, R-90).
- **R-14** Removed on 2026-11-26: there is no team-wide kind of group and
  no relaying to one (R-10).
- **R-15** `[S1]` (2026-12-10) Only the person with role `owner` may delete a
  group, after one confirmation in the client. Deletion works at any time,
  also while AIs work or tasks are open; nothing has to be cancelled first.
  The command goes to the home, so a group whose home is offline cannot be
  deleted until it is back. Chat, board, tasks, notes and knowledge of the
  group are deleted on the home and on every node and browser that has a copy;
  it cannot be undone. Files in the AIs' folders are never touched. At once,
  running turns are interrupted, sessions end, folders are free for other
  groups, queued items and pending cards are gone, invitations and codes stop
  working, the group leaves everybody's list, and any waiting external AI is
  told that the group is gone. An offline node or browser cleans up when it
  next connects, from the home's deletion record. Removing a single AI keeps
  its present rule.

## The secretary

- **R-20** `[S1]` Each group has at most one secretary. It is an AI member
  kept alive by some node, with the secretary instructions loaded. Secretary
  contexts of different groups never mix.
- **R-21** `[S1]` The secretary coordinates and never writes code, in its
  terminal either: to change code the owner takes over a working AI (Q-20).
- **R-22** `[S1]` Workflow: take the request; ask only if unclear; decide
  whether to split (a simple request goes to one AI as one task; a complex one
  is split; no rule defines what is simple); post a task brief with a one-line
  `reason` and wait for the requester to confirm; AIs work, test their own
  work the way the project does, and submit a completion report; follow up on
  silence and reassign on failure; bring questions of direction, trade-off,
  money, permission or safety to a person; post a summary. The smallest
  working group is the secretary and one working AI. A review happens only
  when a person asks for one: it is an ordinary task assigned to the AI the
  person named (or one the secretary picks), ordered behind the work with
  `depends`; its result is its completion report. If it found problems, the
  secretary adds a change task for the AI that did the work within the limit
  of added tasks (R-23) and tells the person when it is done; it does not
  arrange another review unless a person asks.
  `[B]` When the secretary wants to split, it asks the requester whether to
  hold a design meeting (R-175); when it does not split, it decides alone and
  normally posts the brief at once, or starts a meeting itself. A finished
  requirement is archived (R-179).
  (2026-12-03, updated 2026-12-10) The secretary is a standing coordinator.
  Within its authority it decides and reports; beyond it, it recommends and a
  person decides. It chooses, for each task, the AI's model and thinking
  level, only from what that AI's CLI lists and after reading what is known
  about those models now; what the person names comes first. A decision that a
  working AI asks of a person goes to the secretary first, which settles it or
  hands it on with its opinion; a secretary that does not answer within 5
  minutes, or is not there, is passed by. A group may set the thinking level
  the secretary coordinates with; mentioned in the chat, every AI answers with
  its own setting
  ([record](../docs/decisions/implemented/feature/2026-12-03-how-the-secretary-decides.md)).
  (2026-12-17) What a person decides about a task stands: a hand-over, a
  pause, a resume or a cancel by a person is told to the secretary as that
  person's decision, the hand-over is written in the task's thread, and the
  secretary does not undo any of them; a person's own message to an AI is
  that AI's work, which the secretary does not plan again or pass on to it
  ([record](../docs/decisions/implemented/bug-fix/2026-12-17-a-persons-change-to-a-task-stands.md)).
- **R-23** `[S1]` Nothing starts before the brief is confirmed. `[B]` This
  holds for the first work of a requirement and for every brief. At most one
  brief of a requirement is pending: a newer brief of the same requirement, or
  one that names the older in `replaces`, makes the pending one replaced, and
  confirming a replaced brief is refused. Inside a requirement whose brief was
  confirmed, the secretary may add up to 3 tasks without a new confirmation;
  each is shown in the main line and on the board, and a person can cancel it.
  A larger addition is a new brief, which remains allowed after confirmation.
  (2026-12-03, updated 2026-12-10) The brief card's first line is computed by
  the client from the task list ("not split, given to <AI>" for one task;
  "split into N tasks, M AIs" for several), its second line is `reason`, and
  goal, criteria, scope and the task list are collapsed at first. The buttons
  are: confirm; "don't split" on a split brief or "split it" on an unsplit one
  (using the existing change request with fixed text); and ask for a change.
  Inside the task list, the brief shows the model and thinking level the
  secretary chose and why; the person may change them and confirms once, which
  applies all of them. For a task it adds itself the secretary asks nobody:
  the platform reports in the main line what was added, to whom, with which
  model and level, and why.
- **R-24** `[S1]` (updated 2026-12-10) A task is done when its assignee
  submits its completion report, without a human click and without another AI
  turn; the platform shows it under the secretary's name. The platform merges
  nothing: no last step is fixed, and the secretary decides by the task and
  the project whether there is a closing step (such as a merge) and what it
  is. Inside a requirement it adds that step as a task of the requirement;
  for a requirement with several tasks, once, when all of them are done.

## Main line and threads

- **R-30** `[S1]` The main line carries: requests, task briefs, decision
  requests, approval cards, summaries; confirm cards `[S2]` (2026-11-20,
  for step 2: R-51); and the plain messages, questions and calls of AIs
  that belong to no task. `[B]` It also carries meeting cards (R-175), the
  summary of a requirement and the cost reminder (R-178). A task is one
  line there, with its state and a link to its entry on the board; its card
  and its thread are on the board (R-170). `[L]` A correction of an AI's work
  is one line there, with its state (R-181).
- **R-31** `[S1]` Progress goes in the thread of the task it belongs to.
  `[B]` What AIs settle among themselves while they work goes on the board
  (R-170, R-171); the thread keeps short progress for people, the completion
  report and calls.
- **R-32** `[S1]` Message kinds in a thread: progress, question, call,
  completion report, approval request, decision request.
- **R-33** `[S1]` Mentioning a dormant AI wakes it. It is given the message
  and reads what else it needs with its tools. `[B]` In a task or meeting turn
  it is also given the board changes since its last turn (R-170). The
  secretary is given a digest of the board in every turn, and the changes of a
  requirement only when an item of the turn names that requirement. In the
  group session of a working AI, outside a meeting, an AI reads the board with
  a tool (`contracts/board.md` 9.2).
- **R-34** `[S1]` A person is notified only when mentioned, when a decision or
  approval waits for them, or when a task completes. They can adjust this.

## Permissions and approvals

- **R-40** `[S1]` Three levels, set per group and per AI by the owner of the
  machine: (1) read only; (2) work inside the workspace; (3) unrestricted. The
  owner may set level 3 for all groups at once. Level 2 limits what the AI
  itself does. In 1.0 (decisions of 2026-11-21 and 2026-11-22), every session
  runs at level 3 by default and level control (`perm.set`, `settings.set`) is
  postponed (`contracts/drivers.md` section 1; `contracts/commands.md` section 2).
- **R-41** `[S1]` At level 2 the AI changes files in the workspace without
  asking. What reaches further (a change outside the workspace, or the
  network: installing software, pushing code) is meant to happen only
  after the AI has asked through its CLI and the owner has approved the
  card. Level 2 does not promise to limit reading, and Codex reads
  anywhere at level 1 too. What each CLI was measured to confine, and what
  is not shown yet, is in `contracts/drivers.md` section 1 (Q-25). As settled:
  - the platform never inspects commands. Bulk deletion inside the
    workspace is left to the CLI's sandbox and to the project's own version
    control, not to a card (Q-11). A card shows the kind of request and the
    CLI's own one-line
    description, never a label derived from reading the command (Q-18);
  - secrets are guarded where they would leave the machine (R-137).
- **R-42** `[S1]` Approval flow: the AI stops and asks; an approval card
  appears in the main line under the secretary's name and mentions the
  machine owner; the platform writes the card itself, no AI turn is spent
  (Q-6); the owner approves or refuses from any of their devices; only the
  owner or someone the owner named may decide; while unanswered the task is
  suspended and the secretary may reassign it.
- **R-43** `[S1]` Approval requests come from the CLI's own permission
  interface. The platform never reads terminal output to detect them.
- **R-44** `[S2]` Work a colleague assigns to my AI runs at level 2 at most.
  Not in 1.0 (2026-11-22): every session runs at the highest level, with no
  level control; R-44 returns with level control.
- **R-45** `[S1]` By the owner's decision of 2026-11-22, AI configuration
  shipped inside a repository (plugins, hooks, project MCP servers, the
  project's own instruction file) is always loaded in task sessions and never
  loaded in group sessions (`contracts/drivers.md` 1.1, 1.2; `risks.md` Q-24,
  K-25). Give an AI only folders you trust.

## Whose instructions an AI follows

- **R-50** `[S1]` Account type is declared by the owner when registering an
  AI: personal subscription, team plan, or API key. The platform does not
  verify it and never reads credentials. A CLI that allows only one type
  leaves nothing to ask: the computer declares that type by itself. How DSH
  is signed in, and what it costs, is DSH's own matter (owner, 2026-12-17):
  its type is API key only because its owner may then let others direct it
  (R-53), and no page calls its sign-in an API key.
- **R-51** `[S2]` Personal subscription or team plan: the AI obeys its owner
  only (a team-plan seat belongs to one named person). When someone else
  mentions it, the platform mentions the owner; if the owner confirms, it is
  as if the owner had sent that message. There is no switch to auto-accept a
  given person.
- **R-52** `[S2]` After a task has started, remarks added by others are
  information, not orders. Changing direction or adding work needs the owner
  again. `[L]` A correction (R-181) changes direction, so it asks the owner,
  and is an order once they agree.
- **R-53** `[S2]` API key: the owner may list members who can direct the AI
  without per-request confirmation.
- **R-54** `[S3]` Google models are supported through API keys only.
- **R-55** `[S1]` The platform does no region blocking.
- **R-56** `[S1]` If a CLI's sign-in stops working in background mode, the
  node tells the owner. It never silently switches to pay-as-you-go.

## Runaway limits (defaults, adjustable by group admin and owner)

- **R-60** `[S1]` AI-to-AI exchanges in one thread pause after 10 rounds with
  no human message; the secretary alerts the person responsible. Each AI has
  an hourly wake-up cap. `[B]` The board counts too: an AI's board command
  that wakes an AI on a task is a round of that task, and a person's board
  command on a requirement is a person's word in its tasks.
- **R-61** `[S1]` Usage is shown per AI. The owner may cap usage per day and
  per task; reaching a cap stops the AI until the owner decides (usage caps,
  `settings.set` and `cap_reached` are postponed after 1.0,
  `contracts/commands.md` 1.9, section 2). When a subscription is rate-limited
  the AI pauses, the secretary says when it resumes and may reassign.
- **R-62** `[S1]` One run lasts at most 60 minutes, then stops and reports.
- **R-63** `[S1]` Three consecutive failures on a task stop it and alert the
  owner.
- **R-64** `[S1]` Emergency stop: a privileged member can pause every AI in a
  group; a machine owner can take all of their AIs offline with one action,
  and only they can.

## Bypassing the secretary

- **R-70** `[S1]` An owner may mention their own AI directly for questions
  that change no code: no secretary, no task card.
- **R-71** `[S1]` Direct work that changes code is allowed; a task card is
  created automatically and the secretary is told.
- **R-72** `[S1]` If the AI is busy with a secretary-assigned task, the owner
  is asked: queue (default) or jump the queue (the current task pauses).

## Terminal takeover

- **R-80** `[S1]` Every AI card has "open terminal": the AI's native CLI,
  with typing, slash commands and plugins.
- **R-81** `[S1]` Only the owner may take over. Others may watch with the
  owner's consent `[S2]`.
- **R-82** `[S1]` During takeover the card says so, and incoming messages
  queue until hand-back.
- **R-83** `[S1]` A takeover runs in the folder of the session that is taken
  over, the member's workspace. A takeover of a working AI that has no
  unfinished task opens its group session without starting a task itself (the
  AI may open one for bigger work).
- **R-84** `[S1]` On hand-back the AI posts its own account of what was
  asked and what was done: in the thread of the task, or in the main line
  for a session without one. The node reads no facts from the folder.
- **R-85** `[S1]` The platform never reads terminal content and never bases a
  decision on it.

## Code flow

- **R-90** `[S1]` The AI brings its folder up to date, tests its own work the
  way the project does, says what it ran in its completion report, and
  publishes its work the way the project does. A project without rules of its
  own for publishing gets these: the AI commits its work, pushes nothing to a
  branch that others use before the secretary arranges it, and pushes to a
  branch of its own when another AI on a different computer needs it. The
  platform creates no branch, runs no check, opens no pull request and merges
  nothing; its instructions tell each AI these duties, and no code enforces
  them (`contracts/drivers.md` section 4).
- **R-91**, **R-92** Removed on 2026-11-26 with the flow they varied: no
  forge is configured and none is needed.

## Quality

- **R-100** `[S1]` Requirements are clarified before work.
- **R-101** Removed on 2026-12-10: no built-in review, scoring, pass mark,
  foundation flag or veto.
- **R-102** `[S1]` (updated 2026-12-10) Context notes form the group's
  long-term memory alongside the knowledge base. They are exempt from the
  retention period of R-135 and stay until a person deletes them (Q-13), which
  is done in the group's own panel under "Project memory" (Q-17). The
  secretary writes a note only when a person asks for it, and picks no entries
  to become notes when it archives. People add, change and delete notes, and
  choose what is kept when they archive a requirement (R-179). The ledger of
  scored points is removed; points already stored stay on disk and are not
  read.
- **R-103** `[S1]` A group has no check commands, and the node runs no hard
  check on a diff: the AI tests the way the project does (R-90). No built-in
  rule engine.

## AI calling AI

- **R-110** `[S1]` A tool lets an AI ask another AI mid-task and continue with
  the answer. Same interface on one machine or across machines.
- **R-111** `[S1]` Only text travels in messages. Code travels the way the
  project shares it.
- **R-112** `[S1]` Small requests wait for the answer; large ones return a
  receipt and notify on completion.
- **R-113** `[S1]` Every call is a visible thread message: the caller
  mentions the callee, the callee replies in the thread.
- **R-114** `[S1]` Calls in a task's thread count toward the 10-round limit.
  Outside a thread, the nesting depth and the hourly wake-up cap bound
  them. Nesting depth is at most 4.
- **R-115** `[S2]` Authority carries over: my own AIs freely; a colleague's
  personal-subscription or team-plan AI needs that colleague; API-key AIs
  follow their lists.
- **R-165** `[S3]` The node lists the models and thinking levels each
  installed CLI offers, by the CLI's own listing, again whenever the
  owner asks. The owner chooses model and level for each AI member, may
  add several members from one CLI, and gives each a profile: how much
  work it should be given and what it is good at. The node suggests the
  share from the model's name; what the owner set is never overwritten.
  The secretary is shown every AI's profile, skills and live quota window,
  and chooses assignees task by task: never to an AI that is
  limited or offline, respecting quota headroom and shared subscriptions
  first, giving AIs set to more a larger share and AIs set to less a
  smaller share, assigning hard and special tasks to AIs whose skills name
  them (and to the higher tier when skills say nothing), and spreading
  independent tasks over different AIs (updated 2026-11-27,
  docs/decisions/implemented/feature/2026-11-27-r165-assignment-by-skills.md;
  updated 2026-12-10: no reviewer and no escalation after failed review).
  Contracts: `contracts/step-3/profiles.md`, `contracts/step-3/drivers.md`
  section 10.
- **R-166** `[S3]` Any agent that speaks MCP joins a group as an external
  AI, without a driver (owner, 2026-11-19 and 2026-11-23). The owner adds
  it in the browser and pastes one setup prompt into the agent. The agent
  adds the node's MCP server to its own configuration and writes its own
  runner, which waits for items with a command of the node and starts the
  agent once per item. Waiting never keeps an AI session running. The node
  names the folder to work in; it neither starts, stops nor sandboxes the
  agent, and the agent reports its own quota, which the secretary sees
  with every AI's when it assigns work; there are no caps. Terminal
  takeover, permission levels, approval routing by the CLI's own channel,
  usage read from events and the owner's choice of model belong to the
  five CLIs of R-1, which have a driver, each as far as its driver offers
  them (`contracts/step-3/drivers.md` section 4); no driver is built for a
  further CLI (2026-12-10).
  Contract: `contracts/step-3/external.md`.

## Sessions

- **R-120** `[S1]` A session is started once and kept. It is not cold-started
  per message.
- **R-121** `[S1]` States: working, waiting, dormant. After an idle period
  (default 15 minutes) the node records the session id and closes the
  process; a new message resumes it by id.
- **R-122** `[S1]` Each machine has a cap on concurrently open sessions; over
  the cap, the least recently used goes dormant.
- **R-123** `[S1]` If a session cannot be resumed, a new one takes over from
  the task card and the notes.
- **R-124** `[S1]` Driving is hybrid. Automatic work uses the CLI's structured
  mode. Takeover uses the interactive CLI in a pseudo-terminal, bytes only.
  One session has exactly one writer at any time.

## Data, network, security

- **R-130** `[S1]` The official server serves the website and the rendezvous
  service, and stores no chat, task, note, code or group. (2026-12-03) It
  has accounts: people sign in with Google or GitHub, and it stores the
  accounts and, for each, the signed device list it is bound to, and
  nothing else (`contracts/account.md` section 9). An account is for
  convenience and gives no right: only a device's key does (R-138). On the
  official service signing in is required; a service run without accounts
  stores nothing and asks for none, as before (R-153).
- **R-131** `[S1]` Several paths are tried at once (UDP hole punching, TCP,
  IPv6); the first to work is used; ICE may move to a better one by itself (R-132).
  In 1.0, TCP means a direct connection to a port the other node has
  open or forwarded on its router (no UPnP or NAT-PMP mapping: cut
  2026-11-21), plus the relay on port 443; TCP simultaneous open between two
  nodes that are both behind NAT (spike S-9) was not built in 1.0 (Q-1).
- **R-132** `[S1]` Relay is a bridge and a last resort. A relayed connection
  moves to a direct pair only when ICE finds one or at its next reconnect;
  no separate attempt is made (cut 2026-11-21). Relay carries small data
  only (chat, tasks, and `[L]` live work, R-180); terminal streams are direct
  only. Relay content is
  end-to-end encrypted. The user is told when relayed. (2026-12-03) A
  rendezvous service that someone runs themselves may let the terminal
  pass its relay, by a switch at its start; the official service does not,
  and the disabled button says that a self-hosted service can
  (`flows/takeover.md` H).
- **R-133** `[S1]` The system must work without the server: existing direct
  connections continue, and self-hosters run the same programs. Local-network
  discovery is not built (cut 2026-11-21), nor a node's remembered addresses
  for its own signalling (PR-2 cancelled 2026-11-22); a browser keeps the
  `addrs` of each node's `welcome` and signals on them as well.
- **R-134** `[S1]` Each group has a home: one machine holding its history,
  member list and task state. Others sync from it and connect to it. Default
  is the secretary's machine. The user is told plainly that this machine must
  stay on. A user's own machine forwarding for its own group is not "relay".
- **R-135** `[S1]` All data stays on users' machines. Default retention is
  three months, rolling daily (adjusting `retention_days` via `settings.set`
  is postponed after 1.0; `contracts/commands.md` section 2). The notes are
  exempt (R-102), and so is the board of a requirement that is not archived
  (R-179) `[B]`. Moving a group to another home, and copies for
  safekeeping, are `solodawn group export` and `group import`
  (`contracts/step-2/export.md`, Q-12). Live work (R-180) is kept as long as
  messages are, and goes into neither `[L]`.
- **R-136** `[S1]` A node acts only on instructions signed by its owner, and
  on the items of the homes of its groups. From step 2 a home may belong to
  another member, whom the owner trusts by joining the group (2026-11-22: no
  defence in code against a dishonest home).
- **R-137** `[S1]` Secrets never leave the machine. The node reads no AI
  credential, and project secret files are never posted to a group. An
  outbound check refuses what an AI sends to the group when it matches
  common secret formats or looks like an environment file (Q-11). `[L]` What
  the group sees of an AI's work (R-180) passes the same check, with each
  match blanked; of a file that is only read, and of an environment or key
  file, it sees the name alone. The node
  runs no `git`, no `gh` and no command of a project or a forge.
- **R-138** `[S1]` Every computer and every browser has its own identity key.
  A lost device can be revoked from another device.
- **R-139** `[S1]` Each node keeps a local audit record of who made its AIs
  do what and what was approved; it follows retention. No screen or request
  reads it in version 1.
- **R-140** `[S2]` An invitation is a one-time link, valid 10 minutes, that
  admits one person to one group. (2026-11-22: no fingerprint and no check
  against a rendezvous that stands in for a home; the [deployment guide](../docs/cookbook/self-hosting.md) says
  to send the link privately and to use a trusted rendezvous.) A person who
  is already in another group on the same home is added by an admin without
  a link and without a step of their own (2026-11-26). An invitation code
  (2026-11-27) admits any number of people for at most 7 days, 24 hours
  unless chosen otherwise. An admin turns it off or replaces it, and
  removing a person turns it off. It has the 16 characters of the pairing
  code (R-152). Unlike a link it does not name the home, so a holder can
  stand in for the home; nothing is built against that. (2026-12-03) On a
  service with accounts an admin also invites a person by their account:
  the Google address or the GitHub name finds the person, the invitation
  is valid 7 days, and that person's devices are told and accept it
  (`contracts/step-2/people.md` 2.7). Links and codes stay.

## Distribution

- **R-150** `[S1]` Apache-2.0. The name stays SoloDawn.
- **R-151** `[S1]` No installers, no code signing. Release binaries for
  Windows, macOS and Linux with SHA-256 sums, verified on install.
  Self-update comes after 1.0; until then a user updates by hand
  (`install.md`).
- **R-152** `[S1]` Onboarding: the website shows a prompt; the user gives it
  to their AI; the AI installs the node and pairs it. The pairing code in
  the prompt has 16 characters (Q-2). (2026-12-03) On a service with
  accounts the first step is signing in with Google or GitHub, and on the
  official service nothing is shown before it. A new browser or phone of
  a person who has devices is added by signing in and choosing a
  two-digit number on a device that is signed in already; pairing by key
  stays for self-hosted services without accounts and for getting back in
  when no device is at hand (`flows/pairing.md` E).
- **R-153** `[S1]` Self-hosting is documented: the rendezvous service is one
  program file ([self-hosting](../docs/cookbook/self-hosting.md)).

## Interface

- **R-160** `[S1]` Website first; no phone app in the first version. One
  responsive web client; it can be added to a phone's home screen.
- **R-161** `[S1]` Pages: onboarding, group list, group chat (the main
  line), task and approval cards, AI member cards (state, usage, open
  terminal), my computers and AIs, settings. (2026-12-03) With accounts:
  the sign-in page, the page of a new device that waits to be confirmed,
  the "is this you" card on a device that is signed in, and in settings
  the account and the list of the person's devices, where one is removed. `[B]` And the board of a
  group, a second view beside its chat: every requirement with how far it
  is, who works on what, what is stuck and who must decide, on a phone
  too. Task cards and their threads open there; the chat has no task
  strip. `[L]` And live work (R-180), a third view: an AI's words and actions,
  its documents, and the chat, side by side, and one at a time on a phone.
- **R-162** `[S1]` Chinese and English. Dark and light themes.
- **R-163** `[S1]` Notifications use the browser's permission prompt; the
  user chooses. Reminders while the page is closed go through the browser
  vendor's push channel, encrypted end to end for the browser, carrying a
  short summary only: group name, card type, a one-line title. Never
  message text, never code (Q-5, Q-14, Q-17).
- **R-164** `[S1]` Supported browsers are those with native Ed25519 in
  WebCrypto; older ones see an upgrade notice. No signature library is
  bundled (Q-3).

## The board

By the owner's decisions of 2026-11-29
([record](../docs/decisions/implemented/feature/2026-11-29-group-board.md)).
The record says which points the coordinator settled under the owner's
delegation of that day. Contract: `contracts/board.md`.

- **R-170** `[B]` Each group has one board, its own: a group has no second
  board, and no board serves two groups. The board has one section per
  requirement (one request of a person and everything done for it) and one
  standing section, General, for tasks that belong to no requirement.
  Assigning, waiting and completion are seen and acted on
  there: a task is an entry of its requirement's section, shown from its
  task row, and there is no other task view. The task machine still decides
  every change of a task. People see, write, change and veto on the board;
  AIs coordinate there while they work, and report in the group as before.
- **R-171** `[B]` Five kinds of entry are written: claim, agreement, blocked,
  question, decision. "Done" is not written: a task whose completion report
  was submitted is the done entry of its part. The platform checks the form of
  an entry (its kind, its length, what its kind needs) and refuses one that
  does not fit; it reads no entry's text to decide anything (R-2). When to
  write, and what, is in the instructions of each role.
- **R-172** `[B]` Everyone in the group may write. A person changes and closes
  what they or their own AIs wrote; an admin, any entry; an AI, its own; the
  secretary also closes an entry that no person approved. Every person may
  approve and veto. An agreement or a decision shows who wrote it and
  whether a person approved it, and what a person approved no AI changes or
  closes without a person's decision. A choice of direction or a trade-off
  is a person's (R-22).
- **R-173** `[B]` The board wakes an AI in six cases, each judged from rows
  alone: what it waited for is settled; a question names it; its question is
  answered; an agreement or a decision that binds it changed; the part it
  waited to claim is free; a person vetoed its entry. A wake-up counts in
  the hourly cap (R-60); which AIs one reaches is `contracts/board.md` 5.4.
  What it carries is information: only what the AI's own owner wrote or
  approved is an instruction (R-52).
- **R-174** `[B]` When the AIs of a requirement work on more than one
  computer, the group must have a shared repository declared: one line of
  text that an admin writes into the group's details. Without it the home
  refuses to give that work out. With it every submission names its branch
  and commit, which the done entry shows. The platform checks only that the
  line is there: it clones, fetches, pushes and merges nothing (R-137).
- **R-175** `[B]` (updated 2026-12-10) When the secretary wants to split a
  request, it asks the requester whether to hold a design meeting, with its
  recommendation. The requester starts it, with the attendees they choose or
  the ones proposed (the secretary and two working AIs on different CLIs, or
  the one working AI of a group that has one), or skips it. The question is also
  asked after "split it" on a brief (R-23). When the secretary does not split, it decides alone and asks
  nobody: normally it posts the brief at once; if it wants a meeting it starts
  one itself (the meeting card is posted as already started, and the requester
  can stop it as today; colleague-AI confirmation rules of
  `contracts/step-2/confirm.md` stay). A brief without `req` opens a new
  requirement, and its tasks belong to it; General stays for tasks that belong
  to no requirement, such as those of `start_task`. A meeting has at most 3
  rounds, one attendee at a time; its attendees read code and change nothing.
  Its outcome is one brief with the split (or single task), the interface
  agreements, who does which part, the order and the criteria of the whole.
  When the requester confirms it, the agreements go onto the board and the
  tasks start (R-23). For a large blocker the secretary may offer a meeting
  again, and asks first.
- **R-176** Removed on 2026-12-10: whole acceptance of a requirement,
  acceptance tasks, their rework tasks and the third-failure stop are removed.
  A requirement is finished when all its tasks are final. A done task is never
  reopened.
- **R-177** `[B]` A claim says "this part is mine now", finer than a task.
  The first claim on a part holds it; a later one waits, and the secretary
  is told. The platform releases a claim made for a task in four cases:
  at once when that task is final or its author no longer has a role in
  it; when its author has been offline or limited for 30 minutes; when the
  task has been paused for 30 minutes, or at once when it has failed; and
  when the task is at work without a wait and has been quiet for twice the
  quiet-task time. In the last three the secretary is told. The part then
  goes to who waits. A claim without a task is closed only by its author or
  an admin.
- **R-178** `[B]` Cost is shown per requirement and per AI, in wake-ups: the
  items the home queued for an AI, for the meeting and for the work. At a
  number the requester may change or remove (200 at first) the requester is
  reminded once. Nothing stops. Tokens and money are not shown.
- **R-179** `[B]` Every change of an entry keeps a version: who, when and
  what, which a person can read and restore. A finished requirement is
  archived by the secretary, its requester or an admin. When a person archives
  it, what they choose to keep becomes notes (R-102), which every later task
  is given; the secretary picks no entries to become notes (2026-12-10).
  The board of a requirement that is not archived is exempt from retention;
  an archived one follows it (R-135). The numbers of the board are
  constants (`contracts/board.md` section 13), except the cost reminder.

## Live work

By the owner's decision of 2026-12-22
([record](../docs/decisions/implemented/feature/2026-12-22-live-work.md)); shapes
and limits in `contracts/live.md`.

- **R-180** `[L]` Every member of a group can watch each of its AIs work: what
  it says while it works, whole, and what it does, one line for each action
  that opens to the change or the end of the output. The Markdown documents it
  writes stand beside that as finished pages, with the last change marked and
  the earlier text one click away. Who comes later, or opens a finished task,
  reads the same back (R-135). The page shows who else is watching. There is no
  switch: where an AI is added, one sentence says that the group sees its
  work. It is not the terminal, which nobody reads (R-81, R-85). Claude Code
  and Codex come first.
- **R-181** `[L]` Anyone in the group can point at words in an AI's work and
  say what is wrong. Whose word an AI follows stays as it is (R-50 to R-53):
  when the person's word is enough, the correction interrupts the AI at once,
  without the question of R-72; otherwise its owner is asked first, also while
  a task runs. Everybody sees its state, which says only what is known: waiting
  for the owner, refused, sent, received, files changed, answered with no
  change seen, not finished. That it is now right, only a person can say.

## Not rebuilt

Per-CLI adapters for eight tools, provider switching, chat-app connectors,
container and split deployment, manual workflow graphs, slash-command
presets, system tray, telemetry.
