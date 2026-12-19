<script lang="ts">
  import { avatarArt } from '../lib/art';
  let { id = '', title = '', size = 36 }: { id?: string; title?: string; size?: number } = $props();
  const a = $derived(avatarArt(id, title));
</script>

<span class="av" style:--h={a.hue} style:width="{size}px" style:height="{size}px" style:font-size="{Math.round(size * 0.42)}px" aria-hidden="true">{a.letter}</span>
