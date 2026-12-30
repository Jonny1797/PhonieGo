<script lang="ts">
  import { box } from './box.svelte'
  import { t } from './i18n'
  import { pin } from './pin.svelte'

  let { folder, ondone, onclose }: { folder: string; ondone: () => void; onclose: () => void } = $props()

  // Where to add: a new or an existing folder. Starts with the folder that was open.
  // svelte-ignore state_referenced_locally
  let target = $state(folder)
  let files = $state<File[]>([])
  let progress = $state<number | null>(null)
  let error = $state<{ code: string; files: string[] } | null>(null)
  let done = $state(false)
  // Files of a chosen folder that the box left out.
  let skipped = $state<string[]>([])
  let xhr: XMLHttpRequest | null = null
  // The box refuses uploads while it updates.
  const updating = $derived(!!box.state.update.operation)

  // A folder chosen in the browser gives each file its relative path.
  const nameOf = (f: File) => f.webkitRelativePath || f.name
  function choose(e: Event) {
    files = Array.from((e.target as HTMLInputElement).files ?? [])
    done = false
    skipped = []
    error = null
  }

  async function send(retried = false) {
    if (!(await pin.ensure())) return
    const form = new FormData()
    // The folder comes first: the box reads the upload as a stream.
    form.append('folder', target.trim().replace(/^\/+|\/+$/g, ''))
    for (const f of files) form.append('files', f, nameOf(f))
    progress = 0
    error = null
    done = false
    skipped = []
    // The box remembers why it refused an upload by this id. It is random, so that
    // only this browser can ask (crypto.randomUUID needs https).
    const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('')
    xhr = new XMLHttpRequest()
    xhr.open('POST', `api/upload?id=${id}`)
    xhr.upload.onprogress = (e) => { if (e.lengthComputable) progress = e.loaded / e.total }
    xhr.onload = () => {
      const req = xhr!
      progress = null
      if (req.status === 200) {
        try { skipped = JSON.parse(req.responseText).skipped ?? [] } catch { skipped = [] }
        done = true; files = []; ondone(); return
      }
      // The PIN changed meanwhile: ask again, once.
      if (req.status === 403 && !retried) { pin.refresh().then(() => send(true)); return }
      let body: { error?: string; files?: string[] } = {}
      try { body = JSON.parse(req.responseText) } catch { /* not ours */ }
      error = { code: body.error ?? 'failed', files: body.files ?? [] }
    }
    // A refusal can reach the browser as a lost connection, while it still sends.
    // Ask the box why. If it can't be reached or refused nothing, it is a lost connection.
    xhr.onerror = async () => {
      progress = null
      error = await refusal(id) ?? { code: updating ? 'update_running' : 'network', files: [] }
    }
    xhr.send(form)
  }
  async function refusal(id: string): Promise<{ code: string; files: string[] } | null> {
    try {
      const r = await fetch(`api/upload/refusal?id=${id}`, { cache: 'no-store' })
      if (!r.ok) return null
      const body: { error?: string; files?: string[] } = await r.json()
      return body.error ? { code: body.error, files: body.files ?? [] } : null
    } catch { return null }
  }
  function cancel() { xhr?.abort(); progress = null }
</script>

<section class="upload" aria-label={t('upload.title')}>
  <div class="here">
    <button class="back" aria-label={t('music.back')} onclick={onclose}>‹</button>
    <h2 class="cut">{t('upload.title')}</h2>
  </div>

  <label class="field">
    <span>{t('upload.folder')}</span>
    <input type="text" bind:value={target} placeholder={t('upload.folderHint')} disabled={progress !== null} />
  </label>

  <div class="pick">
    <label class="btn">{t('upload.files')}
      <input type="file" multiple accept=".mp3,.m4a,.flac,.ogg,.opus,.jpg,.png,.webp" onchange={choose} disabled={progress !== null} data-testid="pick-files" />
    </label>
    <label class="btn">{t('upload.wholeFolder')}
      <input type="file" webkitdirectory onchange={choose} disabled={progress !== null} data-testid="pick-folder" />
    </label>
  </div>

  {#if files.length}
    <p>{t('upload.selected', { n: files.length })}</p>
    {#if progress === null}<button class="playall" disabled={updating} onclick={() => send()}>{t('upload.start')}</button>{/if}
  {/if}

  {#if progress !== null}
    <progress value={progress} max="1" aria-label={t('upload.progress')}></progress>
    <p role="status">{t('upload.percent', { n: Math.round(progress * 100) })}</p>
    <button class="btn" onclick={cancel}>{t('upload.cancel')}</button>
  {/if}

  {#if done}<p role="status">{t('upload.done')}</p>{/if}
  {#if done && skipped.length}
    <div role="status" class="problem">
      <p>{t('upload.skipped')}</p>
      <ul>{#each skipped as f}<li>{f}</li>{/each}</ul>
    </div>
  {/if}
  {#if updating && progress === null}
    <div role="alert" class="problem"><p>{t('upload.error.update_running')}</p></div>
  {:else if error}
    <div role="alert" class="problem">
      <p>{t(`upload.error.${error.code}` as never)}</p>
      {#if error.files.length}<ul>{#each error.files as f}<li>{f}</li>{/each}</ul>{/if}
    </div>
  {/if}
</section>
