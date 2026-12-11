<script lang="ts">
  import { untrack } from 'svelte';
  import { api, Pager, type Entry } from './api.svelte';
  import { route, href } from './router.svelte';
  import { lib, toEntry, pageTitle } from './store.svelte';
  import Entries from './Entries.svelte';
  import Logo from './Logo.svelte';
  import Icon from './Icon.svelte';

  // Without an account there is no personal feed to fetch, so "All" is built here:
  // unfinished videos, then picks related to what you watched, then broad topics.
  const CHIPS: { id: string; label: string; q?: string; filter?: string }[] = [
    { id: '', label: 'All' },
    { id: 'trending', label: 'Trending', q: 'trending', filter: 'video.week.popular' },
    { id: 'music', label: 'Music', q: 'music', filter: 'video.month.popular' },
    { id: 'gaming', label: 'Gaming', q: 'gaming', filter: 'video.week.popular' },
    { id: 'news', label: 'News', q: 'news', filter: 'video.today' },
    { id: 'sports', label: 'Sports', q: 'sports highlights', filter: 'video.week' },
    { id: 'learning', label: 'Learning', q: 'explained', filter: 'video.month.popular' },
    { id: 'live', label: 'Live', q: 'live', filter: 'live' },
    { id: 'podcasts', label: 'Podcasts', q: 'podcast', filter: 'video.week.over20' },
    { id: 'films', label: 'Short films', q: 'animated short film', filter: 'video' },
    { id: 'recent', label: 'Recently uploaded', q: 'new', filter: 'video.today' }
  ];
  const STARTERS = ['science documentary', 'music video', 'animated short film', 'technology explained', 'nature 4k'];

  const pager = new Pager<Entry>((t) => api.searchMore(t));
  let loading = $state(false);
  let error = $state('');
  let run = 0;

  const chip = $derived(CHIPS.find((c) => c.id === route.chip) ?? CHIPS[0]);
  const unfinished = $derived(lib.history.filter((h) => h.pos > 10 && (!h.duration || h.pos < h.duration * 0.95)).slice(0, 4).map(toEntry));

  function interleave(lists: Entry[][]): Entry[] {
    const out: Entry[] = [], seen = new Set<string>();
    for (let i = 0; lists.some((l) => i < l.length); i++)
      for (const l of lists) if (l[i] && l[i].kind === 'video' && !seen.has(l[i].id)) (seen.add(l[i].id), out.push(l[i]));
    return out;
  }

  async function loadAll(mine: number) {
    const watched = untrack(() => lib.history.slice(0, 4).map((h) => h.id));
    const seenIds = new Set(untrack(() => lib.history.map((h) => h.id)));
    const sources = watched.length
      ? watched.map((id) => api.watch(id).then((w) => w.related.filter((e) => !seenIds.has(e.id))))
      : STARTERS.map((q) => api.search(q, 'video').then((r) => r.items));
    // Show the feed as soon as the first source answers; later ones fill it in.
    const lists: Entry[][] = [];
    let lastError = '';
    await Promise.all(sources.map((p, i) => p.then(
      (items) => {
        if (mine !== run) return;
        lists[i] = items;
        pager.reset(interleave(lists.filter(Boolean)), '');
        loading = false;
      },
      (e) => (lastError = (e as Error).message)
    )));
    if (mine === run && !lists.filter(Boolean).length) throw new Error(lastError || 'Could not load the home feed.');
  }

  $effect(() => {
    const c = chip;
    const mine = ++run;
    loading = true;
    error = '';
    pager.reset();
    (c.q ? api.search(c.q, c.filter).then((r) => mine === run && pager.reset(r.items, r.continuation)) : loadAll(mine))
      .catch((e) => mine === run && (error = (e as Error).message))
      .finally(() => mine === run && (loading = false));
  });
</script>

<svelte:head><title>{pageTitle()}</title></svelte:head>

<nav class="chipbar" aria-label="Topics">
  {#each CHIPS as c (c.id)}
    <a class="chip" class:on={c.id === chip.id} href={href.home(c.id)} data-nav aria-current={c.id === chip.id ? 'page' : undefined}>{c.label}</a>
  {/each}
</nav>
{#if chip.id || lib.history.length}<h1 class="sr-only">{chip.id ? chip.label : 'Home'}</h1>{/if}

{#if !chip.id && !lib.history.length}
  <section class="hero">
    <Logo size={64} cls="hero-mark" />
    <h1>Watch anything, <span class="grad">right here</span>.</h1>
    <p>Search for a video, a channel or a playlist, or paste a link. Press <kbd>?</kbd> for keyboard shortcuts.</p>
  </section>
{/if}

{#if !chip.id && unfinished.length}
  <h2 class="section"><Icon name="history" size={20} /> Continue watching</h2>
  <Entries items={unfinished} />
  <h2 class="section"><Icon name="sparkle" size={20} /> Picked for you</h2>
{/if}

{#if error}
  <div class="msg err"><h3>Could not load videos</h3><p>{error}</p></div>
{:else}
  <Entries items={pager.items} {pager} {loading} />
  {#if !loading && !pager.items.length}<div class="msg"><h3>Nothing here yet</h3><p>Try another topic or search for something.</p></div>{/if}
{/if}
