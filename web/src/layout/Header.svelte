<script lang="ts">
  import { api, warm } from '../lib/api.svelte';
  import { route, href, navigate, linkFromText, toTop } from '../lib/router.svelte';
  import { lib, set, setSkin, applyTheme, rememberSearch, forgetSearch, WORKBOOK, type Skin } from '../lib/store.svelte';
  import { ui, openDialog, openMenu } from '../lib/ui.svelte';
  import Logo from '../components/Logo.svelte';
  import Icon from '../components/Icon.svelte';

  let input = $state<HTMLInputElement>();
  let text = $state(route.q);
  // What the user typed. Arrow keys put the highlighted option in the box, but the
  // list keeps filtering on this.
  let typed = $state(route.q);
  let open = $state(false);
  let active = $state(-1);
  let remote = $state<string[]>([]);
  let ctl: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;

  // Recent searches that match come first, then live suggestions.
  const options = $derived.by(() => {
    const t = typed.trim().toLowerCase();
    const recent = lib.searches.filter((s) => !t || s.toLowerCase().startsWith(t)).slice(0, t ? 3 : 8);
    const seen = new Set(recent.map((s) => s.toLowerCase()));
    return [...recent.map((s) => ({ s, recent: true })), ...remote.filter((s) => !seen.has(s.toLowerCase())).map((s) => ({ s, recent: false }))].slice(0, 12);
  });

  // On a results page the box follows the URL (back/forward, chips) unless the user is
  // typing. Elsewhere it keeps the last search, as YouTube's does.
  $effect(() => {
    const q = route.q;
    if (route.name === 'results' && document.activeElement !== input) text = typed = q;
  });

  // Fetch results ahead of the Enter key or the click, so the results page opens with
  // its data. A link pasted into the box is not a search.
  let ahead: ReturnType<typeof setTimeout> | undefined;
  function prefetch(q: string, wait: number) {
    clearTimeout(ahead);
    q = q.trim();
    if (q.length < 3 || linkFromText(q)) return;
    ahead = setTimeout(() => api.search(q).catch(() => {}), wait);
  }

  function oninput() {
    typed = text;
    active = -1;
    open = true;
    clearTimeout(timer);
    ctl?.abort();
    const q = text.trim();
    prefetch(q, 450);
    if (!q) return void (remote = []);
    timer = setTimeout(async () => {
      ctl = new AbortController();
      try {
        const list = await api.suggest(q, ctl.signal);
        if (typed.trim() === q) remote = list;
      } catch {
        /* suggestions are optional */
      }
    }, 70);
  }

  function go(q: string) {
    q = q.trim();
    if (!q) return;
    open = false;
    active = -1;
    clearTimeout(ahead);
    const link = linkFromText(q);
    // Focus leaves the box, so the shortcuts work on the page that opens.
    input?.blur();
    if (link) {
      text = typed = '';
      return navigate(link);
    }
    text = typed = q;
    rememberSearch(q);
    if (href.search(q) === location.pathname + location.search) toTop();
    else navigate(href.search(q));
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      if (!options.length) return;
      e.preventDefault();
      open = true;
      const n = options.length;
      active = e.key === 'ArrowDown' ? (active + 1) % n : (active - 1 + n) % n;
      text = options[active].s;
      prefetch(text, 150);
    } else if (e.key === 'Escape') {
      // First Escape closes the list and keeps focus; the next one leaves the box.
      // Always handled here: left alone, a search field clears itself on Escape.
      e.preventDefault();
      if (open && options.length) {
        open = false;
        active = -1;
      } else input?.blur();
    } else if (e.key === 'Delete' && open && active >= 0 && options[active]?.recent) {
      e.preventDefault();
      forgetSearch(options[active].s);
      text = typed;
      active = -1;
    }
  }

  function cycleTheme() {
    const order = ['auto', 'dark', 'light'] as const;
    set('theme', order[(order.indexOf(lib.settings.theme) + 1) % 3]);
    applyTheme();
  }
  const SKINS: { id: Skin; label: string; icon: 'sparkle' | 'sheet' | 'map' }[] = [
    { id: '', label: 'Standard', icon: 'sparkle' }, { id: 'office', label: 'Office worker', icon: 'sheet' }, { id: 'map', label: 'Antique map', icon: 'map' }
  ];
  const skin = $derived(SKINS.find((s) => s.id === lib.settings.skin) ?? SKINS[0]);
  function skinMenu(e: Event) {
    openMenu(e, SKINS.map((s) => ({ icon: s.id === lib.settings.skin ? 'check' : s.icon, label: s.label + ' look', run: () => setSkin(s.id) })));
  }
  function toggleGuide() {
    if (route.name === 'watch' || innerWidth < 1000) ui.drawer = !ui.drawer;
    else set('guide', !lib.settings.guide);
  }
  export const focusSearch = () => (input?.focus(), input?.select());
