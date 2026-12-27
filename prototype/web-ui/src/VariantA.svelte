<script lang="ts">
  // A "Regal": tab bar, cover grid, one page per folder. Assign: options first, then the card.
  import { box, knownCard, MAX_VOLUME, optionText, type Screen } from './box.svelte'
  import { albums, get, length, root, search, time, type Item } from './library'
  import Cover from './Cover.svelte'
  import Icon from './Icon.svelte'
  import Range from './Range.svelte'

  const tabs: [Screen, string, string][] = [['player', 'Player', 'player'], ['music', 'Musik', 'music'], ['cards', 'Karten', 'card'], ['settings', 'Einstellungen', 'gear']]
  let menu = $state<Item | null>(null)
  let current = $state<HTMLElement>()
  let scroller = $state<HTMLElement>()
  let scrolled = $state(false) // the player bar takes over once the big controls are out of view
  const hits = $derived(search(box.q))
  const none = $derived(!hits.folders.length && !hits.albums.length && !hits.songs.length)

  // a new page starts at the top
  $effect(() => { void [box.screen, box.stack.length, box.tab]; if (scroller) scroller.scrollTop = 0 })
  const toCurrent = () => scroller!.scrollTo({ top: current!.offsetTop - 90, behavior: 'smooth' })
  const assign = (i: Item) => { menu = null; box.startAssign(i) }
</script>

