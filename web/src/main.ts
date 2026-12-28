import '@fontsource-variable/baloo-2'
import './app.css'
import { mount } from 'svelte'
import App from './App.svelte'
import { lang } from './i18n/lang.svelte'

document.documentElement.lang = lang.value
mount(App, { target: document.getElementById('app')! })
