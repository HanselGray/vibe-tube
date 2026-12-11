// URL-driven routing with the same paths the real site uses, so pasted links work:
//   /                      home
//   /results?search_query= search (also accepts ?q=)
//   /watch?v=&list=&t=     watch (also /shorts/<id> and the old /?v=)
//   /channel/<id>/<tab>    channel (also /@handle/<tab>)
//   /playlist?list=        playlist (remote id, or a local one: WL, LL, local-…)
//   /feed/<name>           subscriptions, history, playlists, channels, you
// ?mode=stream plays through the local /stream relay instead of the embed.

export type Mode = 'embed' | 'stream';
export type RouteName = 'home' | 'results' | 'watch' | 'channel' | 'playlist' | 'feed' | 'notfound';

export const ID_RE = /^[A-Za-z0-9_-]{11}$/;
export const CHANNEL_RE = /^UC[A-Za-z0-9_-]{22}$/;
export const HANDLE_RE = /^@[A-Za-z0-9_.\-·]{3,60}$/;
const TABS = ['home', 'videos', 'shorts', 'live', 'playlists', 'about', 'search'];
const FEEDS = ['subscriptions', 'history', 'playlists', 'channels', 'you'];

export const route = $state({
  name: 'home' as RouteName,
  q: '',
  filter: '',
  v: '',
  list: '',
  t: 0,
  channel: '',
  tab: 'videos',
  cq: '',
  feed: '',
  chip: '',
  mode: 'embed' as Mode
});

/** "1h2m3s", "90", "1:30" -> seconds */
export function parseTime(s: string | null): number {
  if (!s) return 0;
  if (/^\d+$/.test(s)) return +s;
  if (/^\d+(:\d{1,2}){1,2}$/.test(s)) return s.split(':').reduce((a, p) => a * 60 + +p, 0);
  const m = s.match(/^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$/);
  return m ? (+m[1] || 0) * 3600 + (+m[2] || 0) * 60 + (+m[3] || 0) : 0;
}

/** The last page that was not a watch page: where the miniplayer button returns to. */
let lastPage = '';
export const pageBehindPlayer = () => lastPage || '/';

function read() {
  const p = new URLSearchParams(location.search);
  let path = location.pathname;
  try {
    path = decodeURIComponent(path);
  } catch {
    /* a malformed escape: route the raw path, which ends up as "not found" */
  }
  const seg = path.split('/').filter(Boolean);
  const r = { name: 'notfound' as RouteName, q: '', filter: '', v: '', list: '', t: 0, channel: '', tab: 'videos', cq: '', feed: '', chip: '' };
  const v = p.get('v') || '';
  const q = (p.get('search_query') || p.get('q') || '').trim().slice(0, 200);
  const list = (p.get('list') || '').slice(0, 80);
  if (seg.length === 0) {
    if (ID_RE.test(v)) Object.assign(r, { name: 'watch', v, list });
    else if (q) Object.assign(r, { name: 'results', q });
    else Object.assign(r, { name: 'home', chip: (p.get('chip') || '').slice(0, 40) });
  } else if (seg[0] === 'results') {
    Object.assign(r, { name: q ? 'results' : 'home', q, filter: p.get('filter') || '' });
  } else if (seg[0] === 'watch' && ID_RE.test(v)) {
    Object.assign(r, { name: 'watch', v, list });
  } else if ((seg[0] === 'shorts' || seg[0] === 'embed' || seg[0] === 'live') && ID_RE.test(seg[1] || '')) {
    Object.assign(r, { name: 'watch', v: seg[1] });
  } else if (seg[0] === 'playlist' && list) {
    Object.assign(r, { name: 'playlist', list });
  } else if (seg[0] === 'feed' && FEEDS.includes(seg[1])) {
    Object.assign(r, { name: 'feed', feed: seg[1] });
  } else if ((seg[0] === 'channel' && CHANNEL_RE.test(seg[1] || '')) || HANDLE_RE.test(seg[0])) {
    const rest = seg[0] === 'channel' ? seg.slice(2) : seg.slice(1);
    const cq = (p.get('query') || '').trim().slice(0, 200);
    Object.assign(r, { name: 'channel', channel: seg[0] === 'channel' ? seg[1] : seg[0], tab: TABS.includes(rest[0]) ? rest[0] : 'videos', cq });
    if (r.tab === 'search' && !cq) r.tab = 'videos';
  }
  if (r.name === 'watch') r.t = parseTime(p.get('t') || p.get('start'));
  Object.assign(route, r, { mode: p.get('mode') === 'stream' ? 'stream' : 'embed' });
  if (r.name !== 'watch') lastPage = location.pathname + location.search;
}
read();
addEventListener('popstate', read);