{#snippet grid(items: Item[])}
  <div class="grid">
    {#each items as i (i.id)}
      <button class="tile" onclick={() => box.stack.push(i.id)}>
        <span class="art"><Cover art={i.cover} /></span>
        <b class="two">{i.title}</b><small class="cut">{i.sub}</small>
      </button>
    {/each}
  </div>
{/snippet}

{#snippet songRow(s: Item, ctx: Item, nr: number | null)}
  <li class="song" class:now={box.song === s}>
    <button class="hit" onclick={() => box.play(ctx, s)}>
      {#if nr}<span class="nr">{nr}</span>{:else}<span class="thumb"><Cover art={s.cover} /></span>{/if}
      <span class="grow"><span class="two">{s.title}</span>{#if !nr}<small class="cut">{s.sub}</small>{/if}</span>
      <small>{time(s.dur)}</small>
    </button>
    <button class="icon" aria-label="Mehr zu {s.title}" onclick={() => (menu = s)}><Icon name="more" size={20} /></button>
  </li>
{/snippet}

<div class="a">
  <div class="scroll" bind:this={scroller} onscroll={(e) => (scrolled = e.currentTarget.scrollTop > 380)}>
    {#if box.screen === 'player'}
      {#if !box.song}
        <div class="blank">
          <div class="ghost"><Icon name="card" size={72} /></div>
          <h1>Gerade läuft nichts</h1>
          <p>Leg eine Karte auf die Box oder such dir Musik aus.</p>
          <button class="primary" onclick={() => (box.screen = 'music')}>Musik aussuchen</button>
        </div>
      {:else}
        <section class="player">
          <p class="from" class:held={box.heldPause}>
            <Icon name={box.source === 'card' ? 'card' : 'music'} size={18} />
            {box.heldPause ? 'Pausiert, Karte weggenommen' : box.source === 'card' ? 'Von einer Karte' : 'Hier gestartet'}
          </p>
          <div class="big"><Cover art={box.cover} /></div>
          <h1 class="two">{box.song.title}</h1>
          <p class="album two">{box.item!.title}</p>
          <Range value={box.pos} max={box.song.dur} label="Position" text={time(box.pos)} oninput={(v) => (box.pos = v)} />
          <div class="times"><span>{time(box.pos)}</span><span>{time(box.song.dur)}</span></div>
          <div class="controls">
            <button aria-label="Zurück" onclick={() => box.prev()}><Icon name="prev" size={32} /></button>
            <button class="play" aria-label={box.playing ? 'Pause' : 'Abspielen'} onclick={() => box.toggle()}><Icon name={box.playing ? 'pause' : 'play'} size={36} /></button>
            <button aria-label="Weiter" onclick={() => box.next()}><Icon name="next" size={32} /></button>
          </div>
          <div class="vol"><Icon name="volLow" /><Range value={box.volume} max={MAX_VOLUME} label="Lautstärke" oninput={(v) => (box.volume = v)} /><Icon name="vol" /></div>
          <button class="jump" onclick={toCurrent}><b>Titel {box.idx + 1} von {box.list.length}</b><Icon name="down" size={20} /></button>
          <ol>
            {#each box.list as s, i (s.id)}
              {#if i === box.idx}
                <li class="song now" bind:this={current}><button class="hit" onclick={() => box.jump(i)}><span class="nr"><Icon name={box.playing ? 'play' : 'pause'} size={16} /></span><span class="grow two">{s.title}</span><small>{time(s.dur)}</small></button></li>
              {:else}
                <li class="song"><button class="hit" onclick={() => box.jump(i)}><span class="nr">{i + 1}</span><span class="grow two">{s.title}</span><small>{time(s.dur)}</small></button></li>
              {/if}
            {/each}
          </ol>
        </section>
      {/if}
    {:else if box.screen === 'music'}
      {#if box.picking}
        <div class="pick"><Icon name="card" /><span class="grow">Neue Karte liegt bereit. Such die Musik dafür aus.</span><button class="icon" aria-label="Abbrechen" onclick={() => (box.picking = false)}><Icon name="x" /></button></div>
      {/if}
      {#if box.empty}
        <div class="blank">
          <div class="ghost"><Icon name="music" size={72} /></div>
          <h1>Noch keine Musik</h1>
          <p>Lade Lieder, Hörspiele oder ganze Ordner auf die Box.</p>
          <button class="primary" onclick={() => box.say('Hochladen gehört nicht zum Prototyp')}><Icon name="upload" /> Musik hochladen</button>
        </div>
      {:else if box.open}
        {@const o = box.open}
        <header class="bar"><button class="icon" aria-label="Zurück" onclick={() => box.stack.pop()}><Icon name="back" /></button><span class="cut">{box.stack.length > 1 ? get(box.stack[box.stack.length - 2]).title : 'Musik'}</span></header>
        <section class="detail">
          <div class="head"><div class="art"><Cover art={o.cover} /></div><div><h1>{o.title}</h1><p>{o.sub}</p><p>{length(o.dur)}</p></div></div>
          <div class="actions">
            <button class="primary" onclick={() => box.play(o)}><Icon name="play" size={20} /> Abspielen</button>
            <button class="second" onclick={() => assign(o)}><Icon name="card" size={22} /> Karte zuweisen</button>
          </div>
          {#if o.folders.length}{@render grid(o.folders)}{/if}
          <ol>{#each o.own as s, i (s.id)}{@render songRow(s, o, i + 1)}{/each}</ol>
        </section>
      {:else}
        <section class="music">
          <header><h1>Musik</h1><button class="icon" aria-label="Hochladen" onclick={() => box.say('Hochladen gehört nicht zum Prototyp')}><Icon name="upload" /></button></header>
          <label class="search"><Icon name="search" size={20} /><input type="search" placeholder="Suchen" bind:value={box.q} /></label>
          {#if box.q.trim()}
            {#if none}
              <div class="nohits"><h2>Nichts gefunden zu „{box.q}“</h2><p>Prüf die Schreibweise oder such nach einem kürzeren Wort.</p><button class="second" onclick={() => (box.q = '')}>Suche leeren</button></div>
            {/if}
            {#if hits.folders.length}<h2>Ordner</h2>{@render grid(hits.folders)}{/if}
            {#if hits.albums.length}<h2>Alben</h2>{@render grid(hits.albums)}{/if}
            {#if hits.songs.length}<h2>Titel</h2><ol>{#each hits.songs as s (s.id)}{@render songRow(s, s, null)}{/each}</ol>{/if}
            {#if hits.moreSongs}<p class="moreHits">und {hits.moreSongs} weitere Titel</p>{/if}
          {:else}
            <div class="seg" role="group" aria-label="Ansicht">
              <button aria-pressed={box.tab === 'folders'} onclick={() => (box.tab = 'folders')}>Ordner</button>
              <button aria-pressed={box.tab === 'albums'} onclick={() => (box.tab = 'albums')}>Alben</button>
            </div>
            {@render grid(box.tab === 'folders' ? root : albums)}
          {/if}
        </section>
      {/if}
    {:else}
      <div class="blank"><h1>{box.screen === 'cards' ? 'Karten' : 'Einstellungen'}</h1><p>Folgt später im gewählten Stil.</p></div>
    {/if}
  </div>

  {#if box.screen !== 'player' || scrolled}<div class="mini">
    {#if box.song}
      <button class="hit" onclick={() => (box.screen = 'player')}>
        <span class="thumb"><Cover art={box.cover} /></span>
        <span class="grow"><b class="cut">{box.song.title}</b><small class="cut">{box.heldPause ? 'Karte weggenommen' : box.item!.title}</small></span>
      </button>
      <button class="icon" aria-label={box.playing ? 'Pause' : 'Abspielen'} onclick={() => box.toggle()}><Icon name={box.playing ? 'pause' : 'play'} size={28} /></button>
      <i style="width:{(box.pos / box.song.dur) * 100}%"></i>
    {:else}<span class="quiet">Gerade läuft nichts</span>{/if}
  </div>{/if}
  <nav>
    {#each tabs as [id, name, icon]}
      <button aria-current={box.screen === id ? 'page' : undefined} onclick={() => { if (id === 'music' && box.screen === 'music') { box.stack = []; box.q = '' } box.screen = id }}><Icon name={icon} />{name}</button>
    {/each}
  </nav>

  {#if menu}
    <button class="veil" aria-label="Schließen" onclick={() => (menu = null)}></button>
    <div class="sheet" role="dialog" aria-label={menu.title}>
      <div class="what"><span class="thumb"><Cover art={menu.cover} /></span><b class="two">{menu.title}</b></div>
      <button class="line" onclick={() => { box.play(menu!); menu = null }}><Icon name="play" /> Nur diesen Titel abspielen</button>
      <button class="line" onclick={() => assign(menu!)}><Icon name="card" /> Karte zuweisen</button>
    </div>
  {/if}

  {#if box.assign}
    {@const a = box.assign}
    <div class="veil"></div>
    <div class="sheet" role="dialog" aria-label="Karte zuweisen">
      {#if a.step === 'options'}
        <div class="what"><span class="thumb"><Cover art={a.item.cover} /></span><span class="grow"><small>Karte zuweisen</small><b class="two">{a.item.title}</b></span></div>
        {#if a.item.kind !== 'song'}
          <h3>Reihenfolge</h3>
          <div class="seg"><button aria-pressed={!a.opts.shuffle} onclick={() => (a.opts.shuffle = false)}>Der Reihe nach</button><button aria-pressed={a.opts.shuffle} onclick={() => (a.opts.shuffle = true)}>Zufällig</button></div>
        {/if}
        <h3>Beim Auflegen</h3>
        <div class="seg"><button aria-pressed={a.opts.resume} onclick={() => (a.opts.resume = true)}>Weitermachen</button><button aria-pressed={!a.opts.resume} onclick={() => (a.opts.resume = false)}>Von vorn</button></div>
        <h3>Lautstärke</h3>
        <div class="seg"><button aria-pressed={a.opts.volume == null} onclick={() => (a.opts.volume = null)}>Nicht ändern</button><button aria-pressed={a.opts.volume != null} onclick={() => (a.opts.volume ??= box.volume)}>Festlegen</button></div>
        {#if a.opts.volume != null}<div class="vol"><Range value={a.opts.volume} max={MAX_VOLUME} label="Lautstärke der Karte" oninput={(v) => (a.opts.volume = v)} /><b class="num">{a.opts.volume}</b></div>{/if}
        <button class="primary full" onclick={() => box.confirmOptions()}>{a.card ? 'Speichern' : 'Weiter: Karte auflegen'}</button>
        <button class="plain full" onclick={() => box.cancelAssign()}>Abbrechen</button>
      {:else if a.step === 'waiting'}
        <div class="center">
          <div class="ring" style="--t:{(a.left / 60) * 360}deg"><span><Icon name="card" size={56} /></span></div>
          <h2>Leg jetzt die Karte auf die Box</h2>
          <p>Noch {a.left} Sekunden. Die Karte spielt dabei nichts ab.</p>
          <button class="plain full" onclick={() => box.cancelAssign()}>Abbrechen</button>
        </div>
      {:else if a.step === 'conflict'}
        <h2>Diese Karte ist schon registriert</h2>
        <div class="swap">
          <div><span class="thumb"><Cover art={knownCard.item.cover} /></span><span class="grow"><small>Bisher</small><b class="two">{knownCard.item.title}</b><small>{optionText(knownCard.opts)}</small></span></div>
          <div><span class="thumb"><Cover art={a.item.cover} /></span><span class="grow"><small>Neu</small><b class="two">{a.item.title}</b><small>{optionText(a.opts, a.item.kind === 'song')}</small></span></div>
        </div>
        <p>Beim Ersetzen vergisst die Karte, wo sie stehen geblieben war.</p>
        <button class="primary full" onclick={() => box.accepted()}>Ersetzen</button>
        <button class="second full" onclick={() => box.wait()}>Andere Karte auflegen</button>
        <button class="plain full" onclick={() => box.cancelAssign()}>Abbrechen</button>
      {:else if a.step === 'timeout'}
        <div class="center"><h2>Keine Karte erkannt</h2><p>Die Box hat 60 Sekunden gewartet. Deine Auswahl ist noch da.</p>
          <button class="primary full" onclick={() => box.wait()}>Nochmal versuchen</button><button class="plain full" onclick={() => box.cancelAssign()}>Abbrechen</button></div>
      {:else}
        <div class="center"><div class="ok"><Icon name="check" size={48} /></div><h2>Karte registriert</h2><p><b>{a.item.title}</b><br />{optionText(a.opts, a.item.kind === 'song')}</p>
          <button class="primary full" onclick={() => box.cancelAssign()}>Fertig</button></div>
      {/if}
    </div>
  {:else if box.unknown}
    <button class="veil" aria-label="Schließen" onclick={() => (box.unknown = false)}></button>
    <div class="sheet" role="dialog" aria-label="Unbekannte Karte">
      <h2>Unbekannte Karte aufgelegt</h2><p>Möchtest du sie registrieren? Dann such als Nächstes die Musik dafür aus.</p>
      <button class="primary full" onclick={() => box.register()}>Karte registrieren</button>
      <button class="plain full" onclick={() => (box.unknown = false)}>Nicht jetzt</button>
    </div>
  {/if}
  {#if box.toast}<div class="toast" role="status">{box.toast}</div>{/if}
</div>

<style>
  .a { --bg: light-dark(#fff, #17111a); --ink: light-dark(#21131f, #f8eff5); --soft: light-dark(#f5edf2, #2a202d); --dim: light-dark(#745f6e, #b9a5b4); --hot: light-dark(#c9134f, #ff5d8f); --on: light-dark(#fff, #2b0312);
    height: 100%; display: flex; flex-direction: column; background: var(--bg); color: var(--ink); font: 16px/1.4 'Figtree Variable', sans-serif; --fill: var(--hot); --track: light-dark(#e6d8e0, #46384a); }
  .scroll { flex: 1; min-height: 0; overflow-y: auto; position: relative; }
  h1 { font-size: 26px; line-height: 1.15; font-weight: 800; } h2 { font-size: 20px; font-weight: 750; line-height: 1.2; } h3 { font-size: 14px; font-weight: 600; color: var(--dim); margin: 16px 0 6px; }
  small { font-size: 14px; color: var(--dim); display: block; } p { color: var(--dim); } ol { margin: 0; padding: 0; list-style: none; }
  .grow { flex: 1; } .icon { width: 48px; height: 48px; display: grid; place-items: center; flex: none; }
  .hit { display: flex; align-items: center; gap: 12px; flex: 1; min-height: 52px; }
  .thumb { width: 48px; height: 48px; border-radius: 8px; overflow: hidden; flex: none; }
  .primary, .second, .plain { min-height: 50px; padding: 0 18px; border-radius: 14px; font-weight: 700; display: inline-flex; align-items: center; justify-content: center; gap: 8px; text-align: center; }
  .primary { background: var(--hot); color: var(--on); } .second { background: var(--soft); } .plain { color: var(--dim); } .full { width: 100%; margin-top: 10px; }

  .player { padding: 14px 24px 24px; }
  .from { display: flex; align-items: center; justify-content: center; gap: 8px; font-size: 14px; font-weight: 600; min-height: 32px; }
  .held { background: var(--soft); color: var(--hot); border-radius: 99px; }
  .big { aspect-ratio: 1; border-radius: 20px; overflow: hidden; margin: 12px auto 18px; width: clamp(150px, calc(100dvh - 455px), 100%); }
  .album { margin: 4px 0 6px; } .times { display: flex; justify-content: space-between; font-size: 14px; color: var(--dim); margin-top: -10px; font-variant-numeric: tabular-nums; }
  .controls { display: flex; justify-content: center; align-items: center; gap: 24px; margin: 6px 0; } .controls button { width: 64px; height: 64px; display: grid; place-items: center; }
  .controls .play { width: 80px; height: 80px; border-radius: 50%; background: var(--hot); color: var(--on); }
  .vol { display: flex; align-items: center; gap: 12px; color: var(--dim); } .num { width: 2em; text-align: right; color: var(--ink); }
  .jump { display: flex; width: 100%; justify-content: space-between; align-items: center; min-height: 52px; margin-top: 10px; }
  .song { display: flex; align-items: center; } .nr { width: 32px; color: var(--dim); font-variant-numeric: tabular-nums; flex: none; }
  .song .hit { padding: 6px 0; } .now, .now .nr, .now small { color: var(--hot); font-weight: 700; }

  .music { padding: 14px 20px 24px; } .music header { display: flex; justify-content: space-between; align-items: center; } .music h2 { margin: 22px 0 10px; }
  .search { display: flex; align-items: center; gap: 10px; background: var(--soft); border-radius: 14px; padding: 0 14px; margin: 4px 0 12px; } .search input { flex: 1; height: 48px; border: 0; background: none; outline: none; }
  .search:focus-within { outline: 2px solid var(--hot); }
  .seg { display: flex; background: var(--soft); border-radius: 14px; padding: 4px; } .seg button { flex: 1; min-height: 44px; text-align: center; border-radius: 11px; font-weight: 600; color: var(--dim); } .seg [aria-pressed='true'] { background: var(--bg); color: var(--ink); box-shadow: 0 1px 4px #0003; }
  .grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px 16px; margin-top: 18px; } .tile { display: block; align-self: start; } .art { display: block; aspect-ratio: 1; border-radius: 16px; overflow: hidden; } .tile b { margin-top: 8px; line-height: 1.25; }
  .bar { position: sticky; top: 0; background: var(--bg); display: flex; align-items: center; padding: 4px 8px; z-index: 1; color: var(--dim); font-weight: 600; }
  .detail { padding: 4px 20px 24px; } .head { display: flex; gap: 16px; align-items: center; } .head .art { width: 124px; flex: none; } .head h1 { font-size: 21px; margin-bottom: 6px; overflow-wrap: anywhere; hyphens: auto; }
  .actions { display: flex; gap: 10px; margin: 18px 0 10px; } .actions button { flex: 1 1 auto; padding: 0 12px; }
  .nohits { padding: 20px 0; } .nohits p { margin: 4px 0 16px; } .moreHits { padding: 12px 0; }
  .pick { position: sticky; top: 0; z-index: 2; display: flex; align-items: center; gap: 12px; background: var(--hot); color: var(--on); padding: 6px 8px 6px 20px; font-weight: 600; }
  .blank { min-height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: center; text-align: center; padding: 32px; gap: 10px; } .blank .primary { margin-top: 12px; } .ghost { width: 148px; height: 148px; border-radius: 50%; background: var(--soft); color: var(--hot); display: grid; place-items: center; margin-bottom: 12px; }

  .mini { flex: none; display: flex; align-items: center; position: relative; background: var(--soft); padding: 6px 8px 6px 12px; min-height: 64px; } .mini i { position: absolute; left: 0; top: 0; height: 3px; background: var(--hot); } .mini b { display: block; } .quiet { color: var(--dim); padding-left: 8px; }
  nav { flex: none; display: flex; padding-bottom: env(safe-area-inset-bottom, 0); } nav button { flex: 1 1 auto; display: flex; flex-direction: column; align-items: center; gap: 2px; padding: 8px 2px; font-size: 13px; font-weight: 600; color: var(--dim); } nav [aria-current] { color: var(--hot); }

  .veil { position: absolute; inset: 0; background: #0009; z-index: 10; width: 100%; }
  .sheet { position: absolute; left: 0; right: 0; bottom: 0; z-index: 11; background: var(--bg); border-radius: 24px 24px 0 0; padding: 22px 20px calc(16px + env(safe-area-inset-bottom, 0px)); max-height: 94%; overflow-y: auto; animation: up 0.2s ease-out; } @keyframes up { from { transform: translateY(40%); } }
  .sheet h2 { margin-bottom: 8px; } .what, .swap > div { display: flex; gap: 14px; align-items: center; } .what { margin-bottom: 6px; } .what .thumb { width: 60px; height: 60px; } .line { display: flex; gap: 16px; align-items: center; width: 100%; min-height: 54px; font-weight: 600; }
  .center { text-align: center; } .swap { display: grid; gap: 14px; margin: 14px 0; }
  .ring { width: 172px; height: 172px; margin: 8px auto 20px; border-radius: 50%; background: conic-gradient(var(--hot) var(--t), var(--track) 0); display: grid; place-items: center; } .ring span { width: 152px; height: 152px; border-radius: 50%; background: var(--bg); color: var(--hot); display: grid; place-items: center; }
  .ok { width: 96px; height: 96px; border-radius: 50%; background: var(--hot); color: var(--on); display: grid; place-items: center; margin: 4px auto 16px; }
  .toast { position: absolute; z-index: 20; left: 20px; right: 20px; bottom: 150px; background: var(--ink); color: var(--bg); padding: 14px 18px; border-radius: 14px; text-align: center; }
</style>
