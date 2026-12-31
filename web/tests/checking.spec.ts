import { test, expect } from '@playwright/test'
import { startBox, post, expectFits, words, type RunningBox } from './box'

let box: RunningBox
test.beforeAll(async () => { box = await startBox() })
test.afterAll(() => box.stop())

function texts(locale: string | undefined) {
  return locale?.startsWith('de')
    ? { start: 'Karten prüfen', stop: 'Prüfen beenden', register: 'Registrieren', broken: 'Musik fehlt' }
    : { start: 'Check cards', stop: 'End checking', register: 'Register', broken: 'Music missing' }
}

test('placed cards are shown, and leaving the screen ends checking', async ({ page, locale }) => {
  const x = texts(locale)
  await post(box.url, '/dev/register', { id: 'C1', folder: 'Story', name: 'Bedtime' })
  await page.goto(box.url + '/#/cards')
  await page.getByRole('button', { name: x.start }).click()
  await post(box.url, '/dev/place', { id: 'C1' })
  await expect(page.getByRole('status').getByText('Bedtime')).toBeVisible()
  await post(box.url, '/dev/place', { id: 'NOPE' })
  await expect(page.getByRole('status').getByRole('button', { name: x.register })).toBeVisible()
  await page.goto(box.url + '/#/settings')
  await page.goto(box.url + '/#/cards')
  await expect(page.getByRole('button', { name: x.start })).toBeVisible()
  await expect(page.getByRole('status')).toHaveCount(0)
})

test('a placed card shows its music, play options and commands, and can be edited', async ({ page, locale }) => {
  const t = words(locale)
  await post(box.url, '/dev/register', { id: 'C2', folder: 'Story', name: 'Evening', shuffle: 'true', from_beginning: 'true', volume: '45', commands: 'volume_up' })
  await page.goto(box.url + '/#/cards')
  await page.getByRole('button', { name: t('checking.start') }).click()
  await post(box.url, '/dev/place', { id: 'C2' })
  const shown = page.getByRole('status', { name: t('checking.title') })
  await expect(shown.getByText('Evening', { exact: true })).toBeVisible()
  await expect(shown.getByText(`${t('cards.type.folder')}: Story`)).toBeVisible()
  await expect(shown.getByRole('listitem')).toHaveText([t('cards.shuffle'), t('cards.fromBeginning'), `${t('cards.setVolume')}: 45`, t('cards.command.volume_up')])
  await expectFits(page)
  await page.screenshot({ path: `test-results/checking-${test.info().project.name}.png` })
  await shown.getByRole('button', { name: t('checking.edit') }).click()
  await expect(page.getByLabel(t('cards.shuffle'))).toBeChecked()
  await expect(page.getByRole('slider', { name: t('player.volume') })).toHaveValue('45')
  await page.goto(box.url + '/#/settings') // ends checking
})
