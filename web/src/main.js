import { initLanguage } from './lib/i18n.svelte.js'
import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import { showWhileScrolling } from './lib/scrollbars.js'
import { initTheme } from './lib/theme.svelte.js'

initTheme()
showWhileScrolling()

await initLanguage()
mount(App, { target: document.getElementById('app') })
