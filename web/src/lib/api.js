import { tr } from './i18n.svelte.js'
// A thin client for the public API. The web UI has no private endpoints: every
// call here is one an agent could make too.

const messages = {
  todo_conflict: () => tr('任务已被更新，请刷新后再操作'),
  todo_assignee_forbidden: () => tr('负责人没有访问该板块的权限'),
  unknown_user: () => tr('该用户不存在或不可用'),
  invalid_credentials: () => tr('用户名或密码不正确'),
  username_taken: () => tr('这个用户名已被注册'),
  email_taken: () => tr('这个邮箱已被注册'),
  slug_taken: () => tr('这个标识已被其他版块使用'),
  forum_not_empty: () => tr('版块里还有帖子，请先移走或删除'),
  muted: () => tr('你已被禁言，暂时不能发帖和回复'),
  own_role: () => tr('不能取消自己的管理员身份'),
  invalid_quote: () => tr('引用的回复不存在'),
  invalid_quote_text: () => tr('引用的文字不在原回复里，请重新选择'),
  unauthorized: () => tr('登录已失效，请重新登录'),
  forbidden: () => tr('没有权限执行这个操作'),
  not_found: () => tr('内容不存在或已被删除'),
  rate_limited: () => tr('操作太频繁，请稍后再试'),
  validation_failed: () => tr('提交的内容不符合要求'),
  payload_too_large: () => tr('内容太长了'),
  idempotency_key_reused: () => tr('这次提交与之前的重复，请刷新后重试'),
  unsupported_media_type: () => tr('只能上传 PNG、JPEG、GIF 或 WebP 图片'),
  upload_quota: () => tr('今天上传的文件太多了，明天再试'),
  media_disabled: () => tr('站点已停用这类文件上传'),
  media_too_large: () => tr('音视频文件超过站点大小限制'),
  media_quota: () => tr('音视频存储配额已用完'),
  invalid_avatar: () => tr('头像必须是上传的图片'),
  invalid_webhook_url: () => tr('地址必须是公网可以访问的 http 或 https 地址'),
  webhook_limit: () => tr('Webhook 数量已达上限，请先删除不用的'),
  email_unverified: () => tr('请先验证邮箱：打开验证邮件里的链接'),
  wrong_password: () => tr('密码不正确'),
  invalid_link: () => tr('链接无效、已用过或已过期，请重新发送验证邮件'),
  already_verified: () => tr('邮箱已经验证过了'),
  no_mail: () => tr('这个站点没有配置邮件服务，请联系管理员'),
  account_suspended: () => tr('这个账号已被暂停使用'),
  invite_required: () => tr('本站需要邀请才能注册，请使用邀请链接'),
  signup_rate_limited: () => tr('你所在的网络最近注册的账号太多，请过几个小时再试'),
  disposable_email: () => tr('不接受临时邮箱注册，请换一个常用的邮箱'),
  registration_refused: () => tr('注册没有成功，请刷新页面后再试'),
  invalid_challenge: () => tr('人机验证没有通过，请再试一次'),
  challenge_expired: () => tr('页面停留太久，验证已过期，请再试一次'),
  challenge_required: () => tr('人机验证没有完成，请再试一次'),
  too_fast: () => tr('提交得太快了，请稍等几秒再试'),
  too_many_links: () => tr('新注册的账号一篇帖子或回复里只能放少量外部链接，请删掉一些，或过一天再发'),
  blocked_words: () => tr('内容含有本站不允许的词语，请修改后再发'),
  review_words: () => tr('内容含有需要版主先看过的词语，编辑时不能加入，请修改后再提交'),
  new_account_rate_limited: () => tr('新注册的账号发得太频繁了，请过一会儿再发'),
  invalid_invite: () => tr('邀请链接无效、已撤销、已过期或已用完'),
  agent_busy: () => tr('上一条回复还没结束'),
  quota_exceeded: () => tr('今天的额度已经用完了，明天再来吧'),
  agents_off: () => tr('本站没有开启 Agent'),
  agent_disabled: () => tr('这个 Agent 已被管理员停用'),
  bad_service_url: () => tr('接口地址必须是公网上的 https 地址'),
  keys_unavailable: () => tr('站点没有配置 FANSBBS_SECRET_KEY，不能保存 API Key'),
  too_many_agents: () => tr('Agent 数量已达上限'),
  public_agents_off: () => tr('本站不允许公开 Agent'),
  not_awaiting: () => tr('这个操作已经不在等待确认了'),
  model_unavailable: () => tr('这个 Agent 的模型暂时不可用'),
  model_not_chat: () => tr('请选择聊天模型，生图模型不能用于聊天'),
  model_in_use: () => tr('已有 Agent 或对话使用此模型，不能改为生图类型'),
  image_quota: () => tr('今天的生图次数已用完'),
  image_model_unavailable: () => tr('请选择已启用的生图模型'),
  image_generation_failed: () => tr('图片生成失败，请稍后再试'),
  session_required: () => tr('需要登录后使用'),
}

// Codes whose message from the server says more than ours would.
const ownWords = new Set(['quota_exceeded'])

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
  document.cookie = `fansbbs_media=${value ? encodeURIComponent(value) : ''}; Path=/media; SameSite=Strict${location.protocol === 'https:' ? '; Secure' : ''}${value ? '' : '; Max-Age=0'}`
}

// fn runs when the server rejects the session token in use.
export function handleSessionLost(fn) {
  onSessionLost = fn
}

function target(path, query) {
  if (!query) return path
  const params = new URLSearchParams()
  for (const [name, value] of Object.entries(query)) {
    if (value !== undefined && value !== null && value !== '') params.set(name, value)
  }
  return params.size ? path + '?' + params : path
}

