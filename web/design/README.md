# SoloDawn interface design notes

Date: 2026-11-20; sections 1 and 3 rewritten on 2026-11-26 for the redesign of the web client.
Status: sections 1 and 3 are the visual reference of the client in `web/src/`. The static HTML
mockups in this directory (`index.html`, `chat.html`, `groups.html`, `nodes.html`,
`onboarding.html`, `settings.html`, `terminal.html`, `components.html`, with `base.css`, `base.js`
and `tokens.css`) are superseded: they show the first design and are kept unchanged as a record.
Sections 4 to 11 describe those mockups; where they differ from sections 1 and 3, sections 1 and 3
hold.

## 1. Design idea

**In one sentence: calm neutrals, one accent, and colour only for meaning.** The client should
look premium and still be simple to anyone who sees it for the first time, with a chat that reads
as naturally as the messengers people already use.

- **Calm, tinted paper.** The page is light paper in the light theme and deep ink in the dark one,
  and both take the hue of the theme colour: a change of theme colour changes the whole page, as
  plainly as a change between light and dark. The navigation (the rail, the top bar, the group
  list) and the content area (the chat, the side panel) are one page colour; what stands on it
  (cards, bubbles, dialogs, menus) is a lighter step of the same hue, never white, and leads.
- **One accent.** By default a gold in the light theme and an indigo blue in the dark (the person
  may choose another theme colour, see "Theme colours" below), kept under the token name `--sky`, marks what can be acted on
  and what an AI is doing: primary buttons, links and mentions, the focus ring, the icon of the
  current navigation entry, an AI's working glyph, the current step of a task, the person's own
  bubbles (as the tint `--mine`) and the send button when it can send. Nowhere else.
- **Dawn is a signal.** Amber still means "a person is needed", and only that, but as a small
  signal: the pill of a card that waits, the count of a group with waiting items, a tint in the
  border of a waiting card, the step of a task that waits for the person. Never a frame around
  half the screen and never a button: a button on a waiting card is the accent. The one place it
  fills is the waiting strip of a chat, which must not be missed: a band of soft dawn with the
  count as a filled dawn pill (3.5).
- **Green and red are results.** Green is something passed or finished; red is a failure, a
  refusal that is a failure, or the emergency stop. A refusal by a person and a pause are states,
  not failures: they are neutral.
- **Hierarchy by size, weight and space.** Fewer borders, more alignment, one 4 px rhythm.
  Surfaces are told apart by tone first, a hairline second, a shadow last.
- **Motion confirms.** Short, interruptible, from the place a thing comes from. Nothing waits
  for an animation, and under reduced motion nothing moves.

What stays from the first design:

1. **People are round, AIs are rounded squares** that hold the mark of their vendor; the
   secretary has its badge.
2. **State is never carried by colour alone.** Working is a breathing dot, waiting a hollow
   circle, sleeping a crescent, paused two bars, taken over a square, offline a dashed circle.
3. **The main line does not flood.** Progress, the AIs' talk with each other and reviews live in
   the thread at the foot of a task card.
4. **The thin horizon line** (`--horizon`) is the only gradient, on the logo and the onboarding
   page. No glass, no glow, no coloured card heads, no second accent.
5. **The terminal is dark in both themes.**

## 2. Relation to pachat.ai

I looked at its home page, and took only its level of finish: whitespace, corner radii and consistent font weights. Layout, colors, brand and illustrations were not reused. It is soft pastel gradients with a cartoon mascot, for a general audience; SoloDawn is a workbench for developers to watch AIs work, so it takes a restrained, information-dense route that uses outlines instead of shadows.

## 3. The design language

All tokens are in `web/src/styles/tokens.css`, the shared styles in `web/src/styles/base.css`.
Each fixed colour is one line written as `light-dark(light value, dark value)` with 6-digit hex
values. The surfaces, the hairlines and the texts are
`light-dark(oklch(L calc(C * var(--tint)) var(--hue)), oklch(…))`: a lightness and a chroma of
their own in each theme, the hue and the strength of the tint from the theme colour. Soft fills are
`color-mix(in srgb, var(--x) N%, var(--surface))`, or `light-dark()` of two such mixes where the
part differs by theme. The contrast scenario of
`features/web_a11y.feature` reads these formats. Switching themes changes only `color-scheme`.

### 3.1 Colours

The tinted tokens are given by their OKLCH lightness and chroma, and shown with the default theme
colour of each theme: first light (hue 88) in the light, daybreak (hue 268) in the dark.

| Token           | Light L / C    | Dark L / C    | Light     | Dark      | Use                                                                                    |
| --------------- | -------------- | ------------- | --------- | --------- | -------------------------------------------------------------------------------------- |
| `--bg`          | 0.958 / 0.017  | 0.165 / 0.030 | `#F6F1E5` | `#090E1B` | the page: rail, top bar, group list, chat, side panel                                  |
| `--surface`     | 0.976 / 0.0105 | 0.205 / 0.030 | `#FAF7EF` | `#111725` | cards, dialogs, fields                                                                 |
| `--surface-2`   | 0.944 / 0.021  | 0.245 / 0.032 | `#F2ECDD` | `#1A2030` | inset blocks, the track of a segmented control                                         |
| `--surface-3`   | 0.928 / 0.026  | 0.290 / 0.034 | `#EEE7D4` | `#242B3D` | hover, pressed, tracks, disabled fill                                                  |
| `--raised`      | 0.979 / 0.009  | 0.245 / 0.032 | `#FBF8F1` | `#1A2030` | what is lifted off its ground: others' bubbles, a selected row, a plain button, a menu |
| `--raised-2`    | 0.979 / 0.009  | 0.290 / 0.034 | `#FBF8F1` | `#242B3D` | lifted off `--surface-2`                                                               |
| `--line`        | 0.900 / 0.030  | 0.300 / 0.040 | `#E6DDC8` | `#252D42` | hairlines, card borders                                                                |
| `--line-strong` | 0.600 / 0.035  | 0.560 / 0.040 | `#897F69` | `#6A748D` | input borders (3:1 or more)                                                            |
| `--text`        | 0.210 / 0.020  | 0.950 / 0.008 | `#1C180E` | `#ECEEF4` | body text                                                                              |
| `--text-2`      | 0.430 / 0.035  | 0.800 / 0.025 | `#584F3A` | `#B7BECE` | secondary text                                                                         |
| `--text-3`      | 0.500 / 0.040  | 0.680 / 0.035 | `#6D6249` | `#8F98AF` | auxiliary text (still 4.5:1 or more)                                                   |
| `--sky`         |                |               | `#985800` | `#8FA3FF` | the accent (the default theme colour)                                                  |
| `--dawn`        |                |               | `#D94AA3` | `#F4B256` | needs a person (fill; magenta under first light and afterglow, amber under the others) |
| `--dawn-text`   |                |               | `#A8226F` | `#F4B256` | dawn-coloured text on an ordinary surface                                              |
| `--on-dawn`     |                |               | `#2B0619` | `#2A1A00` | text on a dawn fill                                                                    |
| `--ok`          |                |               | `#117246` | `#5ED193` | passed, finished, online                                                               |
| `--danger`      |                |               | `#BB2C25` | `#FF8A80` | failed, the emergency stop                                                             |

The content area is the frame (the owner's decision of 2026-12-05): the chat, the side panel and
every page stand on `--bg`, the colour of the rail, the top bar and the group list, in both
themes. Nothing on it is white: a card, a dialog or a field (`--surface`) and what is lifted
(`--raised`) are a lighter step of the same hue, an inset block or a hover a darker one. In the
light the card and the lifted colour are a hair apart; in the dark, where a shadow barely shows,
the lifted one is a full step lighter than the card, so that a bubble and a plain button inside a
card still stand out.

Lightness alone sets the steps between the surfaces and the contrast of every text, so both are
the same in every theme colour; the hue changes, and the chroma with `--tint`. A light surface can
carry little chroma before it leaves sRGB (about 0.0105 for blue at the lightness of a card), a
dark one much more, so the dark theme carries the stronger tint. Every tinted token stays inside
sRGB for every theme colour (`features/web_a11y.feature`), so all browsers draw the same colour.

`--sky-soft`, `--dawn-soft`, `--ok-soft` and `--danger-soft` are mixed from the semantic colour and
the card colour; `--mine` is the person's own bubble; `--need-line` is the border of a card that
waits. On the tinted card of the light, the accent's own fills take a little less of it (`--mine`
11%, `--sky-soft` 10%; 14% and 12% in the dark), so that the accent still reads 4.5:1 on them.

