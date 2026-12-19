<script lang="ts">
  import { untrack } from 'svelte';
  import { api, track, Pager, type Entry } from '../lib/api.svelte';
  import { route, href, keepState, savedState } from '../lib/router.svelte';
  import { lib, toEntry, pageTitle } from '../lib/store.svelte';
  import Entries from '../components/Entries.svelte';
  import Icon from '../components/Icon.svelte';
  import ChipBar from '../components/ChipBar.svelte';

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
  // One quote a day from a list that ships with the page. Nothing is fetched.
  const QUOTES: [string, string][] = [
    ['The unexamined life is not worth living.', 'Socrates'],
    ['I think, therefore I am.', 'René Descartes'],
    ['Knowledge is power.', 'Francis Bacon'],
    ['A journey of a thousand miles begins with a single step.', 'Laozi'],
    ['Brevity is the soul of wit.', 'William Shakespeare'],
    ['To thine own self be true.', 'William Shakespeare'],
    ['Fortune favours the bold.', 'Virgil'],
    ['Seize the day.', 'Horace'],
    ['He who has begun is half done.', 'Horace'],
    ['Know thyself.', 'Inscription at Delphi'],
    ['Nothing in excess.', 'Inscription at Delphi'],
    ['The die is cast.', 'Julius Caesar'],
    ['If I have seen further, it is by standing on the shoulders of giants.', 'Isaac Newton'],
    ['The pen is mightier than the sword.', 'Edward Bulwer-Lytton'],
    ['A thing of beauty is a joy for ever.', 'John Keats'],
    ['Hope is the thing with feathers.', 'Emily Dickinson'],
    ['No man is an island.', 'John Donne'],
    ['To err is human; to forgive, divine.', 'Alexander Pope'],
    ['A little learning is a dangerous thing.', 'Alexander Pope'],
    ['Time is money.', 'Benjamin Franklin'],
    ['The only thing we have to fear is fear itself.', 'Franklin D. Roosevelt'],
    ['Whereof one cannot speak, thereof one must be silent.', 'Ludwig Wittgenstein'],
    ['The heart has its reasons, which reason does not know.', 'Blaise Pascal'],
    ['He who has a why to live can bear almost any how.', 'Friedrich Nietzsche'],
    ['It was the best of times, it was the worst of times.', 'Charles Dickens'],
    ['The mass of men lead lives of quiet desperation.', 'Henry David Thoreau'],
    ['I am the master of my fate, I am the captain of my soul.', 'W. E. Henley'],
    ['Give me a place to stand, and I shall move the earth.', 'Archimedes'],
    ['Everything flows.', 'Heraclitus'],
    ['The child is father of the man.', 'William Wordsworth'],
    ['Man is born free, and everywhere he is in chains.', 'Jean-Jacques Rousseau']
  ];
  const now = new Date();
  const quote = QUOTES[Math.floor(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate()) / 864e5) % QUOTES.length];
  const STARTERS = ['science documentary', 'music video', 'animated short film', 'technology explained', 'nature 4k'];

  const pager = new Pager<Entry>((t) => api.searchMore(t));
  let loading = $state(false);
  let error = $state('');
  let complete = false; // the current feed has finished loading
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
    error = '';
    const was = untrack(() => savedState<{ chip: string; items: Entry[]; token: string }>('home'));
    if (was?.items.length && was.chip === c.id) {
      loading = false;
      complete = true;
      return untrack(() => pager.reset([...was.items], was.token));
    }
    loading = true;
    complete = false;
    pager.reset();
    track(c.q ? api.search(c.q, c.filter).then((r) => mine === run && pager.reset(r.items, r.continuation)) : loadAll(mine))
      .catch((e) => mine === run && (error = (e as Error).message))
      .finally(() => mine === run && ((loading = false), (complete = !error)));
  });
  // The "All" feed fills in source by source: a half-built one is not worth keeping.
  $effect(() => keepState('home', () => complete && { chip: chip.id, items: [...pager.items], token: pager.token }));
</script>

<svelte:head><title>{pageTitle()}</title></svelte:head>

<ChipBar label="Topics" sticky>
  {#each CHIPS as c (c.id)}
    <a class="chip" class:on={c.id === chip.id} href={href.home(c.id)} data-nav aria-current={c.id === chip.id ? 'page' : undefined}>{c.label}</a>
  {/each}
</ChipBar>
<h1 class="sr-only">{chip.id ? chip.label : 'Home'}</h1>

{#if !chip.id}
  <figure class="qotd" title="Quote of the day"><blockquote>{quote[0]}</blockquote><figcaption>{quote[1]}</figcaption></figure>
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
