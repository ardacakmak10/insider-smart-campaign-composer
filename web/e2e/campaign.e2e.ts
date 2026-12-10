// Tarayicida uctan uca kampanya akisi (D69): giris -> ornek brief -> segment ve
// icerik uretimi (mock LLM) -> onay -> gonderim -> canli dashboard.
// `make e2e` stack'i ayri bir projede kurar ve bu testi Playwright imajinda kosar.
import { expect, test, type Page } from '@playwright/test'

// confirmDialog uygulama ici onay penceresini (D73) onaylar ve gordugu metni doner.
async function confirmDialog(page: Page): Promise<string> {
  const d = page.getByTestId('confirm-dialog')
  await expect(d).toBeVisible()
  const text = await d.innerText()
  await page.getByTestId('confirm-ok').click()
  await expect(d).toBeHidden()
  return text
}

// Seed'in demo hesabi ve varsayilan sifresi (.env.example SEED_DEMO_PASSWORD).
const EMAIL = 'ayse@demo'
const PASSWORD = process.env.E2E_PASSWORD ?? 'demo1234'

async function login(page: Page) {
  await page.goto('/login')
  await page.getByTestId(`demo-${EMAIL}`).click()
  await page.locator('input[type="password"]').fill(PASSWORD)
  await page.locator('form button[type="submit"]').click()
  await expect(page).toHaveURL(/\/$/)
}

// Case'in kendi ornek brief'i (D71). Kod dosyalari ASCII oldugu icin Turkce
// harfler kacisla yazilir.
const CASE_BRIEF =
  'Son 30 g\u00fcnde sepete \u00fcr\u00fcn ekleyip sat\u0131n almayan \u0130stanbul\'daki kullan\u0131c\u0131lara %30 indirim'

test('case\'in ornek brief\'i kurala donusur, kural duzenlenir ve ozetli onayla gonderilir', async ({ page }) => {
  await login(page)
  await page.getByTestId('new-campaign').click()
  await expect(page).toHaveURL(/\/campaigns\/\d+$/)
  const id = Number(page.url().split('/').pop())

  await page.getByTestId('brief').fill(CASE_BRIEF)
  await page.getByTestId('generate').click()

  // Kural: Istanbul + sepete ekleme + satin almama; anlasilmayan kriter yok.
  await expect(page.getByTestId('segment-description')).toBeVisible({ timeout: 30_000 })
  await expect(page.getByTestId('audience')).toBeVisible()
  const c = (await (await page.request.get(`/api/campaigns/${id}`)).json()).campaign
  expect(c.segment.conditions).toEqual([
    { kind: 'attribute', field: 'city', op: 'eq', value: '\u0130stanbul' },
    { kind: 'event', event: 'cart_add', mode: 'did', within_days: 30, min_count: 1 },
    { kind: 'event', event: 'purchase', mode: 'did_not', within_days: 30 },
  ])
  expect(c.unmapped).toEqual([])

  // Icerik akar, indirim oranini tasir ve kampanya onaya hazirdir.
  await expect(page.getByTestId('field-sms_body').first()).toHaveValue(/%30/, { timeout: 30_000 })
  await expect(page.getByTestId('submit')).toBeEnabled({ timeout: 30_000 })

  // Kural duzenleme (D72): sepete ekleme suresini 30'dan 7 gune indir; kitle yeniden sayilir.
  const before = await page.getByTestId('audience').innerText()
  await page.getByTestId('chip-1').click()
  await page.getByTestId('form-days').fill('7')
  await page.getByTestId('apply-condition').click()
  await page.getByTestId('save-segment').click()
  await expect(page.getByTestId('audience')).not.toHaveText(before, { timeout: 30_000 })
  const edited = (await (await page.request.get(`/api/campaigns/${id}`)).json()).campaign
  expect(edited.segment.conditions[1]).toEqual({ kind: 'event', event: 'cart_add', mode: 'did', within_days: 7, min_count: 1 })

  // Kural degisince icerik eskir; ayni brief'le yeniden uretilir (pencere sorar).
  await page.getByTestId('generate').click()
  await confirmDialog(page)
  await expect(page.getByTestId('submit')).toBeEnabled({ timeout: 30_000 })

  // Onayla ozet gosteren pencereyle sorar (D73): SMS kodlamasi ve toplam SMS.
  await page.getByTestId('submit').click()
  const summary = await confirmDialog(page)
  expect(summary).toContain('UCS-2')
  expect(summary).toMatch(/en fazla \d+ SMS/)
  await expect(page.getByTestId('send-panel')).toBeVisible({ timeout: 30_000 })

  await page.getByTestId('start').click()
  await confirmDialog(page)
  await expect
    .poll(async () => (await (await page.request.get(`/api/campaigns/${id}`)).json()).campaign?.status,
      { timeout: 120_000, intervals: [1_000] })
    .toBe('completed')
})

test('kampanya brief\'ten gonderime kadar arayuzden yurur', async ({ page }) => {
  await login(page)
  await expect(page.getByText('Mock LLM modu')).toBeVisible()

  await page.getByTestId('new-campaign').click()
  await expect(page).toHaveURL(/\/campaigns\/\d+$/)
  const id = Number(page.url().split('/').pop())

  // Ornek brief'lerden ilki; mock LLM onlari taniyan senaryolarla cevaplar.
  await page.locator('[data-test^="example-"]').first().click()
  await expect(page.getByTestId('brief')).not.toHaveValue('')
  await page.getByTestId('generate').click()

  // Segment aciklamasi ve hedef kitle gelir, icerik alanlari dolar.
  await expect(page.getByTestId('segment-description')).toBeVisible({ timeout: 30_000 })
  await expect(page.getByTestId('audience')).toBeVisible()
  await expect(page.getByTestId('field-sms_body').first()).not.toHaveValue('', { timeout: 30_000 })

  // Onayla: kampanyayi yazan onaylar (D64).
  await expect(page.getByTestId('submit')).toBeEnabled({ timeout: 30_000 })
  await page.getByTestId('submit').click()
  await confirmDialog(page)

  // Gonderimi baslat ve dashboard'da bitisini izle.
  await expect(page.getByTestId('send-panel')).toBeVisible({ timeout: 30_000 })
  await page.getByTestId('start').click()
  await confirmDialog(page)
  await expect(page.getByTestId('dashboard')).toBeVisible({ timeout: 30_000 })

  await expect
    .poll(async () => {
      const res = await page.request.get(`/api/campaigns/${id}`)
      return (await res.json()).campaign?.status
    }, { timeout: 120_000, intervals: [1_000] })
    .toBe('completed')

  // Bitince dashboard gonderilenleri gosterir; kuyrukta bekleyen kalmaz.
  await expect(page.getByTestId('card-sent')).not.toContainText(/^\D*0\D*$/)
  await expect(page.getByTestId('card-queued')).toContainText('0')
})
