import { expect, type Page, test } from '@playwright/test'

import type { WikiFields, WikiPage } from '../src/api/wiki'

const user = { id: '1', username: 'test', displayName: '审核员', role: 'admin', active: true }
const note = '回退逻辑未覆盖登录态。修复版本 2.1.0'
const now = '2026-12-18T08:00:00Z'
const title = '登录页闪退'
const markdown = (fields: WikiFields) =>
  `# ${fields.title}\n\n## 症状\n\n${fields.symptoms || '待补充'}\n\n## 根因\n\n${fields.root_cause || '待补充'}\n\n## 标准回复\n\n${fields.standard_reply || '待补充'}\n`

async function fixture(page: Page, initial: 'pending' | 'resolved' = 'pending', failOnce = false) {
  const problem = {
    id: '11',
    datasetId: '7',
    title,
    kind: 'problem',
    status: initial as string,
    priority: 'medium',
    note: '',
    commentCount: 0,
    assigneeId: null,
    dueAt: null,
    effectiveAt: null,
    recurrenceAt: null,
    recurrenceCommentId: null,
  }
  let wiki: WikiPage | null = null
  let polls = 0
  let generates = 0
  let writes = 0
  let links: { id: string; to_page_id: string; slug: string; title: string; link_type: string }[] =
    []
  const other = {
    id: '3',
    to_page_id: '22',
    title: '登录状态循环失效',
    slug: 'login-loop',
    link_type: 'same_version',
  }
  await page.route('**/socket.io/**', (route) => route.abort())
  await page.routeWebSocket('**/socket.io/**', (socket) => socket.close())
  await page.addInitScript(() =>
    localStorage.setItem(
      'insight-ai-settings:1',
      JSON.stringify({
        baseUrl: 'https://example.com/v1',
        apiKey: 'test-key',
        model: 'mock',
        embeddingModel: 'wiki-embedding',
        temperature: 0.2,
      }),
    ),
  )
  await page.route('**/api/**', async (route) => {
    const url = new URL(route.request().url())
    const path = url.pathname
    if (!path.startsWith('/api/')) return route.continue()
    const method = route.request().method()
    const send = (json: unknown) => route.fulfill({ json })
    if (path === '/api/auth/status') return send({ user, csrfToken: 'test' })
    if (path === '/api/users') return send({ users: [user] })
    if (path === '/api/datasets')
      return send({
        datasets: [{ id: '7', name: '合成测试集', permissions: ['view', 'manage_problems'] }],
      })
    if (path.endsWith('/workflows/current')) return send({ job: null })
    if (path.endsWith('/problems/unassigned')) return send({ comments: [], total: 0, page: 1 })
    if (path.endsWith('/problems')) return send({ problems: [problem] })
    if (path.endsWith('/problems/11')) {
      if (method === 'PATCH') {
        writes++
        Object.assign(problem, route.request().postDataJSON())
      }
      return send({ problem, comments: [], events: [], page: 1 })
    }
    if (path === '/api/wiki/pages/by-card/11') return send({ page: wiki })
    if (path === '/api/wiki/generate') {
      expect(problem.status).toBe('resolved')
      expect(route.request().postDataJSON().problem_card_id).toBe('11')
      generates++
      polls = 0
      wiki = {
        id: '21',
        dataset_id: '7',
        problem_card_id: '11',
        slug: 'card-11',
        title,
        status: 'draft',
        generation_status: 'generating',
        generation_error: '',
        symptoms: '',
        impact: '',
        root_cause: problem.note,
        workaround: '',
        resolution: '',
        standard_reply: '',
        tags: ['闪退'],
        module: '登录',
        introduced_version: '',
        fixed_version: '2.1.0',
        content_md: '',
        feedback_count: 4,
        negative_rate_peak: null,
        first_seen_at: now,
        resolved_at: now,
        published_at: null,
        updated_at: now,
        recurrence_count: 10,
      }
      return send({ id: wiki.id, slug: wiki.slug, status: 'generating' })
    }
    if (path === '/api/wiki/pages/id/21') {
      if (wiki?.generation_status === 'generating' && ++polls >= 2) {
        wiki.generation_status = failOnce && generates === 1 ? 'failed' : 'ready'
        wiki.generation_error =
          wiki.generation_status === 'failed' ? '模型请求失败，可重试或手动填写' : ''
        if (wiki.generation_status === 'ready') wiki.symptoms = '用户反馈进入登录页后闪退'
        wiki.content_md = markdown(wiki)
      }
      return send({ page: wiki, links, timeline: [], canManage: true })
    }
    if (path === '/api/wiki/pages/21/preview')
      return send({ content_md: markdown(route.request().postDataJSON()) })
    if (path === '/api/wiki/pages/21' && method === 'PUT' && wiki) {
      Object.assign(wiki, route.request().postDataJSON())
      wiki.content_md = markdown(wiki)
      return send({ page: wiki })
    }
    if (path === '/api/wiki/pages/21' && method === 'DELETE' && wiki) {
      wiki = null
      links = []
      return route.fulfill({ status: 204 })
    }
    if (path === '/api/wiki/pages/21/publish' && wiki) {
      wiki.status = 'published'
      wiki.published_at = now
      return send({ page: wiki })
    }
    if (path === '/api/wiki/pages/21/suggest-links')
      return send({ links: links.length ? [] : [other], pages: links.length ? [] : [{ id: '22', title: other.title }] })
    if (path === '/api/wiki/search') {
      expect(route.request().postDataJSON()).toMatchObject({
        query: '刚打开登录就退出',
        config: { model: 'wiki-embedding' },
      })
      return send({
        limited: false,
        matches: [
          { id: '21', slug: 'card-11', title: wiki?.title, symptoms: wiki?.symptoms, score: 0.95 },
        ],
      })
    }
    if (path === '/api/wiki/pages/21/match-recurrence') {
      expect(route.request().postDataJSON().config.model).toBe('wiki-embedding')
      return send({
        limited: false,
        matches: [{ id: '22', slug: other.slug, title: other.title, symptoms: '', score: 0.91 }],
      })
    }
    if (path === '/api/wiki/pages/21/links') {
      const input = route.request().postDataJSON()
      expect(input.to_page_id).toBe('22')
      const link = { ...other, link_type: input.link_type }
      links = [link]
      return send({ link })
    }
    if (path === '/api/wiki/pages') {
      const status = url.searchParams.get('status') ?? 'published'
      const keyword = url.searchParams.get('keyword') ?? ''
      const tag = url.searchParams.get('tag') ?? ''
      const module = url.searchParams.get('module') ?? ''
      const rows =
        wiki &&
        (status === 'all' || wiki.status === status) &&
        [wiki.title, wiki.symptoms, wiki.standard_reply].some((text) => text.includes(keyword)) &&
        (!tag || wiki.tags.some((text) => text.includes(tag))) &&
        wiki.module.includes(module)
          ? [wiki]
          : []
      return send({
        pages: rows,
        total: rows.length,
        page: 1,
        pageSize: 20,
        draftCount: wiki?.status === 'draft' ? 1 : 0,
      })
    }
    if (path === '/api/wiki/pages/card-11') {
      return send({
        page: wiki,
        links,
        canManage: true,
        reviewProgress: { total: 4, reviewed: 3, distinct: 2 },
        timeline: [
          { id: '1', event_type: 'recurrence', note: '新增疑似复发反馈 +1', created_at: now },
        ],
      })
    }
    if (path === '/api/wiki/pages/login-loop' && wiki) {
      return send({
        page: {
          ...wiki,
          id: '22',
          slug: other.slug,
          title: other.title,
          recurrence_count: 0,
          content_md: markdown({ ...wiki, title: other.title }),
        },
        links: [],
        canManage: false,
        timeline: [],
      })
    }
    return send({})
  })
  return {
    updateWikiFields(fields: Partial<WikiFields>) {
      if (!wiki) throw new Error('Wiki draft has not been generated')
      Object.assign(wiki, fields)
      wiki.content_md = markdown(wiki)
    },
    get generates() {
      return generates
    },
    get writes() {
      return writes
    },
  }
}

