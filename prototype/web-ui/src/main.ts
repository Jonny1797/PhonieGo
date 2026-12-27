// PROTOTYPE, throwaway. Three variants of the PhonieGo web UI, switchable via ?variant=
import '@fontsource-variable/figtree'
import '@fontsource-variable/atkinson-hyperlegible-next'
import '@fontsource-variable/baloo-2'
import './base.css'
import { mount } from 'svelte'
import App from './App.svelte'

mount(App, { target: document.getElementById('app')! })
