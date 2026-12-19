/**
 * CSV 解析工具（从 ImportPage 提取,独立可测）：
 * - splitCsvLine：单行解析,支持双引号包裹字段、引号内逗号、转义引号 ""
 * - downloadCsvTemplate：下载带 UTF-8 BOM 的模板(Excel 打开不乱码)
 */
import { downloadText } from './download'

/**
 * 逐字符状态机：把整份 CSV 文本切成「记录（行）→ 字段（列）」二维数组。
 * - 支持 \r\n / \n / \r 三种换行
 * - 引号字段内的换行原样保留在字段值里（不再按行 split，长评论不会被撕成两条）
 * - 引号字段用 "" 表示一个 "
 * - 开头 BOM（\uFEFF）去掉
 * - 引号字段内容不 trim；非引号字段才 trim
 */
function splitCsvRecords(text: string): string[][] {
  const src = text.startsWith('\uFEFF') ? text.slice(1) : text
  const records: string[][] = []
  let record: string[] = []
  let field = ''
  let inQuotes = false
  /** 当前字段是否被引号包裹：决定该字段是否参与 trim */
  let wasQuoted = false

  const pushField = () => {
    record.push(wasQuoted ? field : field.trim())
    field = ''
    wasQuoted = false
  }
  const pushRecord = () => {
    pushField()
    records.push(record)
    record = []
  }

  for (let i = 0; i < src.length; i++) {
    const ch = src[i]
    if (inQuotes) {
      if (ch === '"') {
        if (src[i + 1] === '"') {
          field += '"'
          i++
        } else {
          inQuotes = false
        }
      } else {
        field += ch
      }
      continue
    }
    if (ch === '"') {
      inQuotes = true
      wasQuoted = true
    } else if (ch === ',') {
      pushField()
    } else if (ch === '\n') {
      pushRecord()
    } else if (ch === '\r') {
      if (src[i + 1] === '\n') i++
      pushRecord()
    } else {
      field += ch
    }
  }
  // 收尾：文本不以换行结束时补最后一条记录；空文本也返回一条空记录（与旧 splitCsvLine('') → [''] 一致）
  if (field !== '' || record.length > 0 || wasQuoted || inQuotes || records.length === 0) {
    pushRecord()
  }
  return records
}

/** 解析单行 CSV：支持双引号包裹字段、引号内逗号、转义引号 "" */
export function splitCsvLine(line: string): string[] {
  return splitCsvRecords(line)[0] ?? []
}

/** 下载 CSV 模板（带 UTF-8 BOM，Excel 打开不乱码） */
export function downloadCsvTemplate(): void {
  const csv = [
    '评论,作者,平台,情感,来源ID,原文链接,评论时间',
    '快递太慢了，等了三天才到,小明,淘宝,neg,order-1001,https://example.com/review/1001,2026-11-30T10:00:00Z',
    '客服态度很好，问题解决很快,小红,京东,pos,order-1002,https://example.com/review/1002,2026-11-30T11:00:00Z',
  ].join('\r\n')
  downloadText('\uFEFF' + csv, '评论导入模板.csv', 'text/csv;charset=utf-8')
}
