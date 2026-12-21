// The moving decoration of the looks that have one drawn in code: a single canvas over
// the page that never takes a click, one animation loop, and the rules every effect
// obeys. It runs only while the `effects` setting is on, the visitor has not asked for
// reduced motion and the tab is visible. A look's effect is a module in this folder,
// downloaded when the look is switched on (see index.ts).

export interface FxEnv {
  readonly ctx: CanvasRenderingContext2D;
  /** The viewport in CSS pixels. The context is already scaled, so draw in CSS pixels. */
  readonly w: number;
  readonly h: number;
  /** Last pointer position in the viewport and its smoothed speed in px/s. `inside` is false for touch and before the first move. */
  readonly pointer: { x: number; y: number; vx: number; vy: number; inside: boolean };
  /** Page scroll speed in px/s, smoothed. Positive while the page moves down. */
  readonly scrollV: number;
  readonly dark: boolean;
  /** 1 on a machine that keeps up, lowered in steps to 0.25 when frames take too long. Scale particle counts by it. */
  readonly quality: number;
  /** A custom property of the page, for example `color('--accent')`. Cached until the look or theme changes. */
  color(name: string): string;
  /** Viewport boxes of the visible elements that match, refreshed a few times a second. For things to land on. */
  rects(selector: string): DOMRect[];
  /** Restarts the loop after `frame` returned false. */
  wake(): void;
}

export interface Fx {
  /**
   * Advance by `dt` seconds (never more than 0.05) and draw. The canvas is cleared before
   * each call. Return false when nothing is moving: the loop then stops, the last picture
   * stays, and the next pointer move, scroll, tap or `wake()` starts it again.
   */
  frame(env: FxEnv, dt: number, t: number): boolean | void;
  resize?(env: FxEnv): void;
  /** A press on empty page background. Presses on links, controls, cards, the player and menus never arrive here. */
  tap?(env: FxEnv, x: number, y: number): void;
  /** The theme changed (dark or light): colours read earlier are stale. */
  restyle?(env: FxEnv): void;
  dispose?(): void;
}
export type FxFactory = (env: FxEnv) => Fx;

// A press counts as "on the page background" only when nothing under it reacts to a press.
// <main> carries tabindex="-1" for the skip link, so it is left out of the tabindex test.
const BUSY = 'a,button,input,textarea,select,label,summary,details,dialog,iframe,video,[role],[tabindex]:not(main),[contenteditable],[data-nav],header,nav,.card,.phost,.menu,.toasts,.chipwrap,.guide';
const FRAME_MS_HIGH = 5; // an effect may not cost more than this per frame on average

let stop: (() => void) | null = null;

