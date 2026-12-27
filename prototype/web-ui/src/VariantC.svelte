<script lang="ts">
  // C "Bühne": the cover sets the scene and its colour fills the screen. Shelves scroll sideways, songs live
  // in a sheet. D is the owner's pick: C with A's cover grid (grid = true) and a name for the card.
  // Assign: the options are open while the box already waits for the card.
  import { box, knownCard, MAX_VOLUME, optionText, type Screen } from './box.svelte'
  import { albums, get, length, root, search, time, type Item } from './library'
  import Cover from './Cover.svelte'
  import Icon from './Icon.svelte'
  import Range from './Range.svelte'

  let { grid = false }: { grid?: boolean } = $props()
  const tabs: [Screen, string][] = [['player', 'Player'], ['music', 'Musik'], ['cards', 'Karten'], ['settings', 'Mehr']]
  let songs = $state(false)
  let volume = $state(false)
  let list = $state<HTMLElement>()
  const hits = $derived(search(box.q))
  const none = $derived(!hits.folders.length && !hits.albums.length && !hits.songs.length)
  const tint = (i: { cover: Item['cover'] } | null) => i?.cover?.c[0] ?? '#6d6f86'
  const byArtist = (n: string) => albums.filter((a) => a.sub === n)
  const artists = [...new Set(albums.map((a) => a.sub))].filter((n) => byArtist(n).length > 1)
  const others = albums.filter((a) => !artists.includes(a.sub))

  $effect(() => {
    if (!songs || !list) return
    const row = list.querySelector<HTMLElement>('.now')
    if (row) list.scrollTop = row.offsetTop - list.clientHeight / 3
  })
  $effect(() => { void [box.screen, box.item]; songs = false; volume = false })
</script>

