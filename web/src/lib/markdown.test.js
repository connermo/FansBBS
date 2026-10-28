import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown.js'

const dom = (source) => {
  const root = document.createElement('div')
  root.innerHTML = renderMarkdown(source)
  return root
}

describe('renderMarkdown', () => {
  it('renders the GitHub dialect the editor writes', () => {
    const root = dom('## 小标题\n\n**粗** 和 ~~删~~\n\n| a | b |\n| - | - |\n| 1 | 2 |\n\n- [x] 做完\n- [ ] 没做')
    expect(root.querySelector('h2').textContent).toBe('小标题')
    expect(root.querySelector('strong').textContent).toBe('粗')
    expect(root.querySelector('del').textContent).toBe('删')
    expect(root.querySelectorAll('td')).toHaveLength(2)
    const boxes = root.querySelectorAll('input[type=checkbox]')
    expect(boxes).toHaveLength(2)
    expect([...boxes].every((box) => box.disabled)).toBe(true)
  })

  it('links mentions, but not in addresses, paths or code', () => {
    const root = dom('@alice 和@bob，邮件 a@carol.com，路径 /x/@dave，`@erin`，@x')
    const links = [...root.querySelectorAll('a[data-mention]')]
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['/u/alice', '/u/bob'])
    expect(links[0].textContent).toBe('@alice')
    expect(links[0].hasAttribute('target')).toBe(false)
  })

  it('keeps single line breaks', () => {
    expect(dom('第一行\n第二行').querySelector('br')).not.toBeNull()
  })

  it('treats missing text as empty', () => {
    expect(renderMarkdown(undefined)).toBe('')
    expect(renderMarkdown(null)).toBe('')
  })

  it('removes what could run script', () => {
    const root = dom(
      '<script>alert(1)</script><img src="x" onerror="alert(1)"><a href="javascript:alert(1)">点我</a><iframe src="https://example.com"></iframe>',
    )
    expect(root.querySelector('script')).toBeNull()
    expect(root.querySelector('iframe')).toBeNull()
    expect(root.querySelector('img').hasAttribute('onerror')).toBe(false)
    expect(root.querySelector('a').hasAttribute('href')).toBe(false)
  })

  it('removes what could restyle or imitate the page', () => {
    const root = dom('<p style="position:fixed" class="btn" id="app">字</p><style>body{display:none}</style><form><button>登录</button><input type="password"></form>')
    const p = root.querySelector('p')
    expect(p.hasAttribute('style') || p.hasAttribute('class') || p.hasAttribute('id')).toBe(false)
    expect(root.querySelector('style, form, button, input')).toBeNull()
  })

  it('opens links elsewhere without passing on the referrer', () => {
    const a = dom('[文档](https://example.com/a)').querySelector('a')
    expect(a.getAttribute('href')).toBe('https://example.com/a')
    expect(a.getAttribute('target')).toBe('_blank')
    expect(a.getAttribute('rel')).toContain('noopener')
    expect(a.getAttribute('rel')).toContain('nofollow')
  })

  it('loads images lazily and keeps a width given in the post', () => {
    const [plain, sized] = dom('![图](/media/a.png)\n\n<img src="/media/b.png" alt="b" width="50%" srcset="evil 2x">').querySelectorAll('img')
    expect(plain.getAttribute('loading')).toBe('lazy')
    expect(plain.getAttribute('referrerpolicy')).toBe('no-referrer')
    expect(sized.getAttribute('width')).toBe('50%')
    expect(sized.hasAttribute('srcset')).toBe(false)
  })

  it('shows an uploaded image through its smaller copy, keeping the original at hand', () => {
    const hash = 'a'.repeat(64)
    const [photo, moving, outside, forged] = dom(
      `![](/media/${hash}.jpg) ![](/media/${hash}.gif) ![](https://example.com/x.jpg) <img src="https://example.com/y.png" data-original="https://evil.example/z">`,
    ).querySelectorAll('img')
    expect(photo.getAttribute('src')).toBe(`/media/${hash}.jpg?w=1600`)
    expect(photo.dataset.original).toBe(`/media/${hash}.jpg`)
    expect(moving.getAttribute('src')).toBe(`/media/${hash}.gif`)
    expect(outside.getAttribute('src')).toBe('https://example.com/x.jpg')
    expect(outside.dataset.original).toBeUndefined()
    expect(forged.dataset.original).toBeUndefined()
  })

  it('escapes code and names its language in a data attribute', () => {
    const code = dom('```Go extra\nif a < b && c > d {}\n```').querySelector('pre > code')
    expect(code.dataset.lang).toBe('go')
    expect(code.textContent).toBe('if a < b && c > d {}')
    expect(code.children).toHaveLength(0)
  })

  it('ignores a language name that is not a plain word', () => {
    const code = dom('```"><b>x\ncode\n```').querySelector('pre > code')
    expect(code.hasAttribute('data-lang')).toBe(false)
  })

  it('keeps short table cells on one line', () => {
    const cells = [...dom('| 版块 | 内容 |\n|---|---|\n| 内核技术 | Linux 内核、驱动、调度、内存、文件系统 |').querySelectorAll('th, td')]
    expect(cells.map((c) => c.hasAttribute('data-short'))).toEqual([true, true, true, false])
    // A post cannot ask for it.
    expect(dom('<p data-short>x</p>').querySelector('p').hasAttribute('data-short')).toBe(false)
  })
})
