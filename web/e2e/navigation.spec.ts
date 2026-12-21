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

test('the navigation count and top alerts follow the selected dataset', async ({ page }) => {
  await mockSite(page, 'admin', true)
  const datasets = ['7', '8'].map(id => ({
    id, name: '反馈 ' + id, type: 'imported', permissions: ['view', 'manage_alerts'],
  }))
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets } }))
  const makeAlert = (id: string, message: string, datasetId = '7') => ({
    id, datasetId, type: 'keyword', severity: 'info', message,
    value: 1, triggeredAt: '2026-12-12T08:00:00Z', acknowledged: false,
  })
  const otherDatasetAlert = makeAlert('90', '其他数据集的告警', '8')
  const alerts = [makeAlert('91', '历史告警'), otherDatasetAlert]
  await page.route(url => url.pathname === '/api/alerts', route => {
    const datasetId = new URL(route.request().url()).searchParams.get('datasetId')
    const rows = datasetId ? alerts.filter(alert => alert.datasetId === datasetId) : alerts
    return route.fulfill({ json: { alerts: rows, unacknowledgedCount: rows.filter(alert => !alert.acknowledged).length } })
  })
  await page.route('**/api/alerts/*/ack', route => {
    const id = new URL(route.request().url()).pathname.split('/').at(-2)
    const alert = alerts.find(row => row.id === id)
    if (alert) alert.acknowledged = true
    return route.fulfill({ json: { ok: true } })
  })
  let sendAlert: ((alert: ReturnType<typeof makeAlert>) => void) | undefined
  await page.routeWebSocket('**/socket.io/**', socket => {
    socket.onMessage(message => {
      if (message === '40') socket.send('40{"sid":"alert-namespace"}')
      if (message === '42["join-dataset","7"]') {
        sendAlert = alert => socket.send('42' + JSON.stringify(['alert:new', alert]))
      }
    })
    socket.send('0{"sid":"alert-test","upgrades":[],"pingInterval":25000,"pingTimeout":20000,"maxPayload":1000000}')
  })

  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/problems?dataset=7')
  const nav = page.getByRole('navigation', { name: '主导航' })
  const alertLink = nav.getByRole('link', { name: /告警中心/ })
  await expect(alertLink.getByRole('img', { name: '当前数据集 1 条未确认告警' })).toBeVisible()
  const top = page.locator('[data-sonner-toaster][data-y-position="top"][data-x-position="center"]')
  await expect(top.getByText('历史告警')).toHaveCount(0)
  await expect.poll(() => Boolean(sendAlert)).toBe(true)
  sendAlert!(otherDatasetAlert)

  const dismissible = makeAlert('92', '检测到敏感关键词「垃圾」')
  alerts.push(dismissible)
  sendAlert!(dismissible)
  await expect(top.getByText(dismissible.message)).toBeVisible()
  await expect(top.getByText(otherDatasetAlert.message)).toHaveCount(0)
  await top.getByRole('button', { name: '关闭提示' }).click()
  await expect(top.getByText(dismissible.message)).toHaveCount(0)
  await expect(alertLink.getByRole('img', { name: '当前数据集 2 条未确认告警' })).toBeVisible()

  const actionable = makeAlert('93', '检测到敏感关键词「退款」')
  alerts.push(actionable)
  sendAlert!(actionable)
  await top.getByRole('button', { name: '查看告警' }).click()
  await expect(page).toHaveURL(/\/alerts\?dataset=7$/)
  await expect(alertLink.getByRole('img', { name: '当前数据集 3 条未确认告警' })).toBeVisible()
  await page.getByRole('button', { name: '确认', exact: true }).first().click()
  await expect(alertLink.getByRole('img', { name: '当前数据集 2 条未确认告警' })).toBeVisible()
  await page.goto('/alerts?dataset=8')
  await expect(alertLink.getByRole('img', { name: '当前数据集 1 条未确认告警' })).toBeVisible()
})