{#snippet shelf(items: Item[])}
  <div class={grid ? 'grid' : 'shelf'}>
    {#each items as i (i.id)}
      <button onclick={() => box.stack.push(i.id)}><span class="art"><Cover art={i.cover} /></span><b class="two">{i.title}</b>{#if grid}<small class="cut">{i.sub}</small>{/if}</button>
    {/each}
  </div>
{/snippet}

{#snippet songRow(s: Item, ctx: Item)}
  <li class:now={box.song === s}>
    <button class="hit" onclick={() => box.play(ctx, s)}><span class="grow two">{s.title}</span><small>{time(s.dur)}</small></button>
    <button class="icon" aria-label="Karte für {s.title} zuweisen" onclick={() => box.startAssign(s)}><Icon name="card" size={22} /></button>
  </li>
{/snippet}

<div class="c" style="--c:{box.screen === 'player' ? tint(box.song) : '#6b4bd8'}">
  <nav>{#each tabs as [id, name]}<button aria-current={box.screen === id ? 'page' : undefined} onclick={() => { if (id === 'music' && box.screen === 'music') { box.stack = []; box.q = '' } box.screen = id }}>{name}</button>{/each}</nav>

  {#if box.unknown}
    <div class="offer"><Icon name="card" size={30} /><span class="grow"><b>Neue Karte entdeckt</b></span><button class="pill" onclick={() => box.register()}>Registrieren</button><button class="icon" aria-label="Nicht jetzt" onclick={() => (box.unknown = false)}><Icon name="x" /></button></div>
  {/if}

  {#if box.screen === 'player'}
    {#if box.song}
      <section class="stage">
        <div class="hero"><Cover art={box.cover} />
          {#if box.heldPause}<div class="held"><Icon name="card" size={44} /><b>Karte weggenommen</b><span>Leg sie wieder auf oder drück auf Abspielen.</span></div>{/if}
        </div>
        <div class="panel">
          <h1 class="two">{box.song.title}</h1>
          <p class="cut">{box.source === 'card' ? 'Karte: ' : ''}{box.item!.title}</p>
          <Range value={box.pos} max={box.song.dur} label="Position" text={time(box.pos)} oninput={(v) => (box.pos = v)} />
          <div class="times"><span>{time(box.pos)}</span><span>{time(box.song.dur)}</span></div>
          <div class="controls">
            <button class="side" aria-expanded={volume} aria-label="Lautstärke" onclick={() => (volume = !volume)}><Icon name="vol" size={28} /></button>
            <button aria-label="Zurück" onclick={() => box.prev()}><Icon name="prev" size={34} /></button>
            <button class="play" aria-label={box.playing ? 'Pause' : 'Abspielen'} onclick={() => box.toggle()}><Icon name={box.playing ? 'pause' : 'play'} size={40} /></button>
            <button aria-label="Weiter" onclick={() => box.next()}><Icon name="next" size={34} /></button>
            <button class="side" aria-label="Titelliste" onclick={() => (songs = true)}><Icon name="list" size={28} /></button>
          </div>
          {#if volume}<div class="vol"><Range value={box.volume} max={MAX_VOLUME} label="Lautstärke" oninput={(v) => (box.volume = v)} /></div>
          {:else}<button class="count" onclick={() => (songs = true)}>Titel {box.idx + 1} von {box.list.length}</button>{/if}
        </div>
      </section>
    {:else}
      <div class="blank"><div class="slot"><Icon name="card" size={64} /></div><h1>Psst, alles still</h1><p>Leg eine Karte auf die Box oder stöbere in der Musik.</p><button class="pill big" onclick={() => (box.screen = 'music')}>Musik stöbern</button></div>
    {/if}
  {:else if box.screen === 'music'}
    <div class="scroll">
      {#if box.empty}
        <div class="blank"><div class="slot"><Icon name="music" size={64} /></div><h1>Die Box ist noch leer</h1><p>Lade Lieder und Hörspiele hoch, dann füllen sich hier die Regale.</p><button class="pill big" onclick={() => box.say('Hochladen gehört nicht zum Prototyp')}>Musik hochladen</button></div>
      {:else}
        {#if box.picking}<div class="offer"><Icon name="card" size={30} /><b class="grow">Welche Musik soll auf die neue Karte?</b><button class="icon" aria-label="Abbrechen" onclick={() => (box.picking = false)}><Icon name="x" /></button></div>{/if}
        <label class="search"><Icon name="search" size={22} /><input type="search" placeholder="Was möchtest du hören?" bind:value={box.q} /></label>
        {#if box.q.trim()}
          {#if none}<div class="blank short"><h1>Nichts gefunden</h1><p>Zu „{box.q}“ gibt es nichts auf der Box.</p><button class="pill big" onclick={() => (box.q = '')}>Alles zeigen</button></div>{/if}
          {#if hits.folders.length}<h2>Ordner</h2>{@render shelf(hits.folders)}{/if}
          {#if hits.albums.length}<h2>Alben</h2>{@render shelf(hits.albums)}{/if}
          {#if hits.songs.length}<h2>Titel</h2><ul class="songs pad">{#each hits.songs as s (s.id)}{@render songRow(s, s)}{/each}</ul>{/if}
          {#if hits.moreSongs}<p class="moreHits">und {hits.moreSongs} weitere Titel</p>{/if}
        {:else}
          <div class="chips"><button aria-pressed={box.tab === 'folders'} onclick={() => (box.tab = 'folders')}>Ordner</button><button aria-pressed={box.tab === 'albums'} onclick={() => (box.tab = 'albums')}>Alben</button></div>
          {#if grid}<div class="gap"></div>{@render shelf(box.tab === 'folders' ? root : albums)}
          {:else if box.tab === 'folders'}
            {#each root as r (r.id)}
              <button class="shelfhead" onclick={() => box.stack.push(r.id)}><h2>{r.title}</h2><small>{r.sub}</small><Icon name="right" size={20} /></button>
              {@render shelf(r.folders.length ? r.folders : [r])}
            {/each}
          {:else}
            {#each artists as n}<h2>{n}</h2>{@render shelf(byArtist(n))}{/each}
            <h2>Weitere</h2>{@render shelf(others)}
          {/if}
        {/if}
      {/if}
    </div>
  {:else}
    <div class="blank"><h1>{box.screen === 'cards' ? 'Karten' : 'Einstellungen'}</h1><p>Folgt später im gewählten Stil.</p></div>
  {/if}

  {#if box.screen !== 'player'}
    <div class="float" style="--c:{tint(box.song)}">
      {#if box.song}
        <button class="hit" onclick={() => (box.screen = 'player')}><span class="disc"><Cover art={box.cover} /></span><span class="grow"><b class="cut">{box.song.title}</b><small class="cut">{box.heldPause ? 'Karte weggenommen' : box.item!.title}</small></span></button>
        <button class="ring" style="--t:{(box.pos / box.song.dur) * 360}deg" aria-label={box.playing ? 'Pause' : 'Abspielen'} onclick={() => box.toggle()}><span><Icon name={box.playing ? 'pause' : 'play'} size={24} /></span></button>
      {:else}<span class="quiet">Gerade läuft nichts</span>{/if}
    </div>
  {/if}

  {#if songs && box.item}
    <button class="veil" aria-label="Schließen" onclick={() => (songs = false)}></button>
    <div class="sheet" role="dialog" aria-label="Titelliste">
      <div class="grip"><b class="two grow">{box.item.title}</b><button class="icon" aria-label="Schließen" onclick={() => (songs = false)}><Icon name="down" /></button></div>
      <ul class="songs" bind:this={list}>
        {#each box.list as s, i (s.id)}<li class:now={i === box.idx}><button class="hit" onclick={() => box.jump(i)}><span class="nr">{i + 1}</span><span class="grow two">{s.title}</span><small>{time(s.dur)}</small></button></li>{/each}
      </ul>
    </div>
  {/if}

  {#if box.screen === 'music' && box.open}
    {@const o = box.open}
    <div class="over" style="--c:{tint(o)}" role="dialog" aria-label={o.title}>
      {#key o.id}
        <div class="oscroll">
          <div class="ohero"><Cover art={o.cover} /></div>
          <div class="obody">
            <h1>{o.title}</h1><p>{o.sub}, {length(o.dur)}</p>
            <div class="duo"><button class="pill big" onclick={() => box.play(o)}><Icon name="play" size={22} /> Abspielen</button><button class="pill big ghost" onclick={() => box.startAssign(o)}><Icon name="card" size={24} /> Karte zuweisen</button></div>
          </div>
          {#if o.folders.length}{@render shelf(o.folders)}{/if}
          <ul class="songs pad">{#each o.own as s (s.id)}{@render songRow(s, o)}{/each}</ul>
        </div>
      {/key}
      <button class="closer" onclick={() => box.stack.pop()}><Icon name="back" />{box.stack.length > 1 ? get(box.stack[box.stack.length - 2]).title : 'Musik'}</button>
    </div>
  {/if}

  {#if box.assign}
    {@const a = box.assign}
    <div class="over assign" style="--c:{tint(a.item)}" role="dialog" aria-label="Karte zuweisen">
      <div class="ahead"><h1>{a.step === 'done' ? 'Karte ist fertig' : 'Neue Karte'}</h1>{#if a.step !== 'done'}<button class="pill ghost" onclick={() => box.cancelAssign()}>Abbrechen</button>{/if}</div>
      <!-- the card itself is the form -->
      <div class="physical" class:solid={a.step === 'done'}>
        <div class="ptop"><span class="part"><Cover art={a.item.cover} /></span>{#if grid && a.step !== 'conflict'}<label class="grow name"><small>Name der Karte</small><input id="card-name" type="text" autocomplete="off" placeholder={a.item.title} bind:value={a.name} /><small class="cut">Spielt: {a.item.title}</small></label>{:else}<b class="three">{a.item.title}</b>{/if}</div>
        {#if a.step === 'conflict'}
          <div class="conflict"><small>Auf dieser Karte ist schon:</small>{#if grid}<b>{knownCard.name}</b><small>Spielt: {knownCard.item.title}</small>{:else}<b>{knownCard.item.title}</b>{/if}<small>{optionText(knownCard.opts)}. Die gemerkte Stelle geht beim Ersetzen verloren.</small></div>
        {:else}
          <div class="opts">
            {#if a.item.kind !== 'song'}<button aria-pressed={a.opts.shuffle} onclick={() => (a.opts.shuffle = !a.opts.shuffle)}><Icon name="shuffle" />{a.opts.shuffle ? 'Zufällig' : 'Der Reihe nach'}</button>{/if}
            <button aria-pressed={a.opts.resume} onclick={() => (a.opts.resume = !a.opts.resume)}><Icon name={a.opts.resume ? 'play' : 'prev'} />{a.opts.resume ? 'Macht weiter' : 'Von vorn'}</button>
            <button aria-pressed={a.opts.volume != null} onclick={() => (a.opts.volume = a.opts.volume == null ? box.volume : null)}><Icon name="vol" />{a.opts.volume == null ? 'Lautstärke bleibt' : `Lautstärke ${a.opts.volume}`}</button>
          </div>
          {#if a.opts.volume != null}<Range value={a.opts.volume} max={MAX_VOLUME} label="Lautstärke der Karte" oninput={(v) => (a.opts.volume = v)} />{/if}
        {/if}
      </div>
      <div class="status">
        {#if a.step === 'waiting'}<div class="reader"><i></i><i></i><Icon name="card" size={40} /></div><h2>Leg jetzt eine Karte auf die Box</h2><p>Noch {a.left} Sekunden</p>
        {:else if a.step === 'conflict'}<button class="pill big" onclick={() => box.accepted()}>Ersetzen</button><button class="pill big ghost" onclick={() => box.wait()}>Andere Karte nehmen</button>
        {:else if a.step === 'timeout'}<h2>Keine Karte erkannt</h2><p>Die 60 Sekunden sind um.</p><button class="pill big" onclick={() => box.wait()}>Nochmal warten</button>
        {:else}<h2><Icon name="check" size={28} /> Gespeichert</h2><p>Änderungen oben gelten sofort.</p><button class="pill big" onclick={() => box.cancelAssign()}>Fertig</button>{/if}
      </div>
    </div>
  {/if}
  {#if box.toast}<div class="toast" role="status">{box.toast}</div>{/if}
</div>

<style>
  .c, .over, .float { --bg: light-dark(color-mix(in oklab, var(--c) 24%, white), color-mix(in oklab, var(--c) 34%, #08070c)); --up: light-dark(color-mix(in oklab, var(--c) 8%, white), color-mix(in oklab, var(--c) 55%, #0d0c12)); --ink: light-dark(color-mix(in oklab, var(--c) 35%, #0b0810), color-mix(in oklab, var(--c) 8%, white)); --dim: light-dark(color-mix(in oklab, var(--c) 35%, #2b2533), color-mix(in oklab, var(--c) 25%, white)); --fill: var(--ink); --track: light-dark(#0000002e, #ffffff3d); color: var(--ink); }
  .c { height: 100%; display: flex; flex-direction: column; background: var(--bg); font: 500 17px/1.3 'Baloo 2 Variable', sans-serif; transition: background-color 0.4s; }
  h1 { font-size: 28px; line-height: 1.1; font-weight: 750; } h2 { font-size: 21px; font-weight: 700; line-height: 1.15; } small { font-size: 15px; color: var(--dim); } p { color: var(--dim); } .grow { flex: 1; }
  .three { display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
  .icon { width: 48px; height: 48px; display: grid; place-items: center; flex: none; } .hit { display: flex; align-items: center; gap: 12px; flex: 1; min-height: 52px; }
  .pill { background: var(--ink); color: var(--bg); border-radius: 99px; min-height: 44px; padding: 0 18px; font-weight: 700; text-align: center; flex: none; } .big { min-height: 54px; font-size: 18px; display: inline-flex; align-items: center; justify-content: center; gap: 8px; } .ghost { background: var(--up); color: var(--ink); }
  nav { display: flex; flex: none; padding: 4px 12px; } nav button { padding: 0 10px; min-height: 48px; font-size: 19px; font-weight: 600; color: var(--dim); opacity: 0.85; } nav [aria-current] { font-size: 25px; font-weight: 800; color: var(--ink); opacity: 1; }
  .offer { display: flex; align-items: center; gap: 10px; background: var(--ink); color: var(--bg); margin: 0 12px 10px; padding: 8px 6px 8px 14px; border-radius: 22px; flex: none; line-height: 1.15; } .offer .pill { background: var(--bg); color: var(--ink); padding: 0 14px; }

  .stage { flex: 1; min-height: 0; display: flex; flex-direction: column; } .hero { flex: 1; min-height: 0; position: relative; } .held { position: absolute; inset: 0; background: #000b; color: #fff; display: flex; flex-direction: column; align-items: center; justify-content: center; text-align: center; padding: 24px; gap: 4px; } .held b { font-size: 24px; }
  .panel { flex: none; background: var(--bg); border-radius: 30px 30px 0 0; margin-top: -30px; position: relative; padding: 22px 22px calc(8px + env(safe-area-inset-bottom, 0px)); }
  .times { display: flex; justify-content: space-between; font-size: 15px; color: var(--dim); margin-top: -10px; } .controls { display: flex; align-items: center; justify-content: space-between; margin-top: 4px; } .controls button { width: 56px; height: 64px; display: grid; place-items: center; } .controls .play { width: 88px; height: 88px; border-radius: 50%; background: var(--ink); color: var(--bg); } .controls [aria-expanded='true'] { background: var(--up); border-radius: 20px; }
  .count { width: 100%; text-align: center; min-height: 48px; font-weight: 600; color: var(--dim); } .vol { --h: 16px; --thumb: 30px; height: 48px; }

  .scroll { flex: 1; min-height: 0; overflow-y: auto; padding-bottom: 100px; } .search { display: flex; align-items: center; gap: 10px; background: var(--up); border-radius: 99px; margin: 4px 16px 12px; padding: 0 18px; } .search input { flex: 1; height: 52px; border: 0; background: none; outline: none; } .search:focus-within { outline: 3px solid var(--ink); }
  .chips { display: flex; gap: 8px; padding: 0 16px; } .chips button { min-height: 44px; padding: 0 20px; border-radius: 99px; background: var(--up); font-weight: 600; } .chips [aria-pressed='true'] { background: var(--ink); color: var(--bg); }
  .shelfhead { display: flex; width: 100%; align-items: baseline; gap: 10px; padding: 0 16px; } .shelfhead small { flex: 1; } .shelfhead h2, .scroll > h2 { padding: 22px 0 8px; } .scroll > h2 { padding-inline: 16px; }
  .shelf { display: flex; gap: 14px; overflow-x: auto; padding: 0 16px 6px; scroll-snap-type: x proximity; scroll-padding: 16px; scrollbar-width: none; } .shelf button { width: 156px; flex: none; scroll-snap-align: start; align-self: start; } .art { display: block; height: 156px; border-radius: 24px; overflow: hidden; margin-bottom: 8px; } .shelf b { line-height: 1.15; font-weight: 600; }
  .grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 18px 14px; padding: 0 16px 6px; } .grid button { align-self: start; } .grid .art { height: auto; aspect-ratio: 1; } .grid b { line-height: 1.15; font-weight: 600; } .grid small { display: block; } .gap { height: 16px; }
  .name small { display: block; } .name input { width: 100%; height: 46px; border: 0; border-bottom: 2px solid var(--ink); background: none; font-weight: 700; outline-offset: 0; border-radius: 0; text-overflow: ellipsis; } .name input::placeholder { color: var(--dim); opacity: 1; }
  .songs li { display: flex; align-items: center; border-radius: 16px; } .pad { padding: 8px 8px 0 20px; } .now { background: var(--up); font-weight: 700; } .pad .now { margin-left: -12px; padding-left: 12px; } .nr { width: 34px; color: var(--dim); flex: none; } .moreHits { padding: 12px 20px; }
  .blank { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; text-align: center; gap: 10px; padding: 32px; } .short { padding-top: 56px; } .slot { width: 200px; height: 130px; border: 4px dashed currentColor; border-radius: 26px; display: grid; place-items: center; margin-bottom: 14px; } .blank .pill { margin-top: 10px; }

  .float { position: absolute; z-index: 6; left: 10px; right: 10px; bottom: calc(10px + env(safe-area-inset-bottom, 0px)); background: var(--bg); border-radius: 99px; display: flex; align-items: center; padding: 7px; min-height: 70px; box-shadow: 0 6px 24px #0006; } .float b { display: block; line-height: 1.2; } .float small { display: block; } .disc { width: 56px; height: 56px; border-radius: 50%; overflow: hidden; flex: none; } .quiet { padding-left: 22px; }
  .ring { width: 56px; height: 56px; border-radius: 50%; background: conic-gradient(var(--ink) var(--t), var(--track) 0); display: grid; place-items: center; flex: none; margin-left: 8px; } .ring span { width: 46px; height: 46px; border-radius: 50%; background: var(--bg); display: grid; place-items: center; }
  .veil { position: absolute; inset: 0; width: 100%; background: #0008; z-index: 8; } .sheet { position: absolute; z-index: 9; left: 0; right: 0; bottom: 0; height: 80%; background: var(--bg); border-radius: 30px 30px 0 0; display: flex; flex-direction: column; } .grip { display: flex; align-items: center; padding: 14px 12px 8px 24px; font-size: 20px; line-height: 1.15; } .sheet .songs { flex: 1; overflow-y: auto; padding: 0 12px 16px; position: relative; } .sheet li { padding: 0 12px; }

  .over { position: absolute; inset: 0; z-index: 5; background: var(--bg); } .oscroll { height: 100%; overflow-y: auto; padding-bottom: 100px; } .ohero { height: 40%; min-height: 200px; } .obody { padding: 18px 20px 14px; } .obody h1 { overflow-wrap: anywhere; hyphens: auto; } .duo { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 16px; } .duo .pill { flex: 1 1 auto; padding: 0 14px; }
  .closer { position: absolute; top: 12px; left: 12px; background: var(--bg); color: var(--ink); border-radius: 99px; min-height: 48px; padding: 0 20px 0 12px; display: flex; align-items: center; gap: 6px; font-weight: 700; }
  .assign { z-index: 12; padding: 16px 18px 20px; display: flex; flex-direction: column; overflow-y: auto; } .ahead { display: flex; justify-content: space-between; align-items: center; min-height: 48px; margin-bottom: 14px; }
  .physical { background: var(--up); border: 3px dashed var(--ink); border-radius: 30px; padding: 16px; flex: none; } .solid { border-style: solid; } .ptop { display: flex; gap: 14px; align-items: center; font-size: 21px; line-height: 1.15; } .part { width: 104px; height: 104px; border-radius: 20px; overflow: hidden; flex: none; }
  .opts { display: grid; gap: 8px; margin-top: 14px; } .opts button { display: flex; align-items: center; gap: 12px; min-height: 52px; padding: 0 16px; border-radius: 18px; background: var(--bg); font-weight: 600; } .opts [aria-pressed='true'] { background: var(--ink); color: var(--bg); } .conflict { margin-top: 14px; padding: 14px 16px; border-radius: 18px; background: var(--bg); display: grid; gap: 4px; }
  .status { flex: 1; display: flex; flex-direction: column; justify-content: center; align-items: center; text-align: center; gap: 8px; padding-top: 18px; } .status h2 { display: flex; gap: 8px; } .status .pill { width: 100%; } .reader { position: relative; width: 96px; height: 96px; display: grid; place-items: center; margin-bottom: 10px; } .reader i { position: absolute; inset: 0; border: 3px solid var(--ink); border-radius: 50%; animation: pulse 2s infinite; } .reader i + i { animation-delay: 1s; } @keyframes pulse { from { transform: scale(0.5); opacity: 1; } to { transform: scale(1.25); opacity: 0; } }
  .toast { position: absolute; z-index: 20; left: 16px; right: 16px; bottom: 96px; background: var(--ink); color: var(--bg); border-radius: 22px; padding: 14px 18px; text-align: center; }
  @media (max-height: 740px) { .part { width: 72px; height: 72px; border-radius: 14px; } .ahead { margin-bottom: 6px; } .physical { padding: 12px; } .opts { margin-top: 10px; gap: 6px; } .opts button { min-height: 46px; } .status { padding-top: 10px; gap: 4px; } .reader { width: 56px; height: 56px; margin-bottom: 4px; } }
</style>
