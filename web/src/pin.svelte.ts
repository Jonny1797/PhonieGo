/** The PIN: whether this browser is unlocked, and the sheet that asks for it. */

type Status = { set: boolean; unlocked: boolean }

class Pin {
  status = $state<Status>({ set: false, unlocked: true })
  /** True while the sheet asks for the PIN. */
  asking = $state(false)
  error = $state<'' | 'wrong' | 'wait'>('')
  wait = $state(0)
  private waiting: ((ok: boolean) => void)[] = []

  async refresh() {
    try {
      const r = await rawFetch('api/pin')
      if (r.ok) this.status = await r.json()
    } catch { /* offline: keep what we know */ }
  }

  /** Resolves true when the browser is (or gets) unlocked, false if the user gives up. */
  ensure(): Promise<boolean> {
    if (this.status.unlocked) return Promise.resolve(true)
    return this.ask()
  }

  /** Opens the sheet; calls to it while it is open share its answer. */
  ask(): Promise<boolean> {
    this.error = ''
    this.asking = true
    return new Promise((ok) => this.waiting.push(ok))
  }

  private finish(ok: boolean) {
    this.asking = false
    for (const w of this.waiting.splice(0)) w(ok)
  }

  cancel = () => this.finish(false)

  async unlock(pin: string) {
    const r = await rawFetch('api/pin/unlock', { method: 'POST', body: new URLSearchParams({ pin }) })
    if (r.ok) {
      await this.refresh()
      this.finish(true)
      return
    }
    let body: { retry_after?: number } = {}
    try { body = await r.json() } catch { /* not ours */ }
    this.wait = body.retry_after ?? 0
    this.error = r.status === 429 || this.wait > 0 ? 'wait' : 'wrong'
    if (r.status === 403 && !this.wait) this.error = 'wrong'
  }

  async lock() {
    await rawFetch('api/pin/lock', { method: 'POST' })
    await this.refresh()
  }

  /** Sets or changes the PIN; the answer says whether the box accepted it. */
  async set(pin: string) {
    const r = await fetch('api/pin/set', { method: 'POST', body: new URLSearchParams({ pin }) })
    await this.refresh()
    return r.ok
  }

  async remove() {
    const r = await fetch('api/pin/remove', { method: 'POST' })
    await this.refresh()
    return r.ok
  }
}

export const pin = new Pin()

const rawFetch = window.fetch.bind(window)

/**
 * Replaces fetch so that a request the box refuses for a missing PIN asks
 * for the PIN and then goes through again.
 */
export function guardFetch() {
  window.fetch = async (input, init) => {
    const r = await rawFetch(input, init)
    if (r.status !== 403) return r
    let body: { error?: string } = {}
    try { body = await r.clone().json() } catch { return r }
    if (body.error !== 'pin_required') return r
    await pin.refresh()
    if (!(await pin.ensure())) return r
    return rawFetch(input, init)
  }
}
