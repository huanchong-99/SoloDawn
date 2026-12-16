# Agent Note: The secretary names only models its AIs offer

Status: implemented

## Problem

The secretary chooses a model and a thinking level for each task, "only from what is available":
its turn lists what each AI's CLI offers, and its instructions say to take one of these
([how the secretary decides](../feature/2026-12-03-how-the-secretary-decides.md), points 4 and 5).
Nothing held it to that. In a hands-on test on 2026-12-16 a brief named a model by its plain name,
which was not the id the assignee's CLI offers. The home accepted the brief, the person confirmed the
card, and the task failed within half a second, again at each new try. A task's model cannot be
changed, so only cancelling helped.

The contract said that the home compares no choice with the list, because it knows no CLI and an
empty or stale list must not stop a brief. That sentence was the coordinator's wording of
2026-12-04, not a decision of the owner, who asked for "only from what is available".

## Decision

The home refuses `propose_brief` and `add_task` with `conflict` when the model or the level of a task
is not among the `offers` of its assignee. The message names the valid ones and says that leaving the
field out takes the AI's default. It goes to the secretary as the answer of its tool, so the
secretary corrects itself before a person sees a card. The rule is in
[profiles](../../../../planning/contracts/step-3/profiles.md) section 9 and knows no CLI:

- a model passes when it is listed or when it contains a listed id;
- a level is compared only with a model that is listed itself;
- an AI whose list is empty refuses nothing, and a list of 24 entries, where a host cuts it, refuses
  no model.

This replaces the sentence "The home compares no choice with that list" of
[how the secretary decides](../feature/2026-12-03-how-the-secretary-decides.md) for what the
secretary names. It stays true for what a person chooses: the changes on the card, a member's own
setting and a computer's defaults.

So that the list is there at a group's first request, `host.join` sends it for the AI it has added
([commands](../../../../planning/contracts/commands.md) 1.9). Before, it came with the first status
of a connection to the home, which a new AI sent only when it began to work.

The coordinator, to whom the owner has delegated the project's decisions, chose this on 2026-12-16.

## Alternatives considered

**Compare every choice, a person's too.** One rule for all. But a person may name on purpose what a
CLI takes and does not list, a full name or an alias, and no one else could tell them that it works.

**Take only a listed model.** It would catch every wrong name. Claude Code lists `opus`, `fable`,
`sonnet` and `haiku`, and takes full names as well: a person who asks the secretary for an older
version would no longer get it.

**Correct the name to the nearest listed one.** No second try, but the task would run with a model
that nobody named.

**Show a warning on the card and accept the brief.** The person would have to know the models of an
AI to do anything with it, and the secretary would not learn of its mistake.

## Consequences

A name that nobody offers costs the secretary one more try instead of costing the person a task.

A wrong name that contains a listed id, such as `claude-opus-99`, still passes and ends as before:
the task's first turn fails and the notice names the model.

An alias that a CLI takes but does not list, or a model that is new since the list was read, is
refused to the secretary. It can leave the model out or take a listed one, and the person can set the
name on the card.

## Related

- [How the secretary decides](../feature/2026-12-03-how-the-secretary-decides.md)
- The issue entry "A task whose model its AI cannot use can only be cancelled" of 2026-12-16
