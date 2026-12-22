### 2026-12-22 · known limitation · The front matter of a document is read as a rule and a heading

- Symptom: a Markdown file that begins with YAML between two `---` lines becomes a `rule` block and a `heading` block that holds all the YAML (`blocks` in `web/src/lib/doc.ts`). A page that draws the documents of an AI will show it that way.
- Cause: front matter is no Markdown. The lexer of `marked` takes the first line for a rule, and the text above the second for a heading underlined with dashes.
- Status: open
