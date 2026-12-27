# PROTOTYPE: PhonieGo web UI (throwaway)

**Question:** what should the web UI look like, and how should it be laid out on a phone?

Variants of the Player, the Music screen and the "Assign to card" flow, switchable via `?variant=A|B|C|D`. All data is fake, nothing is saved, and no sound plays.

```
npm install   # once
npm run dev   # prints the address for the phone under "Network"
```

| | A Regal | B Liste | C Bühne |
|---|---|---|---|
| Navigation | tab bar at the bottom | one dock, menu opens on demand | text tabs at the top |
| Player | cover first, songs below | song list first, controls in the dock | full-width cover, songs in a sheet |
| Music | cover grid, one page per folder | tree that unfolds in place, search at the bottom | shelves to swipe sideways |
| Assign to card | options, then card | card, then options | both at once |

## Verdict (2026-12-27)

**D**, chosen by the owner after seeing A, B and C: C with the folder and album grid from A.

- "Assign to card" works as in C: options stay open while the box waits for the card.
- The small player bar may hide while the full player controls are visible.
- Tapping a song plays its folder or album from that song on.
- Cards get their own name. The prototype suggests the title of the music (assumption).
- The 60 seconds keep running while the options and the name are edited. After a timeout the entries stay.
- A folder and an album with the same name both show up in search results.

The black bar at the top is not part of the designs. "Zustände" jumps to states that are easy to miss and stands in for the card reader.
