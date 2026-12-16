### 2026-12-16 · bug (test) · The Chromium test of the long failure line ran out of its 20 s

- Symptom: "wraps long system failure lines in Chromium without clipping <time>" (`web/src/components/chat/message.test.ts`) timed out at 20 s in a whole run of the web tests while another build kept the computer busy (load 39). Alone it takes 1 to 2 s.
- Cause: the test started the development server and loaded the client for the first time in its own body, so the first compile counted against its budget. This is the file that the entry of 2026-11-28 on the presence and guide-layout files left as it was.
- Status: resolved by the pull request that adds this file: the test uses `devChromium` (`web/features/chromium.ts`), which compiles the client in its 30 s `beforeAll`.
