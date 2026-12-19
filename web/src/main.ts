import { mount } from 'svelte';
// Faces for the antique chart look. The browser only downloads them when that look is on.
import '@fontsource/eb-garamond/400.css';
import '@fontsource/eb-garamond/400-italic.css';
import '@fontsource/eb-garamond/600.css';
import '@fontsource/playfair-display/600.css';
import './styles/index.css';
import App from './App.svelte';

mount(App, { target: document.getElementById('app')! });
