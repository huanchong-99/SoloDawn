import './styles/tokens.css';
import './styles/accents.css';
import './styles/base.css';
import { appInstall } from './lib/appinstall.svelte';
import { boot } from './lib/boot';

// Chromium offers the install once, at any page, before the shell may have mounted.
appInstall.listen(
  window,
  matchMedia('(display-mode: standalone), (display-mode: minimal-ui), (display-mode: fullscreen)'),
);

const start = () =>
  boot(document.body, {
    crypto,
    css: CSS,
    idb: () => indexedDB,
    fetch: (input, init) => fetch(input, init),
  });

// A development server plays a whole world behind the connection at `?demo`: computers, people
// and AIs (web/features/sim). The build has none of it.
if (import.meta.env.DEV && new URLSearchParams(location.search).has('demo'))
  void import('../features/sim/install').then(({ install }) => install()).then(start);
else start();
