<script lang="ts">
  // Plain text with links, #hashtags and timestamps made clickable. Built from text
  // nodes only: nothing from the server is ever inserted as HTML.
  import { href, linkFromText, parseTime } from '../lib/router.svelte';
  import { seek, play } from '../player/player.svelte';

  let { text, timestamps = true }: { text: string; timestamps?: boolean } = $props();

  type Part = { t: 'text' | 'url' | 'app' | 'time' | 'tag'; s: string; to?: string; at?: number };
  const RE = /(https?:\/\/[^\s<>"']+[^\s<>"'.,;:!?)\]])|(?<![\w/])(#[\p{L}\p{N}_]{2,50})|(?<![\w:])((?:\d{1,2}:)?\d{1,2}:\d{2})(?![\w:])/gu;

  function blocked(url: string): boolean {
    try {
      const h = new URL(url).hostname.toLowerCase().replace(/\.$/, '');
      return ['youtube.com', 'youtu.be', 'youtube-nocookie.com'].some((d) => h === d || h.endsWith('.' + d));
    } catch {
      return true;
    }
  }

  const parts = $derived.by(() => {
    const out: Part[] = [];
    let last = 0;
    for (const m of text.matchAll(RE)) {
      if (m.index > last) out.push({ t: 'text', s: text.slice(last, m.index) });
      if (m[1]) {
        const app = linkFromText(m[1]);
        // YouTube links the app cannot open stay plain text: the browser must not go there.
        out.push(app ? { t: 'app', s: m[1], to: app } : blocked(m[1]) ? { t: 'text', s: m[1] } : { t: 'url', s: m[1] });
      } else if (m[2]) out.push({ t: 'tag', s: m[2], to: href.search(m[2]) });
      else if (timestamps) out.push({ t: 'time', s: m[3], at: parseTime(m[3]) });
      else out.push({ t: 'text', s: m[3] });
      last = m.index + m[0].length;
    }
    if (last < text.length) out.push({ t: 'text', s: text.slice(last) });
    return out;
  });
</script>

<span class="rich">{#each parts as p}{#if p.t === 'text'}{p.s}{:else if p.t === 'url'}<a href={p.s} target="_blank" rel="noopener noreferrer nofollow">{p.s}</a>{:else if p.t === 'time'}<button type="button" class="tlink" onclick={() => (seek(p.at ?? 0), play(), scrollTo({ top: 0, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' }))}>{p.s}</button>{:else}<a href={p.to} data-nav>{p.s}</a>{/if}{/each}</span>