function build(path: string, params: Record<string, string | number | undefined>): string {
  const p = new URLSearchParams();
  for (const [k, val] of Object.entries(params)) if (val) p.set(k, String(val));
  if (route.mode === 'stream') p.set('mode', 'stream');
  const s = p.toString();
  return path + (s ? '?' + s : '');
}

export const href = {
  home: (chip = '') => build('/', { chip }),
  search: (q: string, filter = '') => build('/results', { search_query: q, filter }),
  watch: (v: string, o: { list?: string; t?: number } = {}) => build('/watch', { v, list: o.list, t: o.t ? Math.floor(o.t) : undefined }),
  channel: (id: string, tab = '', query = '') => build(`/${id.startsWith('@') ? id : 'channel/' + id}${tab && tab !== 'videos' ? '/' + tab : ''}`, { query }),
  playlist: (list: string) => build('/playlist', { list }),
  feed: (name: string) => build('/feed/' + name, {}),
  mode: (mode: Mode) => {
    const p = new URLSearchParams(location.search);
    if (mode === 'stream') p.set('mode', 'stream');
    else p.delete('mode');
    const s = p.toString();
    return location.pathname + (s ? '?' + s : '');
  }
};


export function navigate(url: string, { replace = false, scroll = true } = {}) {
  if (url === location.pathname + location.search) return;
  const before = route.name + route.v + route.channel + route.list + route.feed;
  const go = () => {
    // The depth counter tells canGoBack() whether "back" stays inside the app.
    const depth = (history.state?.depth ?? 0) + (replace ? 0 : 1);
    history[replace ? 'replaceState' : 'pushState']({ depth }, '', url);
    read();
    if (scroll && !replace && before !== route.name + route.v + route.channel + route.list + route.feed) scrollTo({ top: 0 });
  };
  go(); // no cross-fade: the new page shows on the same frame as the click
}

/** True when the previous history entry is a page of this app. */
export const canGoBack = () => (history.state?.depth ?? 0) > 0;

// One delegated handler: any <a data-nav> becomes a client-side navigation.
addEventListener('click', (e) => {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = (e.target as Element | null)?.closest?.('a[data-nav]') as HTMLAnchorElement | null;
  if (!a || a.origin !== location.origin) return;
  e.preventDefault();
  navigate(a.pathname + a.search);
});

/** Turns pasted text into an in-app URL when it is a video, playlist or channel link. */
export function linkFromText(text: string): string | null {
  const s = text.trim();
  if (ID_RE.test(s) && /[0-9_-]/.test(s) && /[A-Z]/.test(s) && /[a-z]/.test(s)) return href.watch(s);
  if (HANDLE_RE.test(s)) return href.channel(s);
  let u: URL;
  try {
    u = new URL(/^https?:\/\//i.test(s) ? s : 'https://' + s);
  } catch {
    return null;
  }
  const host = u.hostname.replace(/^(www|m|music)\./, '');
  const seg = u.pathname.split('/').filter(Boolean);
  const t = parseTime(u.searchParams.get('t') || u.searchParams.get('start'));
  const list = u.searchParams.get('list') || undefined;
  if (host === 'youtu.be' && ID_RE.test(seg[0] || '')) return href.watch(seg[0], { t, list });
  if (host !== 'youtube.com' && host !== 'youtube-nocookie.com' && u.origin !== location.origin) return null;
  const v = u.searchParams.get('v') || '';
  if (ID_RE.test(v)) return href.watch(v, { t, list });
  if (['shorts', 'embed', 'live', 'v'].includes(seg[0]) && ID_RE.test(seg[1] || '')) return href.watch(seg[1], { t });
  if (seg[0] === 'playlist' && list) return href.playlist(list);
  if (seg[0] === 'channel' && CHANNEL_RE.test(seg[1] || '')) return href.channel(seg[1], seg[2]);
  if (seg[0] && HANDLE_RE.test(decodeURIComponent(seg[0]))) return href.channel(decodeURIComponent(seg[0]), seg[1]);
  const q = u.searchParams.get('search_query');
  if (seg[0] === 'results' && q) return href.search(q);
  return null;
}
