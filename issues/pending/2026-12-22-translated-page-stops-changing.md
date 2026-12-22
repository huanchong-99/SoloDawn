### 2026-12-22 · bug · A page that the browser translated stops changing

- Symptom: Chrome translates a page on its own when its language differs from the browser's. A translated Svelte page shows no new state or count, and its language button does nothing. Seen on the product's website; the web client has the same fault by class.
- Cause: a translation swaps each text node for nested `<font>` elements, and Svelte keeps writing into the nodes that it made, which are no longer in the document. `web/index.html` did not ask the browser to leave the page alone.
- Resolution: `web/index.html` sets `translate="no"` and the `notranslate` meta; `web/src/lib/prefs.test.ts` holds them. Lesson: `docs/solutions/ui-bugs/translated-page-stops-changing.md`.
- Status: resolved
