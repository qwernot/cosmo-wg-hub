/** 接口根地址。 */
export const API_BASE = '/api/v1'

/** 实时推送地址（WebSocket）。 */
export function wsURL(): string {
  const proto = location.protocol === 'https:' ? 'wss' : 'ws'
  return `${proto}://${location.host}${API_BASE}/ws`
}