test('semantic Wiki search and explicit recurrence confirmation on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 900 })
  await fixture(page)
  await closeProblem(page)
  await page.getByRole('button', { name: '生成草稿', exact: true }).click()
  await expect(page.getByLabel('症状', { exact: true })).toHaveValue('用户反馈进入登录页后闪退')
  await page.getByRole('button', { name: '发布知识页' }).click()
  await page.getByRole('link', { name: '返回知识 Wiki' }).click()
  await page.getByLabel('搜索 Wiki').fill('刚打开登录就退出')
  await page.getByRole('button', { name: '语义搜索', exact: true }).click()
  await expect(page.getByRole('heading', { name: '语义搜索结果' })).toBeVisible()
  await page.getByRole('link', { name: `查看 Wiki：${title}`, exact: true }).click()
  await expect(page.getByText('3 / 4 条', { exact: true })).toBeVisible()
  await expect(page.getByText('可对照的不同原文', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: '核对关联反馈' })).toHaveAttribute('href', /tab=quality&dataset=7&reviewCard=11/)
  await page.getByRole('button', { name: '匹配疑似复发' }).click()
  await expect(page.getByRole('button', { name: '确认复发关联' })).toBeVisible()
  await expect(page.getByText('复发关联', { exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: '确认复发关联' }).click()
  await expect(page.getByText('复发关联', { exact: true })).toBeVisible()
  await expect(page.getByText(/疑似复发 · 已记录 10 条反馈/)).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})

