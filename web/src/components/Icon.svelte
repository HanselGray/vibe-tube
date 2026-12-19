<script lang="ts" module>
  // Line icons drawn for this app on a 24px grid. Static markup, so {@html} is safe here.
  const ICONS = {
    play: '<path d="M8 5v14l11-7z" fill="currentColor" stroke="none"/>',
    pause: '<path d="M7 5h3.5v14H7zM13.5 5H17v14h-3.5z" fill="currentColor" stroke="none"/>',
    replay: '<path d="M4.5 12a7.5 7.5 0 1 0 2.4-5.5"/><path d="M4.5 4.5v4.6h4.6"/>',
    next: '<path d="M5 5v14l10-7z" fill="currentColor" stroke="none"/><path d="M18.5 5v14"/>',
    prev: '<path d="M19 5v14L9 12z" fill="currentColor" stroke="none"/><path d="M5.5 5v14"/>',
    search: '<circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.5 15.5 21 21"/>',
    close: '<path d="M6 6l12 12M18 6 6 18"/>',
    check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    menu: '<path d="M4 6h16M4 12h16M4 18h16"/>',
    more: '<circle cx="12" cy="5" r="1.7" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.7" fill="currentColor" stroke="none"/><circle cx="12" cy="19" r="1.7" fill="currentColor" stroke="none"/>',
    home: '<path d="M3 11.5 12 4l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/>',
    subs: '<rect x="3" y="8.5" width="18" height="12" rx="2"/><path d="M6 5.5h12M8.5 2.5h7"/><path d="M10.5 11.5v6l4.5-3z" fill="currentColor" stroke="none"/>',
    history: '<path d="M3.5 12a8.5 8.5 0 1 0 2.6-6.1L3.5 8.5"/><path d="M3.5 4v4.5H8M12 7.5V12l3 2"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.2 2"/>',
    list: '<path d="M4 6h12M4 11h12M4 16h7"/><path d="M15.5 14v6.5l5.5-3.25z" fill="currentColor" stroke="none"/>',
    queue: '<path d="M4 6h16M4 11h16M4 16h8M18 14v7M14.5 17.5h7"/>',
    save: '<path d="M6 4h12a1 1 0 0 1 1 1v15l-7-4-7 4V5a1 1 0 0 1 1-1z"/>',
    like: '<path d="M7 10.5V21H4a1 1 0 0 1-1-1v-8.5a1 1 0 0 1 1-1zm0 0 4-7.2a2 2 0 0 1 3 2l-.9 4.7H19a2 2 0 0 1 2 2.3l-1.1 6.9a2 2 0 0 1-2 1.7H7"/>',
    dislike: '<g transform="rotate(180 12 12)"><path d="M7 10.5V21H4a1 1 0 0 1-1-1v-8.5a1 1 0 0 1 1-1zm0 0 4-7.2a2 2 0 0 1 3 2l-.9 4.7H19a2 2 0 0 1 2 2.3l-1.1 6.9a2 2 0 0 1-2 1.7H7"/></g>',
    share: '<path d="M13.5 5 21 12l-7.5 7v-4.2C8.500 14.800 5.500 16.200 3 19.500 3.800 13.500 7 9.800 13.500 9.200z"/>',
    link: '<path d="M10 14a4 4 0 0 0 5.700 0l3-3A4 4 0 0 0 13 5.300l-1 1M14 10a4 4 0 0 0-5.700 0l-3 3A4 4 0 0 0 11 18.700l1-1"/>',
    expand: '<path d="M14 4h6v6M20 4l-7 7M10 20H4v-6M4 20l7-7"/>',
    mini: '<rect x="3" y="4.500" width="18" height="15" rx="2"/><rect x="12" y="12" width="7" height="5.500" rx="1" fill="currentColor" stroke="none"/>',
    theater: '<rect x="2.500" y="6.500" width="19" height="11" rx="2"/>',
    fullscreen: '<path d="M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5"/>',
    volume: '<path d="M4 9.500v5h3.500L12 18.500v-13L7.500 9.500z" fill="currentColor" stroke="none"/><path d="M15.500 9a4.500 4.500 0 0 1 0 6M18 6.500a8 8 0 0 1 0 11"/>',
    mute: '<path d="M4 9.500v5h3.500L12 18.500v-13L7.500 9.500z" fill="currentColor" stroke="none"/><path d="m16 9.500 5 5M21 9.500l-5 5"/>',
    trash: '<path d="M4 7h16M9.500 7V4h5v3M6 7l1 13h10l1-13M10 11v5.500M14 11v5.500"/>',
    shuffle: '<path d="M3 7h3c5.500 0 6.500 10 12 10h3M3 17h3c1.700 0 3-.900 4.100-2.300M14 9.200C15.100 7.800 16.300 7 18 7h3M18 4l3 3-3 3M18 14l3 3-3 3"/>',
    repeat: '<path d="m17 2 4 4-4 4M3 11V9.500A3.500 3.500 0 0 1 6.500 6H21M7 22l-4-4 4-4M21 13v1.500a3.500 3.500 0 0 1-3.500 3.500H3"/>',
    verified: '<circle cx="12" cy="12" r="9.500" fill="currentColor" stroke="none"/><path d="m7.800 12.300 3 3 5.400-6.300" stroke="var(--bg)" stroke-width="2.200"/>',
    filter: '<path d="M3 6h18M6.500 12h11M10 18h4"/>',
    down: '<path d="m6 9 6 6 6-6"/>',
    up: '<path d="m6 15 6-6 6 6"/>',
    left: '<path d="m15 6-6 6 6 6"/>',
    right: '<path d="m9 6 6 6-6 6"/>',
    keyboard: '<rect x="2.500" y="6" width="19" height="12" rx="2"/><path d="M6.500 10h.010M10.200 10h.010M13.800 10h.010M17.500 10h.010M7.500 14h9"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.500v2M12 19.500v2M2.500 12h2M19.500 12h2M5.300 5.300l1.400 1.400M17.300 17.300l1.400 1.400M5.300 18.700l1.400-1.400M17.300 6.700l1.400-1.400"/>',
    moon: '<path d="M20 14.500A8.500 8.500 0 0 1 9.500 4a8.500 8.500 0 1 0 10.500 10.500z"/>',
    user: '<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>',
    bolt: '<path d="M13 2.500 4.500 14H11l-1 7.500L18.500 10H12z"/>',
    heart: '<path d="M12 20.500s-8-4.800-8-10.800A4.400 4.400 0 0 1 12 7a4.400 4.400 0 0 1 8 2.700c0 6-8 10.800-8 10.800z" fill="currentColor"/>',
    pin: '<path d="M9 3.500h6l-1 6 3.500 3.500h-11L10 9.500zM12 13v8"/>',
    comment: '<path d="M4 5h16v11.500H9.500L4 20.500z"/>',
    live: '<circle cx="12" cy="12" r="2.800" fill="currentColor" stroke="none"/><path d="M7 7a7 7 0 0 0 0 10M17 7a7 7 0 0 1 0 10M4.200 4.200a11 11 0 0 0 0 15.600M19.800 4.200a11 11 0 0 1 0 15.600"/>',
    flame: '<path d="M12 3c.800 4 5.500 5.500 5.500 10.500a5.500 5.500 0 0 1-11 0c0-2.200 1-3.600 2.200-4.700.100 2 1 3.200 2.100 3.200.400-3.200-1.200-5.500 1.200-9z"/>',
    music: '<path d="M9 18V5.500l11-2V16"/><circle cx="6.500" cy="18" r="2.500"/><circle cx="17.500" cy="16" r="2.500"/>',
    game: '<rect x="2" y="7" width="20" height="10.500" rx="5.250"/><path d="M7.500 10.200v4M5.500 12.200h4M15.500 11.200h.010M18 13.200h.010"/>',
    news: '<rect x="3" y="4.500" width="18" height="15" rx="2"/><path d="M7 9h5M7 12.500h10M7 16h10"/>',
    trophy: '<path d="M7.500 4h9v5a4.500 4.500 0 0 1-9 0zM7.500 6H4.500a3 3 0 0 0 3 3.800M16.500 6h3a3 3 0 0 1-3 3.800M12 13.500v4M8.500 21h7M9.500 17.500h5"/>',
    learn: '<path d="M2.500 9.500 12 5l9.500 4.500L12 14zM6.500 11.500v4.300c2 2 9 2 11 0v-4.300"/>',
    server: '<rect x="3.500" y="4" width="17" height="6.500" rx="1.500"/><rect x="3.500" y="13.500" width="17" height="6.500" rx="1.500"/><path d="M7 7.250h.010M7 16.750h.010"/>',
    tree: '<path d="M12 3 7.5 9h2.300L6 14h3l-3.500 4.500h13L15 14h3l-3.800-5h2.300zM12 18.500V21"/>',
    prompt: '<rect x="3" y="4.500" width="18" height="15" rx="1.500"/><path d="m7 9.500 3 2.500-3 2.500M12.500 14.500H17"/>',
    sparkle: '<path d="m12 3 2 6.500 6.500 2-6.500 2-2 6.500-2-6.500-6.500-2 6.500-2z"/>',
    download: '<path d="M12 4v11M7.500 11l4.500 4.500 4.500-4.500M5 20h14"/>',
    upload: '<path d="M12 16V5M7.500 9 12 4.500 16.500 9M5 20h14"/>',
    cc: '<rect x="3" y="5.500" width="18" height="13" rx="2"/><path d="M10.500 10.500a2 2 0 1 0 0 3M17 10.500a2 2 0 1 0 0 3"/>',
    sheet: '<rect x="3.5" y="4" width="17" height="16" rx="1.5"/><path d="M3.5 9.5h17M3.5 14.5h17M9.5 4v16"/>',
    map: '<path d="M3.5 6.5 9 4.5l6 2 5.500-2v13L15 19.500l-6-2-5.500 2zM9 4.500v13M15 6.500v13"/>',
    palette: '<path d="M12 3.500a8.500 8.500 0 1 0 0 17c1.400 0 2-1 1.500-2.200-.600-1.500.300-2.800 2-2.800h1.500a3.500 3.500 0 0 0 3.500-3.500c0-4.700-3.800-8.500-8.500-8.500z"/><circle cx="8" cy="11" r="1" fill="currentColor"/><circle cx="11.500" cy="7.500" r="1" fill="currentColor"/><circle cx="16" cy="9.500" r="1" fill="currentColor"/>',
    pip: '<rect x="3" y="4.500" width="18" height="15" rx="2"/><rect x="11" y="11" width="7.500" height="6" rx="1"/>',
    speed: '<path d="M4.500 17a8.500 8.500 0 1 1 15 0M12 13l4-4.500"/><circle cx="12" cy="13.500" r="1.300" fill="currentColor"/>',
    edit: '<path d="M4 20h4L19 9l-4-4L4 16zM13.500 6.500l4 4"/>',
    gear: '<circle cx="12" cy="12" r="8.400" stroke-width="2.600" stroke-dasharray="3.200 3.397" stroke-linecap="butt"/><circle cx="12" cy="12" r="6.200"/><circle cx="12" cy="12" r="2.400"/>',
    bell: '<path d="M6 16.500V11a6 6 0 0 1 12 0v5.500l1.500 2h-15zM10 20.500a2 2 0 0 0 4 0"/>'
  } as const;
  export type IconName = keyof typeof ICONS;

  // Sidebar icons redrawn for each look. A name that is missing here falls back to ICONS.
  const F = ' fill="currentColor" stroke="none"';
  const LOOKS: Record<string, Partial<Record<IconName, string>>> = {
    // Office worker: the sidebar of a findings tracker. Square corners, thin strokes.
    office: {
      home: '<rect x="3.5" y="3.5" width="7" height="9"/><rect x="13.5" y="3.5" width="7" height="5"/><rect x="13.5" y="11.5" width="7" height="9"/><rect x="3.5" y="15.5" width="7" height="5"/>',
      subs: '<path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="3"/>',
      user: '<rect x="3.5" y="5.5" width="17" height="14"/><path d="M9.5 5.5v-2h5v2M6 16.5a3 3 0 0 1 6 0M14.5 10.5H18M14.5 14H18"/><circle cx="9" cy="11" r="2"/>',
      history: '<path d="M6 3.5h9L18.500 7v13.500H6zM15 3.5V7h3.500M9 11h6.500M9 14h6.500M9 17h4"/>',
      list: '<path d="M5.500 18.500v-13a2 2 0 0 1 2-2h11v13h-11a2 2 0 0 0 0 4h11v-4M9.500 8H15M9.500 11h4"/>',
      clock: '<path d="M6 21V3.500M6 4.500h12l-3 4 3 4H6"/>',
      like: '<path d="M12 3 4.500 6v5.500c0 4.500 3 8 7.500 9.500 4.500-1.500 7.500-5 7.500-9.500V6zM8.500 12l2.500 2.500 4.500-5"/>',
      flame: '<path d="M3.500 3.500v17h17M7 15.500l4-4 3 2.500 5.500-6.500M16 7.500h3.500V11"/>',
      music: '<path d="M4.500 10v4M8.250 6.500v11M12 3.500v17M15.750 7.500v9M19.500 10v4"/>',
      game: '<rect x="2.500" y="7" width="19" height="10.500"/><path d="M7.500 10.200v4M5.500 12.200h4M15.500 11.200h.010M18 13.200h.010"/>',
      news: '<path d="M12 3.500 21.500 20h-19zM12 10v4.500M12 17.250h.010"/>',
      trophy: '<path d="M3.500 20.500h17M5 20.500v-6h4.750M9.750 20.500v-11h4.500v11M14.250 12.500H19v8"/>',
      learn: '<path d="M12 6.500c-2-1.500-5-2-8.500-2v14c3.500 0 6.500.500 8.500 2 2-1.500 5-2 8.500-2v-14c-3.500 0-6.500.500-8.500 2zM12 6.500v14"/>',
      live: '<path d="M2.500 12h4L9 6l4 12 2.500-6h6"/>'
    },
    // Antique map: chart symbols in a fine engraved line.
    map: {
      home: '<circle cx="12" cy="12" r="9"/><path d="m12 3 2 7 7 2-7 2-2 7-2-7-7-2 7-2z"/><path d="M12 3l2 7h-4z"' + F + '/>',
      subs: '<path d="M9.500 21l1-12h3l1 12M9.250 9h5.500M10.500 9V6.500L12 5l1.500 1.500V9M7 21h10M10 15h4M6.500 5 4 4M6.500 7.500h-3M17.500 5 20 4M17.500 7.500h3"/>',
      user: '<path d="M3.500 16.500h17l-2.500 4H6zM12 16.500v-13M12 4.500l6 9.500h-6M12 7l-4.500 7H12"/>',
      history: '<path d="M6.500 3.500h11M6.500 20.500h11M7.500 3.500c0 5 4.500 5.500 4.500 8.500s-4.500 3.500-4.500 8.500M16.500 3.500c0 5-4.500 5.500-4.500 8.500s4.500 3.500 4.500 8.500"/><path d="M9 20.500c.300-1.700 1.500-2.500 3-3 1.500.500 2.700 1.300 3 3z"' + F + '/>',
      list: '<circle cx="5.500" cy="5.500" r="1.800"/><path d="M7.500 6.500c5 1-2.500 6.500 2 8.500s4.500.500 6 2" stroke-dasharray="2 2.300"/><path d="m16.500 16 4 4M20.500 16l-4 4"/>',
      clock: '<circle cx="12" cy="13.500" r="7"/><path d="M12 6.500V4M10 3.500h4M12 10v3.500l2.500 1.500"/>',
      like: '<path d="m12 3.500 2.600 5.600 6 .700-4.500 4.100 1.300 6-5.400-3.100-5.400 3.100 1.300-6-4.500-4.100 6-.700z"/>',
      flame: '<path d="M3 8.500h11A2.500 2.500 0 1 0 11.500 6M3 12.500h15.500A2.500 2.500 0 1 1 16 15M3 16.500h8a2 2 0 1 1-2 2"/>',
      music: '<path d="M8 20.500h8M12 20.500v-3M7 4c-2.500 4-1 10 5 13.500 6-3.500 7.500-9.500 5-13.500M7.500 7.500h9M10 7.500V16M12 7.500v10M14 7.500V16"/>',
      game: '<rect x="4" y="4" width="16" height="16" rx="1.500"/><circle cx="8.500" cy="8.500" r="1.100"' + F + '/><circle cx="15.500" cy="8.500" r="1.100"' + F + '/><circle cx="12" cy="12" r="1.100"' + F + '/><circle cx="8.500" cy="15.500" r="1.100"' + F + '/><circle cx="15.500" cy="15.500" r="1.100"' + F + '/>',
      news: '<path d="M3.500 6.500h17v11h-17zM3.500 6.500 12 13l8.500-6.500"/><circle cx="12" cy="14.500" r="1.600"' + F + '/>',
      trophy: '<path d="M5 21V3.500M5 4.500l14 4.500-14 4.500"/>',
      learn: '<circle cx="12" cy="10" r="6.500"/><path d="M5.500 10h13M12 3.500c-3 2-3 11 0 13M12 3.500c3 2 3 11 0 13M12 16.500v4M8 20.500h8"/>',
      live: '<path d="M12 3c.500 2.500 3 3.500 3 6.500a3 3 0 0 1-6 0c0-1.300.600-2.200 1.300-2.800M7 12.500h10l-1.500 3h-7zM10 15.500 8 21M14 15.500l2 5.500"/>'
    },
    // Christmas: things from the season, drawn in the same line as the standard set.
    xmas: {
      home: '<path d="M3 12 12 4.500 21 12M5.500 10.500V20h13v-9.500M10 20v-5h4v5M15.500 6.800V4h2.500v5"/>',
      subs: '<rect x="3.500" y="9" width="17" height="4"/><path d="M5 13v7.500h14V13M12 9v11.500M12 9c-1.500-4-6-4-5-1.500.600 1.500 3 1.500 5 1.500zm0 0c1.500-4 6-4 5-1.500-.600 1.500-3 1.500-5 1.500z"/>',
      history: '<circle cx="12" cy="10.500" r="7.500"/><path d="M5.500 20.500h13M7.500 17.500l-1 3M16.500 17.500l1 3M12 6.500v8M8.500 8.500l7 4M15.500 8.500l-7 4"/>',
      list: '<path d="M8 3.500h8v6.500a4 4 0 0 0 4 4v3a3.500 3.500 0 0 1-3.500 3.500h-5A3.500 3.500 0 0 1 8 17zM8 7h8"/>',
      clock: '<path d="M12 21V8M12 8c0-2 1-3.500 0-5-1.500 1.200-2 3-0 5zM8.500 21h7M9 12.500c0 1.500 1.300 2.500 3 2.500s3-1 3-2.500"/>',
      like: '<path d="M12 20.500s-8-4.500-8-10.500a4.500 4.500 0 0 1 8-2.800 4.500 4.500 0 0 1 8 2.800c0 6-8 10.500-8 10.500z"/>',
      flame: '<path d="m12 3 2.600 5.600 6 .700-4.500 4.100 1.300 6-5.400-3.100-5.400 3.100 1.300-6-4.500-4.100 6-.700z"/>',
      music: '<path d="M12 4.500c-3.500 0-5 3-5 6v4L5 17.500h14l-2-3v-4c0-3-1.500-6-5-6zM12 4.500V3M10 17.500a2 2 0 0 0 4 0"/>',
      game: '<circle cx="12" cy="7.500" r="3.500"/><circle cx="12" cy="16" r="5"/><path d="M11 7h.010M13 7h.010M12 14.500h.010M12 17h.010M7.500 13.500 4.500 11M16.500 13.500l3-2.500"/>',
      news: '<rect x="3" y="6" width="18" height="12.500" rx="1.500"/><path d="m3.500 7 8.500 6.500L20.500 7"/>',
      trophy: '<circle cx="12" cy="14" r="6.500"/><path d="M10.500 7.500V5.500h3v2M12 5.500V3.500M6 12.500c2 1.500 4-1.500 6 0s4-1.500 6 0"/>',
      learn: '<path d="M12 3 7.500 9h2.300L6 14h3l-3.500 4.500h13L15 14h3l-3.800-5h2.300zM12 18.500V21"/>',
      live: '<path d="M9 21V10.500h6V21M7 21h10M12 10.500V8.500M12 8.500c-1.300-1-1.500-2.700 0-5 1.500 2.300 1.300 4 0 5z"/>'
    },
    // Terminal: boxes and prompts with square ends.
    term: {
      home: '<path d="M3.500 4.500h17v15h-17zM3.500 8.500h17M7 12.500l2.500 2-2.500 2M12 16.500h4"/>',
      subs: '<path d="M5 19.500h.010M5 13.500a6 6 0 0 1 6 6M5 8a11.500 11.500 0 0 1 11.500 11.500M5 3.500A16 16 0 0 1 21 19.500"/>',
      history: '<path d="M4 5.500h16M4 10h11M4 14.500h16M4 19h8"/>',
      list: '<path d="M4 6h3M4 12h3M4 18h3M10 6h10M10 12h10M10 18h10"/>',
      clock: '<path d="M4.500 4.500h15v15h-15zM12 8v4.500h3.500"/>',
      like: '<path d="M5 12.500 10 17.500 19.500 7"/>',
      flame: '<path d="M4 19.500V4M4 19.500h16M8 15.500v-3M12 15.500v-7M16 15.500v-5"/>',
      music: '<path d="M4 9v6M8 6v12M12 3.500v17M16 6v12M20 9v6"/>',
      game: '<path d="M3.500 7.500h17v9h-17zM7.500 10v4M5.500 12h4M15 11h.010M17.500 13h.010"/>',
      news: '<path d="M4 4.500h16v15H4zM7 8.500h10M7 12h10M7 15.500h5"/>',
      trophy: '<path d="M7 4.500h10v5a5 5 0 0 1-10 0zM12 14.500v4M8 19.500h8"/>',
      learn: '<path d="M4 5.500h7v13H4zM13 5.500h7v13h-7zM6.500 9h2M6.500 12h2M15.500 9h2M15.500 12h2"/>',
      live: '<path d="M12 12h.010M8.500 8.500a5 5 0 0 0 0 7M15.500 8.500a5 5 0 0 1 0 7M5.500 5.500a9 9 0 0 0 0 13M18.500 5.500a9 9 0 0 1 0 13"/>'
    }
  };
</script>

<script lang="ts">
  // `look` picks a redrawn set for that look; only the sidebar passes it.
  let { name, size = 22, look = '' }: { name: IconName; size?: number; look?: string } = $props();
</script>

<svg class="ic" width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">{@html (Object.hasOwn(LOOKS, look) ? LOOKS[look][name] : undefined) ?? ICONS[name]}</svg>
