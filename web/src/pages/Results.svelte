<script lang="ts">
  import { pageTitle } from '../lib/store.svelte';
  import { untrack } from 'svelte';
  import { api, track, Pager, type Entry } from '../lib/api.svelte';
  import { route, href, navigate, keepState, savedState } from '../lib/router.svelte';
  import Entries from '../components/Entries.svelte';
  import Icon from '../components/Icon.svelte';
  import ChipBar from '../components/ChipBar.svelte';

  const GROUPS: { title: string; options: [string, string][] }[] = [
    { title: 'Type', options: [['video', 'Videos'], ['short', 'Shorts'], ['channel', 'Channels'], ['playlist', 'Playlists'], ['movie', 'Movies']] },
    { title: 'Upload date', options: [['today', 'Today'], ['week', 'This week'], ['month', 'This month'], ['year', 'This year']] },
    { title: 'Duration', options: [['under3', 'Under 3 minutes'], ['3to20', '3 to 20 minutes'], ['over20', 'Over 20 minutes']] },
    { title: 'Features', options: [['live', 'Live'], ['hd', 'HD'], ['4k', '4K'], ['cc', 'Subtitles']] },
    { title: 'Sort by', options: [['popular', 'Popularity']] }
  ];
  const QUICK: [string, string][] = [['', 'All'], ['video', 'Videos'], ['short', 'Shorts'], ['channel', 'Channels'], ['playlist', 'Playlists'], ['live', 'Live']];

  const pager = new Pager<Entry>((t) => api.searchMore(t));
  let loading = $state(false);
  let error = $state('');
  let showFilters = $state(false);
  let run = 0;

  const tokens = $derived(route.filter ? route.filter.split('.') : []);

  /** Toggles one token; tokens of the same group replace each other. */
  function withToken(tok: string): string {
    const group = GROUPS.find((g) => g.options.some(([t]) => t === tok));
    const single = group && group.title !== 'Features';
    const rest = tokens.filter((t) => t !== tok && !(single && group!.options.some(([o]) => o === t)));
    return (tokens.includes(tok) ? rest : [...rest, tok]).join('.');
  }

  function load() {
    const mine = ++run;
    loading = true;
    error = '';
    track(api.search(route.q, route.filter))
      .then((r) => mine === run && pager.reset(r.items, r.continuation))
      .catch((e) => mine === run && (pager.reset(), (error = (e as Error).message)))
      .finally(() => mine === run && (loading = false));
  }
  $effect(() => {
    void [route.q, route.filter];
    // Back to this search: show the results that were loaded, not the first page again.
    const was = untrack(() => savedState<{ items: Entry[]; token: string }>('results'));
    if (was?.items.length) {
      run++;
      error = '';
      loading = false;
      return untrack(() => pager.reset([...was.items], was.token));
    }
    pager.reset();
    untrack(load);
  });
  $effect(() => keepState('results', () => !loading && !error && { items: [...pager.items], token: pager.token }));
</script>

<svelte:head><title>{pageTitle(route.q)}</title></svelte:head>

<div class="results">
  <h1 class="sr-only">Search results for {route.q}</h1>
  <ChipBar>
    {#each QUICK as [tok, label]}
      <a class="chip" class:on={tok ? tokens.includes(tok) : !tokens.length} aria-current={(tok ? tokens.includes(tok) : !tokens.length) ? 'true' : undefined} href={href.search(route.q, tok ? withToken(tok) : '')} data-nav>{label}</a>
    {/each}
    <button class="btn ghost" type="button" aria-expanded={showFilters} aria-controls="filters" onclick={() => (showFilters = !showFilters)}>
      <Icon name="filter" size={18} /> Filters{tokens.length ? ` (${tokens.length})` : ''}
    </button>
  </ChipBar>
  {#if showFilters}
    <div class="filters" id="filters">
      {#each GROUPS as g}
        <div class="fgroup" role="group" aria-label={g.title}>
          <h3>{g.title}</h3>
          {#each g.options as [tok, label]}
            <button type="button" class="fopt" class:on={tokens.includes(tok)} aria-pressed={tokens.includes(tok)}
              onclick={() => navigate(href.search(route.q, withToken(tok)), { replace: true })}>{label}</button>
          {/each}
        </div>
      {/each}
    </div>
  {/if}

  {#if error}
    <div class="msg err"><h3>Search failed</h3><p>{error}</p><button class="btn primary" type="button" onclick={load}>Try again</button></div>
  {:else}
    <Entries items={pager.items} {pager} {loading} layout="row" desc skeletons={8} />
    {#if !loading && !pager.items.length}
      <div class="msg"><h3>No results found</h3><p>Try different keywords or remove search filters.</p></div>
    {/if}
  {/if}
</div>
