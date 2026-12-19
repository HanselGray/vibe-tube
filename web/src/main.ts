import { mount } from 'svelte';
import './styles/index.css';
import App from './App.svelte';
import { lib } from './lib/store.svelte';
import { loadSkin } from './lib/skins';

// A saved look's stylesheet comes first, so the page is never drawn half dressed.
// A look that fails to load must never keep the app from starting.
await loadSkin(lib.settings.skin).catch(() => {});

mount(App, { target: document.getElementById('app')! });
