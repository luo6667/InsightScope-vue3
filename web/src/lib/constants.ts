/**
 * 📘 lib/constants.ts —— 跨模块共享的常量
 *
 * 只收「多处共用」或「语义需要命名」的值；页面内一次性的数字不往这里塞。
 */

/** 告警记录轮询间隔 */
export const ALERTS_POLL_MS = 5000
/** 分析任务进行中（pending/running/paused）的轮询间隔 */
export const ANALYSIS_JOB_POLL_MS = 3000
/**
 * 评论无限滚动每页条数。
 * 后端 limit 上限是 100，这里取 50：
 * 配合虚拟滚动，每页 50 条只增量渲染可视区的十几项，一次请求的体量也够小。
 */
export const COMMENTS_PAGE_SIZE = 50
/** 评论搜索防抖时长：输入停顿 400ms 才把关键词下推到服务端 */
export const COMMENTS_SEARCH_DEBOUNCE_MS = 400
/** 舆情报告历史：旧版 localStorage key */
export const REPORT_HISTORY_KEY = 'insight-reports'
