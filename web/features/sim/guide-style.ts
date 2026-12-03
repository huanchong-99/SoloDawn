// The look of the fix guide (guide.ts). It is an annotation over the client, so it must never pass
// for a part of it: its own ink (a fuchsia the client uses nowhere, in both themes), a frame with a
// name tab as a design tool marks a selection, a hand-drawn arrow, and a caption in that ink. The
// panel stands on the client's raised surface, set off by the ink. Only transform and opacity
// move, and nothing moves under reduced motion. Every class starts with `sdfg-`, never a class of
// the client (which has its own `guide-*`).
export const css = `
:root {
  --sdfg-ink: light-dark(#a21caf, #f0abfc);
  --sdfg-on-ink: light-dark(#ffffff, #3b0764);
  --sdfg-ink-soft: color-mix(in srgb, var(--sdfg-ink) 13%, transparent);
  --sdfg-ink-line: color-mix(in srgb, var(--sdfg-ink) 38%, transparent);
}
.sdfg-layer, .sdfg-dock {
  margin: 0; padding: 0; border: 0; background: none; color: var(--text);
  overflow: visible; font: inherit; font-size: 13px; line-height: 1.45;
}
.sdfg-layer { position: fixed; inset: 0; width: 100vw; height: 100vh; pointer-events: none; z-index: 2147483000; }
.sdfg-layer[hidden] { display: none; }
.sdfg-layer svg { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; }
.sdfg-layer path { fill: none; stroke: var(--sdfg-ink); stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
.sdfg-frame {
  position: absolute; left: 0; top: 0; border: 2px solid var(--sdfg-ink); border-radius: 12px;
  box-shadow: 0 0 0 4px var(--sdfg-ink-soft), 0 0 0 1px light-dark(#ffffff80, #00000060) inset;
}
.sdfg-frame::after {
  content: ''; position: absolute; inset: -2px; border-radius: inherit; border: 2px solid var(--sdfg-ink);
  opacity: 0; animation: sdfg-ping 1100ms var(--ease-out, ease-out) 260ms 2;
}
.sdfg-tab {
  position: absolute; left: 10px; top: -11px; padding: 0 7px; height: 20px; border-radius: 6px;
  display: inline-flex; align-items: center; gap: 4px; white-space: nowrap;
  background: var(--sdfg-ink); color: var(--sdfg-on-ink); font-size: 12px; font-weight: 600;
  font-variant-numeric: tabular-nums; letter-spacing: 0.01em;
}
.sdfg-caption {
  position: absolute; left: 0; top: 0; width: max-content; max-width: 280px; padding: 9px 12px 10px;
  border-radius: 12px; background: var(--sdfg-ink); color: var(--sdfg-on-ink);
  box-shadow: 0 10px 28px light-dark(rgb(80 7 90 / 0.22), rgb(0 0 0 / 0.45));
}
.sdfg-caption b { display: block; font-size: 14px; font-weight: 600; line-height: 1.4; text-wrap: balance; }
.sdfg-caption small { display: block; margin-top: 2px; font-size: 12px; opacity: 0.86; }
.sdfg-in { animation: sdfg-in 260ms var(--ease-out, ease-out) both; }
.sdfg-arrow-in { animation: sdfg-fade 320ms var(--ease-out, ease-out) 120ms both; }

.sdfg-dock {
  position: fixed; left: 76px; right: auto; bottom: 16px; top: auto; width: 328px; max-height: min(72vh, 620px);
  display: flex; flex-direction: column; border-radius: 16px; background: var(--raised);
  box-shadow: 0 0 0 1px var(--sdfg-ink-line), 0 18px 48px light-dark(rgb(16 24 40 / 0.18), rgb(0 0 0 / 0.5));
  z-index: 2147483001; animation: sdfg-rise 240ms var(--ease-out, ease-out) both;
}
.sdfg-dock[hidden] { display: none; }
.sdfg-dock.sdfg-right { left: auto; right: 16px; }
.sdfg-dock::before {
  content: ''; position: absolute; left: 16px; right: 16px; top: 0; height: 3px;
  border-radius: 0 0 3px 3px; background: var(--sdfg-ink);
}
.sdfg-dock:focus { outline: none; }
.sdfg-dock :focus-visible { outline: 2px solid var(--sdfg-ink); outline-offset: 2px; }
.sdfg-head { display: flex; align-items: center; gap: 8px; padding: 12px 10px 8px 16px; }
.sdfg-mark {
  width: 22px; height: 22px; border-radius: 7px; display: grid; place-items: center; flex: none;
  background: var(--sdfg-ink); color: var(--sdfg-on-ink);
}
.sdfg-mark svg { width: 14px; height: 14px; }
.sdfg-name { font-weight: 600; font-size: 14px; }
.sdfg-count { color: var(--text-2); font-variant-numeric: tabular-nums; font-size: 12.5px; font-weight: 500; }
.sdfg-grow { flex: 1; min-width: 0; }
.sdfg-icon {
  width: 30px; height: 30px; display: grid; place-items: center; border: 0; border-radius: 8px;
  background: none; color: var(--text-2); cursor: pointer; flex: none;
}
.sdfg-icon:hover { background: var(--surface-2); color: var(--text); }
.sdfg-icon[aria-pressed='true'] { background: var(--sdfg-ink-soft); color: var(--sdfg-ink); }
.sdfg-icon svg { width: 16px; height: 16px; }
.sdfg-body { padding: 2px 16px 12px; overflow: auto; }
.sdfg-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; color: var(--text-3); font-size: 12px; }
.sdfg-chip {
  display: inline-flex; align-items: center; height: 20px; padding: 0 7px; border-radius: 6px;
  font-size: 12px; font-weight: 600; font-variant-numeric: tabular-nums;
  background: var(--sdfg-ink-soft); color: var(--sdfg-ink); white-space: nowrap;
}
.sdfg-chip.sdfg-new { background: var(--sdfg-ink); color: var(--sdfg-on-ink); }
.sdfg-title { margin: 6px 0 4px; font-size: 16px; line-height: 1.35; font-weight: 600; text-wrap: balance; }
.sdfg-note { margin: 0; color: var(--text-2); line-height: 1.6; }
.sdfg-status {
  display: flex; gap: 8px; align-items: flex-start; margin: 10px 0 0; padding: 8px 10px; border-radius: 10px;
  background: var(--surface-2); color: var(--text-2); font-size: 12.5px; line-height: 1.5;
}
.sdfg-status.sdfg-todo { background: var(--sdfg-ink-soft); color: var(--text); }
.sdfg-status svg { width: 14px; height: 14px; flex: none; margin-top: 2px; color: var(--sdfg-ink); }
.sdfg-acts { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 10px; }
.sdfg-btn {
  display: inline-flex; align-items: center; gap: 6px; height: 30px; padding: 0 11px; border-radius: 9px;
  border: 1px solid var(--line); background: var(--raised); color: var(--text); font: inherit; font-size: 13px;
  cursor: pointer; white-space: nowrap;
}
.sdfg-btn:hover { border-color: var(--sdfg-ink-line); }
.sdfg-btn.sdfg-ink { border-color: transparent; background: var(--sdfg-ink); color: var(--sdfg-on-ink); font-weight: 600; }
.sdfg-btn.sdfg-ink:hover { opacity: 0.92; }
.sdfg-btn svg { width: 14px; height: 14px; }
.sdfg-btn:disabled { opacity: 0.5; cursor: default; }
.sdfg-foot {
  display: flex; align-items: center; gap: 8px; padding: 10px 12px 12px; border-top: 1px solid var(--line);
}
.sdfg-track { flex: 1; display: flex; gap: 2px; height: 4px; }
.sdfg-track i { flex: 1; border-radius: 2px; background: var(--surface-3); }
.sdfg-track i.sdfg-seen { background: var(--sdfg-ink-line); }
.sdfg-track i.sdfg-cur { background: var(--sdfg-ink); }
.sdfg-keys { color: var(--text-3); font-size: 12px; padding: 0 16px 10px; }
.sdfg-list { list-style: none; margin: 0; padding: 0; }
.sdfg-sec {
  position: sticky; top: 0; display: flex; align-items: center; gap: 6px; margin: 0; padding: 10px 0 4px;
  background: var(--raised); color: var(--text-2); font-size: 12px; font-weight: 600; z-index: 1;
}
.sdfg-row {
  display: grid; grid-template-columns: 26px 1fr auto; align-items: baseline; gap: 6px; width: 100%;
  padding: 7px 8px; margin: 0 -8px; width: calc(100% + 16px); border: 0; border-radius: 8px;
  background: none; color: var(--text); font: inherit; text-align: left; cursor: pointer;
}
.sdfg-row:hover { background: var(--surface-2); }
.sdfg-row[aria-current='step'] { background: var(--sdfg-ink-soft); }
.sdfg-row[aria-current='step'] .sdfg-num { color: var(--sdfg-ink); }
.sdfg-num { font-family: var(--mono, ui-monospace, monospace); color: var(--text-3); font-size: 12px; font-variant-numeric: tabular-nums; }
.sdfg-min { display: flex; align-items: center; gap: 2px; padding: 4px; }
.sdfg-min .sdfg-name { padding: 0 6px 0 4px; font-size: 13px; }

.sdfg-pill {
  display: inline-flex; align-items: center; gap: 6px; margin: 4px 0 4px 6px; padding: 7px 10px; border: 0;
  border-radius: 10px; background: var(--raised); color: var(--text); font: inherit; cursor: pointer;
  box-shadow: var(--shadow-pop), 0 0 0 1px var(--sdfg-ink-line);
}
.sdfg-pill[hidden] { display: none; }
.sdfg-pill i { width: 7px; height: 7px; border-radius: 50%; background: var(--sdfg-ink); }
.sdfg-pill[aria-pressed='true'] { background: var(--sdfg-ink); color: var(--sdfg-on-ink); }
.sdfg-pill[aria-pressed='true'] i { background: var(--sdfg-on-ink); }

@media (max-width: 767px) {
  .sdfg-dock, .sdfg-dock.sdfg-right { left: 8px; right: 8px; bottom: calc(8px + env(safe-area-inset-bottom)); width: auto; max-height: 62vh; }
  .sdfg-layer { display: none; }
}
@keyframes sdfg-in { from { opacity: 0; transform: scale(1.03); } }
@keyframes sdfg-fade { from { opacity: 0; transform: translateY(4px); } }
@keyframes sdfg-rise { from { opacity: 0; transform: translateY(8px); } }
@keyframes sdfg-ping { 0% { opacity: 0.55; transform: scale(1); } 100% { opacity: 0; transform: scale(1.06); } }
@media (prefers-reduced-motion: reduce) {
  .sdfg-in, .sdfg-arrow-in, .sdfg-dock, .sdfg-frame::after { animation: none !important; }
}
`;
