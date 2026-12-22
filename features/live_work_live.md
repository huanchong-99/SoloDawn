# Live work with the real CLIs

`TestLiveWork` is opt-in (`SOLODAWN_LIVE_WORK`, the folder of the run). It has
each CLI do one small task in an empty repository: write `docs/rules.md` with
the rules for splitting a bill, write a program that follows them, run it, and
submit the task. The group is kept by one node and the AI runs on another. When
the document reaches the watcher, the test corrects one sentence of it, once.
Five minutes after the task was given it stops the CLI, wherever it is.

`SOLODAWN_LIVE_WORK_CLIS` chooses the CLIs, `claude,dsh` when it is not set.
`codex` is known too and has to be named. A CLI that is not installed is
skipped, and so is DSH with neither a sign-in nor a key; another CLI that is
not signed in shows a failed turn and no task. The run is billed to the account
the CLI is signed in to. DSH is paid by use, so it gets the model
`deepseek-flash`.

## Run it in a sandbox

The CLIs work at full access: nothing but the sandbox keeps them inside the
folder. The profile has to allow writing in the folder and in `HOME`, where the
CLIs keep their sign-in and their sessions, starting programs, and the network,
that of this computer included. Keep the folder's path short and give every
path in full:

```sh
go test -c -tags acceptance -o live-work.test ./features/
mkdir -p "$RUN"
cd features
SOLODAWN_LIVE_WORK="$RUN" sandbox-exec -f "$PROFILE" ../live-work.test -test.v -test.run '^TestLiveWork$' -test.timeout 20m 2> "$RUN/log.txt"
```

One CLI alone: `SOLODAWN_LIVE_WORK_CLIS=claude`.

The nodes, the repository and the temporary files lie in a folder below `$RUN`
that is deleted at the end. What stays is `live-work-<cli>.md` for each CLI:
the table that the test prints, and below it every step in the order in which
it reached the watcher, without the texts of documents and the output of
commands.

## What to look at

The test fails only when the run itself breaks. The rest is for a person:

- **Words.** Read the `say` lines alone. Do they tell somebody who does not see
  the code what the AI does and why? Is there one before the first document?
- **Documents.** A `doc` after an `edit` was written with the file tool of the
  CLI, one after a `run` with a command. Which of the two a model takes differs
  from run to run.
- **The correction.** `end interrupted` and then `msg` show that the running
  turn was stopped for it. `the change` is the first document after that `msg`;
  `done` is the end of the turn that was given the correction. When the AI did
  not write the sentence it was told to, the test corrects the last line of the
  document instead, and `corrected words` shows it.
- **The task.** `done` means that the AI went on and submitted it.
  `stopped by the test` means that the five minutes were over.
- **Bytes.** Those of the `live.put` frames to the home and of the `live`
  frames to one watcher, as JSON, for the run and for an hour of such work.
- **`NOTE`.** A CLI whose driver hands on no words and no actions shows only
  `msg` and `end` steps. Then no document comes and nothing is corrected.

`TestLiveWorkScripted` takes the same run through scripted CLIs, in every
ordinary run of the acceptance tests.
