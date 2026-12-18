import type { Page } from '@playwright/test'
import { expect, test } from '@playwright/test'

const dataset = {
  id: '7',
  name: '售后反馈',
  type: 'imported',
  commentCount: 120,
  analyzedCount: 80,
}
const otherDataset = {
  id: '8',
  name: '应用反馈',
  type: 'imported',
  commentCount: 1,
  analyzedCount: 0,
  permissions: ['view'],
}

function comment(id: string, content: string) {
  return {
    id,
    content,
    author: '测试用户',
    platform: 'CSV',
    timestamp: '2026-12-10T08:00:00Z',
    sentiment: 'neg',
    topics: [],
    keywords: [],
  }
}

async function mockData(page: Page, role: 'admin' | 'member', permissions: string[]) {
  await page.routeWebSocket('**/socket.io/**', (socket) => socket.close())
  await page.route('**/socket.io/**', (route) => route.abort())
  await page.route('**/api/**', (route) => {
    const path = new URL(route.request().url()).pathname
    if (!path.startsWith('/api/')) return route.continue()
    if (path === '/api/auth/status') {
      const user = { id: '1', username: 'tester', displayName: '数据测试', role, active: true }
      return route.fulfill({ json: { user, csrfToken: 'test' } })
    }
    if (path === '/api/datasets') {
      return route.fulfill({ json: { datasets: [{ ...dataset, permissions }, otherDataset] } })
    }
    if (path === '/api/datasets/7/comments/10') {
      return route.fulfill({ json: { comment: comment('10', '旧链接定位到的评论') } })
    }
    if (path.endsWith('/comments'))
      return route.fulfill({ json: { comments: [], total: 0, page: 1 } })
    if (path.endsWith('/import-jobs')) return route.fulfill({ json: { jobs: [] } })
    return route.fulfill({ json: {} })
  })
}

