<script lang="ts">
  let { size = 32, cls = '' }: { size?: number; cls?: string } = $props();
</script>

<svg class="mark {cls}" width={size} height={size} viewBox="0 0 32 32" aria-hidden="true" focusable="false">
  <path class="mark-body" d="M14.3 3.6a2.6 2.6 0 0 1 3.4 0l10.4 9.1a3 3 0 0 1 1 2.3V25a4 4 0 0 1-4 4H7a4 4 0 0 1-4-4V15a3 3 0 0 1 1-2.3Z" />
  <path class="mark-play" d="M13 13.5v9a1 1 0 0 0 1.5.87l7.2-4.5a1 1 0 0 0 0-1.74l-7.2-4.5A1 1 0 0 0 13 13.5Z" />
</svg>
