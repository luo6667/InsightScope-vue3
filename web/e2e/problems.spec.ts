import type { Page } from '@playwright/test'
import { expect, test } from '@playwright/test'

async function aiAction(page: Page, name: string) {
  const toggle = page.getByRole('button', { name: 'AI', exact: true })
  if (await toggle.getAttribute('aria-expanded') !== 'true') await toggle.click()
  return page.getByRole('button', { name, exact: true })
}

const user = { id: '1', username: 'test', displayName: '测试用户', role: 'admin', active: true }
const cards = [
  { id: '1', datasetId: '7', title: '物流问题', kind: 'problem', status: 'pending', priority: 'medium', note: '', commentCount: 0, recentCount: 0, assigneeId: null, dueAt: null, overdue: false, resolvedAt: null, effectiveAt: null, recurrenceAt: null, recurrenceCommentId: null },
  { id: '2', datasetId: '7', title: '好评', kind: 'praise', status: 'pending', priority: 'medium', note: '', commentCount: 0, recentCount: 0, assigneeId: null, dueAt: null, overdue: false, resolvedAt: null, effectiveAt: null, recurrenceAt: null, recurrenceCommentId: null },
  { id: '3', datasetId: '7', title: '发货问题', kind: 'problem', status: 'pending', priority: 'medium', note: '', commentCount: 1, recentCount: 0, assigneeId: null, dueAt: null, overdue: false, resolvedAt: null, effectiveAt: null, recurrenceAt: null, recurrenceCommentId: null },
]
const comments = [{ id: '10', content: '物流很慢', author: 'A' }, { id: '11', content: '体验很好', author: 'B' }]
const aiStream = (value: unknown) => ({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content: JSON.stringify(value) } }] })}\n\ndata: [DONE]\n\n` })

test.beforeEach(async ({ page }) => {
  await page.route('**/socket.io/**', (route) => route.abort())
  await page.routeWebSocket('**/socket.io/**', (socket) => socket.close())
  await page.addInitScript(() => localStorage.setItem('insight-ai-settings:1', JSON.stringify({ baseUrl: 'https://example.com/v1', apiKey: 'test-key', model: 'mock', temperature: 0.2 })))
  await page.route('**/api/**', async (route) => {
    const path = new URL(route.request().url()).pathname
    if (!path.startsWith('/api/')) return route.continue()
    const method = route.request().method()
    if (path === '/api/auth/status') return route.fulfill({ json: { user, csrfToken: 'test' } })
    if (path === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'manage_problems'] }] } })
    if (path.endsWith('/classification-runs') && method === 'POST') return route.fulfill({ json: { run: { id: '1' } } })
    if (path.endsWith('/simulate')) return route.fulfill({ json: { generation: '', status: 'idle', revision: 0, speed: 5, total: 0, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null, alertCount: 0, alerts: [], liveComments: [] } })
    if (path === '/api/users') return route.fulfill({ json: { users: [user] } })
    if (path.endsWith('/analysis') && method === 'GET') return route.fulfill({ json: { job: null } })
    if (path.endsWith('/problems/unassigned')) return route.fulfill({ json: { comments, total: comments.length, page: 1 } })
    if (path.endsWith('/problems') && method === 'GET') return route.fulfill({ json: { problems: cards } })
    if (/\/problems\/\d+$/.test(path) && method === 'GET') return route.fulfill({ json: { problem: cards.find((card) => path.endsWith('/' + card.id)), comments: path.endsWith('/3') ? [comments[0]] : [], events: [], page: 1 } })
    if (path === '/api/problem-ai') {
      if (route.request().postDataJSON().messages[0].content.includes('检查问题类型')) {
        return route.fulfill({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content: JSON.stringify({ sourceId: '3', targetId: '1', reason: '物流与发货相近' }) } }] })}\n\ndata: [DONE]\n\n` })
      }
      const results = [{ commentId: '10', kind: 'problem', problemId: '1', newTitle: '', reason: '发货慢' }, { commentId: '11', kind: 'praise', problemId: '', newTitle: '', reason: '明确好评' }]
      return route.fulfill({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content: JSON.stringify(results) } }] })}\n\ndata: [DONE]\n\n` })
    }
    if (path.endsWith('/suggestions/confirm')) return route.fulfill({ json: { results: [{ commentId: '10', ok: true }, { commentId: '11', ok: false, error: '请重试' }] } })
    if (path.endsWith('/problems/praise')) return route.fulfill({ json: { problem: cards[1] } })
    if (path.endsWith('/comments') && method === 'POST') return route.fulfill({ json: { ok: true } })
    if (path.endsWith('/problems/merge')) return route.fulfill({ json: { ok: true } })
    return route.fulfill({ json: {} })
  })
  await page.goto('/problems?dataset=7')
})

for (const width of [1280, 390]) {
  test(`resolved issues show evidence without historical trend at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 860 })
    let dismissed = false
    let reopened = false
    const trendRequests: string[] = []
    const resolvedCard = () => ({ ...cards[0], status: reopened ? 'in_progress' : 'resolved', effectiveAt: '2026-11-20T00:00:00Z', resolvedAt: '2026-11-20T01:00:00Z', recurrenceAt: dismissed || reopened ? null : '2026-11-21T01:00:00Z', recurrenceCommentId: dismissed || reopened ? null : 10 })
    page.on('request', request => { if (request.url().endsWith('/trend')) trendRequests.push(request.url()) })
    await page.route('**/api/datasets/7/problems', route => route.fulfill({ json: { problems: [resolvedCard(), cards[1]] } }))
    await page.route('**/api/datasets/7/problems/1**', async route => {
      const path = new URL(route.request().url()).pathname
      if (path.endsWith('/recurrence/dismiss')) {
        expect(route.request().postDataJSON().reason).toBe('核查为旧版本反馈')
        expect(route.request().postDataJSON().commentId).toBe('10')
        dismissed = true
        return route.fulfill({ json: { ok: true } })
      }
      if (route.request().method() === 'PATCH') {
        expect(route.request().postDataJSON().status).toBe('in_progress')
        reopened = true
      }
      return route.fulfill({ json: { problem: resolvedCard(), comments: [], events: [], page: 1 } })
    })
    await page.goto('/problems?dataset=7&problem=1')
    const reminder = page.getByRole('status').filter({ hasText: '修复后出现新增同类负面反馈' })
    await expect(reminder).toBeVisible()
    await expect(page.getByRole('combobox', { name: '状态', exact: true })).toHaveValue('resolved')
    await expect(page.getByText('用于区分修复前后的新增反馈', { exact: false })).toBeVisible()
    await expect(page.getByText('解决前后 7 天反馈趋势')).toHaveCount(0)
    await expect(reminder.getByRole('link', { name: '查看证据' })).toHaveAttribute('href', /comment=10/)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`reminder-${width}.png`), fullPage: true })
    await reminder.getByRole('button', { name: '排除提示' }).click()
    await expect(page.getByText('请先在备注中填写排除复发的依据')).toBeVisible()
    await page.getByPlaceholder('记录处理依据或下一步动作；忽略时须说明原因').fill('核查为旧版本反馈')
    await reminder.getByRole('button', { name: '排除提示' }).click()
    await expect(reminder).toHaveCount(0)
    await expect(page.getByRole('combobox', { name: '状态', exact: true })).toHaveValue('resolved')
    dismissed = false
    await page.reload()
    await expect(reminder).toBeVisible()
    await page.getByRole('combobox', { name: '状态', exact: true }).selectOption('in_progress')
    await page.getByPlaceholder('记录处理依据或下一步动作；忽略时须说明原因').fill('确认仍有问题，重新处理')
    await page.getByRole('button', { name: '保存处理记录' }).click()
    await expect(reminder).toHaveCount(0)
    await expect(page.getByRole('combobox', { name: '状态', exact: true })).toHaveValue('in_progress')
    expect(trendRequests).toEqual([])
    await page.screenshot({ path: testInfo.outputPath(`resolved-${width}.png`), fullPage: true })
  })
}

