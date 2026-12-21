<script lang="ts">
  import { fmtTime } from '../lib/api.svelte';
  import { progressOf, art, lib } from '../lib/store.svelte';
  import Icon from './Icon.svelte';
  import { findingOf } from '../lib/art';

  let { id, title = '', duration = null, live = false, badge = '', stack = false, channel = '' }:
    { id: string; title?: string; duration?: number | null; live?: boolean; badge?: string; stack?: boolean; channel?: string } = $props();
  // The channel and the length go to the generator, which draws them into the picture.
  const svg = $derived(art(id, title, { channel, duration: duration ?? null, live }));
  // Office mode files every video as a finding with a severity.
  const finding = $derived(lib.settings.skin === 'office' && !stack ? findingOf(id) : null);
  const seen = $derived(stack ? undefined : progressOf(id));
  const pct = $derived(seen && seen.pos > 0 && (seen.duration || duration) ? Math.min(100, (seen.pos / (seen.duration || duration || 1)) * 100) : 0);
</script>

<div class="thumb" class:stack>
  {@html svg}
  {#if finding}<span class="sev s{finding.level}" aria-hidden="true">{finding.label}</span>{/if}
  <span class="tplay"><Icon name="play" /></span>
  {#if live}<span class="dur live"><Icon name="live" size={13} /> LIVE</span>
  {:else if badge}<span class="dur">{badge}</span>
  {:else if duration && duration > 0}<span class="dur">{fmtTime(duration)}</span>{/if}
  {#if pct > 0}<span class="tprog" style:width="{pct}%"></span>{/if}
</div>
