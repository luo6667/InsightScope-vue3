import { readFile } from 'node:fs/promises'

import type { Locator, Page } from '@playwright/test'
import { expect, test } from '@playwright/test'

const createdAt = '2026-12-11T08:00:00Z'
const oldSnapshot = {
  id: '31',
  datasetId: '7',
  content: '# 既有处理快照\n\n### 配送问题\n\n- **仍在处理**\n- 评论 #10：配送延迟\n\n<span data-report-preview="raw">原始 HTML</span>',
  metrics: { problems: 1 },
  references: [
    {
      problemId: '4',
      commentId: '10',
      content: '配送延迟',
      sourceUrl: 'https://example.com/feedback/10',
    },
  ],
  createdAt,
}
const newSnapshot = {
  ...oldSnapshot,
  id: '32',
  content: '# 本次处理快照\n记录两个问题的最新处置状态。',
  metrics: { problems: 2 },
  references: [
    ...oldSnapshot.references,
    { problemId: '5', commentId: '12', content: '默认设置入口难找', sourceUrl: '' },
  ],
}
const oldWeekly = {
  id: '51',
  datasetId: '7',
  datasetName: '历史周报样本',
  content: '# 旧周报\n配送延迟。[评论 #10](/comments?dataset=7&comment=10)\n\n恢复入口难找。[评论 #11](/comments?dataset=7&comment=11)\n\n## 原文依据\n\n- [评论 #11](/comments?dataset=7&comment=11)：没找到恢复默认设置的入口。',
  createdAt,
}
const stats = {
  total: 4,
  analyzed: 4,
  sentiment: { pos: 1, neu: 1, neg: 2 },
  topics: [{ name: '配送', count: 2 }],
  keywords: [],
  trend: [{ date: '2026-12-10', pos: 1, neu: 1, neg: 2 }],
}

async function mockReports(page: Page, canGenerate = true, role: 'admin' | 'member' = 'member') {
  const snapshots = [oldSnapshot]
  const weeklies = [oldWeekly]
  const weeklyWrites: { sourceKey: string; datasetName: string; content: string }[] = []
  const permissions = canGenerate ? ['view', 'generate_reports'] : ['view']
  await page.routeWebSocket('**/socket.io/**', (socket) => socket.close())
  await page.route('**/socket.io/**', (route) => route.abort())
  await page.route('**/api/**', (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (!path.startsWith('/api/')) return route.continue()
    if (path === '/api/auth/status') {
      return route.fulfill({
        json: {
          user: {
            id: '1',
            username: 'tester',
            displayName: '报告测试',
            role,
            active: true,
          },
          csrfToken: 'test',
        },
      })
    }
    if (path === '/api/datasets') {
      return route.fulfill({
        json: {
          datasets: [
            { id: '7', name: '售后样本', permissions },
            { id: '8', name: '应用反馈', permissions },
          ],
        },
      })
    }
    if (path === '/api/datasets/7/problem-reports') {
      if (request.method() === 'GET') return route.fulfill({ json: { reports: snapshots } })
      snapshots.unshift(newSnapshot)
      return route.fulfill({ status: 201, json: { report: newSnapshot } })
    }
    if (path === '/api/datasets/7/problem-reports/31' && request.method() === 'DELETE') {
      snapshots.splice(snapshots.findIndex((report) => report.id === '31'), 1)
      return route.fulfill({ json: { ok: true } })
    }
    if (path === '/api/datasets/7/reports') {
      if (request.method() === 'GET') return route.fulfill({ json: { reports: weeklies } })
      const body = request.postDataJSON()
      weeklyWrites.push(body)
      const report = {
        ...oldWeekly,
        id: String(60 + weeklies.length),
        content: body.content,
        datasetName: body.datasetName,
      }
      weeklies.unshift(report)
      return route.fulfill({ status: 201, json: { report } })
    }
    if (path === '/api/datasets/7/reports/51' && request.method() === 'DELETE') {
      weeklies.splice(
        weeklies.findIndex((report) => report.id === '51'),
        1,
      )
      return route.fulfill({ json: { ok: true } })
    }
    if (path.endsWith('/stats')) return route.fulfill({ json: stats })
    if (path.endsWith('/workflows/current')) return route.fulfill({ json: { job: null } })
    if (path.endsWith('/reports') || path.endsWith('/problem-reports'))
      return route.fulfill({ json: { reports: [] } })
    return route.fulfill({ status: 404, json: { error: '未模拟的测试接口' } })
  })
  return { weeklyWrites }
}

