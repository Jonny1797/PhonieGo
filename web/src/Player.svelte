<script lang="ts">
  import { box } from './box.svelte'
  import { t } from './i18n'
  import { time } from './format'
  import Icon from './Icon.svelte'
  import Cover from './Cover.svelte'

  let sheet = $state(false)
  // While the slider is dragged, it shows the thumb's place, not the box's.
  let dragging = $state<number | null>(null)
  let volumeDrag = $state<number | null>(null)

  const s = $derived(box.state)
  const title = $derived(box.title(s.song, s.queue, s.song_index))
  const artist = $derived(s.queue[s.song_index]?.artist ?? '')
  const playing = $derived(s.playback === 'play')
  const idle = $derived(s.playback === 'stop')
  const shown = $derived(dragging ?? box.elapsed)
</script>

<Cover label={title || t('player.nothing')} />

<div class="titles">
  {#if idle}
    <h1>{t('player.nothing')}</h1>
    <p>{t('player.nothingHint')}</p>
  {:else}
    <h1 data-testid="title">{title}</h1>
    <p>{artist || t('player.songOf', { n: s.song_index + 1, total: s.queue.length })}</p>
  {/if}
</div>

<div class="progress">
  <input
    type="range" min="0" max={s.duration || 1} step="1" value={shown} disabled={idle}
    aria-label={t('player.progress')}
    oninput={(e) => (dragging = +e.currentTarget.value)}
    onchange={(e) => { box.seek(+e.currentTarget.value); dragging = null }}
  />
  <span>{time(shown)}</span><span>{time(s.duration)}</span>
</div>

<div class="controls">
  <button aria-label={t('player.previous')} disabled={idle} onclick={() => box.command('previous')}><Icon name="prev" size={30} /></button>
  <button class="main" aria-label={playing ? t('player.pause') : t('player.play')} onclick={() => box.command('play_pause')}>
    <Icon name={playing ? 'pause' : 'play'} size={36} />
  </button>
  <button aria-label={t('player.next')} disabled={idle || (s.repeat !== 'all' && s.song_index + 1 >= s.queue.length)} onclick={() => box.command('next')}><Icon name="next" size={30} /></button>
</div>

<div class={["row", s.muted && "muted"]}>
  <button class="mute" aria-label={t('player.mute')} aria-pressed={s.muted} onclick={() => box.setMuted(!s.muted)}>
    <Icon name={s.muted ? 'mute' : 'vol'} />
  </button>
  <input
    type="range" min="0" max={s.max_volume} step="1" value={volumeDrag ?? s.volume}
    aria-label={t('player.volume')}
    oninput={(e) => { volumeDrag = +e.currentTarget.value; box.setVolume(volumeDrag) }}
    onchange={() => (volumeDrag = null)}
  />
  <span class="volnum" data-testid="volume-number">{volumeDrag ?? s.volume}</span>
</div>
{#if s.muted}
  <p class="muted-note" role="status" data-testid="muted">{t('player.muted')}</p>
{/if}

<div class="extras">
  <button class="songs-button" disabled={s.queue.length === 0} onclick={() => (sheet = true)}>
    <Icon name="list" size={20} />{t('player.songs')}
  </button>
  <button class={["songs-button", "shuffle", s.shuffled && "on"]} aria-pressed={s.shuffled} disabled={idle} onclick={() => box.setShuffle(!s.shuffled)}>
    <Icon name="shuffle" size={20} />{t('player.shuffle')}
  </button>
  <button class={["songs-button", "shuffle", s.repeat !== 'off' && "on"]} aria-pressed={s.repeat !== 'off'} data-repeat={s.repeat} disabled={idle} onclick={() => box.setRepeat(s.repeat === 'off' ? 'all' : s.repeat === 'all' ? 'one' : 'off')}>
    <Icon name={s.repeat === 'one' ? 'repeatOne' : 'repeat'} size={20} />{t('player.repeat')}{#if s.repeat !== 'off'}: {t(s.repeat === 'all' ? 'player.repeatAll' : 'player.repeatOne')}{/if}
  </button>
</div>

<section class="sleep" aria-label={t('player.sleep')}>
  <h2>{t('player.sleep')}</h2>
  <div class="extras">
    {#each [15, 30, 45, 60] as m}
      <button class="songs-button" onclick={() => box.startSleepTimer(m)}>{t('player.sleepMinutes', { n: m })}</button>
    {/each}
  </div>
  {#if box.sleepLeft !== null}
    <p class="sleep-left" role="status" data-testid="sleep-left">
      <span>{t('player.sleepLeft', { time: time(box.sleepLeft) })}</span>
      <button class="songs-button" onclick={() => box.cancelSleepTimer()}>{t('player.sleepCancel')}</button>
    </p>
  {/if}
</section>

{#if sheet}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="sheet-backdrop" onclick={(e) => { if (e.target === e.currentTarget) sheet = false }}>
    <div class="sheet" role="dialog" aria-modal="true" aria-label={t('player.songs')}>
      <header>
        <h2>{t('player.songs')}</h2>
        <button aria-label={t('player.close')} onclick={() => (sheet = false)}><Icon name="x" /></button>
      </header>
      <ul>
        {#each s.queue as song, i}
          <li aria-current={i === s.song_index}>
            <button onclick={() => { box.playSong(i); sheet = false }}>
              <span class="n">{i + 1}</span>
              <span class="cut" style="flex:1">{song.title || song.file.split('/').pop()}</span>
              <span>{time(song.duration)}</span>
            </button>
          </li>
        {/each}
      </ul>
    </div>
  </div>
{/if}
