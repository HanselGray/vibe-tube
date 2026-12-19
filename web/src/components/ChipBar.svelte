<script lang="ts">
  // A row of chips that scrolls sideways. Arrow buttons appear at an end that has more
  // to show, since a mouse wheel cannot scroll it.
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';

  let { children, label = '', sticky = false }: { children: Snippet; label?: string; sticky?: boolean } = $props();
  let el = $state<HTMLElement>();
  let atStart = $state(true);
  let atEnd = $state(true);
  function sync() {
    if (!el) return;
    atStart = el.scrollLeft < 2;
    atEnd = el.scrollLeft + el.clientWidth > el.scrollWidth - 2;
  }
  $effect(() => {
    if (!el) return;
    sync();
    const ro = new ResizeObserver(sync);
    ro.observe(el);
    return () => ro.disconnect();
  });
  const page = (dir: 1 | -1) =>
    el?.scrollBy({ left: dir * el.clientWidth * 0.75, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="chipwrap" class:sticky onpointerenter={sync}>
  <!-- The arrows are a pointer convenience: the chips themselves are reachable with Tab. -->
  {#if !atStart}<button class="ibtn chip-arrow l" type="button" tabindex="-1" aria-hidden="true" onclick={() => page(-1)}><Icon name="left" size={20} /></button>{/if}
  <div class="chipbar" role={label ? 'navigation' : undefined} aria-label={label || undefined} bind:this={el} onscroll={sync}>{@render children()}</div>
  {#if !atEnd}<button class="ibtn chip-arrow r" type="button" tabindex="-1" aria-hidden="true" onclick={() => page(1)}><Icon name="right" size={20} /></button>{/if}
</div>