async function expectMarkdown(page: Page, action: Locator, content: string, title: string) {
  const [download] = await Promise.all([page.waitForEvent('download'), action.click()])
  expect(download.suggestedFilename()).toMatch(new RegExp(`^${title}-.*\\.md$`))
  expect(await readFile(await download.path(), 'utf8')).toBe(content)
}

test('processing reports open by default and keep snapshot links, generation, history, and Markdown export', async ({
  page,
}) => {
  await mockReports(page)
  const aiRequests: string[] = []
  page.on('request', (request) => {
    if (new URL(request.url()).pathname === '/api/ai') aiRequests.push(request.url())
  })
  await page.goto('/reports?dataset=7')
  const tabs = page.getByRole('navigation', { name: '报告标签' })
  const processing = page.getByRole('region', { name: '处理报告', exact: true })
  await expect(tabs.getByRole('link', { name: '处理报告', exact: true })).toHaveAttribute(
    'aria-current',
    'page',
  )
  await expect(page.getByRole('button', { name: '生成 AI 周报' })).toHaveCount(0)
  await processing.getByRole('button', { name: /1 个问题/ }).click()
  await expect(processing.getByRole('heading', { name: '既有处理快照' })).toBeVisible()
  await expect(processing.getByRole('button', { name: '删除处理报告' })).toHaveCount(0)
  await expect(processing.getByRole('heading', { name: '配送问题', level: 3 })).toBeVisible()
  await expect(processing.getByRole('listitem').getByText('仍在处理')).toBeVisible()
  await expect(processing.locator('[data-report-preview="raw"]')).toHaveCount(0)
  await processing.getByRole('button', { name: '查看问题依据' }).click()
  await expect(processing.getByRole('button', { name: '查看问题依据' })).toHaveAttribute('aria-pressed', 'true')
  await expect(processing.getByRole('link', { name: '问题卡片' })).toHaveAttribute(
    'href',
    '/problems?dataset=7&problem=4',
  )
  await expect(processing.getByRole('link', { name: '评论 #10' })).toHaveAttribute(
    'href',
    '/data?tab=comments&dataset=7&comment=10',
  )
  await expect(processing.getByRole('link', { name: '评论 #10' })).toHaveCSS('border-top-width', '1px')
  await expect(processing.getByRole('link', { name: '外部原文' })).toHaveAttribute(
    'href',
    'https://example.com/feedback/10',
  )
  await processing.getByRole('button', { name: '生成处理报告' }).click()
  await expect(processing.getByText(/本次处理快照/)).toBeVisible()
  await expect(processing.getByRole('link', { name: '查看问题列表' })).toHaveAttribute(
    'href',
    '/problems?dataset=7',
  )
  await expect(processing.getByRole('link', { name: '问题卡片', exact: true })).toHaveCount(0)
  await expectMarkdown(
    page,
    processing.getByRole('button', { name: '导出 Markdown' }),
    newSnapshot.content,
    '处理报告',
  )
  await page.reload()
  await processing.getByRole('button', { name: /2 个问题/ }).click()
  await expect(processing.getByText(/本次处理快照/)).toBeVisible()
  expect(aiRequests).toEqual([])
})

