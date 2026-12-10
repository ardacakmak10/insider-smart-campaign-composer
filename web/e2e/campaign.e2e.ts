// Tarayicida uctan uca kampanya akisi (D69): giris -> ornek brief -> segment ve
// icerik uretimi (mock LLM) -> onay -> gonderim -> canli dashboard.
// `make e2e` stack'i ayri bir projede kurar ve bu testi Playwright imajinda kosar.
import { expect, test, type Page } from '@playwright/test'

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

test('kampanya brief\'ten gonderime kadar arayuzden yurur', async ({ page }) => {
  // Baslat ve onay pencereleri window.confirm ile sorar; test onaylar.
  page.on('dialog', (d) => d.accept())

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

  // Gonderimi baslat ve dashboard'da bitisini izle.
  await expect(page.getByTestId('send-panel')).toBeVisible({ timeout: 30_000 })
  await page.getByTestId('start').click()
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