for (const field of ['截止时间', '修复实际生效时间']) {
  test(`invalid ${field} preserves problem edits and shows an inline error`, async ({ page }) => {
    await page.getByRole('button', { name: /物流问题/ }).click()
    await page.getByRole('combobox', { name: '状态', exact: true }).selectOption('resolved')
    const note = page.getByPlaceholder('记录处理依据或下一步动作；忽略时须说明原因')
    await note.fill('待核对处理时间')
    const date = page.getByLabel(field)
    await date.fill('10000-01-01T12:00')
    await page.getByRole('button', { name: '保存处理记录' }).click()
    await expect(page.getByText('Invalid time value', { exact: true })).toBeVisible()
    await expect(note).toHaveValue('待核对处理时间')
    await expect(date).toHaveValue('10000-01-01T12:00')
  })
}

test('problem list keeps the detail panel height when dataset permissions arrive late', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 720 })
  let release = () => {}
  const pending = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/datasets', async route => {
    await pending
    await route.fallback()
  })
  await page.route('**/api/datasets/7/problems', route => route.fulfill({
    json: { problems: [cards[0], ...Array.from({ length: 8 }, (_, index) => ({
      ...cards[0], id: String(index + 10), title: `问题类型 ${index + 1}`,
    }))] },
  }))
  await page.reload()
  const list = page.getByRole('region', { name: '问题卡片列表' })
  await expect(list).toBeVisible()
  const toolbar = page.getByRole('button', { name: 'AI', exact: true })
  await expect(toolbar).toBeHidden()
  // Finish the route's vertical entrance animation before releasing the delayed response.
  await expect(page.locator('main > div')).toHaveCSS('opacity', '1')
  release()
  await expect(toolbar).toBeVisible()
  await expect.poll(() => list.evaluate(element => {
    const detailColumn = element.parentElement!.nextElementSibling!
    return Math.abs(element.getBoundingClientRect().height - detailColumn.getBoundingClientRect().height)
  })).toBe(0)
  expect(await list.evaluate(element => element.clientHeight)).toBeGreaterThanOrEqual(470)
  expect(await list.evaluate(element => element.scrollHeight)).toBeGreaterThan(
    await list.evaluate(element => element.clientHeight),
  )
  await list.getByRole('button', { name: /问题类型 8/ }).scrollIntoViewIfNeeded()
  expect(await list.evaluate(element => element.scrollTop)).toBeGreaterThan(0)
})

test('AI dialog restores scrolling when the active dataset disappears', async ({ page }) => {
  await page.evaluate(() => { document.body.style.overflow = 'auto' })
  await (await aiAction(page, 'AI 整理')).click()
  await expect(page.getByRole('dialog', { name: 'AI 整理' })).toBeVisible()
  await expect(page.locator('body')).toHaveCSS('overflow', 'hidden')
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [] } }))
  await page.evaluate(() => {
    window.dispatchEvent(new Event('offline'))
    window.dispatchEvent(new Event('online'))
  })
  await expect(page.getByText('导入评论后可整理问题卡片')).toBeVisible()
  await expect(page.locator('body')).toHaveCSS('overflow', 'auto')
})

test('processing history displays Chinese status and priority labels', async ({ page }) => {
  const detail = '待研判 → 已解决；优先级 中 → 高；实际生效 2026-08-07T06:25:00Z；备注 medium 保留原文'
  await page.route('**/api/datasets/7/problems/1**', route => route.fulfill({ json: { problem: cards[0], comments: [], events: [{ id: 1, kind: 'update', actorId: 1, createdAt: '2026-12-02T06:58:24Z', detail }], page: 1 } }))
  await page.goto('/problems?dataset=7&problem=1')
  await page.getByRole('tab', { name: /^处理记录/ }).click()
  await expect(page.getByText(detail, { exact: false })).toBeVisible()
  await expect(page.getByText('pending → resolved', { exact: false })).toHaveCount(0)
  await expect(page.getByText('优先级 medium → high', { exact: false })).toHaveCount(0)
})

for (const width of [1280, 390]) {
  test(`linked comment actions have button styling at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 860 })
    await page.getByRole('button', { name: /发货问题/ }).click()
    const original = page.getByRole('link', { name: '查看原评论', exact: true })
    const praise = page.getByRole('button', { name: '移入好评', exact: true })
    const remove = page.getByRole('button', { name: '移出', exact: true })
    await expect(praise).toHaveCount(0)
    for (const control of [original, remove]) {
      await expect(control).toBeVisible()
      expect(await control.evaluate(element => getComputedStyle(element).borderTopWidth)).toBe('1px')
    }
    await expect(original).toHaveAttribute('href', /comment=10/)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`comment-actions-${width}.png`), fullPage: true })
    const unassigned = page.waitForRequest(request => request.method() === 'DELETE' && request.url().endsWith('/problems/3/comments/10'))
    await remove.click()
    await unassigned
  })

  test(`member deletion confirms and preserves rows on failure at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 860 })
    let members = [user, { id: '2', username: 'member', displayName: '待删除人员', role: 'member', active: true }]
    let calls = 0
    let fail = true
    let release = () => {}
    const pending = new Promise<void>(resolve => { release = resolve })
    await page.route('**/api/users', route => route.fulfill({ json: { users: members } }))
    await page.route('**/api/users/2', async route => {
      expect(route.request().method()).toBe('DELETE')
      calls++
      if (fail) return route.fulfill({ status: 500, json: { error: '删除失败，请重试' } })
      await pending
      members = members.filter(member => member.id !== '2')
      return route.fulfill({ status: 204 })
    })
    await page.goto('/users')
    const row = page.locator('div.border-b').filter({ has: page.getByText('待删除人员 (member)', { exact: true }) }).last()
    const buttons = row.getByRole('button')
    await expect(buttons).toHaveText(['配置权限', '停用', '删除成员'])
    const deleteButton = row.getByRole('button', { name: '删除成员' })
    const color = await deleteButton.evaluate(element => getComputedStyle(element).color)
    const rgb = color.match(/[\d.]+/g)!.map(Number)
    expect(rgb[0]).toBeGreaterThan(rgb[1]!)
    await expect(page.getByRole('button', { name: '删除成员' }).first()).toBeDisabled()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`member-delete-${width}.png`), fullPage: true })
    page.once('dialog', dialog => dialog.dismiss())
    await deleteButton.click()
    expect(calls).toBe(0)
    page.once('dialog', dialog => dialog.accept())
    await deleteButton.click()
    await expect(page.getByText('删除失败，请重试', { exact: true })).toBeVisible()
    await expect(deleteButton).toBeEnabled()
    fail = false
    page.once('dialog', dialog => dialog.accept())
    await deleteButton.click()
    await expect(row.getByRole('button', { name: '删除中…' })).toBeDisabled()
    release()
    await expect(page.getByText('待删除人员 (member)', { exact: true })).toHaveCount(0)
    expect(calls).toBe(2)
  })
}

