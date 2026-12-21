import { expect, test } from '@playwright/test'

test('AI triage cites known feedback and saves only a manually edited note', async ({ page }) => {
  const user = { id: '1', username: 'test', displayName: '测试员', role: 'admin', active: true }
  const problem = { id: '3', datasetId: '7', title: '物流问题', kind: 'problem', status: 'pending', priority: 'medium', note: '', commentCount: 1, recentCount: 1 }
  const comment = { id: '10', content: '下单一周还未发货', author: 'A', sentiment: 'neg', timestamp: '2026-11-20T10:00:00Z' }
  let fail = true
  const writes: unknown[] = []
  await page.routeWebSocket('**/socket.io/**', socket => socket.close())
  await page.addInitScript(() => localStorage.setItem('insight-ai-settings:1', JSON.stringify({ baseUrl: 'https://example.com/v1', apiKey: 'test-key', model: 'mock', temperature: 0.2 })))
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    if (!path.startsWith('/api/')) return route.continue()
    if (path === '/api/auth/status') return route.fulfill({ json: { user, csrfToken: 'test' } })
    if (path === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'manage_problems'] }] } })
    if (path === '/api/users') return route.fulfill({ json: { users: [user] } })
    if (path.endsWith('/problems')) return route.fulfill({ json: { problems: [problem] } })
    if (path.endsWith('/problems/unassigned')) return route.fulfill({ json: { comments: [], total: 0 } })
    if (path.endsWith('/problems/3')) {
      if (route.request().method() === 'PATCH') writes.push(route.request().postDataJSON())
      return route.fulfill({ json: { problem, comments: [comment], events: [], page: 1 } })
    }
    if (path === '/api/problem-ai') {
      if (fail) return route.fulfill({ status: 502, json: { error: '模型暂时不可用' } })
      const content = JSON.stringify({ summary: '发货等待时间过长', evidenceIds: [10, '999'], questions: ['核实仓库出库状态'] })
      const chunk = JSON.stringify({ choices: [{ delta: { content } }] })
      return route.fulfill({ contentType: 'text/event-stream', body: 'data: ' + chunk + '\n\ndata: [DONE]\n\n' })
    }
    return route.fulfill({ json: {} })
  })
  await page.goto('/problems?dataset=7&problem=3')
  const generate = page.getByRole('button', { name: '生成 AI 研判草稿' })
  await page.getByRole('button', { name: '生成研判草稿', exact: true }).click()
  await expect(page.getByText('模型暂时不可用')).toBeVisible()
  const note = page.getByPlaceholder('记录处理依据或下一步动作')
  await expect(note).toBeEditable()
  await note.fill('人工已检查订单')
  fail = false
  await generate.click()
  await expect(page.getByRole('link', { name: '评论 #10' })).toHaveAttribute('href', /dataset=7&comment=10/)
  await expect(page.getByRole('link', { name: '评论 #999' })).toHaveCount(0)
  await expect(page.getByRole('textbox', { name: '研判草稿' })).toHaveValue(/发货等待时间过长/)
  await expect(page.getByRole('textbox', { name: '研判草稿' })).toHaveValue(/还需要核实什么：核实仓库出库状态/)
  await expect(page.getByRole('textbox', { name: '研判草稿' })).toHaveValue(/建议下一步：待人工补充/)
  await page.getByRole('textbox', { name: '研判草稿' }).fill('人工确认后，先查看物流记录')
  await expect(page.getByRole('button', { name: '追加到处理备注' })).toHaveCount(0)
  await expect(note).toHaveValue('人工已检查订单')
  await page.getByRole('button', { name: '清除草稿' }).click()
  await expect(page.getByRole('textbox', { name: '研判草稿' })).toHaveCount(0)
  expect(writes).toEqual([])
  await page.getByRole('button', { name: '保存处理记录' }).click()
  await expect.poll(() => writes).toMatchObject([{ status: 'pending', note: '人工已检查订单' }])
})
