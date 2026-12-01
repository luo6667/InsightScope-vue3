export interface SessionUser {
  id: string
  username: string
  displayName: string
  role: 'admin' | 'member'
  active: boolean
}

export const UNAUTHORIZED_EVENT = 'insight:unauthorized'
export const SESSION_CHANGED_EVENT = 'insight:session-changed'

let csrfToken = ''
let user: SessionUser | null = null
let lastUnauthorizedAt = 0
let sessionEpoch = 0

export function getCSRFToken(): string { return csrfToken }
export function getCurrentUser(): SessionUser | null { return user }
export function getSessionEpoch(): number { return sessionEpoch }

export function setSession(nextUser: SessionUser, nextCSRF: string): void {
  sessionEpoch++
  user = nextUser
  csrfToken = nextCSRF
  window.dispatchEvent(new Event(SESSION_CHANGED_EVENT))
}

export function clearSession(): void {
  sessionEpoch++
  user = null
  csrfToken = ''
  window.dispatchEvent(new Event(SESSION_CHANGED_EVENT))
}

export function notifyUnauthorized(): void {
  const now = Date.now()
  if (now - lastUnauthorizedAt < 1500) return
  lastUnauthorizedAt = now
  clearSession()
  window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
}
