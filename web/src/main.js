import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import { showWhileScrolling } from './lib/scrollbars.js'

showWhileScrolling()

mount(App, { target: document.getElementById('app') })
