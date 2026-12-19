<script lang="ts">
  // The one player. Docked in the watch page's grid, or fixed in the corner as a
  // miniplayer. It never moves in the DOM, so the video keeps playing across pages.
  import { untrack } from 'svelte';
  import { api, fmtTime } from '../lib/api.svelte';
  import { route, href } from '../lib/router.svelte';
  import { lib, toast, set, art } from '../lib/store.svelte';
  import {
    player, setBackend, report, describe, close, expand, togglePlay, playNext, playPrevious, nextVideo, cancelCountdown, tickCountdown, seek, toggleMute,
    setVolume, volumeBy, seekBy, setRate, toggleCaptions, toggleTheater, toggleMini, RATES, chapters, menus, closeMenus, sleep, setSleep,
    type Backend
  } from './player.svelte';
  import { closeFloat, toggleFloat, redress, type FloatKind } from './pip.svelte';
  import { attachKeys } from '../lib/keys';
  import { copyText } from '../lib/ui.svelte';
  import Icon from '../components/Icon.svelte';

  // The page mounts this with no props. The floating window mounts its own copy with
  // its window, so listeners and timers go to the document the player is really in.
  let { win = window, floating = '' }: { win?: Window; floating?: '' | FloatKind } = $props();

  const EMBED_ORIGIN = 'https://www.youtube-nocookie.com';
  // 101/150: the uploader disabled embedding; 152/153: the embed was refused.
  const EMBED_BLOCKED = new Set([101, 150, 152, 153]);
  const STATES: Record<number, typeof player.state> = { [-1]: 'loading', 0: 'ended', 1: 'playing', 2: 'paused', 3: 'loading', 5: 'paused' };

  let host = $state<HTMLDivElement>();
  let iframe = $state<HTMLIFrameElement>();
  let video = $state<HTMLVideoElement>();
  let fallback = $state(false); // the embed refused this video: play it through /stream
  let error = $state('');
  let frameKey = $state(0); // bump to rebuild the iframe / video element
  let frameSrc = $state(''); // src of the current iframe: set once per frame, never per video
  let streamId = $state('');
  let ready = false; // the embed answered: commands can be sent
  let loadedId = ''; // the video the current frame is showing
  let seenLoad = -1;
  let nudgedFor = -1;
  let pinger: number | undefined;
  let autoStart = $state(true);
  // The browser refused to start playback on its own (a new floating window needs one click).
  let needsClick = $state(false);

  // Why /stream could not play this video. The embed takes over, the mirror image of
  // `fallback`. Most videos end up here: YouTube now offers them only as separate
  // picture and sound files, or stops the download after the first minute.
  let streamFailed = $state('');
  // Both ways to play failed. Nothing in the app can open youtube.com, so the message offers the link to copy.
  const NEITHER = 'This video cannot be played here. Its owner turned off embedding on other sites, and YouTube does not offer it as a single file for the local stream.';
  let errorDetail = $state('');
  const useStream = $derived((route.mode === 'stream' && !streamFailed) || fallback);
  const docked = $derived(!floating && route.name === 'watch' && route.v === player.id);
  const audio = $derived(lib.settings.audio);
  const next = $derived(player.countdown ? nextVideo() : null);
  // With autoplay off, a finished video offers the next one, where YouTube shows its end screen.
  const after = $derived(player.state === 'ended' && !player.countdown ? nextVideo() : null);

  function send(func: string, ...args: unknown[]) {
    iframe?.contentWindow?.postMessage(JSON.stringify({ event: 'command', func, args, id: 1, channel: 'widget' }), EMBED_ORIGIN);
  }

  const embed: Backend = {
    play: () => send('playVideo'),
    pause: () => send('pauseVideo'),
    seek: (t) => send('seekTo', t, true),
    setVolume: (v, muted) => (send('setVolume', v), send(muted ? 'mute' : 'unMute')),
    setRate: (r) => send('setPlaybackRate', r),
    setCaptions: (on) => (on ? (send('loadModule', 'captions'), send('setOption', 'captions', 'track', { languageCode: 'en' })) : send('unloadModule', 'captions'))
  };
  const native: Backend = {
    play: () => void video?.play().catch(() => {}),
    pause: () => video?.pause(),
    seek: (t) => video && (video.currentTime = t),
    setVolume: (v, muted) => video && ((video.volume = v / 100), (video.muted = muted)),
    setRate: (r) => video && (video.playbackRate = r),
    setCaptions: () => toast('Subtitles are only available in the embedded player.')
  };

  // Start or switch videos whenever the player is told to load something.
  $effect(() => {
    const key = player.loadKey, id = player.id, stream = useStream;
    untrack(() => {
      if (!id) {
        win.clearInterval(pinger);
        setBackend(null);
        loadedId = streamId = frameSrc = '';
        ready = false;
        fallback = false;
        streamFailed = '';
        error = '';
        return;
      }
      if (key === seenLoad && loadedId === id && (stream ? streamId === id : !!frameSrc)) return;
      const switched = loadedId !== id;
      seenLoad = key;
      loadedId = id;
      error = '';
      if (switched && streamFailed) {
        streamFailed = ''; // a new video gets a fresh chance with the stream
        if (route.mode === 'stream') return; // the effect re-runs with useStream true
      }
      if (switched && fallback && route.mode !== 'stream') {
        fallback = false; // a new video gets a fresh chance with the embed
        return; // the effect re-runs with useStream false
      }
      setBackend(stream ? native : embed);
      autoStart = !player.holdPaused;
      player.holdPaused = false;
      if (!autoStart) nudgedFor = key;
      if (stream) {
        streamId = id;
        frameSrc = '';
        ready = false;
        frameKey++;
      } else if (ready && iframe && frameSrc) {
        // Same iframe, new video: much faster than reloading the embed.
        send('loadVideoById', { videoId: id, startSeconds: player.startAt });
      } else {
        streamId = '';
        const p = new URLSearchParams({ autoplay: autoStart ? '1' : '0', playsinline: '1', rel: '0', enablejsapi: '1', origin: location.origin });
        // The control bar is ours, so the embed shows none and takes no keys.
        for (const k of ['controls', 'disablekb', 'fs']) p.set(k, '0');
        p.set('iv_load_policy', '3');
        if (player.startAt > 0) p.set('start', String(Math.floor(player.startAt)));
        frameSrc = `${EMBED_ORIGIN}/embed/${encodeURIComponent(id)}?${p}`;
        frameKey++;
      }
    });
  });

  // The embed talks through postMessage (no IFrame API script is loaded).
  $effect(() => {
    const onMsg = (e: MessageEvent) => {
      if (e.origin !== EMBED_ORIGIN || e.source !== iframe?.contentWindow) return;
      let d: { event?: string; info?: unknown };
      try {
        d = typeof e.data === 'string' ? JSON.parse(e.data) : e.data;
      } catch {
        return;
      }
      if (!ready) {
        ready = true;
        win.clearInterval(pinger);
        embed.setVolume(lib.settings.volume, lib.settings.muted);
        if (lib.settings.rate !== 1) embed.setRate(lib.settings.rate);
        // Subtitles stay on from one video to the next, but a new frame starts without them.
        if (player.captions) embed.setCaptions(true);
      }
      if (d?.event === 'onError') {
        const code = Number(d.info);
        if (EMBED_BLOCKED.has(code) && streamFailed) (error = NEITHER), (errorDetail = streamFailed);
        else if (EMBED_BLOCKED.has(code)) fallback = true;
        else error = code === 100 ? 'This video is unavailable.' : `The embedded player reported error ${code}.`;
        return;
      }
      const info = (d?.event === 'onStateChange' ? { playerState: d.info } : d?.info) as Record<string, unknown> | null;
      if (!info || typeof info !== 'object') return;
      // The embed sometimes sits in "unstarted" or "cued" instead of autoplaying
      // (seen with a start time). Ask it to play once per load.
      if ((info.playerState === -1 || info.playerState === 5) && nudgedFor !== seenLoad) {
        nudgedFor = seenLoad;
        setTimeout(() => player.state !== 'playing' && player.state !== 'paused' && send('playVideo'), 700);
        setTimeout(() => player.state !== 'playing' && player.state !== 'paused' && !error && (needsClick = true), 1800);
      }
      const up: Parameters<typeof report>[0] = {};
      if (typeof info.currentTime === 'number') up.time = info.currentTime;
      if (typeof info.duration === 'number' && info.duration > 0) up.duration = info.duration;
      if (typeof info.playerState === 'number' && info.playerState in STATES) up.state = STATES[info.playerState];
      if (typeof info.volume === 'number') up.volume = info.volume;
      if (typeof info.muted === 'boolean') up.muted = info.muted;
      if (typeof info.playbackRate === 'number') up.rate = info.playbackRate;
      if (typeof info.videoLoadedFraction === 'number') loaded = info.videoLoadedFraction;
      report(up);
      const vd = info.videoData as { video_id?: string; title?: string; author?: string } | undefined;
      if (vd?.video_id === player.id && vd.title) describe({ id: player.id, title: vd.title, author: vd.author });
    };
    // The embed answers the window whose script knocked. That is always the page's
    // (this code runs there), even when the iframe sits in the floating window.
    addEventListener('message', onMsg);
    return () => removeEventListener('message', onMsg);
  });

  function onFrameLoad() {
    // The embed's script may not be listening yet when the frame fires "load": keep knocking.
    let tries = 0;
    win.clearInterval(pinger);
    const knock = () => {
      if (ready || ++tries > 240) return win.clearInterval(pinger);
      iframe?.contentWindow?.postMessage(JSON.stringify({ event: 'listening', id: 1, channel: 'widget' }), EMBED_ORIGIN);
    };
    knock();
    pinger = win.setInterval(knock, 250);
  }

  // Keyboard shortcuts only reach this page while it has focus. A click inside the
  // embed moves focus into it, so hand focus back (but leave Tab navigation alone).
  let lastTab = 0;
  $effect(() => {
    const doc = win.document;
    const onKey = (e: KeyboardEvent) => e.key === 'Tab' && (lastTab = Date.now());
    const onBlur = () => {
      if (Date.now() - lastTab < 300) return;
      win.setTimeout(() => {
        if (doc.activeElement === iframe) {
          iframe?.blur();
          win.focus();
        }
      }, 0);
    };
    const onFs = () => (player.fullscreen = !!host && doc.fullscreenElement === host);
    win.addEventListener('keydown', onKey, true);
    win.addEventListener('blur', onBlur);
    doc.addEventListener('fullscreenchange', onFs);
    return () => {
      win.removeEventListener('keydown', onKey, true);
      win.removeEventListener('blur', onBlur);
      doc.removeEventListener('fullscreenchange', onFs);
    };
  });

  export function toggleFullscreen() {
    if (!host || !player.id) return;
    const doc = host.ownerDocument;
    if (doc.fullscreenElement) doc.exitFullscreen();
    else host.requestFullscreen?.().catch(() => {});
  }

  // ---- the floating window
  $effect(() => {
    if (!floating) return;
    const stopKeys = attachKeys(win);
    // The page behind may be a hidden tab with slow timers; this window's are not.
    const t = win.setInterval(tickCountdown, 500);
    return () => (stopKeys(), win.clearInterval(t));
  });
  $effect(() => {
    void [lib.settings.theme, lib.settings.skin, player.video?.title];
    if (floating) redress();
  });
  $effect(() => {
    if (floating && !player.id) closeFloat();
  });
  $effect(() => {
    if (player.state === 'playing') needsClick = false;
  });

  // ---- our own controls. They sit inside the frame and hide while the video plays untouched.
  let active = $state(true);
  let playerEl = $state<HTMLDivElement>();
  let loaded = $state(0); // how much of the video is buffered, 0 to 1
  // A change of video or of the player's place (docked, miniplayer, full screen) closes the menus.
  $effect(() => {
    void [docked, player.id, player.fullscreen];
    untrack(closeMenus);
  });
  $effect(() => {
    void player.id;
    loaded = 0;
  });
  // A press anywhere outside an open menu closes it. A press on the picture only closes
  // it: that click must not also pause the video.
  let swallowClick = false;
  $effect(() => {
    if (!menus.gear && !menus.ctx) return;
    const doc = win.document;
    const onDown = (e: PointerEvent) => {
      const t = e.target as Element | null;
      if (t?.closest?.('.pc-menu, .pc-gear')) return;
      swallowClick = !!t?.closest?.('.pcover');
      closeMenus();
    };
    doc.addEventListener('pointerdown', onDown, true);
    return () => doc.removeEventListener('pointerdown', onDown, true);
  });
  // An open menu takes the focus, so the arrow keys and Escape work in it.
  $effect(() => {
    void [menus.gear, menus.ctx];
    if (menus.gear || menus.ctx) queueMicrotask(() => playerEl?.querySelector<HTMLElement>('.pc-menu button')?.focus({ preventScroll: true }));
  });
  function menuKeys(e: KeyboardEvent) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    const items = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>('button')];
    const i = items.indexOf(win.document.activeElement as HTMLElement);
    e.preventDefault();
    e.stopPropagation();
    items[(i + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length]?.focus();
  }
  // Right click: our menu. A second right click closes it and gets the browser's own.
  function onContext(e: MouseEvent) {
    if (menus.ctx || error || player.countdown || !playerEl) return closeMenus();
    e.preventDefault();
    const r = playerEl.getBoundingClientRect();
    menus.gear = '';
    menus.ctx = { x: e.clientX - r.left, y: e.clientY - r.top };
  }
  const ytLink = (at = 0) => `https://youtu.be/${encodeURIComponent(player.id)}${at >= 1 ? `?t=${Math.floor(at)}` : ''}`;
  const attr = (s: string) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
  const embedCode = () => `<iframe width="560" height="315" src="${EMBED_ORIGIN}/embed/${encodeURIComponent(player.id)}" title="${attr(player.video?.title || 'Video')}" frameborder="0" allow="autoplay; encrypted-media; picture-in-picture" referrerpolicy="strict-origin-when-cross-origin" allowfullscreen></iframe>`;
  const pick = (fn: () => unknown) => () => (closeMenus(), void fn());
  const rateName = (r: number) => (r === 1 ? 'Normal' : r + 'x');
  const SLEEPS = [10, 15, 20, 30, 45, 60];
  const sleepName = () => (sleep.end ? 'End of video' : sleep.at ? `${Math.max(1, Math.ceil((sleep.at - Date.now()) / 60_000))} min` : 'Off');
  const chapterNow = $derived.by(() => {
    let title = '';
    for (const c of chapters.list) if (c.t <= shownTime) title = c.title;
    return title;
  });
  // The wheel over the volume control changes the volume. Svelte's own wheel handler
  // is passive and could not stop the page from scrolling.
  function wheelVolume(node: HTMLElement) {
    const onWheel = (e: WheelEvent) => (e.preventDefault(), volumeBy(e.deltaY < 0 ? 5 : -5));
    node.addEventListener('wheel', onWheel, { passive: false });
    return { destroy: () => node.removeEventListener('wheel', onWheel) };
  }
  // A double tap on the left or right third seeks ten seconds, like YouTube on a phone.
  let lastDown = { touch: false, x: 0.5 };
  function onDouble() {
    if (lastDown.touch && lastDown.x < 0.35) return seekBy(-10);
    if (lastDown.touch && lastDown.x > 0.65) return seekBy(10);
    if (fsBtn) toggleFullscreen();
  }
  let quietTimer: number | undefined;
  function wake() {
    active = true;
    win.clearTimeout(quietTimer);
    quietTimer = win.setTimeout(() => (active = false), 2600);
  }
  const quiet = $derived(player.state === 'playing' && !active && !menus.gear && !menus.ctx && !audio);
  let touchWake = false; // a first tap on a hidden bar only shows it
  const fsBtn = $derived(docked || player.fullscreen);
  let scrub = $state<number | null>(null); // the position under the thumb while dragging
  const shownTime = $derived(scrub ?? player.time);
  const pct = $derived(player.duration ? Math.min(100, (shownTime / player.duration) * 100) : 0);
  const buf = $derived(Math.max(pct, Math.min(100, loaded * 100)));
  // The time under the pointer on the seek bar, with the chapter it falls in.
  let tip = $state<{ x: number; t: number; chapter: string } | null>(null);
  function tipMove(e: PointerEvent) {
    if (!player.duration || e.pointerType === 'touch') return;
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const pad = 11.5; // the bar's side margin plus half the thumb
    const t = Math.max(0, Math.min(1, (e.clientX - r.left - pad) / (r.width - 2 * pad))) * player.duration;
    let chapter = '';
    for (const c of chapters.list) if (c.t <= t) chapter = c.title;
    tip = { x: Math.max(28, Math.min(r.width - 28, e.clientX - r.left)), t, chapter };
  }
  let remaining = $state(false); // the clock counts down instead of up
  const ended = $derived(player.state === 'ended');
  function toggleAudio() {
    set('audio', !audio);
  }

  // ---- <video> backend events
  function onMeta() {
    if (!video) return;
    video.volume = lib.settings.volume / 100;
    video.muted = lib.settings.muted;
    video.playbackRate = lib.settings.rate;
    if (player.startAt > 0) video.currentTime = player.startAt;
    report({ duration: video.duration });
    if (autoStart) video.play().catch(() => (needsClick = true));
  }
  const vstate = (state: typeof player.state) => () => report({ state, time: video?.currentTime ?? 0 });
  async function onVideoError() {
    const id = player.id;
    let why: string;
    try {
      await api.resolve(id);
      why = 'The stream was interrupted or is in a format this browser cannot play.';
    } catch (e) {
      why = (e as Error).message;
    }
    if (id !== player.id || !streamId) return;
    if (fallback) {
      // The embed was refused first, so there is nothing left to try.
      error = NEITHER;
      errorDetail = why;
    } else {
      player.startAt = player.time;
      streamFailed = why;
    }
  }

  function retry() {
    error = errorDetail = '';
    streamFailed = '';
    fallback = false;
    ready = false;
    loadedId = '';
    player.startAt = player.time;
    player.loadKey++;
  }

  // Fading feedback for keyboard actions.
  let bezelShown = $state(false);
  let bezelTimer: ReturnType<typeof setTimeout>;
  $effect(() => {
    if (!player.bezelKey) return;
    bezelShown = true;
    clearTimeout(bezelTimer);
    bezelTimer = setTimeout(() => (bezelShown = false), floating ? 1400 : 700);
  });
