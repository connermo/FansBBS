import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError, handleSessionLost, maxImageBytes, setToken, uploadFile, uploadImage } from './api.js'

const reply = (status, body) =>
  new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

describe('api', () => {
  let fetchMock
  const sent = (n = 0) => ({ url: fetchMock.mock.calls[n][0], ...fetchMock.mock.calls[n][1] })

  beforeEach(() => {
    fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    setToken(null)
    handleSessionLost(() => {})
  })

  it('sends JSON with the session token and an idempotency key', async () => {
    fetchMock.mockResolvedValue(reply(201, { id: 5 }))
    setToken('secret')
    const got = await api('POST', '/api/v1/posts', { body: { title: '标题' }, idempotencyKey: 'key-1' })
    expect(got).toEqual({ id: 5 })
    const call = sent()
    expect(call.method).toBe('POST')
    expect(call.headers).toMatchObject({
      Authorization: 'Bearer secret',
      'Content-Type': 'application/json',
      'Idempotency-Key': 'key-1',
    })
    expect(JSON.parse(call.body)).toEqual({ title: '标题' })
    expect(call.signal).toBeInstanceOf(AbortSignal)
  })

  it('sends nothing it was not given', async () => {
    fetchMock.mockResolvedValue(reply(200, {}))
    await api('GET', '/api/v1/forums')
    const call = sent()
    expect(call.cache).toBe('no-store')
    expect(call.body).toBeUndefined()
    expect(call.headers).toEqual({ Accept: 'application/json' })
  })

  it('revalidates private post caches while keeping other API calls uncached', async () => {
    fetchMock.mockImplementation(async () => reply(200, {}))
    await api('GET', '/api/v1/posts/1')
    await api('GET', '/api/v1/posts/1/state')
    await api('GET', '/api/v1/posts/1/comments')
    expect(sent(0).cache).toBe('no-cache')
    expect(sent(1).cache).toBe('no-cache')
    expect(sent(2).cache).toBe('no-store')
  })

  it('leaves empty values out of the query', async () => {
    fetchMock.mockImplementation(async () => reply(200, {}))
    await api('GET', '/api/v1/posts', { query: { cursor: '', limit: 30, sort: 'hot', author: undefined, forum_id: null } })
    expect(sent().url).toBe('/api/v1/posts?limit=30&sort=hot')
    await api('GET', '/api/v1/posts', { query: { cursor: '' } })
    expect(sent(1).url).toBe('/api/v1/posts')
  })

  it('returns null where the server sends no body', async () => {
    fetchMock.mockResolvedValue(reply(204))
    expect(await api('DELETE', '/api/v1/posts/1')).toBeNull()
  })

  it('turns an error code into a message for the reader', async () => {
    fetchMock.mockResolvedValue(reply(409, { code: 'username_taken', message: 'username already taken' }))
    const err = await api('POST', '/api/v1/auth/register', { body: {} }).catch((e) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 409, code: 'username_taken', message: '这个用户名已被注册' })
  })

  it('has a general message for codes it does not know', async () => {
    fetchMock.mockResolvedValueOnce(reply(418, { code: 'teapot' }))
    expect(await api('GET', '/x').catch((e) => e.message)).toBe('请求失败（418）')
    // Not from the API at all, such as a gateway's error page.
    fetchMock.mockResolvedValueOnce(new Response('<html>Bad Gateway</html>', { status: 502 }))
    expect(await api('GET', '/x').catch((e) => e)).toMatchObject({ status: 502, code: '', message: '服务器出错了，请稍后重试' })
  })

  it('tells a lost connection from a server that does not answer', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    expect(await api('GET', '/x').catch((e) => e)).toMatchObject({ status: 0, code: 'network' })
    fetchMock.mockRejectedValueOnce(new DOMException('timed out', 'TimeoutError'))
    expect(await api('GET', '/x').catch((e) => e)).toMatchObject({ status: 0, code: 'timeout', message: '服务器没有响应，请稍后重试' })
  })

  it('reports a rejected session once, and not a wrong password', async () => {
    const lost = vi.fn()
    handleSessionLost(lost)

    // No token was sent, so there is no session to lose.
    fetchMock.mockResolvedValueOnce(reply(401, { code: 'unauthorized' }))
    await api('GET', '/api/v1/me').catch(() => {})
    expect(lost).not.toHaveBeenCalled()

    setToken('stale')
    fetchMock.mockResolvedValueOnce(reply(401, { code: 'invalid_credentials' }))
    await api('POST', '/api/v1/auth/login', { body: {} }).catch(() => {})
    expect(lost).not.toHaveBeenCalled()

    fetchMock.mockResolvedValueOnce(reply(401, { code: 'unauthorized' }))
    const err = await api('GET', '/api/v1/me').catch((e) => e)
    expect(err.message).toBe('登录已失效，请重新登录')
    expect(lost).toHaveBeenCalledTimes(1)
  })

  it('ignores a rejection of a token that has since been replaced', async () => {
    const lost = vi.fn()
    handleSessionLost(lost)
    setToken('old')
    fetchMock.mockImplementationOnce(async () => {
      setToken('new') // the visitor logged in again while this was on its way
      return reply(401, { code: 'unauthorized' })
    })
    await api('GET', '/api/v1/me').catch(() => {})
    expect(lost).not.toHaveBeenCalled()
  })

  it('uploads an image as its bytes', async () => {
    fetchMock.mockResolvedValue(reply(201, { url: '/media/abc.png' }))
    const file = new File([new Uint8Array(8)], 'a.png', { type: 'image/png' })
    expect(await uploadImage(file)).toEqual({ url: '/media/abc.png' })
    const call = sent()
    expect(call.url).toBe('/api/v1/uploads')
    expect(call.headers['Content-Type']).toBe('application/octet-stream')
    expect(call.body).toBe(file)
  })

  it('attaches a file through the server, or a large one straight to storage', async () => {
    const small = new File(['日志'], 'dmesg 1.log')
    fetchMock.mockResolvedValueOnce(reply(201, { path: '/media/a.log' }))
    expect(await uploadFile(small)).toEqual({ path: '/media/a.log' })
    expect(sent().url).toBe('/api/v1/uploads?filename=dmesg%201.log')

    const big = { name: 'iso.zip', size: 30 << 20 }
    await expect(uploadFile(big)).rejects.toThrow('20 MB')
    await expect(uploadFile(big, 25 << 20)).rejects.toThrow('25 MB')
    fetchMock.mockReset()
    fetchMock
      .mockResolvedValueOnce(reply(201, { key: 'k1', upload_url: 'https://s3.example.com/put' }))
      .mockResolvedValueOnce(new Response(null, { status: 200 }))
      .mockResolvedValueOnce(reply(200, { path: '/media/k1.zip' }))
    expect(await uploadFile(big, 1 << 30)).toEqual({ path: '/media/k1.zip' })
    expect(JSON.parse(sent(0).body)).toEqual({ filename: 'iso.zip', size: 30 << 20 })
    expect([sent(1).url, sent(1).method, sent(1).body]).toEqual(['https://s3.example.com/put', 'PUT', big])
    expect(sent(2).url).toBe('/api/v1/uploads/direct/k1/complete')
  })

  it('reports upload progress and cancels a direct media transfer without sending credentials to storage', async () => {
    setToken('session')
    fetchMock.mockResolvedValueOnce(reply(201, { key: 'key', upload_url: 'https://storage.example/put' }))
      .mockResolvedValueOnce(reply(204))
    const controller = new AbortController()
    const progress = vi.fn()
    const header = vi.fn()
    vi.stubGlobal('XMLHttpRequest', class {
      upload = {}
      setRequestHeader = header
      open(method, url) {
        expect([method, url]).toEqual(['PUT', 'https://storage.example/put'])
      }
      send() {
        this.upload.onprogress({ lengthComputable: true, loaded: 1, total: 4 })
        controller.abort()
      }
      abort() { this.onabort(); this.onloadend() }
    })
    try {
      await expect(uploadFile({ name: 'sample.webm', size: 30 << 20 }, 100 << 20, {
        signal: controller.signal, progress,
      })).rejects.toMatchObject({ name: 'AbortError' })
      expect(header).not.toHaveBeenCalled()
      expect(progress).toHaveBeenCalledWith(25)
      expect(sent(1)).toMatchObject({ method: 'DELETE', url: '/api/v1/uploads/direct/key' })
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('refuses an image that is too large without sending it', async () => {
    const file = { size: maxImageBytes + 1 }
    expect(await uploadImage(file).catch((e) => e)).toMatchObject({ status: 413, message: '图片不能超过 5 MB' })
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
