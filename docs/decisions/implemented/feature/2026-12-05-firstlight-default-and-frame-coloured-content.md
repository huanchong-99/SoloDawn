# Agent Note: First light is the light default and daybreak the dark default; the content area takes the frame colour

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
   Settings > Appearance, **in the light theme, and 黎明 Daybreak** (`daybreak`) **in the dark**.
   The owner first made first light the default of both; having seen its warm brown dark theme he
   decided the same day that a person who has not chosen sees daybreak's dark. A theme colour the
   person chooses holds in both themes.
2. **The chat area takes the colour of the frame around it, in every theme colour and in both
   themes**: "the chat box colour should equal the colour around it; no white". The chat, the side
   panel and the strips and sticky heads on them stand on `--bg`.
3. **What is inside is not white either.** Cards, bubbles, dialogs, menus and fields are a
   lighter step of the same hue (`--surface`, `--raised`), and the layers stay clearly apart.
   The owner first asked for the light theme; the same day he extended the rule to the dark one.

How it is carried, chosen by the coordinator's designer under the owner's delegation
([web design README](../../../../web/design/README.md), section 3.1):

- `prefs.accent` is `auto` until the person chooses; `defaultAccent` in
  `web/src/lib/prefs.svelte.ts` names the default of each theme, and `shownAccent()` gives the
  colour `<html data-accent>` carries, following the system or the chosen theme. The swatches keep
  their order by hue.
- Before the preference is applied, `<html>` has no `data-accent`: first light's block in
  `web/src/styles/accents.css` is also `:root:not([data-accent])`, and a
  `prefers-color-scheme: dark` block after it gives daybreak's values and the amber waiting
  signal, so the first paint is right in both system schemes.
- In Settings > Appearance the swatch shown is checked, and the line under "Theme colour" says it
  is the default and which colour each theme takes; picking any swatch, the checked one included,
  makes it the person's choice.
- The light ladder (OKLCH lightness / chroma, the chroma times `--tint`): page 0.958 / 0.017,
  card 0.976 / 0.0105, lifted 0.979 / 0.009, inset 0.944 / 0.021, hover 0.928 / 0.026, hairline
  0.900 / 0.030. The dark ladder keeps its values: page 0.165 / 0.030, card 0.205 / 0.030, lifted
  and inset 0.245 / 0.032, hover 0.290 / 0.034, hairline 0.300 / 0.040; with daybreak's hue the
  default dark page is `#090e1b`.
- Others' bubbles move from the inset colour to the lifted one, so that in the light they are
  lighter than the page, as the cards are; the dark value of both is the same, so the dark bubble
  does not change.
- On the tinted card the accent's own fills take less of the accent in the light (`--mine` 11%,
  `--sky-soft` 10%; the dark keeps 14% and 12%), so that the accent still reads 4.5:1 on them.
- The browser bar (`web/index.html`) takes the default page colour of each theme, `#f6f1e5` and
  `#090e1b`; the installed app's one colour (`web/public/manifest.webmanifest`) is the dark one.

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
- The browser bar and the installed app keep the default colours when the person chooses another
  theme colour (`issues.md`).
- A person who has chosen cannot return to "default" from the settings; they choose a colour.

## Verification

`features/web.feature` (first light shown in the light and daybreak in the dark until the person
chooses, and a chosen colour kept in both themes),
`features/web_a11y.feature` with `web/features/a11y.spec.ts` (every text 4.5:1 and every control
border 3:1 on every surface, in sRGB, in all ten theme colours and both themes) and
`web/src/lib/prefs.test.ts`.

## Related

- [theme colours and tint](2026-11-27-theme-colours-and-tint.md)
- [web design README](../../../../web/design/README.md) (section 3.1)
- [tokens.css](../../../../web/src/styles/tokens.css)
- [accents.css](../../../../web/src/styles/accents.css)