test('legacy data links preserve queries and anchors, and mobile navigation restores the active dataset and tab', async ({
  page,
}) => {
  await mockData(page, 'admin', ['view', 'append_import'])
  const tabs = page.getByRole('navigation', { name: '数据标签' })
  const extras = 'dataset=7&tag=a&tag=b&flag'

  await page.goto(`/datasets?${extras}#overview`)
  await expect(page).toHaveURL(new RegExp(`/data\\?${extras}#overview$`))
  await expect(tabs.getByRole('link', { name: '概览' })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('link', { name: '分析', exact: true })).toHaveAttribute(
    'href',
    '/analysis?dataset=7',
  )
  const desktop = page.getByRole('navigation', { name: '主导航' })
  await expect(desktop.getByRole('link', { name: '数据', exact: true })).toHaveCount(1)
  await expect(
    desktop.locator('a[href="/datasets"], a[href="/import"], a[href="/comments"]'),
  ).toHaveCount(0)

  await page.goto(`/import?${extras}#csv`)
  await expect(page).toHaveURL(new RegExp(`/data\\?${extras}&tab=import#csv$`))
  await expect(page.getByRole('button', { name: '导入字段说明' })).toBeVisible()
  await expect(page.getByLabel('导入到')).toHaveValue('7')
  await expect(page.getByLabel('导入到').locator('option[value="new"]')).toHaveCount(1)

  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(`/comments?${extras}&comment=10#source`)
  const sharedUrl = new RegExp(`/data\\?${extras}&comment=10&tab=comments#source$`)
  await expect(page).toHaveURL(sharedUrl)
  await expect(page.getByText('旧链接定位到的评论')).toBeVisible()
  await page.reload()
  await expect(page.getByText('旧链接定位到的评论')).toBeVisible()
  await page.getByRole('button', { name: '取消', exact: true }).click()
  await expect(tabs.getByRole('link', { name: '评论' })).toHaveAttribute('aria-current', 'page')

  await tabs.getByRole('link', { name: '概览' }).click()
  await page.locator('.el-select__wrapper').click()
  await page.getByRole('option', { name: /应用反馈/ }).click()
  await expect(page).toHaveURL(/dataset=8&tag=a&tag=b&flag&comment=10&tab=overview#source$/)
  await expect(page.getByRole('link', { name: '分析', exact: true })).toHaveAttribute(
    'href',
    '/analysis?dataset=8',
  )
  await page.goBack()
  await expect(page.getByRole('link', { name: '分析', exact: true })).toHaveAttribute(
    'href',
    '/analysis?dataset=7',
  )
  await page.goBack()
  await expect(page).toHaveURL(sharedUrl)
  await expect(page.getByText('旧链接定位到的评论')).toBeVisible()
  await page.goForward()
  await expect(tabs.getByRole('link', { name: '概览' })).toHaveAttribute('aria-current', 'page')
  const mobile = page.getByRole('navigation', { name: '移动导航' })
  await expect(mobile.getByRole('link', { name: '数据', exact: true })).toBeVisible()
  const dimensions = await page.evaluate(() => ({
    content: document.documentElement.scrollWidth,
    viewport: document.documentElement.clientWidth,
  }))
  expect(dimensions.content).toBeLessThanOrEqual(dimensions.viewport)
})

test('an append member maps and previews CSV, follows the async job across tabs, and can reopen batch history', async ({
  page,
}) => {
  await mockData(page, 'member', ['view', 'append_import'])
  const job = {
    id: '42',
    datasetId: '7',
    status: 'running',
    totalCount: 2,
    processedCount: 0,
    addedCount: 0,
    skippedCount: 0,
    failedCount: 0,
    errorMessage: '',
  }
  const finished = {
    ...job,
    status: 'succeeded',
    processedCount: 2,
    addedCount: 1,
    skippedCount: 1,
  }
  let complete = false
  await page.route('**/api/import-previews', async (route) => {
    const body = route.request().postData() ?? ''
    expect(body).toContain('"content":"response"')
    expect(body).toContain('"author":"作者"')
    expect(body).toMatch(/name="datasetId"\r\n\r\n7\r\n/)
    await route.fulfill({
      json: {
        preview: {
          id: 'preview-42',
          totalCount: 2,
          validCount: 2,
          invalidCount: 0,
          errors: [],
          samples: [{ row: 2, content: '导入预检样本', author: 'A' }],
        },
      },
    })
  })
  await page.route('**/api/import-jobs', async (route) => {
    expect(route.request().postDataJSON()).toEqual({
      previewId: 'preview-42',
      datasetId: '7',
      name: '',
      platform: 'CSV 导入',
    })
    await route.fulfill({ json: { job } })
  })
  await page.route('**/api/import-jobs/42', (route) =>
    route.fulfill({ json: { job: complete ? finished : job } }),
  )
  await page.route('**/api/datasets/7/import-jobs', (route) =>
    route.fulfill({ json: { jobs: complete ? [finished] : [] } }),
  )

  await page.goto('/data?tab=import&dataset=7')
  await expect(page.getByLabel('导入到')).toHaveValue('7')
  await expect(page.getByLabel('导入到').locator('option')).toHaveCount(1)
  await expect(page.getByText('粘贴评论导入', { exact: true })).toHaveCount(0)
  await expect(page.getByText('URL 定时抓取', { exact: true })).toHaveCount(0)
  await expect(page.getByText('演示数据 · 内置舆情场景')).toHaveCount(0)
  await page
    .locator('input[type=file]')
    .setInputFiles({
      name: 'feedback.csv',
      mimeType: 'text/csv',
      buffer: Buffer.from('response,作者\n导入预检样本,A\n重复反馈,B'),
    })
  await expect(page.getByRole('combobox', { name: '作者', exact: true })).toHaveValue('作者')
  await page.getByRole('combobox', { name: '评论内容（必填）' }).selectOption('response')
  await page.getByRole('button', { name: '预检 CSV' }).click()
  await expect(page.getByText('第 2 行：导入预检样本')).toBeVisible()
  await page.getByRole('button', { name: '确认并开始导入' }).click()
  await expect(page.getByText(/任务 #42 · running/)).toBeVisible()

  const tabs = page.getByRole('navigation', { name: '数据标签' })
  await tabs.getByRole('link', { name: '评论' }).click()
  complete = true
  await tabs.getByRole('link', { name: '导入' }).click()
  await expect(page.getByText('新增 1 · 重复跳过 1 · 无效 0')).toBeVisible()
  await expect(page.getByRole('link', { name: '查看问题卡片' })).toHaveAttribute(
    'href',
    '/problems?dataset=7',
  )

  await page.reload()
  await page.getByRole('button', { name: '#42 succeeded' }).click()
  await expect(page.getByText(/任务 #42 · succeeded · 已处理 2 \/ 2/)).toBeVisible()
})

test('comments keep server filtering, paging, and virtual scrolling in the data tab', async ({
  page,
}) => {
  await mockData(page, 'member', ['view'])
  await page.route('**/api/datasets/7/comments?*', (route) => {
    const query = new URL(route.request().url()).searchParams
    const pageNumber = Number(query.get('page'))
    const limit = Number(query.get('limit'))
    if (query.get('q') === '物流' && query.get('sentiment') === 'neg') {
      return route.fulfill({
        json: { comments: [comment('111', '筛选后的物流评论')], total: 1, page: pageNumber },
      })
    }
    const start = (pageNumber - 1) * limit + 1
    const comments = Array.from({ length: limit }, (_, i) =>
      comment(String(start + i), `测试评论 ${start + i}`),
    )
    return route.fulfill({ json: { comments, total: 120, page: pageNumber } })
  })

  await page.goto('/data?tab=comments&dataset=7')
  await page.getByLabel('每页显示条数').selectOption('50')
  await expect(page.getByRole('button', { name: /^测试评论 1 / })).toBeVisible()
  await expect(page.getByRole('button', { name: /^测试评论 50 / })).toHaveCount(0)
  await page
    .locator('.overscroll-contain')
    .filter({ has: page.getByRole('button', { name: /^测试评论 1 / }) })
    .evaluate((el) => {
      el.scrollTop = el.scrollHeight
    })
  await expect(page.getByRole('button', { name: /^测试评论 50 / })).toBeVisible()
  await page.getByRole('button', { name: '下一页' }).click()
  await expect(page.getByRole('button', { name: /^测试评论 51 / })).toBeVisible()
  const filtered = page.waitForRequest((request) => {
    const url = new URL(request.url())
    return (
      url.pathname.endsWith('/7/comments') &&
      url.searchParams.get('q') === '物流' &&
      url.searchParams.get('sentiment') === 'neg' &&
      url.searchParams.get('page') === '1'
    )
  })
  await page.getByPlaceholder('搜索评论内容，如 闪退、客服…').fill('物流')
  await page
    .locator('select')
    .filter({ has: page.locator('option', { hasText: '全部情感' }) })
    .selectOption('neg')
  await filtered
  await expect(page.getByRole('button', { name: /筛选后的物流评论/ })).toBeVisible()
})

test('view-only members cannot open import or request another dataset’s comment', async ({
  page,
}) => {
  await mockData(page, 'member', ['view'])
  const unavailable: string[] = []
  page.on('request', (request) => {
    if (request.url().includes('/api/datasets/99/')) unavailable.push(request.url())
  })
  await page.goto('/import?dataset=7#csv')
  await expect(page.getByText('当前账号没有导入权限')).toBeVisible()
  await expect(page.getByRole('link', { name: '导入', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '预检 CSV' })).toHaveCount(0)

  await page.goto('/comments?dataset=99&comment=10#source')
  await expect(page).toHaveURL(/\/data\?dataset=99&comment=10&tab=comments#source$/)
  await expect(page.getByText('选择数据集浏览评论')).toBeVisible()
  await expect(page.getByRole('link', { name: '评论', exact: true })).toHaveAttribute(
    'aria-current',
    'page',
  )
  expect(unavailable).toEqual([])
})