</script>

<header class="top">
  <button class="ibtn" type="button" onclick={toggleGuide} aria-label="Menu" aria-expanded={ui.overlay ? ui.drawer : lib.settings.guide}><Icon name="menu" /></button>
  <a class="logo" href={href.home()} data-nav aria-label="VibeTube home">
    <Logo size={32} />
    {#if lib.settings.skin === 'office'}<span class="wb">{WORKBOOK}</span><span class="tlp" title="Traffic Light Protocol: limited disclosure">TLP:AMBER</span>{:else}<span>Vibe<b>Tube</b></span>{/if}
  </a>

  <form class="search" role="search" onsubmit={(e) => (e.preventDefault(), go(text))}>
    <span class="sicon"><Icon name="search" size={19} /></span>
    <input bind:this={input} bind:value={text} type="search" name="search_query" placeholder="Search, or paste a link" autocomplete="off" spellcheck="false" enterkeyhint="search" maxlength="200"
      role="combobox" aria-label="Search" aria-expanded={open && options.length > 0} aria-controls="suggestions" aria-autocomplete="list"
      aria-activedescendant={active >= 0 ? `sg-${active}` : undefined}
      {oninput} {onkeydown} onfocus={() => ((open = true), warm())} onblur={() => setTimeout(() => (open = false), 120)} />
    {#if text}
      <button class="sclear" type="button" aria-label="Clear search" onclick={() => ((text = typed = ''), (remote = []), input?.focus())}><Icon name="close" size={17} /></button>
    {:else}
      <kbd class="khint" aria-hidden="true">/</kbd>
    {/if}
    <div class="sr-only" role="status">{open && options.length ? `${options.length} suggestions. Delete removes a recent search.` : ''}</div>
    {#if open && options.length}
      <ul class="suggest" id="suggestions" role="listbox" aria-label="Search suggestions">
        {#each options as o, i (o.s)}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li id="sg-{i}" role="option" aria-selected={i === active} class:active={i === active} onpointerenter={() => prefetch(o.s, 120)} onpointerdown={(e) => e.preventDefault()} onclick={() => go(o.s)}>
            <Icon name={o.recent ? 'history' : 'search'} size={17} />
            <span>{o.s}</span>
            {#if o.recent}
              <button type="button" class="sg-del" tabindex="-1" aria-hidden="true" title="Remove from search history (Delete)" onclick={(e) => (e.stopPropagation(), forgetSearch(o.s))}>Remove</button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  </form>

  <a class="mode" aria-label={route.mode === 'stream' ? 'Player: local stream. Switch to the embedded player' : 'Player: embed. Switch to the local stream'} href={href.mode(route.mode === 'stream' ? 'embed' : 'stream')} data-nav
    title={route.mode === 'stream' ? 'Playing through the local server. Click to use the embedded player.' : 'Using the embedded player. Click to play through the local server.'}>
    {route.mode === 'stream' ? 'Stream' : 'Embed'}
  </a>
  <button class="ibtn hide-s" type="button" onclick={() => openDialog('keys')} aria-label="Keyboard shortcuts" title="Keyboard shortcuts (?)"><Icon name="keyboard" /></button>
  <button class="ibtn" class:on={lib.settings.audio} type="button" onclick={() => set('audio', !lib.settings.audio)} aria-pressed={lib.settings.audio} aria-label="Sound only"
    title={lib.settings.audio ? 'Sound only is on: videos play without the picture (a)' : 'Sound only: play videos without the picture (a)'}><Icon name="music" /></button>
  <button class="ibtn" type="button" onclick={skinMenu} aria-haspopup="menu" aria-label="Look: {skin.label}" title="Look: {skin.label}"><Icon name={skin.id === 'office' ? 'sheet' : skin.id === 'map' ? 'map' : 'palette'} /></button>
  <button class="ibtn hide-s" type="button" onclick={cycleTheme} aria-label="Theme: {lib.settings.theme}" title="Theme: {lib.settings.theme}">
    <Icon name={lib.settings.theme === 'light' ? 'sun' : lib.settings.theme === 'dark' ? 'moon' : 'sparkle'} />
  </button>
  <a class="avatar" href={href.feed('you')} data-nav aria-label="Your library" title="You"><span><Icon name="user" size={18} /></span></a>
</header>