test('AI suggestions support filtering, select all, and partial failures', async ({ page }) => {
  await (await aiAction(page, 'AI 整理')).click()
  const dialog = page.getByRole('dialog', { name: 'AI 整理' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByText('物流很慢')).toBeVisible()
  await expect(dialog.getByText('体验很好')).toBeVisible()
  await expect(dialog.getByLabel('筛选类型').locator('option[value=praise]')).toHaveCount(0)
  await dialog.getByLabel('筛选类型').selectOption('existing:1')
  await expect(dialog.getByText('物流很慢')).toBeVisible()
  await expect(dialog.getByText('体验很好')).toBeHidden()
  await dialog.getByLabel('筛选类型').selectOption('all')
  await dialog.getByRole('button', { name: '全选筛选结果' }).click()
  await expect(dialog.getByText(/已选 2 条/)).toBeVisible()
  await dialog.getByRole('button', { name: '确认勾选的建议' }).click()
  await expect(dialog.getByText(/成功 1 条，失败 1 条/)).toBeVisible()
  await expect(dialog.getByText('请重试')).toBeVisible()
})

for (const arrival of ['before', 'after', 'before-as-title', 'after-as-title']) {
  test(`merged target is applied when classification arrives ${arrival} merge confirmation`, async ({ page }) => {
    page.on('dialog', dialog => dialog.accept())
    let merged = false
    let releaseComments = () => {}
    const commentsGate = new Promise<void>(resolve => { releaseComments = resolve })
    const writes: string[] = []
    await page.route('**/api/datasets/7/problems', route => route.fulfill({ json: { problems: merged ? cards.filter(card => card.id !== '3') : cards } }))
    await page.route('**/api/problem-ai', async route => {
      if (route.request().postDataJSON().messages[0].content.includes('检查问题类型')) return route.fulfill(aiStream({ sourceId: '3', targetId: '1', reason: '同属物流' }))
      if (arrival.startsWith('after')) await commentsGate
      const target = arrival.endsWith('as-title') ? { newTitle: '发货问题' } : { problemId: '3' }
      await route.fulfill(aiStream([{ commentId: '10', kind: 'problem', ...target, reason: '发货慢' }]))
    })
    await page.route('**/api/datasets/7/problems/merge', route => { writes.push('merge'); merged = true; return route.fulfill({ json: { ok: true } }) })
    await page.route('**/api/datasets/7/problems/suggestions/confirm', route => {
      writes.push('comments')
      expect(route.request().postDataJSON().items[0].problemId).toBe('1')
      return route.fulfill({ json: { results: [{ commentId: '10', ok: true }] } })
    })
    await (await aiAction(page, 'AI 整理')).click()
    const dialog = page.getByRole('dialog', { name: 'AI 整理' })
    if (arrival.startsWith('before')) {
      await expect(dialog.getByLabel('评论归类目标')).toHaveValue(arrival.endsWith('as-title') ? '' : '3')
      await dialog.getByLabel('筛选类型').selectOption(arrival.endsWith('as-title') ? 'new:发货问题' : 'existing:3')
    } else await expect(dialog.getByRole('progressbar', { name: '评论分析进度' })).toBeVisible()
    expect(writes).toEqual([])
    await dialog.getByRole('button', { name: '确认类型合并' }).click()
    await expect(dialog.getByText(/已将“发货问题”合并到“物流问题”/)).toBeVisible()
    releaseComments()
    await expect(dialog.getByLabel('评论归类目标')).toHaveValue('1')
    if (arrival.startsWith('before')) await expect(dialog.getByLabel('筛选类型')).toHaveValue('existing:1')
    await expect(dialog.getByLabel('筛选类型').locator('option[value="existing:3"]')).toHaveCount(0)
    await dialog.getByRole('button', { name: '确认勾选的建议' }).click()
    await expect(dialog.getByText(/成功 1 条，失败 0 条/)).toBeVisible()
    expect(writes).toEqual(['merge', 'comments'])
  })
}

test('merge failure preserves comment results and retries only type analysis', async ({ page }) => {
  let mergeCalls = 0
  let commentCalls = 0
  await page.route('**/api/problem-ai', async route => {
    if (route.request().postDataJSON().messages[0].content.includes('检查问题类型')) {
      mergeCalls++
      return mergeCalls === 1 ? route.fulfill({ status: 500, json: { error: '类型分析暂不可用' } }) : route.fulfill(aiStream({ sourceId: '', targetId: '', reason: '' }))
    }
    commentCalls++
    return route.fulfill(aiStream([{ commentId: '10', kind: 'problem', problemId: '1' }, { commentId: '11', kind: 'praise' }]))
  })
  await (await aiAction(page, 'AI 整理')).click()
  const dialog = page.getByRole('dialog', { name: 'AI 整理' })
  await expect(dialog.getByText('物流很慢')).toBeVisible()
  await expect(dialog.getByRole('button', { name: '确认勾选的建议' })).toBeEnabled()
  await dialog.getByRole('button', { name: '重试类型分析' }).click()
  await expect(dialog.getByText('AI 未发现仍需合并的重复类型。')).toBeVisible()
  await expect(dialog.getByText('体验很好')).toBeVisible()
  expect(commentCalls).toBe(1)
  expect(mergeCalls).toBe(2)
})

test('comment confirmation is independent while type analysis is pending', async ({ page }) => {
  let releaseMerge = () => {}
  const gate = new Promise<void>(resolve => { releaseMerge = resolve })
  let merges = 0
  await page.route('**/api/problem-ai', async route => {
    if (route.request().postDataJSON().messages[0].content.includes('检查问题类型')) { await gate; return route.fulfill(aiStream({ sourceId: '3', targetId: '1', reason: '重复' })) }
    return route.fulfill(aiStream([{ commentId: '10', kind: 'problem', problemId: '1' }]))
  })
  await page.route('**/api/datasets/7/problems/merge', route => { merges++; return route.fulfill({ json: { ok: true } }) })
  await (await aiAction(page, 'AI 整理')).click()
  const dialog = page.getByRole('dialog', { name: 'AI 整理' })
  await dialog.getByRole('button', { name: '确认勾选的建议' }).click()
  await expect(dialog.getByText(/成功 1 条，失败 0 条/)).toBeVisible()
  expect(merges).toBe(0)
  releaseMerge()
  await expect(dialog.getByRole('button', { name: '确认类型合并' })).toBeEnabled()
})

test('switching datasets waits for fresh comments before enabling AI', async ({ page }) => {
  let releaseComments = () => {}
  const gate = new Promise<void>(resolve => { releaseComments = resolve })
  const secondCard = { ...cards[0], id: '8', datasetId: '8', title: '新评论集类型' }
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'manage_problems'] }, { id: '8', name: '评论集B', permissions: ['view', 'manage_problems'] }] } }))
  await page.route('**/api/datasets/8/**', async route => {
    const path = new URL(route.request().url()).pathname
    if (path.endsWith('/unassigned')) { await gate; return route.fulfill({ json: { comments: [{ id: '20', content: '新评论集原文' }], total: 1, page: 1 } }) }
    if (path.endsWith('/classification-runs')) return route.fulfill({ json: { run:{id:'2'} } })
    if (path.endsWith('/problems')) return route.fulfill({ json: { problems: [secondCard] } })
    if (path.endsWith('/problems/8')) return route.fulfill({ json: { problem: secondCard, comments: [], events: [], page: 1 } })
    return route.fulfill({ json: { job: null } })
  })
  let calls = 0
  await page.route('**/api/problem-ai', route => {
    calls++
    const input = JSON.parse(route.request().postDataJSON().messages[1].content)
    expect(input.comments.map((row: { id: string }) => row.id)).toEqual(['20'])
    return route.fulfill(aiStream([{ commentId: '20', kind: 'problem', problemId: '8' }]))
  })
  await page.reload()
  await expect((await aiAction(page, 'AI 整理'))).toBeEnabled()
  await page.locator('.el-select__wrapper').first().click()
  await page.getByRole('option', { name: '评论集B', exact: true }).click()
  await expect(page).toHaveURL(/dataset=8/)
  await expect((await aiAction(page, 'AI 整理'))).toBeDisabled()
  expect(calls).toBe(0)
  releaseComments()
  await (await aiAction(page, 'AI 整理')).click()
  await expect(page.getByRole('dialog', { name: 'AI 整理' }).getByText('新评论集原文')).toBeVisible()
  expect(calls).toBe(1)
})