### Theme colours

The settings page offers ten theme colours as a row of swatches; each sets the accent `--sky`,
`--on-sky` and the hue of the page `--hue` (`src/styles/accents.css`), and everything tinted or
mixed from them follows. The set covers the accent colours people know from their systems and
apps (macOS: blue, purple, pink, yellow, green, graphite; Telegram's palette adds cyan; Todoist's
themes are the same families), and one warm theme: cream paper and warm brown ink with a clay
accent. Pure red and orange are left out: red is the failure and the emergency stop, and orange
at text contrast is the same brown as amber. The names are SoloDawn's own: scenes of a day from
dawn to night, which echo the product's name, not the colour words other products use.

| Theme colour                     | Id           | Light     | Dark      | Page hue | Tint |
| -------------------------------- | ------------ | --------- | --------- | -------- | ---- |
| 黎明 Daybreak (dark default)     | `daybreak`   | `#3A57E8` | `#8FA3FF` | 268      | 1    |
| 雨后 After rain                  | `rain`       | `#46668C` | `#8FADD6` | 250      | 1    |
| 深潭 Deep pool                   | `pool`       | `#155F72` | `#5AAEC4` | 220      | 1    |
| 浅湾 Shallows                    | `shallows`   | `#00735F` | `#4FC4A2` | 178      | 1    |
| 林荫 Tree shade                  | `shade`      | `#387026` | `#8ABD70` | 140      | 1    |
| 远山 Far hills                   | `hills`      | `#7A4E93` | `#BB98CF` | 312      | 1    |
| 朝霞 Morning glow                | `glow`       | `#B52C62` | `#F58BAD` | 355      | 1    |
| 余晖 Afterglow                   | `afterglow`  | `#A3492A` | `#E8956F` | 82       | 0.6  |
| 晨曦 First light (light default) | `firstlight` | `#985800` | `#E0A24C` | 88       | 1    |
| 夜幕 Nightfall                   | `nightfall`  | `#434A57` | `#ADB3BD` | 262      | 0.25 |

- The page hue is the accent's own OKLCH hue, except for the two warm themes: afterglow's paper is
  warm ivory (82, at 0.6 tint for low chroma) under a clay accent (40 to 45), and first light's a
  yellower gold (88) than its accent, so the two warm pages stay apart. Nightfall keeps a quarter of
  the tint: a cool grey page.
- Afterglow is the evening counterpart of morning glow, the last warm light of the day; it sits
  between morning glow and first light, by hue.

- Until the person chooses a theme colour, the default depends on the theme shown: first light in
  the light theme, daybreak in the dark (the owner's decisions of 2026-12-05; daybreak was the
  default of both before). A colour the person chooses holds in both themes. `defaultAccent` in
  `src/lib/prefs.svelte.ts` names the two, so the order of the swatches stays by hue; `<html>`
  carries the colour shown (`shownAccent`), and before the preference is applied `accents.css`
  gives `<html>` first light, or daybreak's values under a dark system. `src/lib/prefs.test.ts`
  holds them. In the settings, the swatch shown is checked and the line under "Theme colour"
  says "Default: First light in the light theme, Daybreak in the dark" until the person picks
  one, the checked one included, which makes it their choice.
- Each theme colour tints the whole page, not only what can be acted on: the surfaces, the
  hairlines and the texts take its hue (section 3.1). The person sees the new colour at
  once when they choose one; the page cross-fades to it where the browser has view transitions,
  and changes at once under reduced motion.
- Every theme colour passes the same contrast pairs as the default in both themes: each text,
  the accent, dawn's text and the result colours 4.5:1 on every surface (`--bg`, `--surface`,
  `--surface-2`, `--surface-3`, `--raised`, `--raised-2`, `--mine`, `--sky-soft`), and the accent
  3:1 against the hairline and the inset fill, so that the neutral nightfall still shows the
  focus ring and a chosen border.
- Any two theme colours are at least 17 apart in CIE Lab (ΔE 1976) in each theme, so no two
  swatches read as one.
- With first light or afterglow as the accent, dawn turns magenta (`#D94AA3` / `#F08AC8`, text
  `#A8226F` / `#F08AC8`): still warm and loud, about 70° of hue from first light and 54° from
  afterglow. It is 40° from the red of
  a failure, a little further than the default amber is (30°). The waiting signal stays at least
  45° of hue from the accent in every theme colour (`features/a11y.spec.ts`).
- Some accents sit near a result colour: afterglow is 13° of hue from the red of a failure,
  morning glow 25°, shallows 16° from the green of a passed result, tree shade 48° from it. The state glyphs and the
  words beside them tell them apart (`issues.md`).
- A swatch is a radio named by its colour; the chosen one has a ring in its colour and a tick.

Rules:

- A selected row of the group list is neutral (`--raised` with `--shadow-1`), never the accent.
- A note (`.note`) is a neutral inset block; its tone colours its glyph and lead words only. The
  one note on dawn is the "home of N groups" line of the computers page, which asks for attention.
- Avatars and group marks are tinted from the hue of their id: `oklch(0.94 0.04 h)` with the
  initial in `oklch(0.42 0.09 h)` in the light theme, `oklch(0.32 0.05 h)` with
  `oklch(0.86 0.07 h)` in the dark one (7:1 or more). They are computed in `Avatar.svelte`.

### 3.2 Type

Geist for Latin and numbers and Geist Mono for code, branches and the terminal, both self-hosted
(OFL); Chinese comes from the system (PingFang SC, Hiragino Sans GB, Microsoft YaHei, Noto Sans
CJK SC). Weights 400, 500 and 600 only. Headings are 600 with `text-wrap: balance`; the Latin
ones are tightened by 0.01em (`:lang(en)`), Chinese ones are not. Numbers that line up are
tabular. No text is smaller than 12 px, except the 11 px labels of the navigation. A section head
(`.sec-title`) is 13/600 in `--text-2`; a Latin one is upper case at 12 px, 0.04em apart.

| Token      | Size / line height            | Use                                       |
| ---------- | ----------------------------- | ----------------------------------------- |
| `--fs-xs`  | 12 / 1.4                      | times, meta, badges                       |
| `--fs-sm`  | 13 / 1.5                      | thread rows, card meta, side panel values |
| `--fs-ui`  | 14 / 1.45                     | buttons, list previews, form labels       |
| `--fs-md`  | 15 / 1.6                      | message text, list names                  |
| `--fs-lg`  | 16 / 1.3                      | card titles, dialog titles                |
| `--fs-xl`  | 20 / 1.3                      | page titles                               |
| `--fs-2xl` | 26 / 1.25                     | summary numbers                           |
| `--fs-3xl` | clamp(30px, 5vw, 44px) / 1.15 | onboarding headline                       |

### 3.3 Space, radius, size, elevation

- Spacing is on a 4 px base (`--sp-1` to `--sp-16`).
- Radius: `--r-sm` 6 (badges, inline code, chips), `--r-md` 10 (buttons, inputs), `--r-lg` 14
  (cards, popovers), `--r-xl` 18 (bubbles, the composer, dialogs), `--r-full`.
- Controls are 36 px (`--ctl`), 30 px small (`--ctl-sm`), and 44 px under a coarse pointer.
- Widths: rail 64 (76 in English), group list 300, side panel 340, top bar 52, chat head 56,
  `--measure` 760, `--card-w` 560 (the widest card in the chat), `--bubble-w` min(72%, 600px)
  (82% on a phone).
