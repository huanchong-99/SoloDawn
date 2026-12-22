### 2026-12-22 · deviation · Claude Code speaks after its first look, not before its first tool call

- Symptom: the instructions ask for a sentence before the first tool call of a turn and before each call that begins something new. In six real runs with Claude Code 2.1.332, one small task each, no turn that began a task had words before its first call. In four of them a sentence came after that look and before the first document, and one before the correction was carried out; in one the first words came when the program had run, in one only at the end.
- Cause: the model decides. Five wordings were tried, one or two runs each, which is too few to rank them. DSH prints a sentence before nearly every step, with the text of now as with the one before.
- Status: open
