<script lang="ts">
  // Popover menu, dialogs (share, save to playlist, shortcuts) and toasts.
  import { fmtTime } from '../lib/api.svelte';
  import { href } from '../lib/router.svelte';
  import { lib, toggleInList, inList, createList, toasts, toast } from '../lib/store.svelte';
  import { ui, closeMenu, closeDialog, copyText } from '../lib/ui.svelte';
  import Icon from '../components/Icon.svelte';

  // ---- menu
  let menuEl = $state<HTMLDivElement>();
  let pos = $state({ x: 0, y: 0 });
  $effect(() => {
    if (!ui.menu || !menuEl) return;
    const w = menuEl.offsetWidth, h = menuEl.offsetHeight;
    pos = { x: Math.max(8, Math.min(ui.menu.x - w, innerWidth - w - 8)), y: ui.menu.y + h > innerHeight - 8 ? Math.max(8, ui.menu.y - h - 44) : ui.menu.y };
    menuEl.querySelector<HTMLElement>('[role="menuitem"]')?.focus();
  });
  function menuKey(e: KeyboardEvent) {
    const items = [...(menuEl?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])];
    const i = items.indexOf(document.activeElement as HTMLElement);
    if (e.key === 'ArrowDown') (e.preventDefault(), items[(i + 1) % items.length]?.focus());
    else if (e.key === 'ArrowUp') (e.preventDefault(), items[(i - 1 + items.length) % items.length]?.focus());
    else if (e.key === 'Home') (e.preventDefault(), items[0]?.focus());
    else if (e.key === 'End') (e.preventDefault(), items.at(-1)?.focus());
    else if (e.key === 'Escape' || e.key === 'Tab') (e.preventDefault(), e.stopPropagation(), closeMenu());
  }

  // ---- dialogs
  let dlg = $state<HTMLDialogElement>();
  $effect(() => {
    if (ui.dialog && dlg && !dlg.open) dlg.showModal();
  });
  let withTime = $state(false);
  let newName = $state('');
  $effect(() => {
    void ui.dialog;
    withTime = false;
    newName = '';
  });
  const shareTime = $derived(Math.floor(ui.dialog?.time || 0));
  const shareLocal = $derived(ui.dialog?.video ? location.origin + href.watch(ui.dialog.video.id, { t: withTime ? shareTime : 0 }).replace(/[?&]mode=stream/, '') : '');
  const shareShort = $derived(ui.dialog?.video ? `https://youtu.be/${ui.dialog.video.id}${withTime && shareTime ? `?t=${shareTime}` : ''}` : '');

  function addNew() {
    const l = createList(newName, ui.dialog?.video);
    toast(ui.dialog?.video ? `Saved to ${l.title}` : `Created ${l.title}`);
    newName = '';
    if (!ui.dialog?.video) closeDialog();
  }

  const KEYS: [string, [string, string][]][] = [
    ['Playback', [['k or Space', 'Play or pause'], ['j / l', 'Back or forward 10 seconds'], ['← / →', 'Back or forward 5 seconds'], ['0 to 9', 'Jump to 0% to 90% of the video'],
      ['Home / End', 'Jump to the start or the end'], ['Ctrl + ← / →', 'Previous or next chapter'], ['Shift + P / N', 'Previous or next video'], ['< / >', 'Slower or faster'],
      [', / .', 'One frame back or forward while paused']]],
    ['Sound and subtitles', [['↑ / ↓', 'Volume up or down'], ['m', 'Mute'], ['c', 'Subtitles on or off']]],
    ['View', [['f', 'Full screen'], ['t', 'Theater mode'], ['i', 'Miniplayer'], ['p', 'Picture in picture (a window that stays on top)'], ['a', 'Sound only'], ['Esc', 'Close the miniplayer, menu or dialog']]],
    ['Navigation', [['/', 'Go to the search box'], ['g then h', 'Home'], ['g then s', 'Subscriptions'], ['g then y', 'History'], ['g then l', 'Playlists'], ['?', 'Show this list']]]
  ];
</script>

{#if ui.menu}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="menu-scrim" onclick={closeMenu} oncontextmenu={(e) => (e.preventDefault(), closeMenu())}></div>
  <div class="menu" role="menu" tabindex="-1" bind:this={menuEl} style:left="{pos.x}px" style:top="{pos.y}px" onkeydown={menuKey}>
    {#each ui.menu.items as it}
      <button type="button" role="menuitem" class:danger={it.danger} onclick={() => (closeMenu(), it.run())}><Icon name={it.icon} size={19} /> {it.label}</button>
    {/each}
  </div>
{/if}

{#if ui.dialog}
  {@const d = ui.dialog}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
  <dialog bind:this={dlg} class="dialog" class:wide={d.name === 'keys'} aria-labelledby="dlg-title" onclose={closeDialog} onclick={(e) => e.target === dlg && dlg?.close()}>
    <header>
      <h2 id="dlg-title">{d.name === 'share' ? 'Share' : d.name === 'save' ? (d.video ? 'Save video to…' : 'New playlist') : 'Keyboard shortcuts'}</h2>
      <button class="ibtn" type="button" aria-label="Close" onclick={() => dlg?.close()}><Icon name="close" /></button>
    </header>

    {#if d.name === 'share' && d.video}
      <p class="cmeta dlg-sub">{d.video.title}</p>
      <label class="field">Link to this app
        <span class="copyrow"><input readonly value={shareLocal} onfocus={(e) => e.currentTarget.select()} /><button class="btn primary" type="button" onclick={() => copyText(shareLocal, 'Link copied')}>Copy</button></span>
      </label>
      <label class="field">Short link to the original video
        <span class="copyrow"><input readonly value={shareShort} onfocus={(e) => e.currentTarget.select()} /><button class="btn" type="button" onclick={() => copyText(shareShort, 'Link copied')}>Copy</button></span>
      </label>
      {#if shareTime > 0}
        <label class="switch"><input type="checkbox" bind:checked={withTime} /><span>Start at {fmtTime(shareTime)}</span></label>
      {/if}
    {:else if d.name === 'save'}
      {#if d.video}
        <ul class="savelist">
          {#each lib.lists as l (l.id)}
            <li><label class="check"><input type="checkbox" checked={inList(l.id, d.video.id)} onchange={() => d.video && toast(toggleInList(l.id, d.video) ? `Saved to ${l.title}` : `Removed from ${l.title}`)} /><span>{l.title}</span><span class="cmeta">{l.items.length}</span></label></li>
          {/each}
        </ul>
      {/if}
      <form class="copyrow" onsubmit={(e) => (e.preventDefault(), newName.trim() && addNew())}>
        <input bind:value={newName} placeholder="New playlist name" aria-label="New playlist name" maxlength="100" />
        <button class="btn primary" type="submit" disabled={!newName.trim()}><Icon name="plus" size={18} /> Create</button>
      </form>
    {:else if d.name === 'keys'}
      <div class="keys">
        {#each KEYS as [group, rows]}
          <section>
            <h3>{group}</h3>
            <dl>{#each rows as [k, what]}<div><dt><kbd>{k}</kbd></dt><dd>{what}</dd></div>{/each}</dl>
          </section>
        {/each}
      </div>
      <p class="cmeta">Shortcuts work while the page has focus. The player hands focus back after a click.</p>
    {/if}
  </dialog>
{/if}

<div class="toasts" role="status" aria-live="polite">
  {#each toasts as t (t.id)}
    <div class="toast">{t.text}{#if t.action}<button type="button" class="btn link" onclick={t.action.run}>{t.action.label}</button>{/if}</div>
  {/each}
</div>
