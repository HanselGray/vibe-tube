<script lang="ts">
  // Calls onreach when it scrolls near the viewport: the trigger for endless lists.
  let { onreach, active = true }: { onreach: () => void; active?: boolean } = $props();
  let el = $state<HTMLDivElement>();
  $effect(() => {
    if (!el || !active) return;
    const io = new IntersectionObserver((es) => es.some((e) => e.isIntersecting) && onreach(), { rootMargin: '600px 0px' });
    io.observe(el);
    return () => io.disconnect();
  });
</script>

<div bind:this={el} class="sentinel" aria-hidden="true"></div>