- Elevation: `--shadow-1` (cards, a selected row), `--shadow-pop` (menus, popovers, notices),
  `--shadow-dlg` (dialogs, sheets, the panel that slides over the chat), `--scrim`.
- Icons are Lucide's paths (`web/src/components/ICONS-NOTICE.md`), stroke 1.75 at 20 px and 1.5 at
  16 px, round caps and joins; 24 px in empty states only.

### 3.4 Shared parts

- **Buttons.** Primary is the accent; `.btn-dawn` keeps its class and looks like it. The plain
  button is `--raised` with a hairline and `--shadow-1`; ghost has no border; danger is red text
  on the plain button, and `.btn-danger.solid` is the button that confirms something destructive.
  Disabled is `--surface-3` with `--text-3`. Hover is a layer whose opacity changes; a press
  sinks the button to 0.96.
- **Inputs** are 36 px on `--surface` with a `--line-strong` border. Radios and checkboxes are
  drawn at 18 px with the accent when chosen; the switch is 44 by 26.
- **Badges** are 20 px pills; `.solid` is for counts. The pill of a waiting card is soft dawn
  with a dot.
- **Segmented control**: a `--surface-2` track with a raised thumb that slides by `--at`.
- **Settings**: a grouped list on a card, rows of 52 px, hairlines inset 16 px.
- **Dialogs**: radius 18, `--shadow-dlg`, 480 px (`.wide` 640), padding 24. Below 768 px a dialog
  is a bottom sheet with a decorative grabber and safe-area padding.
- **Radio cards** (`.acct`, the options of a decision, the AIs of the add-AI dialog): 56 px,
  radius 12; the chosen one has the accent border and `--sky-soft`; a disabled one is at 0.55.
- **Empty states** (`.blank`): a 48 px circle with a 24 px icon, a title, one line, at most one
  primary button. No dashed borders.
- **Ready for lists of members and folders**: `.pick-row` (a member to pick, 52 px), `.path-row`
  (a folder path in mono with its action), `.sec-title` (a section head with its count).

### 3.5 The chat

The main line is a conversation, so it has bubbles; a card is a document with actions, so it
stands on its own surface; a thread is a work log, so it is compact flat rows.

- **Others** stand on the left: a 36 px picture (32 on a phone) at the top of a run, the name in
  13/500, badges, the time, then the bubble on `--raised`. A run is what the code calls
  `joined`: its later messages have no head and are 4 px apart, and the corners toward a
  neighbour on the author's side tighten to 6 px.
- **The person's own** messages stand on the right without a picture, on `--mine`; the head is
  one quiet line ("You · 19:42").
- **Cards** stand in the author's column, at most `--card-w` wide; on a phone they span it.
- **The day** is a small pill on a band of the page colour that stays at the top of the line.
- **Notes of the home** are centred lines of 12 px.
- **A task** is one framed line of 40 px on `--surface-2` (state glyph, `T-12` in mono, title,
  assignee, the task's words, "Open board" in the accent; in a card of 440 px or less, as on a
  phone, the picture and the words stand under the number and the title, and the words wrap), and
  under a hairline, a line of its own for its progress: the three steps of its board card as 6 px segments, 4 px apart (done ok,
  current accent, waiting for the person dawn in diagonal stripes, failed red, later an empty
  groove of 20% `--text-3`), then where the task is in words, 12/600 after a 14 px glyph, and at
  the line's end "Watch live" for a task of an AI, under "Open board". Only a step that moves says what is being done ("Step 2 of 3 · In review",
  「第 2 / 3 步 · 评审中」), in the accent with a live dot; every other step says the task's
  status, the badge's words ("Step 1 of 3 · Sent back · round 1"). The glyph tells them apart
  without colour: a bell when it waits on the person (dawn), a clock when it waits on someone
  else, for a reviewer or in the queue, a warning when it must ask a stronger AI (dawn) or its
  AI's turn failed (red), arrows when its review sent it back (red), a terminal while the AI's
  owner drives, pause bars when paused, a cross when stopped (red) or cancelled, a tick when
  done (ok). The words are never cut: they take the room they need and the track shrinks to
  88 px (56 in a narrow card), then they wrap beside it. It follows the task live; "Open board"
  leads to the task's card (`?task=`). In the column beside the live work the first line is the
  number, the title and the assignee alone.
- **The waiting strip** under the head, while something waits for the person: 48 px of
  `--dawn-soft` with a `--need-line` edge; first the count, "Waiting on you · 3", as a 32 px
  filled dawn pill with a dot, which stays at the start while the chips scroll under it; then a
  neutral raised chip for each card. A chip leads to its card, whose border lights in dawn for a
  moment.
- **The time of a joined message** shows beside its bubble under the pointer, and for all of them
  while keyboard focus is on the main line.
- **The composer** is one raised container of radius 18: the text on top and a row with the
  mention button and the send circle under it; one row on a phone and in a thread. Its hint fits
  one line of a 375 px phone in both languages; in a narrower field it wraps and the field grows
  to show it whole: a hint is never cut.
- **Threads**: rows of 13/1.5 with a 20 px picture, 8 px apart, no boxes. While a turn on the
  task runs, the thread ends with the AI's picture, three small dots and "… is working".
- **An AI that is replying** stands where its answer will: under the newest message, on the left,
  its 36 px picture, a 36 px bubble on `--raised` with three 6 px dots in the accent that
  breathe in turn, and one quiet line in 12 px ("Secretary is replying · 2 min"). A second AI is a
  20 px picture before the line. The answer takes its place.
- **The guide pill** (the folded guide, bottom right) is one raised capsule with two buttons. The
  first holds the ring of the five steps with the number of the current step, what is missing in
  `--text` and the action in the accent with an arrow: the words that can be acted on. A hairline,
  then a 32 px round button with a chevron that points up, where the list opens. It stands in a
  lane of its own, 12 px from its edges: the page ends above the lane on a hairline (on a phone
  the lane sits on the bottom navigation, which then drops its own hairline), and beside a
  group's side column the lane is an opaque band at the foot of that column, with the pill
  within it. Nothing scrolls under the pill. The lane stays while the guide is open, so the page
  does not move when the guide opens or folds.

### 3.6 Cards

One anatomy for every card: a head (a 16 px glyph, the kind in 13/500, an optional id in mono,
the state pill on the right), a title in 16/600, key-value rows (`.kv`: labels 72 px wide in
Chinese and 96 px in English, 13 px in `--text-3`; values 14 px), actions on the left with the
primary first and a quiet note after them. The kind is told by glyph and words, never by a colour.

- **Waiting for the person**: a tint of dawn in the border and the soft pill; nothing else.
- **Settled**: no shadow, the title in `--text-2`, the pill as the outcome (ok for confirmed, a
  neutral pill with a cross for a refusal).
- **Decision**: the options are radio cards with the key in mono; the chosen one has the accent
  border and a tick.
- **Task**: the stages are one row of 4 px segments for any number of steps (done ok, current
  accent, waiting dawn, later `--surface-3`), with the stage in words beside it; questions asked
  in place and holds are inset blocks on `--surface-2`.
- **Summary**: figures in 26/600, additions green and removals red.
- **The secretary's advice** (a design meeting, a routed decision): an inset on `--surface-2`
  in the secretary's voice, its 20 px picture, the advice or "The secretary's opinion" in
  `--text`/500 and the reason under it in `--text-2`. It stands before the choices it weighs.
- **A recommended choice** is never preselected and never the primary fill. A meeting's two
  choices are buttons of one size: the recommended one has the accent border, `--sky-soft` and
  the accent text, with a filled 18 px "Recommended" tag inside it; the other is plain. A
  decision's recommended option is a radio card with the accent border and a soft accent tag at
  its top right; the chosen one keeps the fill and the tick.
