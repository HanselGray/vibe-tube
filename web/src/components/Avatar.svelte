<script lang="ts">
  import { avatarArt } from '../lib/art';
  import { sigil } from '../lib/art/core';
  let { id = '', title = '', size = 36 }: { id?: string; title?: string; size?: number } = $props();
  const a = $derived(avatarArt(id, title));
  // The channel's mark, the one its thumbnails carry in the corner. The letter stays
  // only where there is no id to draw a mark from.
  const mark = $derived(sigil(id).map(([x, y]) => `M${x} ${y}h1v1h-1z`).join(''));
  // Whole pixels per cell, so the mark stays sharp at 24px.
  const font = $derived(Math.round(size * 0.42));
  const side = $derived(Math.max(2, Math.round((size * 0.58) / 5)) * 5);
</script>

<span class="av" style:--h={a.hue} style:width="{size}px" style:height="{size}px" style:font-size="{font}px" aria-hidden="true">
  {#if mark}<svg viewBox="0 0 5 5" style:width="{(side / font).toFixed(3)}em" focusable="false"><path d={mark} /></svg>{:else}{a.letter}{/if}
</span>
