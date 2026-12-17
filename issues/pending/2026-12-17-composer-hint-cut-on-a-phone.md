### 2026-12-17 · bug · the hint of the chat box is cut off on a phone

- Symptom: in a real-model test of `bf128e918`, at 390 px the main line's hint 「发需求给 @秘书，或者直接 @ 你自己的 AI」 ended in a fade, its last words gone.
- Cause: the hint was longer than the field (281 px of text in 270 px at 15 px; 300 px in 246 px with a touch screen's 16 px), and `web/src/components/chat/Composer.svelte:303-306` kept a hint on one line (`white-space: nowrap`) and faded what did not fit.
- Status: resolved 2026-12-17 on branch `fix-small-ui`: shorter hints that fit one line of a 375 px phone in both languages (「发需求给 @秘书，或 @ 你的 AI」, "Ask the secretary, or @ your AI"), and no cut: a hint too long for its field wraps, and the field, sized while empty by the hint as well as by the text, grows to show it (`web/src/components/chat/composer.test.ts`, in Chromium at 390, 375 and 320 px).