test('closing analysis isolates late responses from a new session', async ({ page }) => {
  page.on('dialog', dialog => dialog.accept())
  let releaseOld = () => {}
  const oldGate = new Promise<void>(resolve => { releaseOld = resolve })
  let commentsCalls = 0
  let mergeCalls = 0
  let oldFinished = 0
  await page.route('**/api/problem-ai', async route => {
    const merge = route.request().postDataJSON().messages[0].content.includes('检查问题类型')
    const call = merge ? ++mergeCalls : ++commentsCalls
    if (call === 1) await oldGate
    const result = merge ? { sourceId: '', targetId: '', reason: '' } : [{ commentId: '10', kind: 'problem', problemId: '1', reason: call === 1 ? '旧一轮结果' : '新一轮结果' }]
    await route.fulfill(aiStream(result)).catch(() => {})
    if (call === 1) oldFinished++
  })
  await (await aiAction(page, 'AI 整理')).click()
  const dialog = page.getByRole('dialog', { name: 'AI 整理' })
  await expect.poll(() => commentsCalls + mergeCalls).toBe(2)
  await dialog.getByRole('button', { name: '关闭', exact: true }).click()
  await expect(dialog).toBeHidden()
  await (await aiAction(page, 'AI 整理')).click()
  await expect(dialog.getByText('建议理由：新一轮结果')).toBeVisible()
  releaseOld()
  await expect.poll(() => oldFinished).toBe(2)
  await expect(dialog.getByText('建议理由：旧一轮结果')).toHaveCount(0)
  await expect(dialog.getByText('建议理由：新一轮结果')).toBeVisible()
})

test('failed merge write keeps the original target until successful confirmation', async ({ page }) => {
  page.on('dialog', dialog => dialog.accept())
  let mergeWrites = 0
  await page.route('**/api/problem-ai', route => {
    if (route.request().postDataJSON().messages[0].content.includes('检查问题类型')) return route.fulfill(aiStream({ sourceId: '3', targetId: '1', reason: '重复' }))
    return route.fulfill(aiStream([{ commentId: '10', kind: 'problem', problemId: '3' }]))
  })
  await page.route('**/api/datasets/7/problems/merge', route => {
    mergeWrites++
    return mergeWrites === 1 ? route.fulfill({ status: 500, json: { error: '暂时无法合并' } }) : route.fulfill({ json: { ok: true } })
  })
  await (await aiAction(page, 'AI 整理')).click()
  const dialog = page.getByRole('dialog', { name: 'AI 整理' })
  await expect(dialog.getByLabel('评论归类目标')).toHaveValue('3')
  await dialog.getByRole('button', { name: '确认类型合并' }).click()
  await expect(dialog.getByText('暂时无法合并')).toBeVisible()
  await expect(dialog.getByLabel('评论归类目标')).toHaveValue('3')
  await expect(dialog.getByRole('button', { name: '重试类型分析' })).toHaveCount(0)
  await dialog.getByRole('button', { name: '确认类型合并' }).click()
  await expect(dialog.getByLabel('评论归类目标')).toHaveValue('1')
  expect(mergeWrites).toBe(2)
})

test('saved merge refresh failure retries reads without rerunning AI or merge', async ({ page }) => {
  page.on('dialog', dialog => dialog.accept())
  let merged = false
  let refreshes = 0
  let writes = 0
  await page.route('**/api/datasets/7/problems', route => {
    if (merged && ++refreshes === 1) return route.fulfill({ status: 500, json: { error: '刷新暂不可用' } })
    return route.fulfill({ json: { problems: merged ? cards.filter(card => card.id !== '3') : cards } })
  })
  await page.route('**/api/datasets/7/problems/merge', route => { writes++; merged = true; return route.fulfill({ json: { ok: true } }) })
  await (await aiAction(page, 'AI 整理')).click()
  const dialog = page.getByRole('dialog', { name: 'AI 整理' })
  await dialog.getByRole('button', { name: '确认类型合并' }).click()
  await expect(dialog.getByText(/合并已保存，但刷新失败/)).toBeVisible()
  await expect(dialog.getByRole('button', { name: '重试类型分析' })).toHaveCount(0)
  await dialog.getByRole('button', { name: '刷新类型状态' }).click()
  await expect(dialog.getByText(/合并已保存，但刷新失败/)).toHaveCount(0)
  await expect(dialog.getByText('物流很慢')).toBeVisible()
  expect(writes).toBe(1)
})

