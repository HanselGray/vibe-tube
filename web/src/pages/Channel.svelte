<script lang="ts">
  import { untrack } from 'svelte';
  import { api, track, Pager, type Channel, type Entry, type SortOption } from '../lib/api.svelte';
  import { route, href, navigate, keepState, savedState } from '../lib/router.svelte';
  import { isSubscribed, toggleSub, toast, pageTitle, art } from '../lib/store.svelte';
  import Entries from '../components/Entries.svelte';
  import Card from '../components/Card.svelte';
  import Avatar from '../components/Avatar.svelte';
  import Icon from '../components/Icon.svelte';
  import ChipBar from '../components/ChipBar.svelte';
  import RichText from '../components/RichText.svelte';

  let ch = $state<Channel | null>(null);
  let error = $state('');
  let loading = $state(false);
  let sort = $state<SortOption[]>([]);
  let query = $state(route.cq);
  let run = 0;
  const pager = new Pager<Entry>((t) => api.more('browse', t).then(own));

  const subbed = $derived(!!ch && isSubscribed(ch.id));
  const tab = $derived(route.tab);
  const base = $derived(ch?.id || route.channel);

  /** Channel lists leave the owner out: fill it in so cards and saves have it. */
  function own<T extends { items: Entry[] }>(page: T): T {
    if (ch) for (const e of page.items) if (e.kind !== 'channel' && !e.author) (e.author = ch.title), (e.channelId = ch.id);
    return page;
  }

  $effect(() => {
    const id = route.channel, t = route.tab === 'about' ? 'videos' : route.tab, q = route.cq;
    const mine = ++run;
    error = '';
    const was = untrack(() => savedState<{ sig: string; ch: Channel; sort: SortOption[]; items: Entry[]; token: string }>('channel'));
    if (was && was.sig === [id, t, q].join('|')) {
      loading = false;
      ch = was.ch;
      sort = was.sort;
      return untrack(() => pager.reset([...was.items], was.token));
    }
    loading = true;
    pager.reset();
    untrack(() => {
      if (ch && ch.id !== id && ch.handle?.toLowerCase() !== id.toLowerCase()) ch = null;
    });
    track(api.channel(id, t, q))
      .then((c) => {
        if (mine !== run) return;
        ch = c;
        sort = c.sort || [];
        pager.reset(c.items, c.continuation || '');
      })
      .catch((e) => mine === run && (error = (e as Error).message))
      .finally(() => mine === run && (loading = false));
  });

  $effect(() => keepState('channel', () => ch && !loading && !error && { sig: [route.channel, route.tab === 'about' ? 'videos' : route.tab, route.cq].join('|'), ch, sort, items: [...pager.items], token: pager.token }));

  async function sortBy(s: SortOption) {
    const mine = ++run;
    sort = sort.map((o) => ({ ...o, selected: o.token === s.token }));
    loading = true;
    pager.reset();
    try {
      const page = own(await track(api.more('browse', s.token)));
      if (mine === run) pager.reset(page.items, page.continuation || '');
    } catch (e) {
      if (mine === run) error = (e as Error).message;
    } finally {
      if (mine === run) loading = false;
    }
  }
  const tabs = $derived([...(ch?.tabs ?? [{ id: 'videos', title: 'Videos' }]), { id: 'about', title: 'About' }]);
</script>

<svelte:head><title>{pageTitle(ch?.title)}</title></svelte:head>

{#if error && !ch}
  <div class="msg err"><h3>Could not load this channel</h3><p>{error}</p></div>
{:else}
  <div class="channel">
    <div class="banner" aria-hidden="true">{@html art(route.channel, ch?.title || '')}</div>
    <div class="chead">
      <Avatar id={ch?.id || route.channel} title={ch?.title || route.channel} size={112} />
      <div class="chead-text">
        <h1>{ch?.title || ' '}{#if ch?.verified}<span class="vmark"><Icon name="verified" size={18} /><span class="sr-only">Verified</span></span>{/if}</h1>
        <p class="cmeta">{[ch?.handle, ch?.subs, ch?.videoCount].filter(Boolean).join(' • ')}</p>
        {#if ch?.description}<p class="cdesc">{ch.description.split('\n')[0]}</p>{/if}
        {#if ch}
          <button class="btn sub" class:on={subbed} type="button" aria-pressed={subbed}
            onclick={() => ch && toast(toggleSub(ch) ? `Subscribed to ${ch.title}` : `Unsubscribed from ${ch.title}`)}>
            {subbed ? 'Subscribed' : 'Subscribe'}
          </button>
        {/if}
      </div>
    </div>

    <div class="tabs"><nav class="tabnav" aria-label="Channel sections">
      {#each tabs as t (t.id)}
        <a class="tab" class:on={tab === t.id} aria-current={tab === t.id ? 'page' : undefined} href={href.channel(base, t.id)} data-nav>{t.title}</a>
      {/each}
      </nav>
      <form class="chsearch" role="search" onsubmit={(e) => (e.preventDefault(), query.trim() && navigate(href.channel(base, 'search', query.trim())))}>
        <Icon name="search" size={17} />
        <input type="search" bind:value={query} placeholder="Search this channel" aria-label="Search this channel" maxlength="200" />
      </form>
    </div>

    {#if tab === 'about'}
      <div class="about">
        <h2>About</h2>
        <p class="dtext"><RichText text={ch?.description || 'This channel has no description.'} timestamps={false} /></p>
        <p class="cmeta">{[ch?.handle, ch?.subs, ch?.videoCount].filter(Boolean).join(' • ')}</p>
      </div>
    {:else if tab === 'home' && ch?.shelves?.length}
      {#each ch.shelves as s, i (i)}
        <h2 class="section">{s.title}</h2>
        <div class="shelf">
          {#each s.items as e (e.kind + e.id)}<Card {e} layout="grid" />{/each}
        </div>
      {/each}
    {:else}
      {#if tab === 'search'}<h2 class="section">Results for “{route.cq}”</h2>{/if}
      {#if sort.length > 1}
        <ChipBar>
          {#each sort as s, i (i)}
            <button class="chip" class:on={s.selected} type="button" aria-pressed={s.selected} onclick={() => sortBy(s)}>{s.title}</button>
          {/each}
        </ChipBar>
      {/if}
      {#if error}<div class="msg err"><p>{error}</p></div>{/if}
      <Entries items={pager.items} {pager} {loading} layout={tab === 'search' ? 'row' : 'grid'} desc />
      {#if !loading && !pager.items.length && !error}<div class="msg"><h3>Nothing here</h3><p>This channel has no content in this tab.</p></div>{/if}
    {/if}
  </div>
{/if}