- **A brief's tasks** carry the secretary's model, thinking level and review method in three
  columns of one width in every task, so the tasks read down as a table: a 12 px `--text-3`
  label over a 13/500 value. The review method has its glyph (eye, play, compass). One that
  uses the person's browser or screen says so on a line of its own in `--dawn-text` with the
  shield, dawn being "a person is needed". The reason follows in `--text-2`. "Change" is a
  small ghost button at the row's end; open, the fields take the places of the values, the row
  has the whole width and "Done" stands under it. A task the person changed shows a soft accent
  "Changed" pill with the secretary's own choice beside it, and the hint by the confirm button
  counts the changed tasks: one confirmation starts them all. A model or level that is not set
  reads 「不指定」 "Not set" in `--text-2`, with what it means under it in 12 px `--text-3`: the
  AI's own setting, or for a level under a chosen model, the CLI's default
  (`planning/contracts/step-3/profiles.md` section 9). The first option of each list says the
  same in full; typed fields say it once under them. The lists are what the AI's CLI lists on
  the person's own computer, else what its member row offers (`offers`); with neither, the
  fields are typed. Whether the secretary read the
  models' notes online is a key-value row with a tick (`--ok`) and the day it read them (a day,
  never a time of day), or an info glyph when it could not.
- **A question the secretary has first** (`asked`, `planning/contracts/messages.md` 3.3) is open
  but waits for nobody: no dawn border, no dawn pill, and it is not in the waiting strip or any
  count. Its pill is neutral, "With the secretary" (「秘书正在看」), led by a 6 px accent dot that
  breathes as an AI at work does. Under the question, a quiet 13 px `--text-3` line beside the
  secretary's 20 px picture says that the secretary looks first, and to a person in `to` that
  they are reminded only when it is handed to them or after 5 minutes, and may decide now: the
  options and the answer field stay live for them. When the card becomes theirs, the dawn pill
  lands with the spring.
- **A question the secretary settled** reads as a report, not a question: the kind "For your
  information", an ok pill, the outcome as the title ("Settled by the secretary: …"), the
  chosen option's effect, "<who> asked: <question>" in `--text-3`, the secretary's reason as
  the inset above; no options and no answer field.
- **A task the secretary added** is a short report under its one-line message: the title, the
  assignee's picture and name, a hairline, the model and level in `--text-2`, the reason, and
  "See it on the board" in the accent with an arrow.
- **The secretary's thinking level** is a row of the group details under the secretary, with
  its hint under the value. Its choice lists the levels of the secretary's model, the way back
  to the secretary's own default once a level is set, and a set level the model no longer
  lists.

### 3.7 Motion

Only `transform` and `opacity` animate; a colour that changes on hover, press or focus is a layer
whose opacity changes. `base.css` holds the one `prefers-reduced-motion: reduce` block.

| Token       | Value  | Use                                      |
| ----------- | ------ | ---------------------------------------- |
| `--dur-1`   | 120 ms | hover, press, small fades                |
| `--dur-2`   | 200 ms | a change of state, a popover, a bubble   |
| `--dur-3`   | 320 ms | a panel, a sheet, a page                 |
| `--dur-4`   | 500 ms | a spring comes to rest                   |
| `--dur-out` | 140 ms | what leaves                              |
| `--travel`  | 12 px  | how far a page and its parts come        |
| `--rise`    | 8 px   | how far a bubble, a pill or a list comes |
| `--stagger` | 30 ms  | between the parts of an arriving page    |

`--ease` is for a change of state, `--ease-out` for an arrival, `--ease-in` for an exit,
`--spring` for what a person moved and for counts.

| What                                                     | How                                                                                                                                                                                      |
| -------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A message that arrives while the chat is open            | fade, rise 8 px and scale from 0.98, from its own side                                                                                                                                   |
| Messages on open and on paging                           | no animation                                                                                                                                                                             |
| A card whose state changes in view                       | the new pill lands with the spring (`data-changed`)                                                                                                                                      |
| A count                                                  | lands with the spring each time it changes                                                                                                                                               |
| The group list reorders                                  | `flip`, 240 ms                                                                                                                                                                           |
| A chip of the waiting strip                              | fade and scale from 0.96                                                                                                                                                                 |
| A card comes to wait (the waiting strip)                 | once: the band glows (a dawn layer, opacity 0 → 0.3 → 0, 1.4 s), the count's pill lands with the spring from 0.9 and a 2 px dawn ring leaves it (scale to 1.12 × 1.45, fading, 900 ms)   |
| The card a chip of the waiting strip led to              | its border lights in dawn with a soft halo, holds, and fades (1.6 s); under reduced motion it holds still as long                                                                        |
| An AI is replying                                        | its row comes as a message does (fade, rise 8 px, scale from 0.98); the three dots breathe in turn (opacity 0.3 → 1, up 2 px, 1.4 s, 180 ms apart)                                       |
| An AI at work                                            | a dot that breathes; with the dots of a running turn and the dot of a decision the secretary has first, the one motion that loops                                                        |
| A paragraph an AI writes (live page)                     | its words come one after the other, 42 ms each, longer after a comma or a stop, a pen after the last; at once for who reads back and under reduced motion                                |
| A document changes while it is open                      | what goes is struck through (`leave`, 620 ms), then the new words are written; several changes 380 ms apart                                                                              |
| A correction is sent (live page)                         | the picture of the person flies in an arc from the box to the AI, 620 ms, or to its owner when their word is needed, and the picture it reaches swells once                              |
| Somebody's correction waits for the reader (live page)   | the card slides in over the work, 320 ms, and one dawn ring lights and fades around it (1.8 s)                                                                                           |
| A way to the words or to the change is taken             | the page scrolls there and the marks are lit for 1.6 s                                                                                                                                   |
| The panel over the chat below 1024 px                    | slides in over a scrim in 320 ms, out in 140 ms                                                                                                                                          |
| A dialog; a sheet on a phone                             | fade and scale from 0.97; up from the bottom edge                                                                                                                                        |
| A menu, the stop panel, the mention list                 | fade and scale from 0.96 from the trigger's corner, 160 ms                                                                                                                               |
| A notice                                                 | down from the top, fades out in 140 ms                                                                                                                                                   |
| A task stage advances                                    | its segment fills from the left, on the card and in the track of the task's line in the chat; a stage taken back empties toward the left                                                 |
| The step of a task's line in the chat moves              | a light sweeps along its segment (2.4 s, then a rest), a ring leaves the live dot (1.8 s); only while it moves, not under reduced motion                                                 |
| The send button can send                                 | its glyph lands with the spring                                                                                                                                                          |
| Another instance of a CLI arrives (create-group dialog)  | fade and rise `--rise`; the thread to it draws downward from the instance above (`scaleY` from the top, `--dur-3`)                                                                       |
| The shared repository inset comes with a second computer | fade and rise (`--dur-3`); each computer's pill lands with the spring                                                                                                                    |
| The tip of the relay mark                                | fade and scale from 0.96 from the mark (`popin`, 160 ms); it leaves at once                                                                                                              |
| A disclosure                                             | the chevron turns                                                                                                                                                                        |
| A pairing step is done                                   | its tick lands with the spring                                                                                                                                                           |
| An account screen arrives                                | its card arrives as a page does (fade, `--travel` up)                                                                                                                                    |
| The number of a waiting device                           | its two figures land with the spring, 70 ms apart, each time a number is given; the countdown is a 3 px track that empties toward the left, 1 s linear per step                          |
| A waiting device is confirmed                            | in the same card the number gives way to a tick that pops; each computer's lock turns into an "Available" tick, 90 ms apart; then the groups rise in, 60 ms apart                        |
| "Is this you logging in?"                                | the one card that slides: down from 32 px above with the spring on a desktop (a sheet up from the bottom edge on a phone); its three numbers land 60 ms apart                            |
| The welcome horizon, steps and guide dock                | horizon sweeps from left; steps stagger; dock fades and lifts; pill and sheet toggle scale from 0.96                                                                                     |
| A guide step finishes or all five complete               | tick scales in with the spring; segment fills from left; finish horizon sweeps from left                                                                                                 |
| The guide beacon                                         | ring enters from 1.04 scale and pulses out to 1.12 twice, then fades                                                                                                                     |
| The guide pill                                           | its words change by fade and rise; the number of the step lands with the spring; the arrow moves 2 px under the pointer                                                                  |
| The closed-guide note                                    | fades and lifts from the dock corner, fades out in 140 ms                                                                                                                                |
| A permission is allowed                                  | its tick lands with the spring (scale 0.6 → 1, `--dur-4`, `--spring`); line with `appear`; badge swaps with `.swap`; coach leaves at once                                                |
| A permission coach opens                                 | `appear` (fade and rise `--rise`, `--dur-2`, `--ease-out`)                                                                                                                               |
| The editor of a brief's task opens                       | its fields fade in and settle 4 px down into the places of the values (`--dur-2` fade, `--dur-3` settle, `--ease-out`)                                                                   |
| "See it on the board" under the pointer                  | its arrow moves 2 px toward the board                                                                                                                                                    |
| The alert sketch                                         | a 2 px `--sky` ring around the "Allow" pill pulses twice (scale 1 → 1.25, opacity 0.5 → 0, 900 ms, `--ease-out`, 300 ms after the coach), then stays still                               |
| The drag sketch                                          | a copy of the app tile rises from the panel into the list (1.4 s, `--ease`), the new list line fades in green; twice, then still. It plays again when the coach is hovered or gets focus |
| Page change, theme and language, press, logo, focus ring | as `web/README.md` (Motion) says                                                                                                                                                         |

