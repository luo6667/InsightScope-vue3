/**
 * 📘 lib/socket.ts —— socket.io 客户端单例（技术栈：socket.io-client）
 *
 * 模块级缓存一个 Socket 实例（getSocket() 懒创建），全局只连一条连接：
 * - 默认与页面同源；Vite 和生产反代都转发 /socket.io；
 * - 握手使用个人会话 Cookie；实时连接失败时核对 HTTP 会话后再决定是否退出登录；
 * - refreshSocketAuth()：登录后重连。
 */
import { io, type Socket } from 'socket.io-client'

import { getCSRFToken, getCurrentUser, notifyUnauthorized } from './auth'
import { apiUrl } from './env'

let socket: Socket | null = null

/**
 * socket.io 连接地址：
 * 默认同源，避免浏览器用 127.0.0.1 打开页面时把 Cookie 发送到 localhost。
 * 显式设置 VITE_SOCKET_URL 时仍可连接独立部署的 Socket.IO 服务。
 */
const SOCKET_URL = import.meta.env.VITE_SOCKET_URL || undefined

export function getSocket(): Socket {
  if (!socket) {
    socket = io(SOCKET_URL, {
      transports: ['websocket', 'polling'],
      withCredentials: true,
    })
    socket.on('connect_error', async (err) => {
      if (err.message !== 'unauthorized') return
      const user = getCurrentUser()
      const csrf = getCSRFToken()
      if (!user || !csrf) return
      try {
        const response = await fetch(apiUrl('/auth/me'), { credentials: 'include' })
        if (response.status === 401 && getCurrentUser()?.id === user.id && getCSRFToken() === csrf) {
          notifyUnauthorized()
        }
      } catch { /* A realtime transport error is not proof that the HTTP session expired. */ }
    })
    socket.on('disconnect', (reason) => {
      if (reason !== 'io server disconnect') return
      window.dispatchEvent(new Event('insight:permissions-changed'))
      socket?.connect()
    })
  }
  return socket
}

/** 访问口令变化后调用：更新握手凭据并重连（socket.io 重连是新连接） */
export function refreshSocketAuth(): void {
  if (!socket) return
  if (socket.connected) socket.disconnect()
  socket.connect()
}

export function disconnectSocket(): void {
  socket?.disconnect()
}
