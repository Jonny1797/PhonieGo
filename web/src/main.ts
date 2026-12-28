import '@fontsource-variable/baloo-2'
import './app.css'
import { mount } from 'svelte'
import App from './App.svelte'
import { locale } from './i18n'

document.documentElement.lang = locale
mount(App, { target: document.getElementById('app')! })
