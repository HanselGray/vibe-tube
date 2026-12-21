// Which look has an effect drawn in code, and when it runs. The modules are downloaded
// only when their look is on and effects are allowed, like the looks' stylesheets.
import type { FxFactory } from './engine';

const loaders: Record<string, () => Promise<{ default: FxFactory }>> = {
  office: () => import('./office'),
  map: () => import('./map'),
  xmas: () => import('./xmas'),
  term: () => import('./term')
};

const still = matchMedia('(prefers-reduced-motion: reduce)');
let wanted = '';
let last: [skin: string, on: boolean] = ['', false];

/** Call whenever the look or the `effects` setting changes. Starts, swaps or stops the effect. */
export async function syncFx(skin: string, on: boolean): Promise<void> {
  last = [skin, on];
  // The floating player window has no page behind it to decorate.
  const want = on && !still.matches && !document.body.classList.contains('float') && Object.hasOwn(loaders, skin) ? skin : '';
  if (want === wanted) return;
  wanted = want;
  const engine = await import('./engine');
  engine.stopFx();
  if (!want) return;
  try {
    const mod = await loaders[want]();
    if (wanted === want) engine.startFx(mod.default); // the look may have changed while the module loaded
  } catch {
    wanted = ''; // a failed download leaves the page without the effect, and a later switch tries again
  }
}
still.addEventListener('change', () => syncFx(...last));
