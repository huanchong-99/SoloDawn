# Agent Note: First light is the default theme colour, and the content area takes the frame colour

Status: implemented

## Problem

The web client opened in 黎明 Daybreak, the blue theme colour the redesign was approved with
([theme colours and tint](2026-11-27-theme-colours-and-tint.md)). In the light theme the chat,
the side panel, the cards and the dialogs stood on `--surface`, oklch(0.991 0.004 hue), a near
white, inside a tinted frame (`--bg`: the rail, the top bar and the group list). The owner found
the white chat area out of place in its own frame.

## Decision

The owner decided this on 2026-12-05. His words are translated from the Chinese of the
coordinator's decision log, which is not in the repository.

1. **The default theme colour is 晨曦 First light** (`firstlight`), the ninth swatch of
   Settings > Appearance. A person who never chose a theme colour sees it.
2. **The chat area takes the colour of the frame around it, in every theme colour and in both
   themes**: "the chat box colour should equal the colour around it; no white". The chat, the side
   panel and the strips and sticky heads on them stand on `--bg`.
3. **What is inside is not white either.** Cards, bubbles, dialogs, menus and fields are a
   lighter step of the same hue (`--surface`, `--raised`), and the layers stay clearly apart.
   The owner first asked for the light theme; the same day he extended the rule to the dark one.

How it is carried, chosen by the coordinator's designer under the owner's delegation
([web design README](../../../../web/design/README.md), section 3.1):

- `defaultAccent` in `web/src/lib/prefs.svelte.ts` names the default, so the swatches keep their
  order by hue. Its block in `web/src/styles/accents.css` is also `:root:not([data-accent])`, so
  the page is first light before the preference is applied, and a later choice wins whatever the
  order of the blocks.
- The light ladder (OKLCH lightness / chroma, the chroma times `--tint`): page 0.958 / 0.017,
  card 0.976 / 0.0105, lifted 0.979 / 0.009, inset 0.944 / 0.021, hover 0.928 / 0.026, hairline
  0.900 / 0.030. The dark ladder keeps its values: page 0.165 / 0.030, card 0.205 / 0.030, lifted
  and inset 0.245 / 0.032, hover 0.290 / 0.034, hairline 0.300 / 0.040.
- Others' bubbles move from the inset colour to the lifted one, so that in the light they are
  lighter than the page, as the cards are; the dark value of both is the same, so the dark bubble
  does not change.
- On the tinted card the accent's own fills take less of the accent in the light (`--mine` 11%,
  `--sky-soft` 10%; the dark keeps 14% and 12%), so that the accent still reads 4.5:1 on them.
- The browser bar (`web/index.html`) takes first light's page colour, `#f6f1e5` and `#140d01`.

## Alternatives considered

- **A separate content token equal to `--bg` in the light and one step lighter in the dark** was
  the first build; once the rule covered the dark theme too it was the same colour as `--bg` in
  both, so the content area uses `--bg` itself.
- **Others' bubbles one step darker than the page**: the step below the page is narrow, as the
  accent of first light must stay 4.5:1 on the hover colour (0.928), and a darker bubble on a
  tinted page read muddy; a lighter one matches the cards and the owner's "a lighter step".
- **Keeping the soft fills' share of the accent and accepting less contrast**: the contrast test
  (`web/features/a11y.spec.ts`) holds the accent 4.5:1 on `--mine` and `--sky-soft`, and it is not
  loosened.

## Consequences

- In the light the frame and the content are one surface; the hairlines (`--line`, a little darker
  than before) and the lighter cards separate them.
- The orange Claude mark stands 2.9:1 on its tinted avatar square (`issues.md`).
- The installed app's colours in `web/public/manifest.webmanifest` are still the untinted grey of
  before (`issues.md`).

## Verification

`features/web.feature` (the theme colour scenario: first light is chosen on a first visit),
`features/web_a11y.feature` with `web/features/a11y.spec.ts` (every text 4.5:1 and every control
border 3:1 on every surface, in sRGB, in all ten theme colours and both themes) and
`web/src/lib/prefs.test.ts`.

## Related

- [theme colours and tint](2026-11-27-theme-colours-and-tint.md)
- [web design README](../../../../web/design/README.md) (section 3.1)
- [tokens.css](../../../../web/src/styles/tokens.css)
- [accents.css](../../../../web/src/styles/accents.css)
