import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// host: true makes the prototype reachable from a phone on the home network
export default defineConfig({ plugins: [svelte()], server: { host: true, port: 5180 } })