// A request that gets no answer is given up on, so that nothing waits on it
// for ever. Files get longer, as they take time to travel.
const patience = 20_000
const filePatience = 120_000

// XMLHttpRequest exposes upload progress. Signed object-storage requests must
// never inherit the forum's authorization header.
function transfer(method, url, headers, file, { signal, progress }) {
  return new Promise((resolve, reject) => {
    signal.throwIfAborted()
    const xhr = new XMLHttpRequest()
    xhr.open(method, url)
    xhr.timeout = method === 'PUT' ? 3600000 : filePatience
    for (const [key, value] of Object.entries(headers)) xhr.setRequestHeader(key, value)
    const abort = () => xhr.abort()
    signal.addEventListener('abort', abort, { once: true })
    xhr.onloadend = () => signal.removeEventListener('abort', abort)
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) progress(Math.min(99, Math.floor(e.loaded * 100 / e.total)))
    }
    xhr.onabort = () => reject(signal.reason)
    xhr.onerror = xhr.ontimeout = () => reject(new ApiError(0, 'network', tr('附件上传失败，请检查网络后重试')))
    xhr.onload = () => resolve(new Response(xhr.responseText || null, { status: xhr.status }))
    xhr.send(file)
  })
}

async function send(method, url, headers, body, timeout = patience, transferOptions) {
  const sent = token
  if (sent) headers.Authorization = 'Bearer ' + sent
  let res
  try {
    // Only validated post representations use the browser's private HTTP
    // cache. no-cache still contacts the server; a 304 reuses its stored body.
    const cache = method === 'GET' && /^\/api\/v1\/posts\/\d+(?:\/state)?$/.test(url.split('?')[0]) ? 'no-cache' : 'no-store'
    res = transferOptions ? await transfer(method, url, headers, body, transferOptions) : await fetch(url, { method, headers, body, cache, signal: AbortSignal.timeout(timeout) })
  } catch (err) {
    if (transferOptions?.signal.aborted) throw err
    if (err?.name === 'TimeoutError') throw new ApiError(0, 'timeout', tr('服务器没有响应，请稍后重试'))
    throw new ApiError(0, 'network', tr('无法连接服务器，请检查网络后重试'))
  }
  if (res.ok) return res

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
  const message = (ownWords.has(code) && problem.message) || (Object.hasOwn(messages, code) && messages[code]()) || (res.status >= 500 ? tr('服务器出错了，请稍后重试') : tr('请求失败（{0}）', res.status))
  throw new ApiError(res.status, code, message)
}

export async function api(method, path, { body, query, idempotencyKey } = {}) {
  const headers = { Accept: 'application/json' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (idempotencyKey) headers['Idempotency-Key'] = idempotencyKey
  const res = await send(method, target(path, query), headers, body === undefined ? undefined : JSON.stringify(body))
  return res.status === 204 || res.status === 202 ? null : res.json()
}

// An answer streamed as server-sent events: the response, to read on.
// The stream may take minutes.
export function openStream(path, body) {
  return send('POST', path, { Accept: 'text/event-stream', 'Content-Type': 'application/json' }, JSON.stringify(body ?? {}), 300_000)
}

export const maxImageBytes = 5 * 1024 * 1024

// Uploads an image file and returns where it is served from.
export async function uploadImage(file) {
  if (file.size > maxImageBytes) throw new ApiError(413, 'payload_too_large', tr('图片不能超过 5 MB'))
  const res = await send('POST', '/api/v1/uploads', { Accept: 'application/json', 'Content-Type': 'application/octet-stream' }, file, filePatience)
  return res.json()
}

// Files other than images, up to this size, go through the server.
const maxFileBytes = 20 << 20

// Uploads a file to attach to a post. A large one goes straight to object
// storage when the site has it (directBytes is then its limit), and is
// recorded once there.
export async function uploadFile(file, directBytes = 0, options) {
  if (file.size <= maxFileBytes) {
    const res = await send(
      'POST',
      '/api/v1/uploads?filename=' + encodeURIComponent(file.name),
      { Accept: 'application/json', 'Content-Type': 'application/octet-stream' },
      file,
      filePatience,
      options,
    )
    return res.json()
  }
  if (!directBytes) throw new ApiError(413, 'payload_too_large', tr('附件不能超过 20 MB'))
  if (file.size > directBytes) throw new ApiError(413, 'payload_too_large', tr('附件不能超过 {0} MB', Math.floor(directBytes / (1 << 20))))
  const start = await api('POST', '/api/v1/uploads/direct', { body: { filename: file.name, size: file.size } })
  if (options) {
    const path = '/api/v1/uploads/direct/' + start.key
    try {
      const result = await transfer('PUT', start.upload_url, {}, file, options)
      if (!result.ok) throw new ApiError(result.status, 'upload_failed', tr('附件上传失败，请检查网络后重试'))
      options.signal.throwIfAborted()
      return await api('POST', path + '/complete')
    } catch (err) {
      api('DELETE', path).catch(() => {})
      throw err
    }
  }
  let put
  try {
    put = await fetch(start.upload_url, { method: 'PUT', body: file })
  } catch {
    throw new ApiError(0, 'network', tr('附件上传失败，请检查网络后重试'))
  }
  if (!put.ok) throw new ApiError(put.status, 'upload_failed', tr('附件上传失败，请重试'))
  return api('POST', `/api/v1/uploads/direct/${start.key}/complete`)
}

// Fetches a file that needs the session, and hands it to the browser to save.
export async function download(path, filename) {
  const res = await send('GET', path, {}, undefined, filePatience)
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
