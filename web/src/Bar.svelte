<script lang="ts">
  import { box } from './box.svelte'
  import { t } from './i18n'
  import Icon from './Icon.svelte'
  import Cover from './Cover.svelte'

  const s = $derived(box.state)
  const title = $derived(box.title(s.song, s.queue, s.song_index))
</script>

{#if s.playback !== 'stop'}
  <div class="bar" data-testid="bar">
    <div class="mini"><Cover label="" size={22} /></div>
    <a class="open cut" href="#/player" aria-label={t('bar.open')} style="color:inherit;text-decoration:none">
      {title}
    </a>
    <button class="play" aria-label={s.playback === 'play' ? t('player.pause') : t('player.play')} onclick={() => box.command('play_pause')}>
      <Icon name={s.playback === 'play' ? 'pause' : 'play'} />
    </button>
    <div class="thin"><i style:width="{s.duration ? (box.elapsed / s.duration) * 100 : 0}%"></i></div>
  </div>
{/if}
