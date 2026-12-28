import '@fontsource-variable/baloo-2'
import './app.css'
import { mount } from 'svelte'
import App from './App.svelte'
import { lang } from './i18n/lang.svelte'
import { guardFetch, pin } from './pin.svelte'

guardFetch()
pin.refresh()

document.documentElement.lang = lang.value
mount(App, { target: document.getElementById('app')! })