test('empty comments do not prevent type analysis and one type does not prevent classification', async ({ page }) => {
  await page.route('**/api/datasets/7/problems/unassigned*', route => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  await page.reload()
  await (await aiAction(page, 'AI 整理')).click()
  let dialog = page.getByRole('dialog', { name: 'AI 整理' })
  await expect(dialog.getByText('当前页没有未归类评论，无需归类。')).toBeVisible()
  await expect(dialog.getByRole('button', { name: '确认类型合并' })).toBeEnabled()
  await page.route('**/api/datasets/7/problems', route => route.fulfill({ json: { problems: [cards[0]] } }))
  await page.route('**/api/datasets/7/problems/unassigned*', route => route.fulfill({ json: { comments, total: 2, page: 1 } }))
  await page.reload()
  await (await aiAction(page, 'AI 整理')).click()
  dialog = page.getByRole('dialog', { name: 'AI 整理' })
  await expect(dialog.getByText('不足两个问题类型，无需检查合并。')).toBeVisible()
  await expect(dialog.getByText('物流很慢')).toBeVisible()
})

test('automatic workflow shares progress and controls across pages', async ({ page }) => {
  const job = { id: '91', datasetId: '7', status: 'running', stage: 'classification', total: 2, analysisDone: 2, processed: 1, assigned: 1, failed: 0, unassigned: 0, attempt: 1, error: '', reportId: null as number | null }
  let started = false
  const actions: string[] = []
  page.on('dialog', (dialog) => dialog.accept())
  await page.route('**/api/datasets', (route) => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'manage_problems', 'run_analysis', 'generate_reports'] }] } }))
  await page.route('**/api/datasets/7/workflows**', async (route) => {
    const path = new URL(route.request().url()).pathname
    if (path.endsWith('/current')) return route.fulfill({ json: { job: started ? job : null } })
    if (path.endsWith('/items')) return route.fulfill({ json: { items: [{ commentId: '10', content: '物流很慢', status: 'done', kind: 'problem', reason: '物流问题', error: '' }], total: 1 } })
    const action = path.split('/').at(-1)!
    actions.push(action)
    if (action === 'workflows') started = true
    if (action === 'pause') job.status = 'paused'
    if (action === 'resume') job.status = 'running'
    if (action === 'stop') job.status = 'stopped'
    if (action === 'retry') { job.status = 'running'; job.attempt++ }
    return route.fulfill({ json: { id: job.id, ok: true } })
  })
  await page.reload()
  await (await aiAction(page, '一键自动分析')).click()
  const confirmation = page.getByRole('dialog', { name: '启动一键 AI 自动分析' })
  await expect(confirmation).toBeVisible()
  await confirmation.getByRole('button', { name: '取消', exact: true }).click()
  expect(actions).toEqual([])
  await (await aiAction(page, '一键自动分析')).click()
  await page.keyboard.press('Escape')
  await expect(confirmation).toHaveCount(0)
  expect(actions).toEqual([])
  await (await aiAction(page, '一键自动分析')).click()
  await confirmation.getByRole('button', { name: '确认启动' }).click()
  await expect(page.getByText('任务 #91 · 运行中', { exact: false })).toBeVisible()
  await expect(page.getByRole('progressbar', { name: '自动流程进度' })).toHaveAttribute('aria-valuenow', '60')
  await expect(page.getByRole('button', { name: '创建问题', exact: true })).toBeDisabled()
  await expect((await aiAction(page, 'AI 整理'))).toBeDisabled()
  await page.getByRole('button', { name: 'AI', exact: true }).press('Escape')
  await page.getByRole('button', { name: '暂停整个流程' }).click()
  await expect(page.getByRole('button', { name: '继续自动流程' })).toBeVisible()
  await page.goto('/analysis?dataset=7')
  await expect(page.getByText('任务 #91 · 已暂停', { exact: false })).toBeVisible()
  await expect(page.getByRole('button', { name: '仅分析情感、主题与关键词', exact: false })).toBeDisabled()
  await page.getByRole('button', { name: '继续自动流程' }).click()
  await page.getByRole('button', { name: '停止自动流程' }).click()
  await page.getByRole('dialog', { name: '停止自动分析', exact: true }).getByRole('button', { name: '确认停止' }).click()
  await expect(page.getByText('任务 #91 · 已停止', { exact: false })).toBeVisible()
  await page.getByRole('button', { name: '重试失败或未完成部分' }).click()
  await expect(page.getByText('任务 #91 · 运行中', { exact: false })).toBeVisible()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: '查看逐条结果' }).click()
  await expect(page.getByText('物流很慢', { exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
  job.status = 'completed'; job.stage = 'done'; job.processed = 2; job.assigned = 2; job.reportId = 51
  await expect(page.getByRole('link', { name: '查看自动报告' })).toBeVisible({ timeout: 10000 })
  await expect(page.getByRole('link', { name: '查看归类评估' })).toHaveAttribute('href', '/problems?dataset=7&tab=quality')
  await page.route('**/api/datasets/7/reports', (route) => route.fulfill({ json: { reports: [{ id: '51', datasetId: '7', datasetName: '测试评论集', content: '自动分析报告已保存。\n[评论 #10](/comments?dataset=7&comment=10)', createdAt: new Date().toISOString() }] } }))
  await page.route('**/api/datasets/7/problem-reports', (route) => route.fulfill({ json: { reports: [] } }))
  await page.getByRole('link', { name: '查看自动报告' }).click()
  await expect(page.getByText('自动分析报告已保存。', { exact: false })).toBeVisible()
  await expect(page.getByRole('link', { name: '查看评论 #10' })).toHaveAttribute('href', '/data?tab=comments&dataset=7&comment=10')
  expect(actions).toEqual(['workflows', 'pause', 'resume', 'stop', 'retry'])
})

test('praise cards are hidden while their comments remain browsable on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByRole('region', { name: '问题卡片列表' })).toBeVisible()
  await expect(page.getByRole('button', { name: '好评', exact: true })).toHaveCount(0)
  await page.route('**/api/datasets/7/comments?*', route => route.fulfill({ json: { comments: [{ id: '11', content: '体验很好', author: 'B', platform: 'CSV', timestamp: '2026-12-02T08:00:00Z', sentiment: 'pos', topics: [], keywords: [] }], total: 1, page: 1 } }))
  await page.goto('/data?dataset=7&tab=comments')
  await expect(page.getByText('体验很好', { exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
})

test('analysis can be stopped and retried', async ({ page }) => {
  let calls = 0
  await page.route('**/api/problem-ai', async (route) => {
    if (route.request().postDataJSON().messages[0].content.includes('检查问题类型')) return route.fallback()
    calls++
    if (calls === 1) { await new Promise((resolve) => setTimeout(resolve, 1500)); await route.abort().catch(() => {}); return }
    const results = [{ commentId: '10', kind: 'problem', problemId: '1', reason: '物流' }, { commentId: '11', kind: 'praise', reason: '好评' }]
    await route.fulfill({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content: JSON.stringify(results) } }] })}\n\ndata: [DONE]\n\n` })
  })
  await (await aiAction(page, 'AI 整理')).click()
  await expect(page.getByRole('progressbar', { name: '评论分析进度' })).toBeVisible()
  await page.getByRole('button', { name: '停止分析' }).click()
  await expect(page.getByText(/分析已停止/)).toBeVisible()
  await page.getByRole('button', { name: '重试未完成项' }).click()
  await expect(page.getByRole('dialog', { name: 'AI 整理' }).getByText('体验很好')).toBeVisible()
})

test('malformed AI output can be retried', async ({ page }) => {
  let calls = 0
  await page.route('**/api/problem-ai', async (route) => {
    if (route.request().postDataJSON().messages[0].content.includes('检查问题类型')) return route.fallback()
    calls++
    const content = calls === 1 ? '{invalid' : JSON.stringify([{ commentId: '10', kind: 'problem', problemId: '1' }, { commentId: '11', kind: 'praise' }])
    await route.fulfill({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content } }] })}\n\ndata: [DONE]\n\n` })
  })
  await (await aiAction(page, 'AI 整理')).click()
  await expect(page.getByText(/部分评论未能分析/)).toBeVisible()
  await page.getByRole('button', { name: '重试未完成项' }).click()
  await expect(page.getByRole('dialog', { name: 'AI 整理' }).getByText('体验很好')).toBeVisible()
})

