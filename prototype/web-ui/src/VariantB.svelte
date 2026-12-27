<script lang="ts">
  // B "Liste": everything is a list, everything you press is at the bottom. One dock holds player and
  // navigation. Folders unfold in place. Assign: the card first, then its options.
  import { box, knownCard, MAX_VOLUME, optionText, type Screen } from './box.svelte'
  import { albums, get, length, root, search, time, type Item } from './library'
  import { untrack } from 'svelte'
  import Cover from './Cover.svelte'
  import Icon from './Icon.svelte'
  import Range from './Range.svelte'

  const pages: [Screen, string, string][] = [['player', 'Player', 'player'], ['music', 'Musik', 'music'], ['cards', 'Karten', 'card'], ['settings', 'Einstellungen', 'gear']]
  let menu = $state(false)
  let opened = $state<Record<string, boolean>>({})
  let picked = $state<string | null>(null) // the song whose actions are shown
  let scroller = $state<HTMLElement>()
  const hits = $derived(search(box.q))
  const none = $derived(!hits.folders.length && !hits.albums.length && !hits.songs.length)

  // unfold what a scene asks for
  $effect(() => { const s = [...box.stack]; untrack(() => (opened = Object.fromEntries(s.map((id) => [id, true])))) })
  // long lists: keep the current song in view
  $effect(() => {
    if (box.screen !== 'player' || !scroller) return
    void box.item
    const row = scroller.querySelector<HTMLElement>(`[data-i="${box.idx}"]`)
    if (row) scroller.scrollTop = row.offsetTop + row.offsetHeight > scroller.clientHeight ? row.offsetTop - scroller.clientHeight / 3 : 0
  })
  const go = (s: Screen) => { box.screen = s; menu = false }
</script>

