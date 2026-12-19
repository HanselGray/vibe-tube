<script lang="ts">
  import { untrack } from 'svelte';
  import { api, type Comment, type SortOption } from '../lib/api.svelte';
  import { href } from '../lib/router.svelte';
  import Avatar from './Avatar.svelte';
  import Icon from './Icon.svelte';
  import RichText from './RichText.svelte';
  import Sentinel from './Sentinel.svelte';

  let { token, owner = '' }: { token: string; owner?: string } = $props();

  let items = $state<Comment[]>([]);
  let next = $state('');
  let count = $state('');
  let sort = $state<SortOption[]>([]);
  let loading = $state(false);
  let error = $state('');
  let started = $state(false);
  let run = 0;
  // Replies per comment id.
  const replies = $state<Record<string, { open: boolean; items: Comment[]; next: string; loading: boolean; error: string }>>({});

  async function load(tok: string, append: boolean) {
    const mine = ++run;
    loading = true;
    error = '';
    try {
      const page = await api.comments(tok);
      if (mine !== run) return;
      items = append ? [...items, ...page.items.filter((c) => !items.some((x) => x.id === c.id))] : page.items;
      next = page.continuation && page.continuation !== tok ? page.continuation : '';
      if (page.count) count = page.count;
      if (page.sort?.length) sort = page.sort;
    } catch (e) {
      if (mine === run) error = (e as Error).message;
    } finally {
      if (mine === run) loading = false;
    }
  }

  // A new video resets everything; loading waits until the section scrolls into view.
  $effect(() => {
    void token;
    run++;
    items = [];
    next = count = error = '';
    sort = [];
    started = loading = false;
    untrack(() => {
      for (const k of Object.keys(replies)) delete replies[k];
    });
  });

  async function toggleReplies(c: Comment) {
    const r = (replies[c.id] ??= { open: false, items: [], next: c.repliesToken || '', loading: false, error: '' });
    r.open = !r.open;
    if (r.open && !r.items.length) await moreReplies(c.id);
  }
  async function moreReplies(id: string) {
    const r = replies[id];
    if (!r || r.loading || !r.next) return;
    r.loading = true;
    r.error = '';
    try {
      const page = await api.comments(r.next);
      r.items.push(...page.items.filter((c) => !r.items.some((x) => x.id === c.id)));
      r.next = page.continuation && page.continuation !== r.next ? page.continuation : '';
    } catch (e) {
      r.error = (e as Error).message;
    } finally {
      r.loading = false;
    }
  }
</script>

{#snippet comment(c: Comment, small: boolean)}
  <article class="comment" class:small>
    <a href={c.channelId ? href.channel(c.channelId) : undefined} data-nav tabindex="-1" aria-hidden="true"><Avatar id={c.channelId || c.author} title={c.author} size={small ? 26 : 40} /></a>
    <div class="cbody">
      {#if c.pinned}<p class="cpin"><Icon name="pin" size={13} /> Pinned{owner ? ` by ${owner}` : ''}</p>{/if}
      <p class="chead">
        {#if c.channelId}<a class="cname" class:creator={c.creator} href={href.channel(c.channelId)} data-nav>{c.author}</a>
        {:else}<b class="cname">{c.author}</b>{/if}
        {#if c.verified}<span class="vmark"><Icon name="verified" size={12} /><span class="sr-only">Verified</span></span>{/if}
        <span class="cmeta">{c.time}</span>
      </p>
      <p class="ctext"><RichText text={c.text} /></p>
      <p class="cfoot">
        {#if c.likes}<span class="clikes"><Icon name="like" size={15} /> {c.likes}</span>{/if}
        {#if c.hearted}<span class="cheart" title="Loved by the creator"><Icon name="heart" size={14} /></span>{/if}
      </p>
      {#if !small && c.repliesToken}
        {@const r = replies[c.id]}
        <button class="btn link" type="button" aria-expanded={!!r?.open} onclick={() => toggleReplies(c)}>
          <Icon name={r?.open ? 'up' : 'down'} size={16} /> {c.replies || ''} {c.replies === '1' ? 'reply' : 'replies'}
        </button>
        {#if r?.open}
          <div class="replies">
            {#each r.items as rc (rc.id)}{@render comment(rc, true)}{/each}
            {#if r.loading}<p class="cmeta">Loading replies…</p>{/if}
            {#if r.error}<p class="cmeta err">{r.error}</p>{/if}
            {#if r.next && !r.loading}<button class="btn link" type="button" onclick={() => moreReplies(c.id)}>Show more replies</button>{/if}
          </div>
        {/if}
      {/if}
    </div>
  </article>
{/snippet}

<section class="comments" aria-label="Comments">
  <div class="chdr">
    <h2>{count ? `${count} Comments` : 'Comments'}</h2>
    {#if sort.length > 1}
      <label class="csort"><Icon name="filter" size={18} /> <span class="sr-only">Sort comments</span>
        <select onchange={(e) => load(e.currentTarget.value, false)}>
          {#each sort as s}<option value={s.token} selected={s.selected}>{s.title}</option>{/each}
        </select>
      </label>
    {/if}
  </div>
  <p class="cnote">Comments are read-only here: there is no account to post with.</p>
  {#if !started}
    <Sentinel onreach={() => ((started = true), load(token, false))} />
  {/if}
  {#each items as c (c.id)}{@render comment(c, false)}{/each}
  {#if loading}<p class="cmeta">Loading comments…</p>{/if}
  {#if error}
    <div class="msg err"><p>{error}</p><button class="btn" type="button" onclick={() => load(next || token, !!next)}>Try again</button></div>
  {:else if started && !loading && !items.length}
    <p class="cmeta">No comments to show.</p>
  {:else if next && !loading}
    <Sentinel onreach={() => load(next, true)} />
  {/if}
</section>