test('weekly streaming survives a tab switch and keeps migration, saved history, export, and deletion', async ({
  page,
}) => {
  const { weeklyWrites } = await mockReports(page, true, 'admin')
  await page.addInitScript(() => {
    localStorage.setItem(
      'insight-ai-settings:1',
      JSON.stringify({
        baseUrl: 'https://example.com/v1',
        apiKey: 'test-key',
        model: 'mock',
        temperature: 0.2,
      }),
    )
    if (!sessionStorage.getItem('seeded-history')) {
      localStorage.setItem(
        'insight-reports',
        JSON.stringify([
          {
            id: 'local-weekly',
            datasetId: '7',
            datasetName: '浏览器旧周报',
            content: '# 本地旧报告',
            createdAt: '2026-12-01T08:00:00Z',
          },
        ]),
      )
      sessionStorage.setItem('seeded-history', '1')
    }
  })
  const deltas = ['# 本周综述\n', '配送是本周的重点反馈。']
  const markdown = deltas.join('')
  let releaseStream = () => {}
  const streamGate = new Promise<void>((resolve) => {
    releaseStream = resolve
  })
  await page.route('**/api/ai', async (route) => {
    const request = route.request().postDataJSON()
    expect(request).toMatchObject({ datasetId: '7', apiKey: 'test-key', model: 'mock' })
    expect(request.messages[0]).toMatchObject({
      role: 'system',
      content: expect.stringContaining('## 五、改进建议'),
    })
    expect(request.messages[1]).toMatchObject({
      role: 'user',
      content: expect.stringContaining('评论总数：4（已分析 4）'),
    })
    await streamGate
    const events = deltas.map(
      (content) => `data: ${JSON.stringify({ choices: [{ delta: { content } }] })}\n\n`,
    )
    await route.fulfill({
      contentType: 'text/event-stream',
      body: `${events.join('')}data: [DONE]\n\n`,
    })
  })

  try {
    await page.goto('/reports?dataset=7&tab=weekly')
    const tabs = page.getByRole('navigation', { name: '报告标签' })
    const weekly = page.getByRole('region', { name: 'AI 周报', exact: true })
    await expect(weekly.getByRole('button', { name: /浏览器旧周报/ })).toBeVisible()
    expect(weeklyWrites.map((report) => report.sourceKey)).toEqual(['legacy:local-weekly'])
    await weekly.getByRole('button', { name: '生成 AI 周报' }).click()
    await expect(weekly.getByText('AI 正在撰写报告…')).toBeVisible()
    await tabs.getByRole('link', { name: '处理报告' }).click()
    await expect(page.getByRole('button', { name: '停止生成' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: '生成处理报告' })).toBeVisible()
    releaseStream()

    await tabs.getByRole('link', { name: 'AI 周报' }).click()
    await expect(weekly.getByRole('heading', { name: '本周综述' })).toBeVisible()
    await expect(weekly.getByText(/配送是本周的重点反馈/)).toBeVisible()
    await expect(weekly.getByRole('button', { name: '生成 AI 周报' })).toBeEnabled()
    expect(weeklyWrites[1]).toMatchObject({ content: markdown, metrics: stats })
    await expectMarkdown(
      page,
      weekly.getByRole('button', { name: '导出 Markdown' }),
      markdown,
      '舆情周报',
    )
    await page.reload()
    await weekly.getByRole('button', { name: /售后样本/ }).click()
    await expect(weekly.getByText(/配送是本周的重点反馈/)).toBeVisible()
    const oldRow = weekly.getByRole('button', { name: /历史周报样本/ }).locator('..')
    await expectMarkdown(
      page,
      oldRow.getByRole('button', { name: '导出', exact: true }),
      oldWeekly.content,
      '舆情周报',
    )
    await oldRow.getByRole('button', { name: '删除历史报告' }).click()
    await page.getByRole('dialog', { name: '删除周报' }).getByRole('button', { name: '确认删除' }).click()
    await expect(weekly.getByRole('button', { name: /历史周报样本/ })).toHaveCount(0)
  } finally {
    releaseStream()
  }
})

test('an administrator can delete a processing report after confirming', async ({ page }) => {
  await mockReports(page, true, 'admin')
  await page.goto('/reports?dataset=7&tab=processing')
  await page.getByRole('button', { name: /1 个问题/ }).click()
  await expect(page.getByRole('heading', { name: '既有处理快照' })).toBeVisible()
  await page.getByRole('button', { name: '删除处理报告' }).click()
  const confirmation = page.getByRole('dialog', { name: '删除处理报告' })
  await confirmation.getByRole('button', { name: '取消' }).click()
  await expect(page.getByRole('heading', { name: '既有处理快照' })).toBeVisible()
  await page.getByRole('button', { name: '删除处理报告' }).click()
  await confirmation.getByRole('button', { name: '确认删除' }).click()
  await expect(page.getByRole('button', { name: /1 个问题/ })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: '既有处理快照' })).toHaveCount(0)
})