What leaves the page through a Svelte block (a menu, a list, a pill) leaves at once: the test
DOM never ends an exit transition, so only the notices and the confirm cards over the terminal,
which had one before, fade out.

### 3.8 The board

The board is the second view of a group (`#/groups/<g>/board/<num>`): its project dashboard, where
the tasks, what was written and the cards that wait are seen and acted on. It stands where the main
line and the composer stand; the head, the waiting strip and the side column stay. The chat has no
task strip: a task is an entry of the board.

- **Chat and Board** are two links after the group's name, drawn as the segmented control (a
  `--surface-2` track, a raised thumb that slides with the spring). The current one has
  `aria-current="page"`. Board carries a dawn dot and the count of the cards on the board that wait
  for the person. On a phone the two links take a row of their own under the name.
- **One column**, at most 880 px, centred, 24 px aside (16 on a phone). From 768 px a section's
  head stays at the top while the section is read; on a phone it scrolls away.
- **The overview**, with more than one requirement: one row of 52 px each on a card, hairlines
  inset 16 px: the number in mono, the title in 15/500, the stage track with the stage in words,
  tasks done of all, the pictures of the AIs at work, a neutral pill "Waits for Bob" for each
  other person who must act, a dawn pill "n needs you", the wake-ups in mono. What is 0 is not
  drawn. In a narrow column the title keeps its line and the rest goes under it; on a phone a row
  is a card of three lines.
- **A section** is named by its head: the number in mono, the title in 16/600, the stage as a pill
  (the accent while something runs, ok when ready to archive), the wake-ups as a ghost button in mono
  (dawn-soft with a dot once over the reminder), the menu of the requester and admins, and the
  chevron. Inside, in this order: the stage track, the plan, the six groups, and "Write on the
  board". On a phone the head is two lines: number, title and chevron; then the rest.
- **The stage track** is the segment row of the task card with four steps: Meeting, Plan, Work,
  Archive. Done is `--ok`, current the accent, later `--surface-3`; a meeting that was
  not held is a hollow segment with "not held". The words stand under the segments in a section,
  the current stage beside them in the overview and on a phone.
- **The plan** mounts the cards of the requirement as the chat does: a card that waits, and a
  running meeting, open; the newest confirmed brief folded to one inset line on `--surface-2`
  ("Plan · confirmed by Alex · 5 tasks · …") that opens to the card; older cards under "Earlier".
- **The six groups**, in the order a person must see them: Blocked, Questions, Decisions, Claims,
  Agreements, Done (卡住、待定问题、决定、认领、约定、完成). Each has a 16 px glyph, a `.sec-title`
  and its count; a group is a list with hairlines between its lines. Decisions names the entries
  without a person in a neutral pill. Done shows its newest three; what is closed is folded.
- **A task line** is a 44 px button: the state glyph, `T-12` in mono, the title in 14/500, the
  badges (Acceptance, Rework of T-12, Added by the secretary), the pictures of the assignee and
  the reviewer, and the words of the task in a pill: neutral with a hairline for a wait, dawn
  when the person must act, ok for passed, danger for stopped; on a phone the pill takes a second
  line rather than cut them. In English the words are those of
  `board.md` 3.1 word for word ("passed 94 of 90", `paused by "Alex"`); in Chinese a score reads
  "62 / 90". A done task's branch and commit are a mono chip that copies. Open, it shows the task
  card in place.
- **A written line** is flat: a 20 px picture, the text in 14/1.6 (four lines, then "More"), a
  meta line in 12 px `--text-3` (author, task in mono, time, `v3` that opens the history), and to
  the right, under the text on a phone, what its kind adds: the claimed part as a mono chip
  shortened in the middle, the `refs` of a blocked entry as chips in the accent that lead to their
  line, whom a question asks, and the approval (an ok pill "Approved by Alex", or a neutral pill
  with "Approve" in the accent and "Veto" ghost). A veto is a neutral pill with a cross and the
  reason under the text, set off by a 2 px rule.
- **Menus of actions** (`.pop-menu`, `.pop-item`) show on hover and on focus under a fine
  pointer and grow from their button's corner; under a coarse pointer and on a phone the same
  items are a bottom sheet (`.pop-sheet`) with 44 px rows and a Cancel button.
- **Writing** opens in place on `--raised` with radius 14 (a sheet on a phone): the segmented
  control of the kind, the text with the room left, whom to ask, what is claimed, and the primary
  "Write". A refusal stands under the field in `--danger` with the alert glyph; the text stays.
- **The cost table** is a popover from the head (a sheet on a phone): one row per AI with its
  picture, Meeting, Work and the sum, the total in 600, and the reminder with an edit button.
- **The history** is a dialog (a sheet on a phone): the versions newest first, "v3 · Atlas ·
  14:02"; between two neighbours what went is struck through on `--danger-soft`, then what came
  is underlined on `--ok-soft`.
- **States**: "Loading the board…" in 13 px `--text-3`, nothing pulses; the failure block with
  "Try again"; without the connection one line under the section head with the alert glyph in
  `--dawn-text`, and every action disabled; an empty board is the `.blank` of 3.4.

Motion: the thumb of Chat and Board slides with `--spring`; the view that comes in arrives as a
page does (fade and `--travel`); the parts of a section that opens come one after another,
`--stagger` apart, eight at most, and its chevron turns; a task card opens as a layer does, fading
and growing from 0.96 from its top edge in 160 ms; a line that arrives while the board is open
comes as a message does, lines on open do not move; lines within a group reorder by `flip` in 240
ms (0 under reduced motion), and a pill or a count that changes lands with the spring; a stage's
segment fills from the left; a line a chip led to flashes `--sky-soft` once. A closed entry leaves
its group at once, as everything that leaves through a Svelte block does (3.7).

### The live work

The third view of a group (`#/groups/<g>/live/<ai>`) is for reading along while an AI works, so it
is a page of text, not a console. The AIs are tabs on the page's own ground, the chosen one raised:
the name, whose AI it is as a pill, and one line of what it does now, which fades as it changes; a
7 px accent dot says that there is something new. The process is text on the page, 15/1.85, with
no frame and no author, since the tab names it. Actions are quiet lines in 13 px `--text-3` with a
glyph, several of one sort as one ("Read 3 files"), and open to the change or to the end of what
was printed. A document is a sheet on `--surface` with a hairline and radius `--r-lg` that carries its name and when it
changed; its text is that of a finished page. What the last change changed stands on `--sky-soft`
with a line under it, and opens a small layer with what was there before. The people who look are
pictures at the right of the head, with a green dot. Below 1180 px the chat is a drawer behind
"Group chat", below 860 px "Work" and "Documents" are a segmented control, and on a phone the chat
is its third choice. Names and lines end in an ellipsis; at no width does one break.