</script>

{#if player.id}
  <div class="phost" class:docked class:mini={!docked && !floating} class:float={!!floating} class:audio class:idle={player.state !== 'playing'} class:blocked={needsClick && player.state !== 'playing' && !error}
    class:theater={docked && lib.settings.theater} class:quiet bind:this={host} onpointermove={wake} onpointerdown={wake} onpointerleave={() => (active = false)} onfocusin={wake} role="group" aria-label="Video player">
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="player" bind:this={playerEl} oncontextmenu={onContext}>
      {#key frameKey}
        {#if streamId}
          <!-- svelte-ignore a11y_media_has_caption -->
          <video bind:this={video} src={`${location.origin}/stream/${encodeURIComponent(streamId)}`} autoplay={autoStart} playsinline preload="auto" tabindex="-1"
            onloadedmetadata={onMeta} onplaying={vstate('playing')} onpause={vstate('paused')} onwaiting={vstate('loading')} onended={vstate('ended')}
            ontimeupdate={() => report({ time: video?.currentTime ?? 0 })}
            onvolumechange={() => video && report({ volume: Math.round(video.volume * 100), muted: video.muted })}
            onratechange={() => video && report({ rate: video.playbackRate })}
            onprogress={() => video && video.duration && video.buffered.length && (loaded = video.buffered.end(video.buffered.length - 1) / video.duration)}
            onerror={onVideoError}></video>
        {:else if frameSrc}
          <iframe bind:this={iframe} src={frameSrc} title="Video player" onload={onFrameLoad} inert
            allow="autoplay; encrypted-media; fullscreen" allowfullscreen
            sandbox="allow-scripts allow-same-origin allow-presentation"
            referrerpolicy="strict-origin-when-cross-origin"></iframe>
        {/if}
      {/key}

      <button class="pcover" type="button" onpointerdown={(e) => ((touchWake = quiet && e.pointerType === 'touch'), (lastDown = { touch: e.pointerType === 'touch', x: e.offsetX / (e.currentTarget.clientWidth || 1) }))}
        onclick={() => (touchWake ? (touchWake = false) : swallowClick ? (swallowClick = false) : togglePlay())} ondblclick={onDouble} aria-label={player.state === 'playing' ? 'Pause' : 'Play'}>
        {#if audio}
          {@html art(player.id, player.video?.title || '')}
          <span class="pc-meta">
            <span class="pc-tag"><span class="eq" aria-hidden="true"><i></i><i></i><i></i></span> Sound only</span>
            <b>{player.video?.title || 'Playing'}</b>
            {#if player.video?.author}<span>{player.video.author}</span>{/if}
          </span>
        {/if}
        {#if needsClick && player.state !== 'playing' && !error}
          <span class="pc-start"><span class="pc-big"><Icon name="play" size={30} /></span><b>Click to play</b></span>
        {:else if ended && !player.countdown && !error}
          <span class="pc-big"><Icon name="replay" size={30} /></span>
        {:else if player.state === 'loading' && (streamId || audio) && !error}
          <span class="pc-spin" aria-hidden="true"></span>
        {/if}
        {#if player.pulse && !ended && !error}
          {#key player.pulseKey}<span class="pc-pulse" aria-hidden="true"><Icon name={player.pulse} size={30} /></span>{/key}
        {/if}
      </button>
      {#if player.fullscreen}
        <div class="pc-title"><b>{player.video?.title || ''}</b>{#if player.video?.author}<span>{player.video.author}</span>{/if}</div>
      {/if}
      {#if menus.stats}
        <div class="pc-stats">
          <button type="button" onclick={() => (menus.stats = false)} aria-label="Close the statistics">[X]</button>
          <dl>
            <dt>Video ID</dt><dd>{player.id}</dd>
            <dt>Player</dt><dd>{streamId ? 'local stream (/stream)' : 'embed (youtube-nocookie.com)'}</dd>
            <dt>Viewport</dt><dd>{void player.time, playerEl?.clientWidth}x{playerEl?.clientHeight} @ {win.devicePixelRatio}</dd>
            <dt>State</dt><dd>{player.state}, {player.rate}x</dd>
            <dt>Position</dt><dd>{player.time.toFixed(1)} / {player.duration.toFixed(1)} s</dd>
            <dt>Buffered</dt><dd>{Math.round(loaded * 100)}%</dd>
            <dt>Volume</dt><dd>{player.volume}%{player.muted ? ' (muted)' : ''}</dd>
            <dt>Chapters</dt><dd>{chapters.list.length}</dd>
          </dl>
        </div>
      {/if}
      {#if menus.ctx}
        <div class="pc-menu pc-ctx" role="menu" aria-label="Video menu" tabindex="-1" style:left="min({menus.ctx.x}px, calc(100% - 262px))" style:top="min({menus.ctx.y}px, calc(100% - {floating ? 232 : 268}px))" onkeydown={menuKeys}>
          <button type="button" role="menuitemcheckbox" aria-checked={player.loop} onclick={pick(() => (player.loop = !player.loop))}><Icon name="repeat" size={18} /> Loop {#if player.loop}<span class="pc-state"><Icon name="check" size={16} /></span>{/if}</button>
          <button type="button" role="menuitem" onclick={pick(() => copyText(ytLink(), 'Video link copied'))}><Icon name="link" size={18} /> Copy video URL</button>
          <button type="button" role="menuitem" onclick={pick(() => copyText(ytLink(player.time), 'Video link copied'))}><Icon name="clock" size={18} /> Copy video URL at current time</button>
          <button type="button" role="menuitem" onclick={pick(() => copyText(embedCode(), 'Embed code copied'))}><Icon name="share" size={18} /> Copy embed code</button>
          {#if !floating}<button type="button" role="menuitem" onclick={pick(toggleFloat)}><Icon name="pip" size={18} /> Picture in picture</button>{/if}
          <button type="button" role="menuitem" onclick={pick(() => (menus.stats = !menus.stats))}><Icon name="sheet" size={18} /> Stats for nerds</button>
        </div>
      {/if}
      {#if menus.gear}
        <div class="pc-menu pc-gearmenu" role="menu" aria-label="Playback settings" tabindex="-1" onkeydown={menuKeys}>
          {#if menus.gear === 'main'}
            {#if !streamId}
              <button type="button" role="menuitemcheckbox" aria-checked={player.captions} onclick={toggleCaptions}><Icon name="cc" size={18} /> Subtitles <span class="pc-state">{player.captions ? 'On' : 'Off'}</span></button>
            {/if}
            <button type="button" role="menuitem" onclick={() => (menus.gear = 'sleep')}><Icon name="moon" size={18} /> Sleep timer <span class="pc-state">{void player.time, sleepName()} <Icon name="right" size={14} /></span></button>
            <button type="button" role="menuitem" onclick={() => (menus.gear = 'speed')}><Icon name="speed" size={18} /> Playback speed <span class="pc-state">{rateName(player.rate)} <Icon name="right" size={14} /></span></button>
            <button type="button" role="menuitemcheckbox" aria-checked={player.loop} onclick={() => (player.loop = !player.loop)}><Icon name="repeat" size={18} /> Loop <span class="pc-state">{player.loop ? 'On' : 'Off'}</span></button>
            <button type="button" role="menuitemcheckbox" aria-checked={audio} onclick={toggleAudio}><Icon name="music" size={18} /> Sound only <span class="pc-state">{audio ? 'On' : 'Off'}</span></button>
          {:else if menus.gear === 'speed'}
            <button class="pc-back" type="button" onclick={() => (menus.gear = 'main')}><Icon name="left" size={16} /> Playback speed</button>
            {#each RATES as r}
              <button type="button" role="menuitemradio" aria-checked={player.rate === r} onclick={() => (setRate(r), (menus.gear = 'main'))}><span class="pc-tick">{#if player.rate === r}<Icon name="check" size={16} />{/if}</span> {rateName(r)}</button>
            {/each}
          {:else}
            <button class="pc-back" type="button" onclick={() => (menus.gear = 'main')}><Icon name="left" size={16} /> Sleep timer</button>
            <button type="button" role="menuitemradio" aria-checked={!sleep.at && !sleep.end} onclick={() => (setSleep(0), (menus.gear = 'main'))}><span class="pc-tick">{#if !sleep.at && !sleep.end}<Icon name="check" size={16} />{/if}</span> Off</button>
            {#each SLEEPS as m}
              <button type="button" role="menuitemradio" aria-checked={false} onclick={() => (setSleep(m), (menus.gear = 'main'))}><span class="pc-tick"></span> {m} minutes</button>
            {/each}
            <button type="button" role="menuitemradio" aria-checked={sleep.end} onclick={() => (setSleep('end'), (menus.gear = 'main'))}><span class="pc-tick">{#if sleep.end}<Icon name="check" size={16} />{/if}</span> End of video</button>
          {/if}
        </div>
      {/if}
      <div class="pctl">
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="pc-bar" onpointermove={tipMove} onpointerleave={() => (tip = null)}>
          {#if tip}<span class="pc-tip" style:left="{tip.x}px" aria-hidden="true">{#if tip.chapter}<b>{tip.chapter}</b>{/if}{fmtTime(tip.t)}</span>{/if}
          <!-- A mouse drag must not leave the focus on the slider: the arrow keys would then move it by one second. -->
          {#if player.duration}
            {#each chapters.list as c}{#if c.t > 0 && c.t < player.duration}<i class="pc-chap" style:--at={c.t / player.duration}></i>{/if}{/each}
          {/if}
          <input class="pc-seek pc-main" type="range" min="0" max={Math.max(1, Math.floor(player.duration))} step="1" value={Math.floor(shownTime)} style:--p="{pct}%" style:--b="{buf}%"
            aria-label="Seek" aria-valuetext="{fmtTime(shownTime)} of {fmtTime(player.duration)}" disabled={!player.duration}
            oninput={(e) => (scrub = +e.currentTarget.value)} onchange={(e) => (seek(+e.currentTarget.value), (scrub = null))} onpointerup={(e) => e.currentTarget.blur()} />
        </div>
        <div class="pc-row">
          <button class="ibtn" type="button" onclick={playPrevious} aria-label="Previous" data-tip="Previous (Shift+P)"><Icon name="prev" size={18} /></button>
          <button class="ibtn" type="button" onclick={togglePlay} aria-label={player.state === 'playing' ? 'Pause' : ended ? 'Replay' : 'Play'} data-tip={player.state === 'playing' ? 'Pause (k)' : ended ? 'Replay (k)' : 'Play (k)'}>
            <Icon name={player.state === 'playing' ? 'pause' : ended ? 'replay' : 'play'} size={20} />
          </button>
          <button class="ibtn" type="button" onclick={playNext} aria-label="Next" data-tip="Next (Shift+N)"><Icon name="next" size={18} /></button>
          <span class="pc-volgrp" use:wheelVolume>
          <button class="ibtn" type="button" onclick={toggleMute} aria-label={player.muted ? 'Unmute' : 'Mute'} data-tip={player.muted ? 'Unmute (m)' : 'Mute (m)'}><Icon name={player.muted ? 'mute' : 'volume'} size={18} /></button>
          <input class="pc-seek pc-vol" type="range" min="0" max="100" step="5" value={player.muted ? 0 : player.volume} style:--p="{player.muted ? 0 : player.volume}%"
            aria-label="Volume" oninput={(e) => setVolume(+e.currentTarget.value, +e.currentTarget.value === 0)} onpointerup={(e) => e.currentTarget.blur()} />
          </span>
          <button class="pc-time" type="button" onclick={() => (remaining = !remaining)} title={remaining ? 'Show the time played' : 'Show the time left'} aria-label="{fmtTime(shownTime)} of {fmtTime(player.duration)}">{remaining && player.duration ? '-' + fmtTime(player.duration - shownTime) : fmtTime(shownTime)}{player.duration ? ` / ${fmtTime(player.duration)}` : ''}</button>
          {#if chapterNow}<span class="pc-chapter" title={chapterNow}>{chapterNow}</span>{/if}
          <span class="pc-sp"></span>
          {#if !streamId}
            <button class="ibtn pc-extra" class:on={player.captions} type="button" onclick={toggleCaptions} aria-pressed={player.captions} aria-label="Subtitles" data-tip="Subtitles (c)"><Icon name="cc" size={18} /></button>
          {/if}
          <button class="ibtn pc-gear pc-extra" class:on={!!menus.gear} class:pc-dot={!!sleep.at || sleep.end} type="button" onclick={() => ((menus.ctx = null), (menus.gear = menus.gear ? '' : 'main'))} aria-haspopup="menu" aria-expanded={!!menus.gear} aria-label="Settings" data-tip={menus.gear ? undefined : 'Settings'}><Icon name="gear" size={18} /></button>
          <button class="ibtn pc-extra" class:on={audio} type="button" onclick={toggleAudio} aria-pressed={audio} aria-label="Sound only" data-tip="Sound only (a)"><Icon name="music" size={18} /></button>
          {#if floating}
            <button class="ibtn" type="button" onclick={closeFloat} aria-label="Back to the tab" data-tip="Back to the tab (p)"><Icon name="expand" size={18} /></button>
          {:else}
            {#if !player.fullscreen}
              <button class="ibtn" type="button" onclick={toggleFloat} aria-label="Picture in picture" data-tip="Picture in picture (p)"><Icon name="pip" size={18} /></button>
            {/if}
            {#if docked && !player.fullscreen}
              <button class="ibtn" type="button" onclick={toggleMini} aria-label="Miniplayer" data-tip="Miniplayer (i)"><Icon name="mini" size={18} /></button>
              <button class="ibtn pc-wide" class:on={lib.settings.theater} type="button" onclick={toggleTheater} aria-pressed={lib.settings.theater} aria-label="Theater mode" data-tip={lib.settings.theater ? 'Default view (t)' : 'Theater mode (t)'}><Icon name="theater" size={18} /></button>
            {/if}
            {#if fsBtn}
              <button class="ibtn" type="button" onclick={toggleFullscreen} aria-label={player.fullscreen ? 'Exit full screen' : 'Full screen'} data-tip={player.fullscreen ? 'Exit full screen (f)' : 'Full screen (f)'}><Icon name="fullscreen" size={18} /></button>
            {/if}
          {/if}
        </div>
      </div>

      {#if bezelShown && player.bezel}
        <div class="bezel" aria-hidden="true">{player.bezel}</div>
      {/if}
      <div class="sr-only" aria-live="polite">{bezelShown ? player.bezel : ''}</div>

      {#if player.countdown && next}
        <div class="upnext" role="status">
          <p class="un-label"><span aria-hidden="true">Up next in {player.countdown}</span><span class="sr-only">Up next. Press Escape to cancel.</span></p>
          <p class="un-title">{next.video.title || 'Next video'}</p>
          {#if next.video.author}<p class="un-author">{next.video.author}</p>{/if}
          <div class="un-actions">
            <button class="btn" type="button" onclick={cancelCountdown}>Cancel</button>
            <button class="btn primary" type="button" onclick={() => (cancelCountdown(), playNext())}>Play now</button>
          </div>
        </div>
      {/if}

      {#if after && !error}
        <div class="upnext" role="group" aria-label="Up next">
          <p class="un-label">Up next</p>
          <p class="un-title">{after.video.title || 'Next video'}</p>
          {#if after.video.author}<p class="un-author">{after.video.author}</p>{/if}
          <div class="un-actions">
            <button class="btn" type="button" onclick={() => (seek(0), togglePlay())}>Replay</button>
            <button class="btn primary" type="button" onclick={() => void playNext()}>Play next</button>
          </div>
        </div>
      {/if}

      {#if error}
        <div class="perr" role="alert">
          <p title={errorDetail || undefined}>{error}</p>
          <div class="un-actions">
            <button class="btn" type="button" onclick={retry}>Retry</button>
            {#if error === NEITHER}<button class="btn" type="button" onclick={() => copyText(`https://youtu.be/${player.id}`, 'YouTube link copied')}>Copy the YouTube link</button>{/if}
          </div>
        </div>
      {/if}
    </div>

    {#if !docked && !floating}
      <div class="mini-bar">
        <a class="mini-info" href={href.watch(player.id, { list: player.list })} data-nav title="Back to the video">
          <b>{player.video?.title || 'Playing'}</b>
          <span>{player.video?.author || ''}</span>
        </a>
        <button class="ibtn" type="button" onclick={expand} aria-label="Expand player (i)" title="Expand (i)"><Icon name="expand" size={19} /></button>
        <button class="ibtn" type="button" onclick={close} aria-label="Close player (Esc)" title="Close (Esc)"><Icon name="close" size={20} /></button>
      </div>
    {/if}
    {#if docked && streamFailed && !error}
      <p class="notice" title={streamFailed}><Icon name="server" size={16} /> The local stream is not available for this video, so it is playing in the embedded player.</p>
    {/if}
    {#if docked && fallback && route.mode !== 'stream' && !error}
      <p class="notice"><Icon name="server" size={16} /> Embedding is disabled for this video, so it is playing through the local server.</p>
    {/if}
  </div>
{/if}