async function closeProblem(page: Page) {
  await page.goto('/problems?dataset=7&problem=11')
  await page.getByRole('button', { name: '编辑', exact: true }).click()
  await page.getByRole('combobox', { name: '状态', exact: true }).selectOption('resolved')
  await page.getByPlaceholder('记录处理依据或下一步动作').fill(note)
  await page.getByRole('button', { name: '保存处理记录' }).click()
  await expect(page.getByRole('dialog', { name: '生成 Wiki 草稿？' })).toBeVisible()
}

test('Wiki cards use a footer action and the empty state uses an outlined link', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.addInitScript(() => localStorage.setItem('insight-theme', 'light'))
  await fixture(page)
  const wikiListRequests: string[] = []
  page.on('request', request => {
    const url = new URL(request.url())
    if (url.pathname === '/api/wiki/pages') wikiListRequests.push(url.searchParams.get('dataset') || '')
  })
  await page.goto('/wiki')
  const status = page.getByLabel('状态', { exact: true })
  await expect(status).toHaveValue('all')
  await expect(status.locator('option')).toHaveText(['全部', '已发布', '待审核', '已归档'])
  const dataset = page.getByLabel('数据集', { exact: true })
  await expect(dataset).toHaveValue('')
  await expect(page.getByText('选择数据集以查看知识页', { exact: true })).toBeVisible()
  expect(wikiListRequests).toEqual([])
  const filtered = page.waitForRequest(request => {
    const url = new URL(request.url())
    return url.pathname === '/api/wiki/pages' && url.searchParams.get('dataset') === '7'
  })
  await dataset.selectOption('7')
  await filtered
  await expect(page.getByRole('link', { name: /^待审核/ })).toHaveAttribute('href', /dataset=7/)
  const emptyAction = page.getByRole('link', { name: '前往问题处理', exact: true })
  await expect(emptyAction).toHaveAttribute('href', '/problems?dataset=7')
  await expect(emptyAction).toHaveCSS('border-top-width', '1px')
  await expect(emptyAction).toHaveCSS('text-decoration-line', 'none')
  await page.screenshot({ path: testInfo.outputPath('wiki-empty-action.png') })

  await closeProblem(page)
  await page.getByRole('button', { name: '生成草稿', exact: true }).click()
  await expect(page).toHaveURL(/\/wiki\/review\/21$/)
  await page.getByRole('link', { name: '返回待审核列表' }).click()
  await expect(dataset).toHaveValue('7')
  const heading = page.getByRole('heading', { name: title, exact: true })
  const review = page.getByRole('link', { name: `审核 Wiki：${title}`, exact: true })
  await expect(page.getByRole('link', { name: title, exact: true })).toHaveCount(0)
  await expect(heading).toBeVisible()
  await expect(review).toHaveAttribute('href', '/wiki/review/21')
  const [headingBox, reviewBox] = await Promise.all([heading.boundingBox(), review.boundingBox()])
  expect(reviewBox!.y).toBeGreaterThan(headingBox!.y)
  expect(reviewBox!.x).toBeGreaterThan(headingBox!.x)
  await page.screenshot({ path: testInfo.outputPath('wiki-draft-action.png') })
  await review.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/wiki\/review\/21$/)
})

