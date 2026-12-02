import { expect, test } from '@playwright/test'

for (const width of [1280, 390]) {
  test(`evaluation separates rounds and preserves original predictions at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 900 })
    const runs = [
      { id: '2', source: 'automation', model: '新模型', status: 'completed', temperature: 0.2, createdAt: '2026-12-02T08:00:00Z' },
      { id: '1', source: 'assist', model: '旧模型', status: 'completed', temperature: 0.2, createdAt: '2026-12-01T08:00:00Z' },
    ]
    let sampled = false
    let reviewed = false
    const writes: string[] = []
    await page.route('**/socket.io/**', route => route.abort())
    await page.routeWebSocket('**/socket.io/**', socket => socket.close())
    await page.route('**/api/**', route => {
      const request = route.request()
      const path = new URL(request.url()).pathname
      if (!path.startsWith('/api/')) return route.continue()
      if (request.method() !== 'GET') writes.push(path)
      if (path === '/api/auth/status') return route.fulfill({ json: { user: { id: '1', username: 'test', role: 'admin', active: true, displayName: '测试核对员' }, csrfToken: 'test' } })
      if (path === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '评估评论集', permissions: ['view', 'manage_problems'] }] } })
      if (path.endsWith('/problems')) return route.fulfill({ json: { problems: [{ id: '8', title: '物流问题', kind: 'problem' }] } })
      if (path.endsWith('/classification-runs')) return route.fulfill({ json: { runs } })
      if (path.endsWith('/2/sample')) {
        sampled = true
        return route.fulfill({ json: { sampled: 1 } })
      }
      if (path.endsWith('/2/predictions/20')) {
        expect(request.postDataJSON()).toEqual({ kind: 'praise' })
        reviewed = true
        return route.fulfill({ json: { ok: true } })
      }
      if (path.endsWith('/classification-runs/2')) return route.fulfill({ json: {
        run: runs[0], accuracy: reviewed ? 0 : null,
        metrics: { total: 3, valid: 1, failed: 1, pending: 1, sampled: sampled ? 1 : 0, reviewed: reviewed ? 1 : 0, correct: 0 },
        previous: { '10': { kind: 'praise', title: '好评' } },
        items: sampled ? [{ id: '20', commentId: '10', content: '这次体验很好，物流也很快。', kind: 'problem', problemId: 8, predictionTitle: '物流问题', reason: '原始模型判断', goldKind: reviewed ? 'praise' : '', goldTitle: reviewed ? '好评' : '', correct: reviewed ? false : null, reviewedAt: reviewed ? '2026-12-02T08:01:00Z' : null }] : [],
      } })
      if (path.endsWith('/classification-runs/1')) return route.fulfill({ json: { run: runs[1], accuracy: 1, metrics: { total: 2, valid: 2, failed: 0, pending: 0, sampled: 2, reviewed: 2, correct: 2 }, items: [], previous: {} } })
      return route.fulfill({ json: {} })
    })
    const consoleErrors: string[] = []
    page.on('pageerror', error => consoleErrors.push(error.message))
    await page.goto('/quality?dataset=7')
    await expect(page.getByLabel('AI 评估轮次')).toHaveValue('2')
    await expect(page.getByText('暂无评估', { exact: true })).toBeVisible()
    await expect(page.getByText('请求失败或响应无效 1 条', { exact: false })).toBeVisible()
    await page.getByRole('button', { name: '抽取本轮最多 150 条核对样本' }).click()
    const choice = page.getByLabel('人工标注归属')
    await expect(choice).toHaveValue('__prediction')
    await expect(page.getByText('上轮人工答案（仅供参考）：好评')).toBeVisible()
    await choice.focus()
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('ArrowDown')
    await expect(choice).toHaveValue('praise')
    await page.getByRole('button', { name: '确认正确归属' }).click()
    await expect(page.getByText('0%', { exact: true })).toBeVisible()
    await expect(page.getByText('0 / 1', { exact: true })).toBeVisible()
    await expect(page.getByText('AI 原判断：物流问题 · 原始模型判断')).toBeVisible()
    await expect(page.getByText('人工答案：好评 · 判断错误', { exact: false })).toBeVisible()
    await expect(page.getByRole('link', { name: '前往问题处理' })).toHaveAttribute('href', /problem=8/)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`accuracy-${width}.png`), fullPage: true })
    await page.getByLabel('AI 评估轮次').selectOption('1')
    await expect(page.getByText('100%', { exact: true })).toBeVisible()
    await expect(page.getByText('2 / 2', { exact: true })).toBeVisible()
    await page.getByLabel('AI 评估轮次').selectOption('2')
    await expect(page.getByText('0%', { exact: true })).toBeVisible()
    expect(writes).toEqual(['/api/datasets/7/classification-runs/2/sample', '/api/datasets/7/classification-runs/2/predictions/20'])
    expect(consoleErrors).toEqual([])
  })
}