test('types can be merged and linked feedback remains accessible after praise retirement', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.getByLabel('选择要合并的类型').selectOption('3')
  await page.getByLabel('选择保留的类型').selectOption('1')
  const merged = page.waitForRequest((request) => request.url().endsWith('/problems/merge') && request.method() === 'POST')
  await page.getByRole('button', { name: '确认合并' }).click()
  expect((await merged).postDataJSON()).toMatchObject({ sourceId: '3', targetId: '1' })
  await page.getByRole('button', { name: /发货问题/ }).click()
  await expect(page.getByRole('button', { name: /发货问题/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('button', { name: /物流问题/ })).toHaveAttribute('aria-pressed', 'false')
  await expect(page.getByRole('tab', { name: /已关联/ })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('tab', { name: /未归类/ }).click()
  await page.getByRole('button', { name: /发货问题/ }).click()
  await expect(page.getByRole('tab', { name: /已关联/ })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('link', { name: '查看原评论', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '移入好评', exact: true })).toHaveCount(0)
  await expect(page.getByText('当前页归类来源', { exact: false })).toHaveCount(0)
})

test('measures batched AI analysis with controlled responses', async ({ page }, testInfo) => {
  const rows = Array.from({ length: 20 }, (_, i) => ({ id: String(i + 100), content: `物流反馈 ${i}`, author: '测试' }))
  await page.route('**/api/datasets/7/problems/unassigned*', (route) => route.fulfill({ json: { comments: rows, total: rows.length, page: 1 } }))
  let calls = 0
  let failures = 0
  await page.route('**/api/problem-ai', async (route) => {
    if (route.request().postDataJSON().messages[0].content.includes('检查问题类型')) return route.fallback()
    calls++
    await new Promise((resolve) => setTimeout(resolve, 100))
    try {
      const input = route.request().postDataJSON() as { messages: { content: string }[] }
      const payload = JSON.parse(input.messages[1]!.content) as { comments: { id: string }[] }
      const result = payload.comments.map((row) => ({ commentId: row.id, kind: 'problem', problemId: '1', reason: '物流' }))
      await route.fulfill({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content: JSON.stringify(result) } }] })}\n\ndata: [DONE]\n\n` })
    } catch (error) { failures++; throw error }
  })
  await page.reload()
  await page.getByRole('tab', { name: /未归类/ }).click()
  await expect(page.getByText('物流反馈 0')).toBeVisible()
  const start = Date.now()
  await (await aiAction(page, 'AI 整理')).click()
  await expect(page.getByText('分析完成，共 20 条建议。')).toBeVisible()
  console.log(`AI mock: ${Date.now() - start} ms, ${calls} batches, ${failures} failures, 100 ms simulated latency per batch`)
  expect(calls).toBe(4)
  expect(failures).toBe(0)
  const dialog = page.getByRole('dialog', { name: 'AI 整理' })
  const scrolling = dialog.locator('.overflow-y-auto')
  expect(await scrolling.evaluate((element) => element.scrollHeight > element.clientHeight)).toBeTruthy()
  expect(await page.locator('body').evaluate((element) => element.style.overflow)).toBe('hidden')
  await dialog.getByRole('button', { name: '关闭' }).focus()
  await page.keyboard.press('Tab')
  expect(await dialog.evaluate((element) => element.contains(document.activeElement))).toBeTruthy()
  await page.screenshot({ path: testInfo.outputPath('ai-assist-desktop.png') })
  await page.setViewportSize({ width: 390, height: 844 })
  const bounds = (await dialog.boundingBox())!
  expect(bounds.x).toBeGreaterThanOrEqual(0)
  expect(bounds.x + bounds.width).toBeLessThanOrEqual(390)
  expect(bounds.height).toBeLessThanOrEqual(844 * 0.9 + 1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
  await page.screenshot({ path: testInfo.outputPath('ai-assist-narrow.png') })
})

test('dashboard loads the deferred charts', async ({ page }) => {
  await page.route('**/api/datasets/7/stats**', (route) => route.fulfill({ json: { total: 2, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [{ name: '物流', count: 1 }], keywords: [], trend: [] } }))
  await page.route('**/api/datasets/7/comments**', (route) => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  const start = Date.now()
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('情感分布', { exact: true })).toBeVisible()
  await expect(page.getByText('评论趋势（按天）', { exact: true })).toBeVisible()
  await expect(page.getByRole('region', { name: '评论重放' })).toHaveCount(0)
  console.log(`Dashboard mock: charts visible after ${Date.now() - start} ms`)
})

test('demo mode opts into replay and built-in scenarios across reloads', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1280, height: 900 })
  const requests: string[] = []
  const actions: string[] = []
  const createdScenarios: string[] = []
  await page.route('**/api/datasets/7/stats**', (route) =>
    route.fulfill({ json: { total: 2, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [], keywords: [], trend: [] } }),
  )
  await page.route('**/api/datasets/7/comments**', (route) => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  await page.route('**/api/scenarios', (route) => {
    requests.push('scenarios')
    return route.fulfill({ json: { scenarios: [{ id: 'trial', name: '演示场景样本', description: '预标注样本', count: 2, days: 1 }] } })
  })
  await page.route('**/api/datasets', (route) => {
    if (route.request().method() !== 'POST') return route.fallback()
    createdScenarios.push(route.request().postDataJSON().scenarioId)
    return route.fulfill({ json: { id: '7', count: 2 } })
  })
  let replay = { generation: 'first', status: 'idle', revision: 0, speed: 5, total: 2, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null, alertCount: 0, alerts: [], liveComments: [] }
  await page.route('**/api/datasets/7/simulate**', (route) => {
    if (route.request().method() === 'GET') {
      requests.push('replay')
    } else {
      const action = new URL(route.request().url()).pathname.split('/').at(-1)!
      actions.push(action)
      replay = { ...replay, revision: replay.revision + 1 }
      if (action === 'start') replay = { ...replay, status: 'playing', inflow: 1 }
      if (action === 'pause') replay = { ...replay, status: 'paused' }
      if (action === 'replay') replay = { ...replay, status: 'playing', generation: 'restarted', inflow: 0 }
    }
    return route.fulfill({ json: replay })
  })

  const replayPanel = page.getByRole('region', { name: '评论重放' })
  const toggle = page.getByRole('switch', { name: '启用演示模式' })
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('情感分布', { exact: true })).toBeVisible()
  await expect(replayPanel).toHaveCount(0)
  await page.screenshot({ path: testInfo.outputPath('dashboard-default.png'), fullPage: true })
  await page.goto('/import')
  await expect(page.getByText('粘贴评论导入', { exact: true })).toBeVisible()
  await expect(page.getByText('演示数据 · 内置舆情场景')).toHaveCount(0)
  expect(requests).toEqual([])

  await page.goto('/settings')
  await expect(toggle).not.toBeChecked()
  await toggle.press('Space')
  await expect(toggle).toBeChecked()
  await page.reload()
  await expect(toggle).toBeChecked()
  await expect(page.locator('main > div')).toHaveCSS('opacity', '1')
  await page.screenshot({ path: testInfo.outputPath('demo-mode-settings.png'), fullPage: true })
  await page.goto('/import')
  await page.getByRole('button', { name: /演示场景样本/ }).click()
  await expect(page).toHaveURL(/\/dashboard\?dataset=7$/)
  expect(createdScenarios).toEqual(['trial'])
  await replayPanel.getByRole('button', { name: '播放', exact: true }).click()
  await replayPanel.getByRole('button', { name: '暂停', exact: true }).click()
  await expect(replayPanel.getByText(/已暂停 · 1 \/ 2 条/)).toBeVisible()
  await page.reload()
  await expect(replayPanel.getByRole('button', { name: '继续', exact: true })).toBeEnabled()
  await replayPanel.getByRole('button', { name: '重播', exact: true }).click()
  const confirmation = page.getByRole('dialog', { name: '重新播放评论' })
  await expect(confirmation).toBeVisible()
  await confirmation.getByRole('button', { name: '确认重播' }).click()
  await expect(replayPanel.getByText(/播放中 · 0 \/ 2 条/)).toBeVisible()
  await page.screenshot({ path: testInfo.outputPath('dashboard-demo-mode.png'), fullPage: true })
  expect(actions).toEqual(['start', 'pause', 'replay'])
  expect(requests).toContain('scenarios')
  expect(requests).toContain('replay')

  await page.goto('/settings')
  await toggle.press('Space')
  await page.reload()
  await expect(toggle).not.toBeChecked()
  const requestCount = requests.length
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('情感分布', { exact: true })).toBeVisible()
  await expect(replayPanel).toHaveCount(0)
  await page.goto('/import')
  await expect(page.getByText('粘贴评论导入', { exact: true })).toBeVisible()
  await expect(page.getByText('演示数据 · 内置舆情场景')).toHaveCount(0)
  expect(requests).toHaveLength(requestCount)
})

test('empty dashboard directs users to import and mentions scenarios only in demo mode', async ({ page }) => {
  await page.route('**/api/datasets', (route) => route.fulfill({ json: { datasets: [] } }))
  await page.goto('/dashboard')
  await expect(page.getByText(/先导入一批真实反馈/)).toBeVisible()
  await expect(page.getByText(/创建内置场景/)).toHaveCount(0)
  await expect(page.getByRole('link', { name: '导入数据', exact: true }).last()).toHaveAttribute('href', '/data?tab=import')
  await page.goto('/settings')
  await page.getByRole('switch', { name: '启用演示模式' }).press('Space')
  await page.goto('/dashboard')
  await expect(page.getByText(/创建内置场景/)).toBeVisible()
})

test('settings remove the dictionary and dashboard explains saved AI keywords', async ({ page }) => {
  await page.goto('/settings')
  await expect(page.getByRole('button', { name: '保存词典' })).toHaveCount(0)
  await expect(page.getByText('自定义关键词词典', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '保存设置', exact: true })).toBeVisible()
  const dictionaryRequests: string[] = []
  page.on('request', request => { if (new URL(request.url()).searchParams.has('dictionary')) dictionaryRequests.push(request.url()) })
  await page.route('**/api/datasets/7/stats**', route => route.fulfill({ json: { total: 3, analyzed: 2, sentiment: { pos: 1, neu: 1, neg: 1 }, topics: [], keywords: [{ word: 'AI识别的业务关键词', count: 2 }], trend: [] } }))
  await page.route('**/api/datasets/7/comments**', route => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('关键词云（AI 分析结果）', { exact: true })).toBeVisible()
  await expect(page.getByText('汇总已分析 2 / 3 条评论的关键词；同一关键词在每条评论中只计一次。')).toBeVisible()
  expect(dictionaryRequests).toEqual([])
  await page.route('**/api/datasets/7/stats**', route => route.fulfill({ json: { total: 3, analyzed: 3, sentiment: { pos: 1, neu: 1, neg: 1 }, topics: [], keywords: [], trend: [] } }))
  await page.reload()
  await expect(page.getByText('已分析评论暂未提取到关键词。')).toBeVisible()
})

test('members with dataset view permission can play, change speed, and pause replay', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('insight-demo-mode', 'true'))
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets/7/stats**', route => route.fulfill({ json: { total: 2, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [], keywords: [], trend: [] } }))
  await page.route('**/api/datasets/7/comments**', route => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  const actions: string[] = []
  let state = { generation: 'test-round', status: 'idle', revision: 0, speed: 5, total: 0, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null, alertCount: 0, alerts: [], liveComments: [] }
  await page.route('**/api/datasets/7/simulate**', route => {
    if(route.request().method()==='GET') return route.fulfill({json:state})
    const action=new URL(route.request().url()).pathname.split('/').at(-1)!
    actions.push(action)
    if(action==='start')state={...state,status:'playing',total:2,revision:state.revision+1}
    if(action==='pause')state={...state,status:'paused',revision:state.revision+1}
    if(action==='speed')state={...state,speed:10,revision:state.revision+1}
    return route.fulfill({json:state})
  })
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByRole('button', { name: '播放', exact: true })).toBeEnabled()
  await expect(page.getByLabel('评论重放速度')).toBeEnabled()
  await page.getByRole('button', { name: '播放', exact: true }).click()
  await expect(page.getByRole('button', { name: '暂停', exact: true })).toBeVisible()
  await page.getByLabel('评论重放速度').selectOption('10')
  await page.getByRole('button', { name: '暂停', exact: true }).click()
  await expect(page.getByRole('button', { name: '继续', exact: true })).toBeVisible()
  expect(actions).toEqual(['start', 'speed', 'pause'])
})

test('replay controls remain disabled without dataset view permission', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('insight-demo-mode', 'true'))
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: [] }] } }))
  await page.route('**/api/datasets/7/stats**', route => route.fulfill({ json: { total: 2, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [], keywords: [], trend: [] } }))
  await page.route('**/api/datasets/7/comments**', route => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByRole('button', { name: '播放', exact: true })).toBeDisabled()
  await expect(page.getByLabel('评论重放速度')).toBeDisabled()
  await expect(page.getByText('需要此评论集的查看权限才能控制评论重放。')).toBeVisible()
})

test('missing account model configuration explains disabled analysis without hiding history', async ({ page }) => {
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'run_analysis', 'manage_problems', 'generate_reports'] }] } }))
  await page.route('**/api/datasets/7/workflows/current', route => route.fulfill({ json: { job: { id: '9', datasetId: '7', status: 'completed', stage: 'done', total: 2, analysisDone: 2, processed: 2, assigned: 2, failed: 0, unassigned: 0, reportId: 51, attempt: 1, error: '' } } }))
  await page.route('**/api/datasets/7/analysis', route => route.fulfill({ json: { job: { id: '8', datasetId: '7', status: 'done', total: 2, processed: 2, failed: 0, concurrency: 6 } } }))
  await page.goto('/analysis?dataset=7')
  await expect(page.getByRole('button', { name: '仅分析情感、主题与关键词' })).toBeDisabled()
  await expect((await aiAction(page, '一键自动分析'))).toBeDisabled()
  await expect(page.getByText(/当前账号尚未配置 API Key/)).toBeVisible()
  await expect(page.getByRole('link', { name: '前往模型设置' })).toHaveAttribute('href', '/settings')
  await expect(page.getByText('String must contain at least 1 character(s)')).toHaveCount(0)
  await expect(page.getByText(/任务 #9 · 已完成/)).toBeVisible()
  await expect(page.getByRole('link', { name: '查看自动报告' })).toBeVisible()
  await page.getByRole('link', { name: '前往模型设置' }).click()
  await page.getByPlaceholder('sk-...').fill('test-key-for-member')
  await page.getByPlaceholder('https://api.openai.com/v1').fill('not-a-url')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await page.goto('/analysis?dataset=7')
  await expect(page.getByText(/AI 服务地址格式不正确/)).toBeVisible()
  await expect((await aiAction(page, '一键自动分析'))).toBeDisabled()
  await page.getByRole('link', { name: '前往模型设置' }).click()
  await page.getByPlaceholder('https://api.openai.com/v1').fill('https://example.com/v1')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await page.goto('/analysis?dataset=7')
  await expect((await aiAction(page, '一键自动分析'))).toBeEnabled()
  await expect(page.getByRole('button', { name: '仅分析情感、主题与关键词' })).toBeEnabled()
  await expect(page.getByRole('link', { name: '前往模型设置' })).toHaveCount(0)
})

test('ongoing workflow controls remain usable without a locally saved key', async ({ page }) => {
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'run_analysis', 'manage_problems', 'generate_reports'] }] } }))
  let status = 'running'
  await page.route('**/api/datasets/7/workflows/current', route => route.fulfill({ json: { job: { id: '9', datasetId: '7', status, stage: 'analysis', total: 2, analysisDone: 0, processed: 0, assigned: 0, failed: 0, unassigned: 0, reportId: null, attempt: 1, error: '' } } }))
  await page.route('**/api/datasets/7/workflows/9/pause', route => { status = 'paused'; return route.fulfill({ json: { ok: true } }) })
  await page.goto('/analysis?dataset=7')
  await expect(page.getByText(/当前账号尚未配置 API Key/)).toBeVisible()
  await expect(page.getByRole('button', { name: '停止自动流程' })).toBeEnabled()
  await page.getByRole('button', { name: '暂停整个流程' }).click()
  await expect(page.getByRole('button', { name: '继续自动流程' })).toBeEnabled()
})

test('standalone analysis keeps its start, realtime progress and controls after the legacy redirect', async ({ page }) => {
  await page.route('**/api/datasets', (route) => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'run_analysis'] }] } }))
  let sendProgress: (() => void) | undefined
  await page.routeWebSocket('**/socket.io/**', (socket) => {
    socket.send('0{"sid":"analysis-test","upgrades":[],"pingInterval":25000,"pingTimeout":20000,"maxPayload":1000000}')
    socket.onMessage((message) => {
      if (message === '40') socket.send('40{"sid":"analysis-test"}')
      if (message === '42["join-dataset","7"]') {
        sendProgress = () => socket.send('42["analysis:progress",{"datasetId":"7"}]')
      }
    })
  })
  const job = { id: '8', datasetId: '7', status: 'pending', total: 4, processed: 0, failed: 0, concurrency: 6 }
  let started = false
  const actions: string[] = []
  await page.route('**/api/datasets/7/analysis**', (route) => {
    const request = route.request()
    if (request.method() === 'GET') return route.fulfill({ json: { job: started ? job : null } })
    const action = new URL(request.url()).pathname.split('/').at(-1)!
    actions.push(action)
    if (action === 'analysis') {
      expect(request.postDataJSON()).toMatchObject({ apiKey: 'test-key', model: 'mock', concurrency: 6 })
      started = true
    }
    if (action === 'pause') job.status = 'paused'
    if (action === 'resume') job.status = 'running'
    if (action === 'cancel') started = false
    return route.fulfill({ json: { job, ok: true } })
  })

  await page.goto('/analysis?dataset=7')
  await expect(page).toHaveURL(/\/problems\?dataset=7#workflow-task$/)
  const controls = page.getByRole('region', { name: '单独分析评论' })
  await expect(page.getByRole('button', { name: 'AI', exact: true })).toHaveCount(0)
  await controls.getByRole('button', { name: '仅分析情感、主题与关键词' }).click()
  const progress = controls.getByRole('progressbar', { name: '评论分析进度' })
  await expect(progress).toHaveAttribute('aria-valuenow', '0')
  await expect.poll(() => !!sendProgress).toBe(true)
  job.status = 'running'
  job.processed = 2
  sendProgress?.()
  await expect(progress).toHaveAttribute('aria-valuenow', '50')
  await controls.getByRole('button', { name: '暂停', exact: true }).click()
  await page.reload()
  await expect(progress).toHaveAttribute('aria-valuenow', '50')
  await controls.getByRole('button', { name: '恢复', exact: true }).click()
  await controls.getByRole('button', { name: '取消', exact: true }).click()
  await expect(progress).toHaveCount(0)
  page.once('dialog', (dialog) => dialog.accept())
  await controls.getByRole('button', { name: '清空分析结果' }).click()
  await expect.poll(() => actions).toEqual(['analysis', 'pause', 'resume', 'cancel', 'reset'])
})

test('quality review can label praise without changing business categories', async ({ page }) => {
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member', displayName: '售后处理专员小王' }, csrfToken: 'test' } }))
  const run = { id: '9', source: 'assist', model: 'mock', status: 'completed', createdAt: '2026-12-02T08:00:00Z' }
  let sampled = false
  let reviewed = false
  await page.route('**/api/datasets/7/classification-runs', route => route.fulfill({ json: { runs: [run] } }))
  await page.route('**/api/datasets/7/classification-runs/9?*', route => route.fulfill({ json: {
    run, accuracy: reviewed ? 0 : null,
    metrics: { total: 1, valid: 1, failed: 0, pending: 0, sampled: Number(sampled), reviewed: Number(reviewed), correct: 0 },
    items: sampled ? [{ id: '1', commentId: '11', content: '体验很好', kind: 'uncertain', predictionTitle: '暂不归类', goldKind: 'praise', goldTitle: '好评', reviewedAt: reviewed ? run.createdAt : null, correct: reviewed ? false : null }] : [],
    previous: {},
  } }))
  await page.route('**/api/datasets/7/classification-runs/9/sample', route => {
    sampled = true
    return route.fulfill({ json: { ok: true } })
  })
  await page.route('**/api/datasets/7/classification-runs/9/predictions/1', route => {
    reviewed = true
    return route.fulfill({ json: { ok: true } })
  })
  const businessWrites:string[]=[]
  page.on('request', request => {if(request.method()==='POST' && request.url().includes('/problems'))businessWrites.push(request.url())})
  await page.reload()
  const tabs = page.getByRole('navigation', { name: '问题处理标签' })
  await expect(tabs.getByRole('link', { name: '问题卡片' })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('region', { name: '问题卡片列表' })).toBeVisible()
  await tabs.getByRole('link', { name: '归类评估', exact: true }).click()
  await expect(page).toHaveURL(/\/problems\?dataset=7&tab=quality$/)
  await expect(page.getByRole('region', { name: '问题卡片列表' })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: '归类质量评估' })).toBeVisible()
  await expect(page.getByRole('link', { name: '成员管理', exact: true })).toHaveCount(0)
  await expect(page.getByText('暂无评估', {exact:true})).toBeVisible()
  await page.getByRole('button', { name: '抽取本轮最多 150 条核对样本' }).click()
  await page.getByLabel('人工标注归属').selectOption('praise')
  const saved=page.waitForRequest(request=>request.url().endsWith('/predictions/1')&&request.method()==='PATCH')
  await page.getByRole('button',{name:'确认正确归属'}).click()
  expect((await saved).postDataJSON()).toEqual({kind:'praise'})
  await expect(page.getByText('0%', { exact: true })).toBeVisible()
  await page.goBack()
  await expect(page.getByRole('region', { name: '问题卡片列表' })).toBeVisible()
  await page.goForward()
  await expect(page.getByText('0%', { exact: true })).toBeVisible()
  expect(businessWrites).toEqual([])
})

test('view-only employees can inspect quality results but cannot label', async ({ page }) => {
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view'] }] } }))
  const run={id:'9',source:'automation',model:'mock',status:'completed',createdAt:'2026-12-02T08:00:00Z'}
  await page.route('**/api/datasets/7/classification-runs',route=>route.fulfill({json:{runs:[run]}}))
  await page.route('**/api/datasets/7/classification-runs/9?*',route=>route.fulfill({json:{run,accuracy:null,metrics:{total:1,valid:1,failed:0,pending:0,sampled:1,reviewed:0,correct:0},items:[{id:'1',commentId:'11',content:'体验很好',predictionTitle:'暂不归类',kind:'uncertain',reviewedAt:null}],previous:{}}}))
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/quality?dataset=7&tag=a&tag=b#review')
  await expect(page).toHaveURL(/\/problems\?dataset=7&tag=a&tag=b&tab=quality#review$/)
  await expect(page.getByRole('navigation', { name: '问题处理标签' }).getByRole('link', { name: '归类评估' })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('navigation', { name: '移动导航' }).getByRole('link', { name: '质检', exact: true })).toHaveCount(0)
  await expect(page.getByText('当前评论集仅可查看质检结果，抽样和标注需要“处理问题”权限。')).toBeVisible()
  await expect(page.getByText('体验很好', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '确认正确归属' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '抽取本轮最多 150 条核对样本' })).toHaveCount(0)
  await expect(page.getByLabel('人工标注归属')).toBeDisabled()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
})
