import type { RangeValue } from './types'

export function validPeriod(range: RangeValue): boolean {
  return (
    !!range.from &&
    !!range.to &&
    range.from <= range.to &&
    Number.isFinite(new Date(`${range.from}T00:00:00`).getTime()) &&
    Number.isFinite(new Date(`${range.to}T23:59:59.999`).getTime())
  )
}

export function periodParams(range: RangeValue): { from: string; to: string } {
  return {
    from: new Date(`${range.from}T00:00:00`).toISOString(),
    to: new Date(`${range.to}T23:59:59.999`).toISOString(),
  }
}

export function periodDays(range: RangeValue): number {
  return Math.round((Date.parse(range.to) - Date.parse(range.from)) / 86400000) + 1
}
