<script lang="ts">
  // The one player. Docked in the watch page's grid, or fixed in the corner as a
  // miniplayer. It never moves in the DOM, so the video keeps playing across pages.
  import { untrack } from 'svelte';
  import { api, fmtTime } from '../lib/api.svelte';
  import { route, href } from '../lib/router.svelte';
  import { lib, toast, set, art } from '../lib/store.svelte';
  import {
    player, setBackend, report, describe, close, expand, togglePlay, playNext, playPrevious, nextVideo, cancelCountdown, tickCountdown, seek, toggleMute,
    setVolume, setRate, toggleCaptions, toggleTheater, toggleMini, RATES, chapters,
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
  let menu = $state(false); // the speed and loop menu
  let quietTimer: number | undefined;
  function wake() {
    active = true;
    win.clearTimeout(quietTimer);
    quietTimer = win.setTimeout(() => (active = false), 2600);
  }
  const quiet = $derived(player.state === 'playing' && !active && !menu && !audio);
  let touchWake = false; // a first tap on a hidden bar only shows it
  const fsBtn = $derived(docked || player.fullscreen);
  let scrub = $state<number | null>(null); // the position under the thumb while dragging
  const shownTime = $derived(scrub ?? player.time);
  const pct = $derived(player.duration ? Math.min(100, (shownTime / player.duration) * 100) : 0);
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
    <div class="player">
      {#key frameKey}
        {#if streamId}
          <!-- svelte-ignore a11y_media_has_caption -->
          <video bind:this={video} src={`${location.origin}/stream/${encodeURIComponent(streamId)}`} autoplay={autoStart} playsinline preload="auto" tabindex="-1"
            onloadedmetadata={onMeta} onplaying={vstate('playing')} onpause={vstate('paused')} onwaiting={vstate('loading')} onended={vstate('ended')}
            ontimeupdate={() => report({ time: video?.currentTime ?? 0 })}
            onvolumechange={() => video && report({ volume: Math.round(video.volume * 100), muted: video.muted })}
            onratechange={() => video && report({ rate: video.playbackRate })}
            onerror={onVideoError}></video>
        {:else if frameSrc}
          <iframe bind:this={iframe} src={frameSrc} title="Video player" onload={onFrameLoad} inert
            allow="autoplay; encrypted-media; fullscreen" allowfullscreen
            sandbox="allow-scripts allow-same-origin allow-presentation"
            referrerpolicy="strict-origin-when-cross-origin"></iframe>
        {/if}
      {/key}

      <button class="pcover" type="button" onpointerdown={(e) => (touchWake = quiet && e.pointerType === 'touch')} onclick={() => (touchWake ? (touchWake = false) : menu ? (menu = false) : togglePlay())} ondblclick={() => fsBtn && toggleFullscreen()} aria-label={player.state === 'playing' ? 'Pause' : 'Play'}>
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
        {:else if player.state !== 'playing' && player.state !== 'loading' && !player.countdown && !error}
          <span class="pc-big"><Icon name={ended ? 'replay' : 'play'} size={30} /></span>
        {/if}
      </button>
      {#if menu}
        <div class="pc-menu" role="menu" aria-label="Playback settings" tabindex="-1" onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), (menu = false))}>
          <p>Playback speed</p>
          <div class="pc-rates">
            {#each RATES as r}
              <button type="button" role="menuitemradio" aria-checked={player.rate === r} class:on={player.rate === r} onclick={() => (setRate(r), (menu = false))}>{r === 1 ? 'Normal' : r + 'x'}</button>
            {/each}
          </div>
          <button type="button" role="menuitemcheckbox" aria-checked={player.loop} class:on={player.loop} onclick={() => (player.loop = !player.loop)}>
            <Icon name="repeat" size={16} /> Loop this video <span class="pc-state">{player.loop ? 'On' : 'Off'}</span>
          </button>
        </div>
      {/if}
      <div class="pctl">
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="pc-bar" onpointermove={tipMove} onpointerleave={() => (tip = null)}>
          {#if tip}<span class="pc-tip" style:left="{tip.x}px" aria-hidden="true">{#if tip.chapter}<b>{tip.chapter}</b>{/if}{fmtTime(tip.t)}</span>{/if}
          <!-- A mouse drag must not leave the focus on the slider: the arrow keys would then move it by one second. -->
          <input class="pc-seek pc-main" type="range" min="0" max={Math.max(1, Math.floor(player.duration))} step="1" value={Math.floor(shownTime)} style:--p="{pct}%"
            aria-label="Seek" aria-valuetext="{fmtTime(shownTime)} of {fmtTime(player.duration)}" disabled={!player.duration}
            oninput={(e) => (scrub = +e.currentTarget.value)} onchange={(e) => (seek(+e.currentTarget.value), (scrub = null))} onpointerup={(e) => e.currentTarget.blur()} />
        </div>
        <div class="pc-row">
          <button class="ibtn" type="button" onclick={playPrevious} aria-label="Previous" title="Previous (Shift+P)"><Icon name="prev" size={18} /></button>
          <button class="ibtn" type="button" onclick={togglePlay} aria-label={player.state === 'playing' ? 'Pause' : ended ? 'Replay' : 'Play'} title={player.state === 'playing' ? 'Pause (k)' : ended ? 'Replay (k)' : 'Play (k)'}>
            <Icon name={player.state === 'playing' ? 'pause' : ended ? 'replay' : 'play'} size={20} />
          </button>
          <button class="ibtn" type="button" onclick={playNext} aria-label="Next" title="Next (Shift+N)"><Icon name="next" size={18} /></button>
          <button class="ibtn" type="button" onclick={toggleMute} aria-label={player.muted ? 'Unmute' : 'Mute'} title="Mute (m)"><Icon name={player.muted ? 'mute' : 'volume'} size={18} /></button>
          <input class="pc-seek pc-vol" type="range" min="0" max="100" step="5" value={player.muted ? 0 : player.volume} style:--p="{player.muted ? 0 : player.volume}%"
            aria-label="Volume" oninput={(e) => setVolume(+e.currentTarget.value, +e.currentTarget.value === 0)} onpointerup={(e) => e.currentTarget.blur()} />
          <button class="pc-time" type="button" onclick={() => (remaining = !remaining)} title={remaining ? 'Show the time played' : 'Show the time left'} aria-label="{fmtTime(shownTime)} of {fmtTime(player.duration)}">{remaining && player.duration ? '-' + fmtTime(player.duration - shownTime) : fmtTime(shownTime)}{player.duration ? ` / ${fmtTime(player.duration)}` : ''}</button>
          <span class="pc-sp"></span>
          {#if !streamId}
            <button class="ibtn" class:on={player.captions} type="button" onclick={toggleCaptions} aria-pressed={player.captions} aria-label="Subtitles" title="Subtitles (c)"><Icon name="cc" size={18} /></button>
          {/if}
          <button class="ibtn" class:on={menu} type="button" onclick={() => (menu = !menu)} aria-haspopup="menu" aria-expanded={menu} aria-label="Playback settings" title="Speed and loop"><Icon name="gear" size={18} /></button>
          <button class="ibtn" class:on={audio} type="button" onclick={toggleAudio} aria-pressed={audio} aria-label="Sound only" title="Sound only (a)"><Icon name="music" size={18} /></button>
          {#if floating}
            <button class="ibtn" type="button" onclick={closeFloat} aria-label="Back to the tab" title="Back to the tab (p)"><Icon name="expand" size={18} /></button>
          {:else}
            {#if !player.fullscreen}
              <button class="ibtn" type="button" onclick={toggleFloat} aria-label="Picture in picture" title="Picture in picture (p)"><Icon name="pip" size={18} /></button>
            {/if}
            {#if docked && !player.fullscreen}
              <button class="ibtn" type="button" onclick={toggleMini} aria-label="Miniplayer" title="Miniplayer (i)"><Icon name="mini" size={18} /></button>
              <button class="ibtn pc-wide" class:on={lib.settings.theater} type="button" onclick={toggleTheater} aria-pressed={lib.settings.theater} aria-label="Theater mode" title="Theater mode (t)"><Icon name="theater" size={18} /></button>
            {/if}
            {#if fsBtn}
              <button class="ibtn" type="button" onclick={toggleFullscreen} aria-label={player.fullscreen ? 'Exit full screen' : 'Full screen'} title="Full screen (f)"><Icon name="fullscreen" size={18} /></button>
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