for (const width of [1280, 390]) {
  test(`close, review, publish, search and link a Wiki page at ${width}px`, async ({
    page,
  }, testInfo) => {
    await page.setViewportSize({ width, height: 900 })
    const state = await fixture(page)
    await closeProblem(page)
    await page.getByRole('button', { name: '生成草稿', exact: true }).click()
    await expect(page).toHaveURL(/\/wiki\/review\/21$/)
    await expect(page.getByText('正在生成草稿，完成后将自动刷新。')).toBeVisible()
    await expect(page.getByLabel('症状', { exact: true })).toHaveValue('用户反馈进入登录页后闪退')
    await expect(page.getByLabel(/^根因/)).toHaveValue(note)
    await page.getByLabel('标题', { exact: true }).fill('登录异常处理指南')
    await page.getByLabel('影响', { exact: true }).fill('用户无法继续登录。')
    await page.getByLabel('标准回复', { exact: true }).fill('建议重新登录后检查当前提示。')
    const preview = page.getByLabel('Wiki 实时预览')
    await expect(preview.getByText('建议重新登录后检查当前提示。', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: '发布知识页' })).toBeDisabled()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`wiki-review-${width}.png`), fullPage: true })
    await page.getByRole('button', { name: '保存修改' }).click()
    await expect(page.getByRole('button', { name: '发布知识页' })).toBeEnabled()
    await page.getByRole('button', { name: '发布知识页' }).click()
    await expect(page).toHaveURL(/\/wiki\/card-11$/)
    await expect(page.getByText(/疑似复发 · 已记录 10 条反馈/)).toBeVisible()
    await expect(page.getByRole('link', { name: '查看来源问题卡片' })).toHaveAttribute(
      'href',
      /problem=11/,
    )
    if (width === 1280) {
      await page.getByLabel('关联知识页', { exact: true }).selectOption('22')
      await page.getByRole('button', { name: '关联所选 Wiki' }).click()
    } else {
      await page.getByRole('button', { name: '添加关联', exact: true }).click()
    }
    const related = page.getByRole('link', { name: '登录状态循环失效', exact: true })
    await expect(related).toBeVisible()
    await page.screenshot({ path: testInfo.outputPath(`wiki-detail-${width}.png`), fullPage: true })
    await related.click()
    await expect(page).toHaveURL(/\/wiki\/login-loop$/)
    await page.getByRole('link', { name: '返回知识 Wiki' }).click()
    const searched = page.waitForRequest((request) => {
      const url = new URL(request.url())
      return url.pathname === '/api/wiki/pages' && url.searchParams.get('keyword') === '检查当前' &&
        url.searchParams.get('tag') === '闪' && url.searchParams.get('module') === '录'
    })
    await page.getByLabel('搜索 Wiki').fill('检查当前')
    await page.getByRole('textbox', { name: '标签', exact: true }).fill('闪')
    await page.getByLabel('模块', { exact: true }).fill('录')
    await searched
    await expect(page.getByRole('heading', { name: '登录异常处理指南', exact: true })).toBeVisible()
    await expect(page.getByText('用户反馈进入登录页后闪退', { exact: true })).toBeVisible()
    await expect(page.getByText('用户无法继续登录。', { exact: true })).toBeVisible()
    await expect(page.getByRole('list', { name: '标签' }).getByText('闪退', { exact: true })).toBeVisible()
    await expect(page.getByText('2.1.0', { exact: true })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await expect(page.getByRole('link', { name: '查看 Wiki：登录异常处理指南', exact: true })).toBeVisible()
    const nav = page.getByRole('navigation', { name: width < 1024 ? '移动导航' : '主导航' })
    await expect(nav.getByRole('link', { name: '知识 Wiki' })).toBeVisible()
    expect(state.generates).toBe(1)
    expect(state.writes).toBe(1)
  })
}

test('declining Wiki generation keeps the card resolved', async ({ page }) => {
  const state = await fixture(page)
  await closeProblem(page)
  await page.getByRole('button', { name: '取消', exact: true }).click()
  await expect(page.locator('section[aria-labelledby="problem-detail-title"]').getByText('已解决', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '生成 Wiki 草稿', exact: true })).toBeVisible()
  expect(state.generates).toBe(0)
  expect(state.writes).toBe(1)
})

