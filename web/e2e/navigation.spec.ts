import type { Page } from '@playwright/test'
import { expect, test } from '@playwright/test'

async function mockSite(page: Page, role: 'admin' | 'member', signedIn: boolean) {
  const user = { id: '1', username: 'review', displayName: '验收账号', active: true, role }
  const session = { user, csrfToken: 'test' }
  const alert = { id: '91', datasetId: '7', type: 'negativity', severity: 'warning', message: '配送负面率超过阈值', value: 0.8, triggeredAt: '2026-12-12T08:00:00Z', acknowledged: false }
  await page.routeWebSocket('**/socket.io/**', (socket) => socket.close())
  await page.route('**/socket.io/**', (route) => route.abort())
  await page.route('**/api/**', (route) => {
    const path = new URL(route.request().url()).pathname
    if (!path.startsWith('/api/')) return route.continue()
    if (path === '/api/auth/status') return route.fulfill({ json: signedIn ? session : {} })
    if (path === '/api/auth/login') {
      if (route.request().postDataJSON().password !== 'sample-password') return route.fulfill({ status: 401, json: {} })
      signedIn = true
      return route.fulfill({ json: session })
    }
    if (path === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '售后反馈', type: 'imported', permissions: role === 'admin' ? ['view', 'manage_problems', 'manage_alerts'] : ['view'] }] } })
    if (path === '/api/alerts') return route.fulfill({ json: { alerts: [alert] } })
    if (path === '/api/alerts/rules') return route.fulfill({ json: { rules: [] } })
    if (path === '/api/alerts/91/context') return route.fulfill({ json: { alertId: '91', datasetId: '7', message: alert.message, sampled: false, comments: [{ id: '10', content: '配送迟迟不到', problemId: '4' }] } })
    if (path.endsWith('/analysis') || path.endsWith('/workflows/current')) return route.fulfill({ json: { job: null } })
    if (path.endsWith('/classification-runs')) return route.fulfill({ json: { runs: [] } })
    if (path.endsWith('/reports') || path.endsWith('/problem-reports')) return route.fulfill({ json: { reports: [] } })
    if (path.endsWith('/comments') || path.endsWith('/unassigned')) return route.fulfill({ json: { comments: [], total: 0, page: 1 } })
    if (path.endsWith('/problems')) return route.fulfill({ json: { problems: [] } })
    if (path === '/api/users') return route.fulfill({ json: { users: [user] } })
    return route.fulfill({ json: {} })
  })
}

test('mobile login and navigation reach alert evidence and keep administrator links available', async ({ page }) => {
  await mockSite(page, 'admin', false)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/problems?dataset=7')
  await page.getByPlaceholder('输入账号').fill('review')
  await page.getByPlaceholder('输入密码').fill('wrong')
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByText('账号或密码错误')).toBeVisible()
  await page.getByPlaceholder('输入密码').fill('sample-password')
  await page.getByRole('button', { name: '登录', exact: true }).click()
  const nav = page.getByRole('navigation', { name: '移动导航' })
  await nav.getByRole('button', { name: '更多' }).click()
  await expect(nav.getByRole('link', { name: '成员管理' })).toHaveAttribute('href', '/users')
  await expect(nav.getByRole('link', { name: '舆情报告' })).toHaveAttribute('href', '/reports')
  await expect(nav.getByRole('link', { name: '设置' })).toHaveAttribute('href', '/settings')
  await nav.getByRole('link', { name: '告警中心' }).click()
  await expect(page.getByRole('heading', { name: '告警中心' })).toBeVisible()
  const picker = page.locator('.el-select__wrapper').first()
  await picker.click()
  await page.getByRole('option', { name: /售后反馈/ }).click()
  await page.getByRole('link', { name: '查看关联评论和问题' }).click()
  await expect(page).toHaveURL(/\/problems\?dataset=7&alert=91$/)
  await expect(page.getByText('配送迟迟不到')).toBeVisible()
  await expect(page.getByRole('link', { name: '查看所属问题' })).toHaveAttribute('href', '/problems?dataset=7&problem=4')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})

test('legacy redirects preserve dataset and hash while member navigation excludes administration', async ({ page }) => {
  await mockSite(page, 'member', true)
  await page.setViewportSize({ width: 390, height: 844 })
  for (const [old, current] of [
    ['/datasets', '/data?dataset=7#source'],
    ['/import', '/data?dataset=7&tab=import#source'],
    ['/comments', '/data?dataset=7&tab=comments#source'],
    ['/analysis', '/problems?dataset=7#source'],
    ['/quality', '/problems?dataset=7&tab=quality#source'],
  ]) {
    await page.goto(`${old}?dataset=7#source`)
    await expect(page).toHaveURL(current)
  }
  const nav = page.getByRole('navigation', { name: '移动导航' })
  await nav.getByRole('button', { name: '更多' }).click()
  await expect(nav.getByRole('link', { name: '成员管理' })).toHaveCount(0)
  await nav.getByRole('link', { name: '舆情报告' }).click()
  await expect(page.getByRole('heading', { name: '舆情报告' })).toBeVisible()
})
