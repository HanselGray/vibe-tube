// The looks. Each one beyond the standard look has a stylesheet in styles/skins/ that
// is downloaded only when the look is switched on, so a look costs nothing while off.
import type { ArtStyle } from './art';

export type Skin = '' | 'office' | 'map' | 'xmas' | 'term';

export interface Look {
  id: Skin;
  label: string;
  note: string; // shown in the settings list
  icon: 'palette' | 'sheet' | 'map' | 'tree' | 'prompt';
  art: ArtStyle; // which thumbnail generator the look uses
  bar: [dark: string, light: string]; // the browser's toolbar colour
}

export const LOOKS: Look[] = [
  { id: '', label: 'Standard', note: '', icon: 'palette', art: 'art', bar: ['#101011', '#fafafa'] },
  { id: 'office', label: 'Office worker', note: 'security spreadsheet', icon: 'sheet', art: 'chart', bar: ['#0f3d24', '#107c41'] },
  { id: 'map', label: 'Antique map', note: 'engraved chart', icon: 'map', art: 'map', bar: ['#1a2030', '#e6dab8'] },
  { id: 'xmas', label: 'Christmas', note: 'pine, red and snow', icon: 'tree', art: 'xmas', bar: ['#0c1813', '#f6f3ec'] },
  { id: 'term', label: 'Terminal', note: 'green phosphor', icon: 'prompt', art: 'term', bar: ['#070b07', '#f3f0e6'] }
];
export const lookOf = (id: string): Look => LOOKS.find((l) => l.id === id) ?? LOOKS[0];

const loaders: Record<Exclude<Skin, ''>, () => Promise<unknown>> = {
  office: () => import('../styles/skins/office.css'),
  // The chart look brings its own faces; the browser fetches them only when text uses them.
  map: () =>
    Promise.all([
      import('@fontsource/eb-garamond/400.css'),
      import('@fontsource/eb-garamond/400-italic.css'),
      import('@fontsource/eb-garamond/600.css'),
      import('@fontsource/playfair-display/600.css'),
      import('../styles/skins/map.css')
    ]),
  // The card look sets its headings in Playfair Display, the face the chart look already ships.
  xmas: () => Promise.all([import('@fontsource/playfair-display/600.css'), import('../styles/skins/xmas.css')]),
  term: () => import('../styles/skins/term.css')
};
const loaded = new Map<string, Promise<unknown>>();
/** Resolves when the look's stylesheet is in the page. A failed download leaves the standard styles. */
export function loadSkin(id: string): Promise<unknown> {
  // Own keys only: `in` would also accept `constructor` and the like from a hand-edited setting.
  if (!id || !Object.hasOwn(loaders, id)) return Promise.resolve();
  let p = loaded.get(id);
  if (!p) loaded.set(id, (p = loaders[id as Exclude<Skin, ''>]().catch(() => loaded.delete(id))));
  return p;
}