test('a failed Wiki task leaves an editable draft and can be retried', async ({ page }) => {
  const state = await fixture(page, 'resolved', true)
  await page.goto('/problems?dataset=7&problem=11')
  await page.getByRole('button', { name: '生成 Wiki 草稿', exact: true }).click()
  await expect(page.getByText('模型请求失败，可重试或手动填写')).toBeVisible()
  await expect(page.getByLabel('症状', { exact: true })).toBeEditable()
  await page.getByRole('button', { name: '重试生成' }).click()
  await expect(page.getByLabel('症状', { exact: true })).toHaveValue('用户反馈进入登录页后闪退')
  expect(state.generates).toBe(2)
  expect(state.writes).toBe(0)
})

test('saving a Wiki draft refreshes its title in the review list', async ({ page }) => {
  await fixture(page, 'resolved')
  await page.goto('/problems?dataset=7&problem=11')
  await page.getByRole('button', { name: '生成 Wiki 草稿', exact: true }).click()

  const back = page.getByRole('link', { name: '返回待审核列表' })
  await back.click()
  const previousTitle = page.getByRole('heading', { name: title, exact: true })
  await expect(previousTitle).toBeVisible()
  await page.getByRole('link', { name: `审核 Wiki：${title}`, exact: true }).click()

  const newTitle = '登录故障排查草稿'
  const input = page.getByLabel('标题', { exact: true })
  await expect(input).toBeEditable()
  await input.fill(newTitle)
  await page.getByRole('button', { name: '保存修改' }).click()
  await expect(page.getByText('已保存', { exact: true })).toBeVisible()

  await back.click()
  await expect(page).toHaveURL(/\/wiki\?status=draft$/)
  await expect(page.getByRole('heading', { name: newTitle, exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: `审核 Wiki：${newTitle}`, exact: true })).toBeVisible()
  await expect(previousTitle).toHaveCount(0)
})

test('refreshing Wiki links keeps unsaved draft fields and preview', async ({ page }) => {
  const state = await fixture(page, 'resolved')
  await page.goto('/problems?dataset=7&problem=11')
  await page.getByRole('button', { name: '生成 Wiki 草稿', exact: true }).click()

  const titleInput = page.getByLabel('标题', { exact: true })
  const replyInput = page.getByLabel('标准回复', { exact: true })
  const localTitle = '本地编辑的排查标题'
  const localReply = '请保留这条尚未保存的回复。'
  const serverTitle = '服务器上的排查标题'
  await expect(titleInput).toBeEditable()
  await titleInput.fill(localTitle)
  await replyInput.fill(localReply)
  const preview = page.getByLabel('Wiki 实时预览')
  await expect(preview.getByText(localReply, { exact: true })).toBeVisible()

  state.updateWikiFields({ title: serverTitle, standard_reply: '服务器上不同的回复。' })
  const refreshed = page.waitForResponse('**/api/wiki/pages/id/21')
  await page.getByRole('button', { name: '添加关联', exact: true }).click()
  expect(await (await refreshed).json()).toMatchObject({ page: { title: serverTitle } })
  await expect(page.getByRole('link', { name: '登录状态循环失效', exact: true })).toBeVisible()
  await expect(page.getByText('建议关联', { exact: true })).toHaveCount(0)

  await expect(titleInput).toHaveValue(localTitle)
  await expect(replyInput).toHaveValue(localReply)
  await expect(preview.getByText(localReply, { exact: true })).toBeVisible()
  await expect(page.getByText('有未保存修改', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '发布知识页' })).toBeDisabled()
})

test('an administrator can permanently delete a Wiki entry', async ({ page }) => {
  await fixture(page, 'resolved')
  await page.goto('/problems?dataset=7&problem=11')
  await page.getByRole('button', { name: '生成 Wiki 草稿', exact: true }).click()
  await expect(page.getByRole('button', { name: '删除 Wiki', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '发布知识页' }).click()
  await expect(page).toHaveURL(/\/wiki\/card-11$/)
  await page.getByRole('button', { name: '删除 Wiki', exact: true }).click()
  const confirmation = page.getByRole('dialog', { name: '删除 Wiki' })
  await confirmation.getByRole('button', { name: '取消' }).click()
  await expect(page).toHaveURL(/\/wiki\/card-11$/)
  await page.getByRole('button', { name: '删除 Wiki', exact: true }).click()
  await confirmation.getByRole('button', { name: '确认删除' }).click()
  await expect(page).toHaveURL(/\/wiki\?status=published$/)
  await expect(page.getByText('没有符合条件的知识页')).toBeVisible()
})