{#snippet song(s: Item, ctx: Item, depth: number)}
  <li>
    <div class="row" class:now={box.song === s} style="--d:{depth}">
      <button class="hit" onclick={() => box.play(ctx, s)}><span class="grow two">{s.title}</span><small>{time(s.dur)}</small></button>
      <button class="icon" aria-label="Aktionen für {s.title}" aria-expanded={picked === s.id} onclick={() => (picked = picked === s.id ? null : s.id)}><Icon name={picked === s.id ? 'up' : 'more'} size={20} /></button>
    </div>
    {#if picked === s.id}{@render actions(s, depth)}{/if}
  </li>
{/snippet}

{#snippet actions(i: Item, depth: number)}
  <div class="actions" style="--d:{depth}">
    <button class="solid" onclick={() => box.play(i)}><Icon name="play" size={18} /> {i.kind === 'song' ? 'Nur dieser Titel' : 'Abspielen'}</button>
    <button class="line" onclick={() => box.startAssign(i)}><Icon name="card" size={20} /> Karte zuweisen</button>
  </div>
{/snippet}

{#snippet branch(i: Item, depth: number)}
  <li>
    <div class="row head" class:open={opened[i.id]} style="--d:{depth}">
      <button class="hit" aria-expanded={!!opened[i.id]} onclick={() => (opened[i.id] = !opened[i.id])}>
        <span class="thumb"><Cover art={i.cover} /></span>
        <span class="grow"><b class="two">{i.title}</b><small class="cut">{i.sub}, {length(i.dur)}</small></span>
        <Icon name={opened[i.id] ? 'up' : 'down'} size={20} />
      </button>
    </div>
    {#if opened[i.id]}
      {@render actions(i, depth)}
      <ul>{#each i.folders as f (f.id)}{@render branch(f, depth + 1)}{/each}{#each i.own as s (s.id)}{@render song(s, i, depth + 1)}{/each}</ul>
    {/if}
  </li>
{/snippet}

<div class="b">
  <div class="scroll" bind:this={scroller}>
    {#if box.picking && box.screen === 'music'}
      <div class="notice"><span class="grow">Neue Karte liegt bereit. Wähle die Musik und tippe auf „Karte zuweisen“.</span><button class="icon" aria-label="Abbrechen" onclick={() => (box.picking = false)}><Icon name="x" /></button></div>
    {/if}
    {#if box.unknown}
      <div class="notice stack"><b>Unbekannte Karte aufgelegt</b><div><button class="solid dark" onclick={() => box.register()}>Registrieren</button><button class="line" onclick={() => (box.unknown = false)}>Nicht jetzt</button></div></div>
    {/if}
    {#if box.screen === 'player'}
      {#if box.song}
        <header class="top">
          <div class="cov"><Cover art={box.cover} /></div>
          <div><h1 class="three">{box.item!.title}</h1><p>Titel {box.idx + 1} von {box.list.length}</p><p>{box.heldPause ? 'Karte weggenommen' : box.source === 'card' ? 'Von einer Karte' : 'Hier gestartet'}</p></div>
        </header>
        <ol>
          {#each box.list as s, i (s.id)}
            <li data-i={i}><div class="row" class:now={i === box.idx}><button class="hit" onclick={() => box.jump(i)}><span class="nr">{i + 1}</span><span class="grow two">{s.title}</span><small>{time(s.dur)}</small></button></div></li>
          {/each}
        </ol>
      {:else}
        <div class="blank"><h1>Gerade läuft nichts.</h1><p>Leg eine Karte auf die Box oder wähle Musik aus der Liste.</p><button class="solid" onclick={() => go('music')}>Zur Musik</button></div>
      {/if}
    {:else if box.screen === 'music'}
      {#if box.empty}
        <div class="blank"><h1>Auf der Box ist noch keine Musik.</h1><p>Lade Dateien oder ganze Ordner hoch.</p><button class="solid" onclick={() => box.say('Hochladen gehört nicht zum Prototyp')}><Icon name="upload" size={20} /> Hochladen</button></div>
      {:else if box.q.trim()}
        {#if none}<div class="blank"><h1>Keine Treffer für „{box.q}“.</h1><p>Prüf die Schreibweise oder such nach einem kürzeren Wort.</p></div>{/if}
        {#if hits.folders.length}<h2>Ordner</h2><ul>{#each hits.folders as i (i.id)}{@render branch(i, 0)}{/each}</ul>{/if}
        {#if hits.albums.length}<h2>Alben</h2><ul>{#each hits.albums as i (i.id)}{@render branch(i, 0)}{/each}</ul>{/if}
        {#if hits.songs.length}<h2>Titel</h2><ul>{#each hits.songs as s (s.id)}{@render song(s, s, 0)}{/each}</ul>{/if}
        {#if hits.moreSongs}<p class="moreHits">und {hits.moreSongs} weitere Titel</p>{/if}
      {:else}
        <ul>{#each box.tab === 'folders' ? root : albums as i (i.id)}{@render branch(i, 0)}{/each}</ul>
      {/if}
    {:else}
      <div class="blank"><h1>{box.screen === 'cards' ? 'Karten' : 'Einstellungen'}</h1><p>Folgt später im gewählten Stil.</p></div>
    {/if}
  </div>

  {#if box.screen === 'music' && !box.empty}
    <div class="find">
      <label><Icon name="search" size={20} /><input type="search" placeholder="Suchen" bind:value={box.q} /></label>
      <button aria-pressed={box.tab === 'folders'} onclick={() => { box.tab = 'folders'; box.q = '' }}>Ordner</button>
      <button aria-pressed={box.tab === 'albums'} onclick={() => { box.tab = 'albums'; box.q = '' }}>Alben</button>
    </div>
  {/if}

  <div class="dock">
    {#if box.screen === 'player' && box.song}
      {#if box.heldPause}<p class="gone"><Icon name="card" /> Karte weggenommen. Abspielen geht auch ohne sie.</p>{/if}
      <b class="title two">{box.song.title}</b>
      <div class="seek"><span>{time(box.pos)}</span><Range value={box.pos} max={box.song.dur} label="Position" text={time(box.pos)} oninput={(v) => (box.pos = v)} /><span>{time(box.song.dur)}</span></div>
      <div class="controls">
        <button aria-label="Zurück" onclick={() => box.prev()}><Icon name="prev" size={34} /></button>
        <button class="play" aria-label={box.playing ? 'Pause' : 'Abspielen'} onclick={() => box.toggle()}><Icon name={box.playing ? 'pause' : 'play'} size={38} /></button>
        <button aria-label="Weiter" onclick={() => box.next()}><Icon name="next" size={34} /></button>
      </div>
      <div class="bottom"><Icon name="vol" /><Range value={box.volume} max={MAX_VOLUME} label="Lautstärke" oninput={(v) => (box.volume = v)} /><button class="nav" onclick={() => (menu = true)}><Icon name="menu" />Menü</button></div>
    {:else}
      <div class="bottom">
        {#if box.song}
          <button class="play small" aria-label={box.playing ? 'Pause' : 'Abspielen'} onclick={() => box.toggle()}><Icon name={box.playing ? 'pause' : 'play'} size={26} /></button>
          <button class="hit" onclick={() => go('player')}><span class="grow"><b class="cut">{box.song.title}</b><small class="cut">{box.heldPause ? 'Karte weggenommen' : `${box.idx + 1} von ${box.list.length}, noch ${time(box.song.dur - box.pos)}`}</small></span></button>
        {:else}<span class="grow">Nichts läuft</span>{/if}
        <button class="nav" onclick={() => (menu = true)}><Icon name="menu" />Menü</button>
      </div>
    {/if}
  </div>

  {#if menu}
    <div class="full menu" role="dialog" aria-label="Menü">
      <div class="space"></div>
      {#each pages as [id, name, icon]}<button aria-current={box.screen === id ? 'page' : undefined} onclick={() => go(id)}><Icon name={icon} size={30} />{name}</button>{/each}
      <button class="close" onclick={() => (menu = false)}><Icon name="x" size={30} />Schließen</button>
    </div>
  {/if}

  {#if box.assign}
    {@const a = box.assign}
    <div class="full assign" class:blue={a.step === 'waiting'} role="dialog" aria-label="Karte zuweisen">
      {#if a.step === 'waiting'}
        <h1>Leg die Karte auf die Box.</h1>
        <p>Für <b>{a.item.title}</b>. Wie sie spielt, stellst du danach ein.</p>
        <div class="count" aria-hidden="true">{a.left}</div>
        <p>Sekunden Zeit</p>
        <button class="line" onclick={() => box.cancelAssign()}>Abbrechen</button>
      {:else if a.step === 'conflict'}
        <h1>Diese Karte hat schon Musik.</h1>
        <div class="old"><span class="thumb"><Cover art={knownCard.item.cover} /></span><span class="grow"><b>{knownCard.item.title}</b><small>{optionText(knownCard.opts)}</small></span></div>
        <p>Soll sie stattdessen <b>{a.item.title}</b> spielen? Ihre gemerkte Stelle geht dabei verloren.</p>
        <div class="space"></div>
        <button class="solid" onclick={() => box.accepted()}>Ja, ersetzen</button>
        <button class="line" onclick={() => box.wait()}>Andere Karte auflegen</button>
        <button class="line" onclick={() => box.cancelAssign()}>Abbrechen</button>
      {:else if a.step === 'timeout'}
        <h1>Es kam keine Karte.</h1><p>Die Box hat 60 Sekunden gewartet.</p><div class="space"></div>
        <button class="solid" onclick={() => box.wait()}>Nochmal warten</button><button class="line" onclick={() => box.cancelAssign()}>Abbrechen</button>
      {:else if a.step === 'options'}
        <h1>Karte erkannt.</h1><p>So spielt sie <b>{a.item.title}</b>:</p>
        <div class="space"></div>
        {#if a.item.kind !== 'song'}<label class="check"><span class="grow"><b>Zufällige Reihenfolge</b><small>{a.opts.shuffle ? 'Gemischt' : 'Der Reihe nach'}</small></span><input type="checkbox" role="switch" bind:checked={a.opts.shuffle} /></label>{/if}
        <label class="check"><span class="grow"><b>Weitermachen, wo sie aufgehört hat</b><small>{a.opts.resume ? 'Merkt sich die Stelle' : 'Beginnt immer von vorn'}</small></span><input type="checkbox" role="switch" bind:checked={a.opts.resume} /></label>
        <label class="check"><span class="grow"><b>Eigene Lautstärke</b><small>{a.opts.volume == null ? 'Lautstärke bleibt, wie sie ist' : `Stellt auf ${a.opts.volume}`}</small></span><input type="checkbox" role="switch" checked={a.opts.volume != null} onchange={(e) => (a.opts.volume = e.currentTarget.checked ? box.volume : null)} /></label>
        {#if a.opts.volume != null}<Range value={a.opts.volume} max={MAX_VOLUME} label="Lautstärke der Karte" oninput={(v) => (a.opts.volume = v)} />{/if}
        <button class="solid" onclick={() => box.confirmOptions()}>Speichern</button>
        <button class="line" onclick={() => box.cancelAssign()}>Verwerfen</button>
      {:else}
        <h1>Gespeichert.</h1><p>Die Karte spielt jetzt <b>{a.item.title}</b>.</p><p>{optionText(a.opts, a.item.kind === 'song')}</p><div class="space"></div>
        <button class="solid" onclick={() => box.cancelAssign()}>Fertig</button>
      {/if}
    </div>
  {/if}
  {#if box.toast}<div class="toast" role="status">{box.toast}</div>{/if}
</div>

<style>
  .b { --bg: light-dark(#fff, #0b0d14); --ink: light-dark(#0b0d14, #f2f4ff); --dim: light-dark(#565b6e, #a4aac2); --rule: light-dark(#d9dce8, #262b3d); --blue: #1b3fe0; --act: light-dark(#1b3fe0, #8fa6ff); --sun: #ffd83d;
    height: 100%; display: flex; flex-direction: column; background: var(--bg); color: var(--ink); font: 17px/1.35 'Atkinson Hyperlegible Next Variable', sans-serif; }
  .scroll { flex: 1; min-height: 0; overflow-y: auto; position: relative; } ol { margin: 0; padding: 0; list-style: none; }
  h1 { font-size: 30px; line-height: 1.1; font-weight: 750; } h2 { font-size: 15px; padding: 18px 16px 6px; color: var(--dim); } small { font-size: 14px; color: var(--dim); display: block; } p { color: var(--dim); } p b { color: inherit; }
  .grow { flex: 1; } .space { flex: 1; } .icon { width: 48px; min-height: 48px; display: grid; place-items: center; flex: none; }
  .hit { display: flex; align-items: center; gap: 12px; flex: 1; min-height: 52px; }
  .row { display: flex; align-items: center; border-bottom: 1px solid var(--rule); padding-left: calc(16px + var(--d, 0) * 14px); } .row .hit { padding: 6px 0; } .row > .hit:last-child { padding-right: 16px; }
  .head b { line-height: 1.2; } .open { background: light-dark(#eef1ff, #161b30); } .thumb { width: 44px; height: 44px; flex: none; }
  .now { background: var(--sun); color: #0b0d14; font-weight: 700; } .now small, .now .nr { color: #0b0d14; } .nr { width: 34px; color: var(--dim); font-variant-numeric: tabular-nums; flex: none; }
  .solid, .line { min-height: 48px; padding: 0 16px; display: inline-flex; gap: 8px; align-items: center; justify-content: center; font-weight: 700; border-radius: 6px; text-align: center; } .solid { background: var(--blue); color: #fff; } .line { box-shadow: inset 0 0 0 2px currentColor; } .dark { background: #0b0d14; }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; padding: 10px 16px 12px calc(16px + var(--d) * 14px); border-bottom: 1px solid var(--rule); background: light-dark(#eef1ff, #161b30); } .actions button { flex: 1 1 auto; padding: 0 10px; }
  .top { display: flex; gap: 16px; padding: 16px; align-items: center; } .cov { width: 112px; height: 112px; flex: none; } .top h1 { font-size: 21px; margin-bottom: 6px; overflow-wrap: anywhere; hyphens: auto; }
  .blank { padding: 40px 20px; display: grid; gap: 14px; justify-items: start; overflow-wrap: anywhere; } .moreHits { padding: 14px 16px; }
  .notice { position: sticky; top: 0; z-index: 3; background: var(--sun); color: #0b0d14; display: flex; align-items: center; padding: 8px 6px 8px 16px; font-weight: 600; } .notice.stack { display: grid; gap: 10px; padding: 14px 16px; } .notice div { display: flex; gap: 8px; } .notice div button { flex: 1; }

  .find { flex: none; display: flex; border-top: 1px solid var(--rule); } .find label { flex: 1; display: flex; align-items: center; gap: 8px; padding-left: 16px; } .find input { width: 100%; height: 52px; border: 0; background: none; outline: none; } .find label:focus-within { box-shadow: inset 0 0 0 2px var(--act); }
  .find button { padding: 0 14px; font-weight: 600; color: var(--dim); } .find [aria-pressed='true'] { color: var(--act); box-shadow: inset 0 -4px var(--act); }
  .dock { flex: none; background: var(--blue); color: #fff; padding: 10px 14px calc(10px + env(safe-area-inset-bottom, 0px)); --fill: #fff; --track: #ffffff55; } .dock small { color: #d9e0ff; } .dock b { font-weight: 700; } .dock b.cut { display: block; }
  .seek span { flex: none; } .gone { background: var(--sun); color: #0b0d14; margin: -10px -14px 8px; padding: 10px 14px; display: flex; gap: 10px; align-items: center; font-size: 16px; font-weight: 600; }
  .three { display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
  .title { font-size: 20px; line-height: 1.2; padding-top: 4px; } .seek { display: flex; align-items: center; gap: 10px; font-size: 14px; font-variant-numeric: tabular-nums; }
  .controls { display: flex; gap: 10px; } .controls button { flex: 1; height: 68px; display: grid; place-items: center; background: #ffffff24; border-radius: 6px; } .controls .play { flex: 1.5; } .play { background: #fff !important; color: var(--blue); }
  .bottom { display: flex; align-items: center; gap: 12px; } .controls + .bottom { margin-top: 10px; } .small { width: 52px; height: 52px; border-radius: 6px; display: grid; place-items: center; flex: none; } .nav { display: flex; align-items: center; gap: 8px; min-height: 52px; padding: 0 0 0 8px; font-weight: 700; flex: none; }

  .full { position: absolute; inset: 0; z-index: 10; display: flex; flex-direction: column; overflow-y: auto; } .menu { background: var(--blue); color: #fff; padding: 20px; } .menu button { display: flex; align-items: center; gap: 18px; min-height: 72px; font-size: 28px; font-weight: 700; border-top: 1px solid #ffffff40; } .menu [aria-current] { color: var(--sun); } .menu .close { font-size: 20px; }
  .assign { background: var(--bg); padding: 28px 20px 20px; gap: 12px; } .assign h1 { font-size: 36px; } .assign p b { color: var(--ink); } .blue { background: var(--blue); color: #fff; } .blue p, .blue p b { color: #fff; }
  .count { flex: 1; display: grid; align-content: end; font-size: 190px; line-height: 0.85; font-weight: 800; font-variant-numeric: tabular-nums; letter-spacing: -0.04em; color: var(--sun); } .old { display: flex; gap: 14px; align-items: center; padding: 14px 0; border-block: 1px solid var(--rule); } .old .thumb { width: 64px; height: 64px; }
  .check { display: flex; align-items: center; gap: 14px; min-height: 68px; border-top: 1px solid var(--rule); cursor: pointer; } .check input { appearance: none; width: 58px; height: 34px; flex: none; margin: 0; border-radius: 99px; background: light-dark(#8a90a6, #535a75); position: relative; cursor: pointer; } .check input::after { content: ''; position: absolute; width: 26px; height: 26px; border-radius: 50%; top: 4px; left: 4px; background: #fff; transition: left 0.15s; } .check input:checked { background: var(--act); } .check input:checked::after { left: 28px; }
  .assign { --fill: var(--act); --track: var(--rule); --h: 10px; --thumb: 28px; }
  .toast { position: absolute; z-index: 20; left: 0; right: 0; top: 0; background: var(--ink); color: var(--bg); padding: 14px 16px; }
</style>
