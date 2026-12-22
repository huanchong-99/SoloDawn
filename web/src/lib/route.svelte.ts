// Hash routing, so the client can be served as static files from any path: #/<path>. The table
// below holds every page: the path with its parameters, the page component in `routes/` that
// draws it, the entry of the navigation it belongs to, and whether it has the whole screen.

/** The entries of the navigation, in its order. */
export const tabs = ['groups', 'nodes', 'settings'] as const;
export type Tab = (typeof tabs)[number];

interface Route {
  /** Segments after `#/`: a word, a parameter `:name`, or an optional last one `:name?`. */
  path: string;
  /** The file in `routes/` without `.svelte`. Until it exists the page says it is coming. */
  view: string;
  /** The entry of the navigation that is current while the page is open. */
  tab?: Tab;
  /** The page has the screen to itself, without the top bar and the navigation: on a phone
   *  (below 768 px), or at every width. */
  full?: 'phone' | 'always';
  /** The address may name a task, with `?task=`. */
  task?: true;
  /** Only a development server opens it: the page reads the node's wire examples. */
  dev?: true;
}

/** The pages of the design (`web/design/index.html`) and the invitation entry point. */
export const routes = {
  onboarding: { path: 'onboarding', view: 'Onboarding', full: 'always' },
  join: { path: 'join/:link?', view: 'Join', full: 'always' },
  groups: { path: 'groups', view: 'Groups', tab: 'groups' },
  board: {
    path: 'groups/:g/board/:num?',
    view: 'Groups',
    tab: 'groups',
    full: 'phone',
    task: true,
  },
  live: { path: 'groups/:g/live/:ai?', view: 'Groups', tab: 'groups', full: 'phone', task: true },
  chat: { path: 'groups/:g', view: 'Groups', tab: 'groups', full: 'phone' },
  terminal: { path: 'terminal/:g/:member/:task?', view: 'Terminal', tab: 'groups', full: 'phone' },
  nodes: { path: 'nodes', view: 'Nodes', tab: 'nodes' },
  settings: { path: 'settings', view: 'Settings', tab: 'settings' },
  states: { path: 'states', view: 'dev/States', dev: true },
} as const satisfies Record<string, Route>;

export type Page = keyof typeof routes;
export const pages = Object.keys(routes) as Page[];

type Segments<S extends string> = S extends `${infer A}/${infer B}` ? A | Segments<B> : S;
type Names<P extends Page> =
  Segments<(typeof routes)[P]['path']> extends infer S
    ? S extends `:${infer N}`
      ? N
      : never
    : never;
/** The parameters of a page, from its path: `{ g: string }` for `groups/:g`. */
export type Params<P extends Page> = P extends Page
  ? { [N in Names<P> as N extends `${string}?` ? never : N]: string } & {
      [N in Names<P> as N extends `${infer M}?` ? M : never]?: string;
    } & ((typeof routes)[P] extends { task: true } ? { task?: string } : unknown)
  : never;

/** What every page component is given: the parameters of its address, and the connection. */
export interface PageProps<P extends Page = Page> {
  params: Params<P>;
  net: import('./net.svelte').Net;
}

/** The parameters of a path, when the address fits it: as many segments, every word equal, and
 *  every parameter given but an optional last one. */
function fit(path: string, parts: string[]) {
  const segments = path.split('/');
  if (parts.length > segments.length) return undefined;
  const params: Record<string, string> = {};
  return segments.every((segment, i) => take(segment, parts[i] ?? '', params)) ? params : undefined;
}

function take(segment: string, part: string, params: Record<string, string>) {
  if (!segment.startsWith(':')) return part === segment;
  if (!part) return segment.endsWith('?');
  params[segment.slice(1).replace('?', '')] = part;
  return true;
}

function decodeParts(hash: string) {
  try {
    const parts = hash.slice(2).split('/').map(decodeURIComponent);
    if (parts.at(-1) === '') parts.pop();
    return parts;
  } catch {}
}

function match(parts: string[], dev: boolean) {
  for (const page of pages) {
    const route: Route = routes[page];
    const params = dev || !route.dev ? fit(route.path, parts) : undefined;
    if (params) return { page, params };
  }
}

/** The page an address opens, with its parameters. One slash at the end is no segment. An
 *  address that fits no path, or the page of a development server in the build, opens the
 *  chats. No address fits two paths. */
export function parse(hash: string, dev = import.meta.env.DEV) {
  if (hash.startsWith('#join=')) return { page: 'join' as const, params: { link: hash } };
  const found = hash.startsWith('#/') ? parsePath(hash, dev) : undefined;
  return found ?? { page: 'groups' as const, params: {} };
}

function parsePath(hash: string, dev: boolean) {
  const [path, ...query] = hash.split('?');
  const found = pageAt(path, dev);
  // On a page that takes no task a `?` is part of a parameter.
  if (!found || !takesTask(found.page)) return pageAt(hash, dev);
  const task = new URLSearchParams(query.join('?')).get('task');
  if (task) found.params.task = task;
  return found;
}

function pageAt(hash: string, dev: boolean) {
  const parts = decodeParts(hash);
  return parts && match(parts, dev);
}

const takesTask = (page: Page) => 'task' in routes[page];

/** The address of a page with its parameters. */
export function href<P extends Page>(
  page: P,
  ...[params]: {} extends Params<P> ? [Params<P>?] : [Params<P>]
) {
  const values: Record<string, string | undefined> = params ?? {};
  const parts = routes[page].path.split('/').map((segment) => {
    if (!segment.startsWith(':')) return segment;
    const value = values[segment.slice(1).replace('?', '')];
    return value === undefined ? undefined : encodeURIComponent(value);
  });
  const query = takesTask(page) && values.task ? `?task=${encodeURIComponent(values.task)}` : '';
  return `#/${parts.filter((part) => part !== undefined).join('/')}${query}`;
}

/** Where a page stands along the navigation: the place of its entry; a page without one stands
 *  before the first entry, or after the last when only a development server opens it. */
function place(page: Page) {
  const route: Route = routes[page];
  if (route.tab) return tabs.indexOf(route.tab);
  return route.dev ? tabs.length : -1;
}

const first = parse(location.hash);

/** The page open now, its parameters, and the way the last change went along the navigation:
 *  1 to a later entry, -1 to an earlier one, 0 within one entry. */
export const route = $state({
  page: first.page,
  params: first.params as Record<string, string | undefined>,
  dir: 1,
});

/** The group whose page is open: its chat, its board or its live work, which share its head. */
export const groupOnPage = () =>
  routes[route.page].view === 'Groups' ? route.params.g : undefined;

/** The group last opened during this session on one of its pages, if any. */
export const lastChat = $state({ g: groupOnPage() });

/** Leaves a deleted group's page (chat, board, live work or terminal) for the group list and
 *  forgets it as the last opened chat. */
export function leaveGroup(g: string) {
  if (lastChat.g === g) lastChat.g = undefined;
  if (route.params.g === g) location.hash = href('groups');
}

/** Where a navigation tab leads: on wide screens, Chats reopens the last group if still known. */
export function tabHref(
  entry: Tab,
  wide: boolean,
  hasGroup: (g: string) => boolean,
  g: string | undefined = lastChat.g,
) {
  return entry === 'groups' && wide && g !== undefined && hasGroup(g)
    ? href('chat', { g })
    : href(entry);
}

addEventListener('hashchange', (event) => {
  const { page, params } = parse(new URL(event.newURL).hash);
  route.dir = Math.sign(place(page) - place(route.page));
  route.page = page;
  route.params = params;
  lastChat.g = groupOnPage() ?? lastChat.g;
});
