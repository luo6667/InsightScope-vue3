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
      return route.fulfill({ json: { comment: { ...comment('10', '旧链接定位到的评论'), topics: null, keywords: null } } })
    }
    if (path.endsWith('/comments'))
      return route.fulfill({ json: { comments: [], total: 0, page: 1 } })
    if (path.endsWith('/import-jobs')) return route.fulfill({ json: { jobs: [] } })
    if (path.endsWith('/import-batches')) return route.fulfill({ json: { batches: [] } })
    if (path.endsWith('/analysis')) return route.fulfill({ json: { job: null } })
    if (path.endsWith('/problems')) return route.fulfill({ json: { problems: [] } })
    if (path.endsWith('/problems/unassigned'))
      return route.fulfill({ json: { comments: [], total: 0, page: 1 } })
    if (path === '/api/users') return route.fulfill({ json: { users: [] } })
    return route.fulfill({ json: {} })
  })
}

test('dataset overview shows analysis counts and links to real import batches', async ({ page }, testInfo) => {
  await mockData(page, 'admin', ['view', 'append_import'])
  await page.addInitScript(() => localStorage.setItem('insight-theme', 'light'))
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.route('**/api/datasets', route => route.fulfill({ json: {
    datasets: [{ ...dataset, name: '平台test', commentCount: 7, analyzedCount: 7, permissions: ['view', 'append_import'] }, otherDataset],
  } }))
  await page.route('**/api/datasets/7/import-batches', route => route.fulfill({ json: {
    batches: [{ id: '42', fileName: '验收样例.csv', addedCount: 7, skippedCount: 0, failedCount: 0, createdAt: '2026-12-19T06:30:00Z' }],
  } }))
  await page.goto('/data?dataset=7')
  const metrics = page.getByRole('region', { name: '评论分析统计' })
  await expect(metrics).toContainText(/评论总量\s*7/)
  await expect(metrics).toContainText(/已分析\s*7/)
  await expect(metrics).toContainText(/未分析\s*0/)
  await expect(page.getByRole('link', { name: '查看评论' })).toHaveAttribute('href', '/data?tab=comments&dataset=7')
  await expect(page.getByText('验收样例.csv')).toBeVisible()
  await expect(page.getByText('新增 7 条')).toBeVisible()
  await page.screenshot({ path: testInfo.outputPath('dataset-overview-a.png') })
  await page.getByRole('link', { name: '查看导入记录' }).click()
  await expect(page).toHaveURL(/\/data\?tab=import&dataset=7#import-history$/)
  const history = page.getByRole('dialog', { name: '导入记录', exact: true })
  await expect(history.getByText('验收样例.csv')).toBeVisible()
  await page.getByRole('button', { name: '关闭', exact: true }).click()
  await expect(history).toBeHidden()
  await expect(page).toHaveURL(/\/data\?tab=import&dataset=7$/)
  const historyButton = page.getByRole('button', { name: '导入记录', exact: true })
  const fieldsButton = page.getByRole('button', { name: '导入字段说明' })
  expect((await historyButton.boundingBox())!.x).toBeGreaterThan((await fieldsButton.boundingBox())!.x)
  await page.screenshot({ path: testInfo.outputPath('import-history-button.png') })
  await historyButton.click()
  await expect(history.getByText('验收样例.csv')).toBeVisible()
  await page.screenshot({ path: testInfo.outputPath('import-history-dialog.png') })
  await page.keyboard.press('Escape')
  await expect(historyButton).toBeFocused()
  await expect(history).toBeHidden()
  await page.goBack()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.locator('.el-select__wrapper').click()
  await page.getByRole('option', { name: /应用反馈/ }).click()
  await expect(metrics).toContainText(/未分析\s*1/)
  await expect(page.getByText('验收样例.csv')).toHaveCount(0)
  await expect(page.getByText('暂无导入批次记录。')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})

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
    '/problems?dataset=7#workflow-task',
  )
  const desktop = page.getByRole('navigation', { name: '主导航' })
  await expect(desktop.getByRole('link', { name: '数据', exact: true })).toHaveCount(1)
  await expect(
    desktop.locator(
      'a[href="/datasets"], a[href="/import"], a[href="/comments"], a[href="/analysis"]',
    ),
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
    '/problems?dataset=8#workflow-task',
  )
  await page.goBack()
  await expect(page.getByRole('link', { name: '分析', exact: true })).toHaveAttribute(
    'href',
    '/problems?dataset=7#workflow-task',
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
    totalCount: 3,
    processedCount: 0,
    addedCount: 0,
    skippedCount: 0,
    failedCount: 0,
    errorMessage: '',
  }
  const finished = {
    ...job,
    status: 'succeeded',
    processedCount: 3,
    addedCount: 1,
    skippedCount: 1,
    failedCount: 1,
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
          totalCount: 3,
          validCount: 2,
          invalidCount: 1,
          errors: ['第 4 行缺少评论内容'],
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
  await page.locator('input[type=file]').setInputFiles({
    name: 'feedback.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from('response,作者\n导入预检样本,A\n重复反馈,B\n,C'),
  })
  await expect(page.getByRole('combobox', { name: '作者', exact: true })).toHaveValue('作者')
  await page.getByRole('combobox', { name: '评论内容（必填）' }).selectOption('response')
  await page.getByRole('button', { name: '预检 CSV' }).click()
  await expect(page.getByText('第 2 行：导入预检样本')).toBeVisible()
  await expect(page.getByText('第 4 行缺少评论内容')).toBeVisible()
  await page.getByRole('button', { name: '确认并开始导入' }).click()
  await expect(page.getByText(/任务 #42 · running/)).toBeVisible()

  const tabs = page.getByRole('navigation', { name: '数据标签' })
  await tabs.getByRole('link', { name: '评论' }).click()
  complete = true
  await tabs.getByRole('link', { name: '导入' }).click()
  await expect(page.getByText('新增 1 · 重复跳过 1 · 无效 1')).toBeVisible()
  await expect(page.getByRole('link', { name: '查看问题卡片' })).toHaveAttribute(
    'href',
    '/problems?dataset=7',
  )
  await expect(page.getByRole('button', { name: '一键自动分析', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '仅分析情感、主题与关键词' })).toHaveCount(0)

  await page.reload()
  await page.getByRole('button', { name: '#42 succeeded' }).click()
  await expect(page.getByText(/任务 #42 · succeeded · 已处理 3 \/ 3/)).toBeVisible()
})

function importJob(id: string, status: string, processedCount = 0) {
  return {
    id,
    datasetId: '7',
    status,
    totalCount: 3,
    processedCount,
    addedCount: status === 'succeeded' ? processedCount : 0,
    skippedCount: 0,
    failedCount: 0,
    errorMessage: '',
  }
}

async function previewCsv(page: Page) {
  await page.route('**/api/import-previews', (route) => route.fulfill({
    json: {
      preview: { id: 'preview', totalCount: 3, validCount: 3, invalidCount: 0, errors: [], samples: [] },
    },
  }))
  await page.goto('/data?tab=import&dataset=7')
  await page.locator('input[type=file]').setInputFiles({
    name: 'feedback.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from('content\nA\nB\nC'),
  })
  await page.getByRole('button', { name: '预检 CSV' }).click()
  await expect(page.getByRole('button', { name: '确认并开始导入' })).toBeEnabled()
}

test('a slow import job read neither overlaps nor replaces the selected history job', async ({ page }) => {
  await mockData(page, 'member', ['view', 'append_import'])
  await page.clock.install()
  const slow = importJob('41', 'running')
  const finished = importJob('42', 'succeeded', 3)
  const slowRead = Promise.withResolvers<void>()
  const release = Promise.withResolvers<void>()
  let slowReads = 0
  await page.route('**/api/datasets/7/import-jobs', (route) => route.fulfill({
    json: { jobs: [slow, { ...finished, processedCount: 2 }] },
  }))
  await page.route('**/api/import-jobs/41', async (route) => {
    if (++slowReads === 1) {
      await route.fulfill({ json: { job: { ...slow, processedCount: 1 } } })
      return
    }
    slowRead.resolve()
    await release.promise
    await route.fulfill({ json: { job: importJob('41', 'succeeded', 3) } })
  })
  await page.route('**/api/import-jobs/42', (route) => route.fulfill({ json: { job: finished } }))

  await page.goto('/data?tab=import&dataset=7')
  await page.getByRole('button', { name: '#41 running' }).click()
  await expect(page.getByText(/任务 #41 · running · 已处理 1 \/ 3/)).toBeVisible()
  await page.clock.runFor(1600)
  await slowRead.promise
  await page.clock.runFor(3100)
  expect(slowReads).toBe(2)

  await page.getByRole('button', { name: '#42 succeeded' }).click()
  const selected = page.getByText(/任务 #42 · succeeded · 已处理 3 \/ 3/)
  await expect(selected).toBeVisible()
  const staleResponse = page.waitForResponse('**/api/import-jobs/41')
  release.resolve()
  await (await staleResponse).finished()
  await page.clock.runFor(1600)
  await expect(selected).toBeVisible()
  await expect(page.getByText(/导入完成，新增/)).toHaveCount(0)
  expect(slowReads).toBe(2)
})

test('reselecting the CSV discards a delayed create response', async ({ page }) => {
  await mockData(page, 'member', ['view', 'append_import'])
  await page.clock.install()
  const posted = Promise.withResolvers<void>()
  const release = Promise.withResolvers<void>()
  let reads = 0
  await page.route('**/api/import-jobs', async (route) => {
    posted.resolve()
    await release.promise
    await route.fulfill({ json: { job: importJob('41', 'running') } })
  })
  await page.route('**/api/import-jobs/41', (route) => {
    reads++
    return route.fulfill({ json: { job: importJob('41', 'succeeded', 3) } })
  })
  await previewCsv(page)
  await page.getByRole('button', { name: '确认并开始导入' }).click()
  await posted.promise
  await page.locator('input[type=file]').setInputFiles({
    name: 'other.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from('content\n其他反馈'),
  })
  const staleResponse = page.waitForResponse('**/api/import-jobs')
  release.resolve()
  await (await staleResponse).finished()
  await page.clock.runFor(1600)
  await expect(page.getByRole('button', { name: '预检 CSV' })).toBeEnabled()
  await expect(page.getByText(/任务 #41 ·/)).toHaveCount(0)
  await expect(page.getByText(/导入完成，新增/)).toHaveCount(0)
  expect(reads).toBe(0)
})

test('cancellation can be retried, polls until cancelled, and refreshes both histories', async ({ page }) => {
  await mockData(page, 'member', ['view', 'append_import'])
  await page.clock.install()
  let status = 'running'
  let cancels = 0
  let reads = 0
  await page.route('**/api/datasets/7/import-jobs', (route) => route.fulfill({
    json: { jobs: [importJob('41', status)] },
  }))
  await page.route('**/api/datasets/7/import-batches', (route) => route.fulfill({
    json: {
      batches: status === 'cancelled'
        ? [{ id: 'batch-41', fileName: '取消后的批次.csv', addedCount: 0, skippedCount: 0, failedCount: 0, createdAt: '2026-12-10T08:00:00Z' }]
        : [],
    },
  }))
  await page.route('**/api/import-jobs/41', (route) => {
    reads++
    return route.fulfill({ json: { job: importJob('41', status) } })
  })
  await page.route('**/api/import-jobs/41/cancel', (route) => {
    if (++cancels === 1) return route.fulfill({ status: 503, json: { error: '暂时无法取消' } })
    status = 'cancel_requested'
    return route.fulfill({ status: 202, json: { status } })
  })

  await page.goto('/data?tab=import&dataset=7')
  await page.getByRole('button', { name: '#41 running' }).click()
  const cancel = page.getByRole('button', { name: '取消任务' })
  const recoveredRead = page.waitForResponse('**/api/import-jobs/41')
  await cancel.click()
  await expect(page.getByText('暂时无法取消')).toBeVisible()
  await (await recoveredRead).finished()
  const readsAfterError = reads
  await page.clock.runFor(1600)
  await expect.poll(() => reads).toBeGreaterThan(readsAfterError)
  await cancel.click()
  await expect(page.getByText(/任务 #41 · cancel_requested/)).toBeVisible()

  await page.getByRole('button', { name: '导入记录' }).click()
  const history = page.getByRole('dialog', { name: '导入记录' })
  await expect(history.getByText('暂无导入批次记录。')).toBeVisible()
  status = 'cancelled'
  await page.clock.runFor(1600)
  await expect(history.getByText('取消后的批次.csv')).toBeVisible()
  await history.getByRole('button', { name: '关闭' }).click()
  await expect(page.getByText(/任务 #41 · cancelled/)).toBeVisible()
  await expect(page.getByRole('button', { name: '#41 cancelled' })).toBeVisible()
  await expect(page.getByRole('button', { name: '重试', exact: true })).toBeEnabled()
  const readsAtTerminal = reads
  await page.clock.runFor(3100)
  expect(reads).toBe(readsAtTerminal)
})

test('retrying the same import job ignores the previous attempt and resumes progress', async ({ page }) => {
  await mockData(page, 'member', ['view', 'append_import'])
  await page.clock.install()
  const failed = importJob('41', 'failed')
  const firstRead = Promise.withResolvers<void>()
  const release = Promise.withResolvers<void>()
  let retried = false
  let finish = false
  await page.route('**/api/datasets/7/import-jobs', (route) => route.fulfill({
    json: { jobs: [finish ? importJob('41', 'succeeded', 3) : failed] },
  }))
  await page.route('**/api/import-jobs/41', async (route) => {
    if (!retried) {
      firstRead.resolve()
      await release.promise
      await route.fulfill({ json: { job: failed } })
      return
    }
    await route.fulfill({ json: { job: finish ? importJob('41', 'succeeded', 3) : importJob('41', 'running', 1) } })
  })
  await page.route('**/api/import-jobs/41/retry', (route) => {
    retried = true
    return route.fulfill({ status: 202, json: { ok: true } })
  })

  await page.goto('/data?tab=import&dataset=7')
  await page.getByRole('button', { name: '#41 failed' }).click()
  await firstRead.promise
  await page.getByRole('button', { name: '重试', exact: true }).click()
  const running = page.getByText(/任务 #41 · running · 已处理 1 \/ 3/)
  await expect(running).toBeVisible()
  const staleResponse = page.waitForResponse('**/api/import-jobs/41')
  release.resolve()
  await (await staleResponse).finished()
  await page.clock.runFor(100)
  await expect(running).toBeVisible()
  finish = true
  await page.clock.runFor(1600)
  await expect(page.getByText(/任务 #41 · succeeded · 已处理 3 \/ 3/)).toBeVisible()
  await expect(page.getByText('导入完成，新增 3 条', { exact: true })).toHaveCount(1)
})

test('an immediately successful import refreshes datasets and announces completion once', async ({ page }) => {
  const permissions = ['view', 'append_import']
  await mockData(page, 'member', permissions)
  await page.clock.install()
  const finished = importJob('41', 'succeeded', 3)
  let created = false
  let jobReads = 0
  await page.route('**/api/datasets', (route) => route.fulfill({
    json: {
      datasets: [{
        ...dataset,
        permissions,
        commentCount: dataset.commentCount + (created ? finished.addedCount : 0),
      }, otherDataset],
    },
  }))
  await page.route('**/api/datasets/7/import-jobs', (route) => route.fulfill({
    json: { jobs: [created ? finished : importJob('41', 'running')] },
  }))
  await page.route('**/api/import-jobs', (route) => {
    created = true
    return route.fulfill({ json: { job: importJob('41', 'pending') } })
  })
  await page.route('**/api/import-jobs/41', (route) => {
    jobReads++
    return route.fulfill({ json: { job: finished } })
  })

  await previewCsv(page)
  await expect(page.getByRole('button', { name: '#41 running' })).toBeVisible()
  const dataPage = page.getByRole('main')
  await expect(dataPage.getByText('售后反馈（120 条）', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '确认并开始导入' }).click()
  const notices = page.getByText(/导入完成，新增/)
  await expect(notices).toHaveCount(1)
  await expect(notices).toHaveText('导入完成，新增 3 条')
  await expect(dataPage.getByText('售后反馈（123 条）', { exact: true })).toBeVisible()
  await page.clock.runFor(5000)
  await expect(notices).toHaveCount(0)
  expect(jobReads).toBe(1)

  const reopen = page.waitForResponse('**/api/import-jobs/41')
  await page.getByRole('button', { name: '#41 succeeded' }).click()
  await (await reopen).finished()
  await page.clock.runFor(1600)
  await expect(page.getByText(/任务 #41 · succeeded · 已处理 3 \/ 3/)).toBeVisible()
  await expect(notices).toHaveCount(0)
  expect(jobReads).toBe(2)
})

test('shows contrasting AI dimensions in comment detail and on the mobile dashboard', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 900 })
  await mockData(page, 'member', ['view'])
  const feedback = {
    ...comment('101', '商品质量好但送得慢'),
    analyzed: true,
    sentimentDimensions: { quality: 'pos', delivery: 'neg' },
  }
  await page.route('**/api/datasets/7/comments?*', (route) =>
    route.fulfill({ json: { comments: [feedback], total: 1, page: 1 } }),
  )
  await page.route('**/api/datasets/7/stats**', (route) =>
    route.fulfill({
      json: {
        total: 1,
        analyzed: 1,
        sentiment: { pos: 0, neu: 0, neg: 1 },
        sentimentDimensions: { quality: { pos: 1 }, delivery: { neg: 1 } },
        sentimentDimensionComments: 1,
        topics: [],
        keywords: [],
        trend: [],
      },
    }),
  )
  await page.goto('/data?tab=comments&dataset=7')
  await page.getByRole('button', { name: /商品质量好但送得慢/ }).click()
  const detail = page.getByRole('region', { name: 'AI 分维度情感' })
  await expect(detail.getByText('产品质量与稳定性 · 正面')).toBeVisible()
  await expect(detail.getByText('物流与交付 · 负面')).toBeVisible()
  await expect(detail.getByText('价格与促销')).toHaveCount(0)
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('1 条评论有维度结果，同一条可计入多个维度。')).toBeVisible()
  await expect(page.getByRole('term').filter({ hasText: '产品质量与稳定性' })).toBeVisible()
  await expect(page.getByRole('term').filter({ hasText: '物流与交付' })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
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
  const list = page
    .locator('.overscroll-contain')
    .filter({ has: page.getByRole('button', { name: /^测试评论 1 / }) })
  const scrollState = () =>
    page.evaluate(() => ({
      overflow: document.documentElement.scrollHeight - document.documentElement.clientHeight,
      scrollY: window.scrollY,
    }))
  await expect.poll(scrollState).toEqual({ overflow: 0, scrollY: 0 })
  await list.hover()
  await page.mouse.wheel(0, 10000)
  await expect(page.getByRole('button', { name: /^测试评论 50 / })).toBeVisible()
  await page.mouse.wheel(0, 1000)
  await expect.poll(scrollState).toEqual({ overflow: 0, scrollY: 0 })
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
  const search = page.getByPlaceholder('搜索评论内容，如 闪退、客服…')
  const pageSize = page.getByLabel('每页显示条数')
  const summary = page.getByText('第 1 / 1 页', { exact: true })
  const searchBox = (await search.boundingBox())!
  for (const control of [pageSize, summary]) {
    const box = (await control.boundingBox())!
    expect(Math.abs(box.y + box.height / 2 - searchBox.y - searchBox.height / 2)).toBeLessThan(2)
  }
  await page.setViewportSize({ width: 390, height: 600 })
  await expect(pageSize).toBeInViewport()
  await expect(page.getByRole('button', { name: /筛选后的物流评论/ })).toBeInViewport()
  await expect.poll(scrollState).toEqual({ overflow: 0, scrollY: 0 })
  const cleared = page.waitForRequest((request) => {
    const url = new URL(request.url())
    return url.pathname.endsWith('/7/comments') && !url.searchParams.has('q') &&
      url.searchParams.get('sentiment') === 'neg' && url.searchParams.get('page') === '1'
  })
  await page.getByRole('button', { name: '清空评论搜索' }).click()
  await cleared
  await expect(search).toHaveValue('')
  await expect(page.getByLabel('情感筛选')).toHaveValue('neg')
  await expect(page.getByRole('button', { name: /^测试评论 1 / })).toBeVisible()
  const reset = page.getByRole('button', { name: '重置', exact: true })
  await reset.click()
  await expect(search).toHaveValue('')
  await expect(page.getByLabel('情感筛选')).toHaveValue('')
  await expect(pageSize).toHaveValue('50')
  await expect(page.getByRole('button', { name: /^测试评论 1 / })).toBeVisible()
  await page.getByRole('button', { name: '下一页' }).click()
  await expect(page.getByRole('button', { name: /^测试评论 51 / })).toBeVisible()
  await reset.click()
  await expect(page.getByRole('button', { name: /^测试评论 1 / })).toBeVisible()
  await expect(reset).toBeDisabled()
})

test('a completed CSV batch can start analysis and reopen the same task on the problem page', async ({
  page,
}) => {
  await mockData(page, 'member', [
    'view',
    'append_import',
    'run_analysis',
    'manage_problems',
    'generate_reports',
  ])
  await page.addInitScript(() =>
    localStorage.setItem(
      'insight-ai-settings:1',
      JSON.stringify({
        baseUrl: 'https://example.com/v1',
        apiKey: 'test-key',
        model: 'mock',
        temperature: 0.2,
      }),
    ),
  )
  const batch = {
    id: '42',
    datasetId: '7',
    status: 'succeeded',
    totalCount: 2,
    processedCount: 2,
    addedCount: 2,
    skippedCount: 0,
    failedCount: 0,
    errorMessage: '',
  }
  const workflow = {
    id: '91',
    datasetId: '7',
    status: 'running',
    stage: 'analysis',
    total: 2,
    analysisDone: 1,
    processed: 0,
    assigned: 0,
    failed: 0,
    unassigned: 0,
    attempt: 1,
    error: '',
    reportId: null,
  }
  let starts = 0
  await page.route('**/api/datasets/7/import-jobs', (route) =>
    route.fulfill({ json: { jobs: [batch] } }),
  )
  await page.route('**/api/import-jobs/42', (route) => route.fulfill({ json: { job: batch } }))
  await page.route('**/api/datasets/7/workflows/current', (route) =>
    route.fulfill({ json: { job: starts ? workflow : null } }),
  )
  await page.route('**/api/datasets/7/workflows', (route) => {
    expect(route.request().method()).toBe('POST')
    expect(route.request().postDataJSON()).toMatchObject({ apiKey: 'test-key', model: 'mock' })
    starts++
    return route.fulfill({ json: { id: workflow.id } })
  })
  await page.route('**/api/datasets/7/workflows/91/pause', (route) => {
    workflow.status = 'paused'
    return route.fulfill({ json: { ok: true } })
  })

  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/data?tab=import&dataset=7')
  await page.getByRole('button', { name: '#42 succeeded' }).click()
  await expect(page.getByRole('button', { name: '全量重新分析', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '仅分析情感、主题与关键词' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '清空分析结果' })).toHaveCount(0)
  await page.getByRole('button', { name: '一键自动分析', exact: true }).click()
  await page
    .getByRole('dialog', { name: '启动一键 AI 自动分析' })
    .getByRole('button', { name: '确认启动' })
    .click()
  await expect(page.getByRole('progressbar', { name: '自动流程进度' })).toHaveAttribute(
    'aria-valuenow',
    '20',
  )
  await page.getByRole('link', { name: '查看问题卡片' }).click()
  await expect(page).toHaveURL(/\/problems\?dataset=7$/)
  const tasks = page.getByRole('region', { name: '分析任务', exact: true })
  await expect(tasks.getByText(/任务 #91 · 运行中/)).toBeVisible()
  await tasks.getByRole('button', { name: '暂停整个流程' }).click()
  await expect(tasks.getByText(/任务 #91 · 已暂停/)).toBeVisible()

  await page.goto('/analysis?dataset=7&source=csv&tag=a&tag=b#workflow-task')
  await expect(page).toHaveURL(/\/problems\?dataset=7&source=csv&tag=a&tag=b#workflow-task$/)
  await expect(tasks.getByRole('button', { name: '继续自动流程' })).toBeEnabled()
  await expect(tasks.getByRole('progressbar', { name: '自动流程进度' })).toHaveAttribute(
    'aria-valuenow',
    '20',
  )
  expect(starts).toBe(1)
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
