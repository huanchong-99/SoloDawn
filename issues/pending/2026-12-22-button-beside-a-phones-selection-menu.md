### 2026-12-22 · known limitation · "This is wrong" beside a phone's own selection menu is not proven on a phone

- Symptom: none seen. On a touch screen the system draws its menu (copy, look up) right over or under the selected words, and no page can ask where it is. The live page puts "This is wrong" at the bottom of the text's pane, or at its top when the words are down there (`besideSelection` in `web/src/components/live/Correct.svelte`). A headless browser draws no such menu.
- Cause: it can be judged only on a real phone, with iOS and with Android, for words at the top, in the middle and at the bottom of the pane.
- Status: open