/** Starts `make` on a fresh canvas, replacing any running effect. */
export function startFx(make: FxFactory): void {
  stopFx();
  const canvas = document.createElement('canvas');
  canvas.className = 'fxlayer';
  canvas.setAttribute('aria-hidden', 'true');
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  document.body.append(canvas);

  const root = document.documentElement;
  const colors = new Map<string, string>();
  const boxes = new Map<string, { at: number; list: DOMRect[] }>();
  const pointer = { x: 0, y: 0, vx: 0, vy: 0, inside: false };
  let w = 0, h = 0, raf = 0, last = 0, quality = 1, cost = 0, scrollV = 0, lastScroll = scrollY, lastMove = 0;

  const env: FxEnv = {
    ctx,
    get w() { return w; },
    get h() { return h; },
    pointer,
    get scrollV() { return scrollV; },
    get dark() { return root.dataset.theme === 'dark'; },
    get quality() { return quality; },
    color(name) {
      let v = colors.get(name);
      if (v === undefined) colors.set(name, (v = getComputedStyle(root).getPropertyValue(name).trim()));
      return v;
    },
    rects(selector) {
      const now = performance.now();
      let hit = boxes.get(selector);
      if (!hit || now - hit.at > 300) {
        const list: DOMRect[] = [];
        for (const el of document.querySelectorAll(selector)) {
          const b = el.getBoundingClientRect();
          if (b.width > 0 && b.height > 0 && b.bottom > 0 && b.top < h) list.push(b);
        }
        boxes.set(selector, (hit = { at: now, list }));
      }
      return hit.list;
    },
    wake
  };

  function size() {
    const dpr = Math.min(devicePixelRatio || 1, 2);
    w = root.clientWidth; // without the scrollbar, as the canvas is laid out
    h = innerHeight;
    canvas.width = Math.round(w * dpr);
    canvas.height = Math.round(h * dpr);
    ctx!.setTransform(dpr, 0, 0, dpr, 0, 0);
    boxes.clear();
  }
  size();
  const fx = make(env);

  function tick(now: number) {
    raf = 0;
    const dt = Math.min(0.05, last ? (now - last) / 1000 : 0.016);
    last = now;
    const dy = scrollY - lastScroll;
    lastScroll = scrollY;
    scrollV += ((dt > 0 ? dy / dt : 0) - scrollV) * 0.2;
    if (now - lastMove > 120) pointer.vx = pointer.vy = 0;
    const t0 = performance.now();
    ctx!.clearRect(0, 0, w, h);
    const moving = fx.frame(env, dt, now / 1000) !== false;
    cost += (performance.now() - t0 - cost) * 0.05;
    if (cost > FRAME_MS_HIGH && quality > 0.25) (quality /= 2), (cost = 0);
    if (moving && !document.hidden) raf = requestAnimationFrame(tick);
    else last = 0;
  }
  function wake() {
    if (!raf && !document.hidden) raf = requestAnimationFrame(tick);
  }

  const onResize = () => (size(), fx.resize?.(env), wake());
  const onMove = (e: PointerEvent) => {
    if (e.pointerType === 'touch') return;
    const now = performance.now(), dt = Math.max(1, now - lastMove) / 1000;
    if (pointer.inside && dt < 0.2) {
      pointer.vx += ((e.clientX - pointer.x) / dt - pointer.vx) * 0.3;
      pointer.vy += ((e.clientY - pointer.y) / dt - pointer.vy) * 0.3;
    }
    pointer.x = e.clientX;
    pointer.y = e.clientY;
    pointer.inside = true;
    lastMove = now;
    wake();
  };
  const onLeave = () => (pointer.inside = false);
  const onDown = (e: PointerEvent) => {
    if (e.button !== 0 || !fx.tap || !(e.target instanceof Element) || e.target.closest(BUSY)) return;
    fx.tap(env, e.clientX, e.clientY);
    wake();
  };
  const onScroll = () => (boxes.clear(), wake());
  const onTheme = new MutationObserver(() => (colors.clear(), fx.restyle?.(env), wake()));
  onTheme.observe(root, { attributes: true, attributeFilter: ['data-theme'] });
  // A sleeping effect keeps its last picture, so it gets one frame whenever the page under it
  // changes: a navigation, a list that loads, a key that moves the layout.
  const onPage = new MutationObserver(onScroll);
  const main = document.getElementById('main');
  if (main) onPage.observe(main, { childList: true, subtree: true });

  addEventListener('resize', onResize);
  addEventListener('pointermove', onMove, { passive: true });
  addEventListener('pointerdown', onDown, { passive: true });
  addEventListener('scroll', onScroll, { passive: true });
  document.addEventListener('pointerleave', onLeave);
  addEventListener('keyup', onScroll, { passive: true });
  addEventListener('click', onScroll, { passive: true });
  document.addEventListener('visibilitychange', wake);
  wake();

  stop = () => {
    cancelAnimationFrame(raf);
    onTheme.disconnect();
    onPage.disconnect();
    removeEventListener('keyup', onScroll);
    removeEventListener('click', onScroll);
    removeEventListener('resize', onResize);
    removeEventListener('pointermove', onMove);
    removeEventListener('pointerdown', onDown);
    removeEventListener('scroll', onScroll);
    document.removeEventListener('pointerleave', onLeave);
    document.removeEventListener('visibilitychange', wake);
    fx.dispose?.();
    canvas.remove();
  };
}

export function stopFx(): void {
  stop?.();
  stop = null;
}
