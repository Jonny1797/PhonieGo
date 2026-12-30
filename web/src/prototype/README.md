# PROTOTYPE: Wi-Fi section and Settings page (throwaway)

**Question:** how should the Wi-Fi and hotspot section in Settings be laid out on a phone? Belongs to #82.

Three variants on the existing `#/settings` page, switched by `?variant=0|A|B|C` (`0` is the layout from #78). The black bar at the bottom isn't part of the design: it sets the variant, the state of the simulated box, the language and light or dark.

```
web/src/prototype/run.sh .   # from the root of the worktree; needs the local Docker image pr78-test
# http://127.0.0.1:5173/?variant=A#/settings      stop: docker rm -f phoniego-ui
```

| A Cards | B One list | C Summary and sheet |
|---|---|---|
| one card per topic, everything unfolds in place | known and nearby networks in one list | two rows, the rest in a sheet, step by step |

## Verdict (2026-12-30)

**A**, chosen by the owner. Added to it afterwards:

- All of Settings is separated into Playback, Wi-Fi, PIN, Software and Other.
- Tapping a Wi-Fi connects to it, after a warning. If that fails, the box goes back to the Wi-Fi before, and opens the hotspot only if that fails too.
- "Other network …" only saves the login while the hotspot is closed.
- A button searches for networks again. It is hidden while the hotspot is open: the single radio can't search then.
- Removing any known network asks first.
- The button to set the PIN is on the same row as the field.

## Not real

- Changing the Wi-Fi while connected is imitated in `store.svelte.ts` (`connect`). The box can only join from its hotspot so far. Opening the hotspot after both networks failed isn't shown.
- "Search again" makes up a new network and other signals.
- `vite.config.ts` has `changeOrigin: false`: without it, the box refuses every change made through `npm run dev`.
