<script lang="ts">
  // Terminal look: the status line along the bottom, as an editor or a terminal
  // multiplexer draws one. It repeats what the page already says, so it is hidden
  // from assistive technology.
  import { route } from '../lib/router.svelte';
  import { player } from '../player/player.svelte';
  import { fmtTime } from '../lib/api.svelte';

  let insert = $state(false); // a text field has the focus
  $effect(() => {
    const check = () => {
      const el = document.activeElement as HTMLInputElement | null;
      insert = !!el && (el.tagName === 'TEXTAREA' || (el.tagName === 'INPUT' && !['range', 'checkbox', 'radio', 'button', 'submit'].includes(el.type)));
    };
    const later = () => setTimeout(check);
    addEventListener('focusin', check);
    addEventListener('focusout', later);
    return () => (removeEventListener('focusin', check), removeEventListener('focusout', later));
  });
  const path = $derived((void [route.name, route.v, route.q, route.channel, route.list, route.feed, route.chip, route.filter], decodeURIComponent(location.pathname + location.search)));
</script>

<footer class="tline" aria-hidden="true">
  <span class="tl-mode" class:ins={insert}>{insert ? 'INSERT' : 'NORMAL'}</span>
  <span class="tl-path">~{path}</span>
  <span class="tl-sp"></span>
  {#if player.id}
    <span class="tl-now">{player.state === 'playing' ? '>' : '||'} {player.video?.title || player.id}</span>
    <span class="tl-seg">{fmtTime(player.time)}/{fmtTime(player.duration)}</span>
    <span class="tl-seg">vol {player.muted ? 'off' : player.volume + '%'}</span>
  {/if}
  <span class="tl-seg tl-help">? keys</span>
</footer>
