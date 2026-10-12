// A thin client for the public API. The web UI has no private endpoints: every
// call here is one an agent could make too.

const messages = {
  invalid_credentials: '用户名或密码不正确',
  username_taken: '这个用户名已被注册',
  email_taken: '这个邮箱已被注册',
  slug_taken: '这个标识已被其他版块使用',
  forum_not_empty: '版块里还有帖子，请先移走或删除',
  muted: '你已被禁言，暂时不能发帖和回复',
  own_role: '不能取消自己的管理员身份',
  invalid_quote: '引用的回复不存在',
  unauthorized: '登录已失效，请重新登录',
  forbidden: '没有权限执行这个操作',
  not_found: '内容不存在或已被删除',
  rate_limited: '操作太频繁，请稍后再试',
  validation_failed: '提交的内容不符合要求',
  payload_too_large: '内容太长了',
  idempotency_key_reused: '这次提交与之前的重复，请刷新后重试',
}

export class ApiError extends Error {
  constructor(status, code, message) {
    super(message)
    this.status = status
    this.code = code
  }
}

let token = null
let onSessionLost = () => {}

export function setToken(value) {
  token = value
}

// fn runs when the server rejects the session token in use.
export function handleSessionLost(fn) {
  onSessionLost = fn
}

export async function api(method, path, { body, query, idempotencyKey } = {}) {
  let url = path
  if (query) {
    const params = new URLSearchParams()
    for (const [name, value] of Object.entries(query)) {
      if (value !== undefined && value !== null && value !== '') params.set(name, value)
    }
    if (params.size) url += '?' + params
  }
  const headers = { Accept: 'application/json' }
  const sent = token
  if (sent) headers.Authorization = 'Bearer ' + sent
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (idempotencyKey) headers['Idempotency-Key'] = idempotencyKey

  let res
  try {
    res = await fetch(url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  } catch {
    throw new ApiError(0, 'network', '无法连接服务器，请检查网络后重试')
  }
  if (res.ok) {
    return res.status === 204 || res.status === 202 ? null : res.json()
  }

  let problem = {}
  try {
    problem = await res.json()
  } catch {
    // Not from the API itself, e.g. a gateway's error page.
  }
  const code = problem.code ?? ''
  if (res.status === 401 && sent && code !== 'invalid_credentials' && sent === token) {
    onSessionLost()
  }
  const message = messages[code] ?? (res.status >= 500 ? '服务器出错了，请稍后重试' : `请求失败（${res.status}）`)
  throw new ApiError(res.status, code, message)
}
