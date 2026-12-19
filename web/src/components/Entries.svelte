<script lang="ts">
  // A list of entries with optional endless paging and loading placeholders.
  import type { Entry, Pager } from '../lib/api.svelte';
  import type { MenuItem } from '../lib/ui.svelte';
  import Card from './Card.svelte';
  import Sentinel from './Sentinel.svelte';

  let { items, pager = null, layout = 'grid', loading = false, skeletons = 12, list = '', currentId = '', numbered = false, desc = false, extra }:
    { items: Entry[]; pager?: Pager<Entry> | null; layout?: 'grid' | 'row' | 'compact'; loading?: boolean; skeletons?: number;
      list?: string; currentId?: string; numbered?: boolean; desc?: boolean; extra?: (e: Entry, i: number) => MenuItem[] } = $props();
</script>

<div class={layout === 'grid' ? 'grid' : 'rows ' + layout} aria-busy={loading || pager?.loading || undefined}>
  {#each items as e, i (e.kind + e.id)}
    <Card {e} {layout} {list} {desc} current={e.id === currentId} index={numbered ? i + 1 : 0} extra={extra?.(e, i) ?? []} />
  {/each}
  {#if loading || pager?.loading}
    {#each Array(loading ? skeletons : layout === 'grid' ? 4 : 3) as _}
      <div class="card {layout} skeleton" aria-hidden="true">
        <div class="skel thumb"></div>
        <div class="cinfo"><div class="skel line"></div><div class="skel line s"></div></div>
      </div>
    {/each}
  {/if}
</div>
{#if pager?.error}
  <div class="msg err"><p>{pager.error}</p><button class="btn" type="button" onclick={() => pager.more()}>Try again</button></div>
{:else if pager?.token && !pager.loading}
  <Sentinel onreach={() => pager.more()} />
{/if}