test('legacy report links open the weekly tab for read-only members and preserve the URL across tabs', async ({
  page,
}) => {
  const { weeklyWrites } = await mockReports(page, false)
  await page.setViewportSize({ width: 390, height: 844 })
  const url = '/reports?dataset=7&report=51&tag=a&tag=b#archive'
  await page.goto(url)
  const tabs = page.getByRole('navigation', { name: '报告标签' })
  const weekly = page.getByRole('region', { name: 'AI 周报', exact: true })
  await expect(page).toHaveURL(new RegExp('/reports\\?dataset=7&report=51&tag=a&tag=b#archive$'))
  await expect(tabs.getByRole('link', { name: 'AI 周报' })).toHaveAttribute('aria-current', 'page')
  await expect(weekly.getByRole('heading', { name: '旧周报' })).toBeVisible()
  await expect(weekly.getByRole('link', { name: '查看评论 #10' })).toHaveAttribute(
    'href',
    '/data?tab=comments&dataset=7&comment=10',
  )
  const evidence = weekly.getByRole('complementary', { name: '报告依据' })
  await weekly.getByRole('button', { name: '评论 #11', exact: true }).first().click()
  await expect(evidence.getByText('没找到恢复默认设置的入口。')).toBeVisible()
  await expect(evidence.getByRole('link', { name: '查看评论 #10' })).toHaveCount(0)
  await expect(evidence.getByRole('link', { name: '查看评论 #11' })).toHaveAttribute(
    'href',
    '/data?tab=comments&dataset=7&comment=11',
  )
  await evidence.getByRole('button', { name: '全部依据' }).click()
  await expect(evidence.getByRole('link', { name: '查看评论 #10' })).toBeVisible()
  await expect(weekly.getByRole('button', { name: '生成 AI 周报' })).toHaveCount(0)
  await expect(weekly.getByRole('button', { name: '删除历史报告' })).toHaveCount(0)
  await expect(weekly.getByRole('button', { name: '导出', exact: true })).toBeVisible()

  await tabs.getByRole('link', { name: '处理报告' }).click()
  await expect(page).toHaveURL(/dataset=7&report=51&tag=a&tag=b&tab=processing#archive$/)
  await expect(page.getByRole('button', { name: '生成处理报告' })).toHaveCount(0)
  await page.getByRole('button', { name: /1 个问题/ }).click()
  await expect(page.getByText(/既有处理快照/)).toBeVisible()
  await page.goBack()
  await expect(weekly.getByText(/旧周报/)).toBeVisible()
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true)
  expect(weeklyWrites).toEqual([])
})

test('stopping a weekly stream leaves the partial draft available for export without saving it', async ({
  page,
}) => {
  const { weeklyWrites } = await mockReports(page)
  const partial = '# 未完成周报\n目前仅收到首段。'
  await page.addInitScript((content) => {
    localStorage.setItem(
      'insight-ai-settings:1',
      JSON.stringify({
        baseUrl: 'https://example.com/v1',
        apiKey: 'test-key',
        model: 'mock',
        temperature: 0.2,
      }),
    )
    const fetchOriginal = window.fetch.bind(window)
    window.fetch = async (input, init) => {
      if (typeof input !== 'string' || new URL(input, location.origin).pathname !== '/api/ai') {
        return fetchOriginal(input, init)
      }
      return new Response(
        new ReadableStream({
          start(controller) {
            const delta = JSON.stringify({ choices: [{ delta: { content } }] })
            controller.enqueue(new TextEncoder().encode(`data: ${delta}\n\n`))
            init?.signal?.addEventListener(
              'abort',
              () => controller.error(new DOMException('已中止', 'AbortError')),
              { once: true },
            )
          },
        }),
        { headers: { 'Content-Type': 'text/event-stream' } },
      )
    }
  }, partial)

  await page.goto('/reports?dataset=7&tab=weekly')
  const weekly = page.getByRole('region', { name: 'AI 周报', exact: true })
  await weekly.getByRole('button', { name: '生成 AI 周报' }).click()
  await expect(weekly.getByText(/目前仅收到首段/)).toBeVisible()
  await weekly.getByRole('button', { name: '停止生成' }).click()
  await expect(weekly.getByRole('button', { name: '生成 AI 周报' })).toBeEnabled()
  await expectMarkdown(
    page,
    weekly.getByRole('button', { name: '导出 Markdown' }),
    partial,
    '舆情周报',
  )
  await page.locator('.el-select__wrapper').click()
  await page.getByRole('option', { name: '应用反馈' }).click()
  await expect(page).toHaveURL(/dataset=8&tab=weekly$/)
  await expect(weekly.getByText(/目前仅收到首段/)).toHaveCount(0)
  expect(weeklyWrites).toEqual([])
})
