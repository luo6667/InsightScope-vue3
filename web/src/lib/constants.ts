/**
 * 📘 lib/constants.ts —— 跨模块共享的常量
 *
 * 只收「多处共用」或「语义需要命名」的值；页面内一次性的数字不往这里塞。
 */

/** 告警记录轮询间隔 */
export const ALERTS_POLL_MS = 5000
/**
 * 评论无限滚动每页条数。
 * 后端 limit 上限是 100，这里取 50：
 * 配合虚拟滚动，每页 50 条只增量渲染可视区的十几项，一次请求的体量也够小。
 */
export const COMMENTS_PAGE_SIZE = 50
/** 文本搜索在停止输入后应用筛选的等待时间 */
export const SEARCH_DEBOUNCE_MS = 500
/** 舆情报告历史：旧版 localStorage key */
export const REPORT_HISTORY_KEY = 'insight-reports'
