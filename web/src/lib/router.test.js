import { beforeEach, describe, expect, it } from 'vitest'
import { route, nav, navigate, link, forumPath, userPath, searchPath, listHref, postHref } from './router.svelte.js'

const at = (path) => {
  navigate(path)
  return { ...route }
}

describe('router', () => {
  beforeEach(() => navigate('/'))

  it.each([
    ['/', { page: 'forum', kind: 'all', postId: null }],
    ['/p/7', { page: 'forum', kind: 'all', postId: 7 }],
    ['/f/3', { page: 'forum', kind: 'forum', forumId: 3, postId: null }],
    ['/f/3/p/7', { page: 'forum', kind: 'forum', forumId: 3, postId: 7 }],
    ['/u/alice_1', { page: 'forum', kind: 'user', username: 'alice_1' }],
    ['/u/alice_1/p/9', { kind: 'user', username: 'alice_1', postId: 9 }],
    ['/todos', { page: 'todos', kind: 'todos', forumId: null, todoId: null }],
    ['/todos/7', { page: 'todos', todoId: 7 }],
    ['/f/3/todos', { page: 'todos', forumId: 3, todoId: null }],
    ['/f/3/todos/7', { page: 'todos', forumId: 3, todoId: 7 }],
    ['/bookmarks', { kind: 'bookmarks' }],
    ['/following', { kind: 'following' }],
    ['/notifications/p/4', { kind: 'notifications', postId: 4 }],
    ['/messages', { page: 'forum', kind: 'messages', conversationId: null, postId: null }],
    ['/messages/12', { page: 'forum', kind: 'messages', conversationId: 12 }],
    ['/agents', { page: 'forum', kind: 'agents', agentId: null, chatId: null, agentEdit: false }],
    ['/agents/new', { kind: 'agents', agentId: null, agentEdit: true }],
    ['/agents/new-site', { kind: 'agents', agentId: null, agentEdit: true, siteAgent: true }],
    ['/a/7', { page: 'forum', kind: 'agent', agentToken: 7, postId: null }],
    ['/a/7/p/3', { page: 'forum', kind: 'agent', agentToken: 7, postId: 3 }],
    ['/agents/5', { kind: 'agents', agentId: 5, chatId: null, agentEdit: false }],
    ['/agents/5/edit', { kind: 'agents', agentId: 5, agentEdit: true }],
    ['/agents/5/tasks', { kind: 'agents', agentId: 5, agentTasks: true, agentTaskEdit: false, agentTaskId: null, agentEdit: false }],
    ['/agents/5/tasks/new', { kind: 'agents', agentId: 5, agentTasks: true, agentTaskEdit: true, agentTaskId: null, agentEdit: false }],
    ['/agents/5/tasks/12/edit', { kind: 'agents', agentId: 5, agentTasks: true, agentTaskEdit: true, agentTaskId: 12, agentEdit: false }],
    ['/agents/5/logs', { kind: 'agents', agentId: 5, agentLogs: true, agentTasks: false }],
    ['/agents/5/c/9', { kind: 'agents', agentId: 5, chatId: 9 }],
    ['/admin/groups', { page: 'admin', tab: 'groups' }],
    ['/search?q=%E5%86%85%E6%A0%B8%20', { kind: 'search', q: '内核' }],
    ['/search/p/2?q=rcu', { kind: 'search', q: 'rcu', postId: 2 }],
    ['/search?q=rcu&forum=3', { kind: 'search', q: 'rcu', forumId: 3 }],
    ['/settings/profile', { page: 'profile' }],
    ['/settings/tokens', { page: 'tokens' }],
    ['/settings/webhooks', { page: 'webhooks' }],
    ['/admin/users', { page: 'admin', tab: 'users' }],
    ['/verify-email?token=abc-_1', { page: 'verify', token: 'abc-_1' }],
    ['/verify-email', { page: 'verify', token: '' }],
    ['/reset-password?token=t1', { page: 'reset', token: 't1' }],
    ['/register?invite=c1', { page: 'register', token: 'c1' }],
    ['/admin/site', { page: 'admin', tab: 'site' }],
    ['/admin/tags', { page: 'admin', tab: 'tags' }],
  ])('%s', (path, expected) => {
    expect(at(path)).toMatchObject(expected)
  })

  it('/admin/users/:username is one account', () => {
    expect(at('/admin/users/alice')).toMatchObject({ page: 'admin', tab: 'users', username: 'alice' })
    expect(at('/admin/users/a').page).toBe('notfound')
  })

  it('/admin is the overview', () => {
    expect(at('/admin')).toMatchObject({ page: 'admin', tab: 'overview' })
  })

  it.each(['/nowhere', '/f/0', '/f/abc', '/f/3/extra', '/u/ab', '/admin/secrets', '/tags', '/users', '/settings/tokens/p/3', '/p/0', '/messages/0', '/messages/3/p/4', '/messages/3/x', '/agents/0', '/agents/5/c', '/agents/5/x', '/agents/5/p/3', '/agents/5/tasks/0/edit', '/agents/5/tasks/12', '/agents/5/tasks/12/x'])(
    '%s is not a page',
    (path) => {
      expect(at(path).page).toBe('notfound')
    },
  )

  it('navigates through history, so that back works', () => {
    navigate('/f/3')
    navigate('/f/3/p/7')
    expect(location.pathname).toBe('/f/3/p/7')
    const before = history.length
    navigate('/f/3/p/8', { replace: true })
    expect(history.length).toBe(before)
    expect(route.postId).toBe(8)
  })

  it('follows the browser going back', async () => {
    navigate('/f/3')
    navigate('/bookmarks')
    history.back()
    await new Promise((resolve) => window.addEventListener('popstate', resolve, { once: true }))
    expect(route).toMatchObject({ kind: 'forum', forumId: 3 })
  })

  it('builds list and post links for the list being looked at', () => {
    expect([listHref(), postHref(5)]).toEqual(['/', '/p/5'])
    navigate('/f/3/p/7')
    expect([listHref(), postHref(5)]).toEqual(['/f/3', '/f/3/p/5'])
    navigate('/u/alice')
    expect([listHref(), postHref(5)]).toEqual(['/u/alice', '/u/alice/p/5'])
    navigate('/notifications')
    expect([listHref(), postHref(5)]).toEqual(['/notifications', '/notifications/p/5'])
    navigate('/search?q=a b')
    expect([listHref(), postHref(5)]).toEqual(['/search?q=a%20b', '/search/p/5?q=a%20b'])
    navigate('/search?q=rcu&forum=3')
    expect([listHref(), postHref(5)]).toEqual(['/search?q=rcu&forum=3', '/search/p/5?q=rcu&forum=3'])
  })

  it('builds paths', () => {
    expect([forumPath(null), forumPath(4), userPath('bob'), searchPath('内核 rcu')]).toEqual([
      '/',
      '/f/4',
      '/u/bob',
      '/search?q=%E5%86%85%E6%A0%B8%20rcu',
    ])
  })

  it('takes plain clicks on links and leaves modified ones to the browser', () => {
    const a = document.createElement('a')
    a.setAttribute('href', '/f/9')
    a.addEventListener('click', link)
    document.body.append(a)

    const modified = new MouseEvent('click', { bubbles: true, cancelable: true, ctrlKey: true })
    a.dispatchEvent(modified)
    expect(modified.defaultPrevented).toBe(false)
    expect(route.forumId).toBeNull()

    const plain = new MouseEvent('click', { bubbles: true, cancelable: true })
    a.dispatchEvent(plain)
    expect(plain.defaultPrevented).toBe(true)
    expect(route.forumId).toBe(9)
    a.remove()
  })
})

it('explicit sidebar navigation refreshes an unchanged list, but modified clicks do not', () => {
  navigate('/f/3')
  const before = nav.refresh
  const event = { button: 0, defaultPrevented: false, currentTarget: { getAttribute: () => '/f/3' }, preventDefault() { this.defaultPrevented = true } }
  link(event, { refresh: true })
  expect(nav.refresh).toBe(before + 1)
  expect(route.forumId).toBe(3)
  link({ ...event, defaultPrevented: false, ctrlKey: true }, { refresh: true })
  expect(nav.refresh).toBe(before + 1)
})

it('records navigation even when opening the current URL to leave an editor', () => {
  navigate('/p/7')
  const before = nav.navigation
  navigate('/p/7')
  expect(nav.navigation).toBe(before + 1)
})
