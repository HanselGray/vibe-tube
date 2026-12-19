<script lang="ts">
  // The playlist / queue panel beside the player.
  import { href } from '../lib/router.svelte';
  import { isLocalList, toggleInList, dequeue, clearQueue, moveInList, QUEUE, toEntry, toast } from '../lib/store.svelte';
  import { player, syncLocalList } from './player.svelte';
  import type { MenuItem } from '../lib/ui.svelte';
  import Card from '../components/Card.svelte';
  import Icon from '../components/Icon.svelte';

  let open = $state(true);
  let box = $state<HTMLDivElement>();
  const index = $derived(player.listItems.findIndex((v) => v.id === player.id));
  const local = $derived(isLocalList(player.list));

  // Keep the playing item in view inside the panel (without scrolling the page).
  $effect(() => {
    void [player.id, player.listItems.length, open];
    const cur = box?.querySelector<HTMLElement>('.current');
    if (cur && box) box.scrollTop = cur.offsetTop - box.offsetTop - 60;
  });

  function extra(id: string, i: number): MenuItem[] {
    if (!local) return [];
    const list = player.list;
    return [
      { icon: 'up', label: 'Move up', run: () => (moveInList(list, i, i - 1), syncLocalList()) },
      { icon: 'down', label: 'Move down', run: () => (moveInList(list, i, i + 1), syncLocalList()) },
      { icon: 'trash', label: list === QUEUE ? 'Remove from queue' : 'Remove from playlist', danger: true,
        run: () => (list === QUEUE ? dequeue(id) : toggleInList(list, { id, title: '' }), syncLocalList()) }
    ];
  }
</script>

<section class="lpanel" aria-label={player.listTitle || 'Playlist'}>
  <header>
    <div class="lp-title">
      {#if player.list === QUEUE}<b>Queue</b>
      {:else}<a href={href.playlist(player.list)} data-nav><b>{player.listTitle || 'Playlist'}</b></a>{/if}
      <span class="cmeta">{index >= 0 ? `${index + 1} / ` : ''}{player.listItems.length}</span>
    </div>
    <button class="ibtn" class:on={player.listLoop} type="button" aria-pressed={player.listLoop} aria-label="Loop playlist" title="Loop playlist" onclick={() => (player.listLoop = !player.listLoop)}><Icon name="repeat" size={19} /></button>
    <button class="ibtn" class:on={player.shuffle} type="button" aria-pressed={player.shuffle} aria-label="Shuffle playlist" title="Shuffle playlist" onclick={() => (player.shuffle = !player.shuffle)}><Icon name="shuffle" size={19} /></button>
    {#if player.list === QUEUE}
      <button class="ibtn" type="button" aria-label="Clear queue" title="Clear queue" onclick={() => (clearQueue(), syncLocalList(), toast('Queue cleared'))}><Icon name="trash" size={19} /></button>
    {/if}
    <button class="ibtn" type="button" aria-expanded={open} aria-label={open ? 'Collapse playlist' : 'Expand playlist'} onclick={() => (open = !open)}><Icon name={open ? 'up' : 'down'} size={20} /></button>
  </header>
  {#if open}
    <div class="lp-items" bind:this={box}>
      {#each player.listItems as v, i (i + v.id)}
        <Card e={toEntry(v)} layout="compact" list={player.list} current={v.id === player.id} index={i + 1} extra={extra(v.id, i)} />
      {:else}
        <p class="cmeta lp-empty">{player.listError ? 'This playlist could not be loaded.' : 'Loading…'}</p>
      {/each}
    </div>
  {/if}
</section>