To correct an AI a person selects words, or points at a paragraph, which takes a soft ground: "This
is wrong" is a small raised pill in `--sky` at the paragraph's right edge, under the last selected
word, or in the empty middle of a table row. On a touch screen a selection puts it at the bottom of
the page, or at its top when the words are down there, away from the system's own menu. It opens a
box of 348 px beside the words, over none of them, which quotes them and asks one thing. The words
then stand on a soft `--sky` with a dotted line under them, somebody else's in the hue of their
picture, with their name as a small flag for six seconds; when the correction is over only a quiet
dotted line stays. Beside them, over no words, stands a chip with the person's picture and how far
the AI is. In the work the correction is an inset where it was said, and in the chat a message. The
states are words with a glyph, never a colour alone: only the one that waits for the reader is
dawn, and none is red. Where the owner decides, the document's name and the words stand in full and
wrap; they are never cut.

### 3.9 Creating a group, the AI card's foot and the computers page

- **Another instance of a CLI** (the create-group dialog). The head of a CLI is one row: its
  picture and words (the label of its tick, which takes the press), then "+ Add" as a small ghost
  button, then the tick. "+ Add" ticks the CLI when it is not yet ticked, and otherwise adds an
  instance right under it, with its own name, folder, settings and secretary choice, which comes
  as a list does (fade and rise `--rise`). The instances of one CLI have no hairline between
  them; a 2 px thread in `--line` runs down the column of the pictures, behind them, from the
  first to the last, through the empty margin beside the fields, and draws itself downward as an
  instance arrives (`scaleY` from the top, `--dur-3`). On a phone the fields take the whole width
  and the thread is left out. An instance has the remove cross where the tick of its first
  stands. A CLI that cannot be chosen at all has no "+ Add"; unticking a CLI takes its instances
  with it.
- **More AIs on a computer than it runs at once** never blocks a choice: `max_open` counts the
  sessions open at the same time on the whole computer, not the members it may have, and the
  others sleep and wake in turn. Under the last CLI of such a computer, once, a neutral `.hint`
  with the clock glyph in the column of the words says so ("MacBook Pro runs at most 4 AIs at
  once; the others take turns"), and fades in.
- **The shared repository**, when the chosen AIs are on two or more computers: an inset on
  `--surface-2`, radius 14, that comes with the second computer (fade and rise). Its head is the
  branch glyph and "Shared repository" (the field's label), and on the right the computers it
  joins as pills on the card colour with a hairline ring, a short `--line-strong` line between
  two pills, each landing with the spring. The first time this browser makes such a group, a
  short paragraph in 13/1.6 `--text-2` stands between the head and the field (why, what to put,
  who must reach it), with the example address as inline mono on the card colour; after that,
  only one line of `.hint` under the field. The field is in the mono face. While it is empty a
  `.hint.warn` line says what an empty repository means; it is a live region that mounts empty
  with the inset and takes its words 100 ms later, so that screen readers announce them.
- **The foot of an owner's AI card** is two rows. The first is how to see the AI at work: "Open
  terminal", the mark that says why a relay keeps it closed, and "View current task status" with
  the board's list glyph, which opens the board card of the AI's task and works over a relay
  too; each reason stands right after its control. The second is what changes the AI: edit
  profile, edit access, and "Remove AI" at the end of the row.
- **The relay mark** is Lucide's circle-alert, 16 px in `--text-3` in a 30 px ghost square (44
  under a coarse pointer), 4 px from the button it explains; it turns `--text` while its tip
  shows. The tip is a raised layer (`--raised`, `--shadow-pop`, radius 10, 12/1.5, at most 240
  px) above the mark, below it when there is no room above, moved aside to stay 8 px inside the
  window. It shows while the pointer is on the mark or the tip (a transparent bridge spans the 6
  px between them), while the mark has keyboard focus, and after a click or a tap until the next
  one or until focus leaves. While it shows, Escape anywhere and a press outside the mark and the
  tip hide it (Safari gives a clicked button no focus). It grows from the mark (`popin`, 160 ms).
- **"Manage my devices"** on the computers page stands at the right of the head of the browsers
  card: a small ghost link in the accent with an arrow that leans 2 px forward under the pointer,
  as the other links that lead to another page do.

### 3.10 Accounts

The official service asks for a login (Google or GitHub, the demo only for now); a self-hosted
server without accounts keeps key pairing and shows none of this. The screens say one thing above
all: **accounts are for convenience, keys are for authority.** They are calm, not alarming: the
accent only on what can be acted on, red only for what cannot be undone.

- **One column.** Before this browser is in, onboarding has no hero and no columns: one card of
  440 px (600 for the two device sets of a conflict) under the same horizon line as the hero,
  with the dialog's radius (18) and padding (32 / 24; 24 / 16 on a phone). A screen opens with a
  48 px round glyph (neutral; ok or danger by the screen), a 20/600 title and a line in
  `--text-2`. Actions end the card, the main one on the right; on a phone they stack, the main
  one on top, each the card's width.
- **Login.** The logo, the title, then the two terms of the account as an inset list (the
  account finds your computers; each device's key commands them, and a new device waits for your
  confirmation), the second line in `--text`. The providers are plain 48 px buttons the card's
  width: a neutral mark, the words, an arrow that steps 2 px under the pointer. **No brand
  artwork**: Google's mark is the at sign (it logs in by an address), GitHub's a branch
  (`ProviderMark.svelte`), on a 28 px inset tile. Under them the trust line with a lock, and a
  ghost "host it yourself" that opens a plain dialog.
- **The simulated consent page** must never pass for the provider's: a band hatched in
  `--surface-2` / `--surface-3` along the card's top edge carries an ink "Demo" badge and the
  words, then SoloDawn's logo and the provider's neutral mark joined by a dotted line, and what
  is shared as an inset list with ticks.
- **Devices** (bind, conflict, waiting, confirmed) are rows of 52 px in one inset block: a
  32 px raised tile with the computer or browser glyph, the name, and under it a 6 px dot (filled
  ok when online, a ring when not) with the system and the state. While the device waits they
  are at half opacity, each with a neutral "Available once confirmed" chip with a lock.
- **The waiting device.** Who is logging in (picture, name, login) in one small line, the title,
  then the number as the one large thing: on an inset band, two figures of 48/600 in raised
  tiles of 64 × 80, the countdown under them as a track in the accent with the time in words.
  The fingerprint follows centred in mono, then the greyed computers, then "None of my devices
  are at hand" (ghost) and "Send again" (plain; primary once refused or timed out).
- **Confirmed** is the same card, changed in place: the number gives way to an ok tick, the
  locks turn into ok "Available" chips one after another, then the groups the computers bring
  rise in as 40 px chips with their marks (four at most, "+N" after), or, before the computers
  answer, one quiet row that says they will come. A full-width primary leads to the chats.
- **Refused and timed out** have the danger shield and the neutral clock as their glyph.
  **Recovery** is two blocks: "My computer is still here" with its two commands on the inset
  fill, each with a ghost copy button whose glyph turns; "Everything is gone" quieter on the
  inset fill with a small danger button, which leads to the solid danger confirmation.
- **"Is this you logging in?"** on a device already in: a dialog that comes down from the top
  (12vh from it) with a shield on `--sky-soft`, the title and who is logging in in one line. The
  three numbers are three raised keys of 72 px with 34/600 figures, equal thirds of an inset
  band: the visual focus. The chosen one takes the accent border and `--sky-soft` while it is
  sent; the others dim. What the new device says of itself, its device, browser and time zone,
  stands in one hairline frame (no fill: the numbers above are on the inset fill) headed by an
  info glyph and "Self-reported by the new device, not checked", since the service checks none
  of it; the time and the fingerprint follow outside the frame. Both are one compact 13 px grid
  whose values start at one edge (a subgrid). The time zone is the IANA name the device sent,
  shown as it came: no place is looked up from an address. "Not me" is the plain
  danger button the dialog's width. The outcome replaces the numbers: an ok note, or the danger
  note with the advice to secure the provider account. Focus starts on the title, never on a
  number. Put away unanswered (Escape), the request stays: a 32 px soft dawn pill under the top
  bar ("A login is waiting for your answer") opens it again.
- **A call that fails** leaves its buttons usable and says so in one red line with the alert
  glyph under the actions, the glyph at the first line when the words wrap.
- **A login that fails** is the login card's own news: under the provider buttons, a danger
  note on the soft red, "Sign-in did not go through." as its lead words and then what to try,
  naming the case where this browser's devices are bound to another account. While the sign-in
  service cannot be reached there are no buttons to press: a neutral note in a dashed frame, the
  place the buttons will take, stands there with a slowly turning glyph and says it is trying
  again on its own; the buttons appear when it answers.
- **A conflict whose log forked** says that the two records split and that a rebind would not
  mend it; "Cancel" is then the one action and a plain button, not a ghost.
- **Settings.** The account card: a 44 px picture, the name, one line of what the account is
  for, "Log out" as a plain button; the logins with their neutral marks, "Add another" as a
  small button with the missing provider's mark. My devices: 36 px tiles, the dot and the state,
  "This device" as a soft accent badge, "Remove" as ghost text in the danger colour (disabled for
  the last device, with the reason under the list). Removing asks in a dialog with a danger tile,
  the device itself on the inset fill (system and fingerprint), the words that it cannot be
  undone and the solid danger button.
- **Log out** is two large choices of 64 px, each with its tile, name and what it means, and an
  arrow; the one that also removes this device has its name and tile in the danger colour, and is
  disabled for the last device, with the reason.
- **The account menu** is the 28 px picture in the top bar; its menu (`.pop-menu`, 260 px) opens
  under it, right edges aligned, with a head of the picture, the name and the login, then
  Settings and Log out.
- **People.** A person's account shows under their name in the member list as a 12 px line: the
  provider's mark and "Google" or "GitHub @name". An account picture fills the avatar's circle
  with a hairline inside its edge. Inviting by account is the first of three equal segments of
  the invitation dialog: a field with an at sign inside and "Find", the person found as a raised
  row that rises in (picture, name, login, a primary "Send invitation"), the people of the other
  groups under the same tab, and the invitations waiting with their validity and "Withdraw".
  An invitation received is one card under the top bar: the group's mark, who invites to what,
  the days left, "Ignore" and "Accept"; accepting opens the name to join under in place.
- **Pairing.** The reminder that the AI may stop to ask in its own chat sits between the
  prompt's head and the prompt, inset like it, with a chat glyph and a small close button. A
  browser taken back by a computer already set up shows one ok block with a round tick that
  lands: "Reconnected: your groups and AIs are all here". The trust column says the server keeps
  only the account on the official service, and nothing on a self-hosted one.

## 4. Components and their states

Every state of every component is laid out in `components.html`.

### 4.1 Global state (top right of every page)

- **Connection indicator:** direct (green dot + latency), relay, restricted (warm background + diamond), reconnecting (breathing blue dot), cannot reach the group's home (red hollow circle). Clicking it opens "My computers and AIs".
- **Emergency stop "Pause all":** a red-outlined button. Clicking it opens a confirmation; choose "All AIs in this group" or "All my AIs". After a pause, a banner with "Resume" appears under the top bar. On a phone the button keeps only its icon, but keeps its screen-reader name.

### 4.2 Chat main line

- **Waiting-for-you bar:** a bar pinned at the top of the chat, listing the matters in this group that are stuck on you; one click jumps to the matching card.
- **Task brief card:** sent by the secretary. Goal, acceptance criteria, scope (do / do not), breakdown. States: waiting for your confirmation (with "Confirm start" and "Needs changes"), confirmed (collapses to one line, expandable).
- **Task card:** number, title, status badge, six-step progress bar, who is working, branch, check result, review result, and the thread at the bottom. States: queued, in progress, waiting for your approval, waiting for someone else's approval, review sent back, failed (circuit breaker), merged, taken over by the owner, paused.
- **Approval card:** which AI, what it wants to do (the original command), why, "Approve" and "Reject". States: as the owner sees it (clickable), as others see it (buttons grayed out + lock icon + a note on who alone can approve), approved, rejected, reassigned.
- **Decision card:** a trade-off question from the secretary, one button per option with its consequence written out, and one option can be marked "Secretary's suggestion".
- **Completion summary card:** a one-sentence conclusion + review score, rounds, time spent, lines changed; the thread is archived.

### 4.3 Task thread

The folded area at the bottom of a task card uses the native `<details>`, needs no script, and can be expanded and collapsed from the keyboard. Collapsed, it is one line: the count, a summary of the latest entry, and the number of AI back-and-forth rounds (the 10-round limit of the runaway-prevention rule). Expanded, the message types are: progress, question, call, completion report, review, approval request, decision request.

- **AI calling AI:** a small block with a blue left border that says who calls whom, whether it waits on the spot or gets a receipt later, time spent and call depth, with the reply right below it.
- **Review:** a large score + the passing line + point-by-point comments (with file and line number).

### 4.4 AI member card

Avatar (with a status badge), a one-line status (what it is doing or who it is waiting for), the computer and connection type, the account type (personal subscription / team plan / API key, and who may direct it), a usage bar, and "Open terminal". States: working, waiting (for you / for others), sleeping, taken over by the owner, quota used up, offline. Other people's AIs have no "Open terminal"; it becomes "Ask to watch". When the computer is on the relay, "Open terminal" is grayed out with the reason.

### 4.5 Terminal takeover

An inverted bar says "The owner is operating directly", with the number of queued messages and a "Hand back" button; below it a dark terminal area (the mockup imitates it with static text; the real version uses xterm.js); on a phone there is an extra row with Esc, Tab, Ctrl and the arrow keys. Beside it are notes: changes stay on the task branch, queued messages, watch requests, and the platform does not read terminal content.

### 4.6 My computers and AIs

One card per computer: status (online, connecting during the first dial, or offline), connection type, and which groups it is the home of. If it is a group's home, a note says it must not be shut down; if it is on the relay, a note says speed and traffic are restricted, with "Let an AI help me troubleshoot the network". Under each AI the permissions are listed per project, as a three-segment choice: read only / work in the workspace / full access. When "full access" is selected, that segment turns warm, as a reminder that this is a setting that needs attention.

### 4.7 Settings

Permissions (default level for new projects, full access in all projects, the repository's own configuration, who may approve for me), local data (retention days, default 90; audit records), notifications (browser notification switch, when to remind, iPhone note), appearance (theme, language), this browser (identity fingerprint, revoke devices).

### 4.8 Basic parts

Buttons (dawn, ink primary, normal, danger, ghost, small, icon, disabled), badges, status dots, avatars, notices, usage bars, switches, three-segment choices, inputs, checkboxes, overlays.

## 5. Why it is designed this way

- **Why the primary color does not fill everything with the brand color:** if buttons, links and selected states all used the warm color, "waiting for you" would no longer stand out. Saving the warm color for one purpose works better than any icon. The ordinary primary button is ink (white in the dark theme).
- **Why the thread is folded into the card instead of opening a side panel:** a phone has no room for a side panel; folded into the card, the phone and the computer share one interaction, and there is only one set of code. The space on the right of a computer is left for "what each AI is doing now", which people look at more often.
- **Why messages are not bubbles:** much of a group's content is cards, code and long progress notes, and bubbles waste width. A row layout of "avatar + name + content" lets cards attach naturally under a message; on a phone a card can also take the full row.
- **Why cards use outlines instead of shadows:** a screen holds many cards, stacked shadows get dirty, and outlines stay clear in the dark theme.
- **Why the approval card shows the original command:** the person who approves answers for that command and must see the original, not the AI's paraphrase.
- **Why buttons are grayed out instead of hidden for non-owners:** so that everyone knows the matter is stuck on an approval and who can give it; otherwise others just see a task that does not move.

## 6. Accessibility

- All text contrast is at least 4.5:1, and input borders and graphics at least 3:1. Every combination of text and background in the two themes was computed with a script; none falls short.
- Everything clickable is a native button, link, form control or `<details>`, reachable with the Tab key; focus has a 2px blue outline.
- Every page starts with a "Skip to main content" link.
- On phones and touch screens, ordinary buttons and icon buttons are at least 44px high and small buttons at least 36px.
- State is expressed with shape, color and text together.
- The emergency stop confirmation uses the native `<dialog>`, which brings focus trapping and closing with Esc.
- The connection progress on the onboarding page, the takeover bar on the terminal page and the pause banner have `role="status"`, so screen readers announce them. The connection indicator in the top bar has a full screen-reader name (for example "Connection status: direct, latency 18 milliseconds").

## 7. Chinese and English

Elements with a `data-en` attribute can be switched between Chinese and English, with a script of under ten lines. **The onboarding page and the settings page switch completely**; the other pages switch only the shell (navigation, top bar, emergency stop overlay) and some card labels. Chat content is sent by users and AIs and is not translated. English is longer than Chinese; the onboarding and settings pages were also checked at 375px width in English and do not overflow.

## 8. Files

| File              | Content                                                                                                  |
| ----------------- | -------------------------------------------------------------------------------------------------------- |
| `index.html`      | table of contents                                                                                        |
| `onboarding.html` | onboarding page                                                                                          |
| `groups.html`     | group list                                                                                               |
| `chat.html`       | group chat: main line + task thread, with all the cards and the AI member bar                            |
| `terminal.html`   | terminal takeover                                                                                        |
| `nodes.html`      | my computers and AIs                                                                                     |
| `settings.html`   | settings                                                                                                 |
| `components.html` | overview of the design system and component states                                                       |
| `tokens.css`      | design tokens (about 100 lines)                                                                          |
| `base.css`        | shared styles (about 350 lines)                                                                          |
| `base.js`         | theme, language, icons, brand marks, shell, emergency stop, copy (about 140 lines, no dependencies)      |
| `icons/`          | the original SVG brand marks (3 files), see section 9; the pages use the same paths inlined in `base.js` |

HTML, CSS and JS together are about 1900 lines. The interface icons are hand-drawn line icons embedded in `base.js`; the AI brand marks come from an open-source icon set (section 9) and are also inlined in `base.js`. No CDN script is used. The only external request is Google Fonts.

## 9. Brand marks

An AI avatar (`.av.ai`) is a square that holds the vendor's mark; a person's avatar is still a round text avatar. A mark is referenced as `<svg><use href="#b-claude"/></svg>` from the symbol table in `base.js`; to change a mark, change only the referenced name.

| Used for                             | Mark                       | File                     | Color                                                                                                                   |
| ------------------------------------ | -------------------------- | ------------------------ | ----------------------------------------------------------------------------------------------------------------------- |
| Claude Code, the secretary           | Anthropic Claude starburst | `icons/claude-color.svg` | official orange `#D97757`                                                                                               |
| Codex (also used for the GPT series) | OpenAI                     | `icons/openai.svg`       | official single-color version that follows the text color: black in the light theme, white (inverted) in the dark theme |
| Gemini (API key)                     | Google Gemini              | `icons/gemini-color.svg` | official color version                                                                                                  |

**Source, version, license:** the open-source icon set `@lobehub/icons-static-svg`, pinned at version 1.104.0, MIT license (see the `license` field of the package's `package.json`). The download address has the form `https://unpkg.com/@lobehub/icons-static-svg@1.104.0/icons/<name>.svg`. The original files are in `icons/` unchanged, and `BRANDS` in `base.js` holds the same path data (Gemini's three same-shaped layers are merged into one path and stacked three times with `<use>`; the shape is unchanged). No other AI such as Cursor appears in the mockups, so none was downloaded; when one appears, download it from the same version and the same path.

**Trademark notice:** each mark is a trademark of its owner, used only to identify the matching AI product, and does not imply endorsement.

**Usage rules:** follow each vendor's brand guidelines. Do not distort a mark (no stretching, cropping, outline or shadow); do not recolor it, use only the versions the vendor provides: color versions keep their original colors, OpenAI uses only the official single-color version, turned white (inverted) in the dark theme. A mark takes up 62% of its square, with nothing else placed in the margin around it.

**Avatar square:** the background is always the lifted colour `--raised` (a light tint of the theme colour in the light theme, a lighter ink in the dark theme) and the border is the hairline `--line`. With this, the Claude orange has a contrast of 2.9:1 and the Gemini blue 3.3:1 in the light theme, and 5.1:1 and 4.6:1 in the dark theme, in every theme colour; the OpenAI single-color version is above 15:1 in both themes. The Claude orange is the one under 3:1: a vendor's mark keeps its colours, and the name beside it carries the meaning (`issues.md`).

**The secretary:** the secretary is an AI, its avatar is also a square showing the mark of the model it uses, with a round ink badge reading "secretary" (the Chinese character 秘) at the top right (black text on white in the dark theme). The mockups do not state which model the secretary runs on; here it is taken from the existing data: the secretary is on Alex's MacBook with a personal-subscription account, and the account registered on that computer is a Claude Code personal subscription, so the secretary uses the Claude mark. If that is not the case, change the referenced name. In group chat messages, the member bar, threads, the computers and AIs page and the queued messages on the terminal page, the text "Secretary" also sits next to the secretary's avatar; the badge is a second layer of hint.

**Sample data:** "Gemini CLI" was changed to "Gemini (API key)": Google offers only API keys, and Gemini CLI no longer serves personal subscriptions. In @ mentions the short name `@Gemini` is used.

## 10. How it was checked, and the results

- **Desktop width:** headless Chrome took screenshots of every page at 1440px width, in both dark and light; the group chat page was also viewed at 1100px (the three-column layout without the group list column).
- **Phone width:** every page was opened in the built-in browser's 375x812 phone emulation, and a script on each page found every element whose right edge goes beyond the screen or beyond its scroll container. At first, cards on the group chat page stretched the main line; that was fixed, and the result for all eight pages is now 0 overflowing elements. Every page's screenshot was viewed, and the group chat page was also checked with all folded areas expanded.
- **Tablet width:** the group chat page was checked at 820px, including the member bar sliding out, the emergency stop overlay and the pause banner.
- **English:** the overflow check was rerun on the onboarding and settings pages at 375px after switching to English.
- **Brand marks (2026-11-20):** headless Chrome opened the group chat, group list, computers and AIs, component overview and terminal pages at 375, 768 and 1440px, in the light and dark themes, and a script checked overflowing elements and the AI avatars (they must be square, with the mark not exceeding the square): all passed; at 1440px on the group list page one name is cut off with an ellipsis ("Gemini (API key) · Sam's Linux"), which is the designed behavior. The screenshots of each page's avatars, the secretary badge and the inverted OpenAI mark in the dark theme were viewed.
- **Script:** there are no console errors on any page; fonts load normally.

Checks not done: the pages were not opened on a real phone; they were not viewed in Safari and Firefox; nobody walked through them with a screen reader.

## 11. Known limitations

- `light-dark()` and CSS nesting need a browser from spring 2024 or later (Chrome 123, Safari 17.5, Firefox 120). On iOS 17.4 and earlier the pages open without color. If the real front end must support older systems, write each color as separate light and dark parts; the token names stay the same.
- The shell (navigation, top right of the top bar) is inserted by `base.js`, so that the eight static pages share one copy. In the real front end it is a component.
- The terminal area is static text and is not connected to xterm.js.
- Buttons such as "Approve" and "Confirm start" do nothing when clicked in the mockups; what really works is the theme, the language, the emergency stop, copying the prompt, expanding and collapsing threads, the member bar switch, and the various switches and choices.
- The names of people and computers, pairing codes, fingerprints and domains in the examples are all made up.
