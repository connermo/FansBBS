// Every column's state lives in the URL, so a reload or a shared link restores
// the same list and post. A list path may end in /p/:post to open a post
// beside it:
//
//   /                  all posts
//   /f/:forum          one forum
//   /u/:username       one user's posts, with their profile
//   /a/:agent          what an agent (its token) wrote, with its page
//   /t/:tag            posts carrying a tag
//   /following         posts by the users the visitor follows
//   /bookmarks         the visitor's bookmarks
//   /notifications     replies to the visitor, in place of the post list
//   /messages          private conversations; /messages/:id opens one beside
//   /agents            the visitor's agents and others' public ones; /agents/:id talks to
//                      one, /agents/:id/c/:chat in one of their chats with it;
//                      /agents/new and /agents/:id/edit make and change one,
//                      /agents/:id/tasks lists its scheduled tasks, /agents/:id/tasks/new
//                      and /agents/:id/tasks/:task/edit make and change one, /agents/:id/logs
//                      what it did
//   /search?q=         search results; &forum= only in a forum
//
//   /verify-email?token=   opened from the link in a confirmation mail
//   /reset-password?token= opened from the link in a password reset mail
//   /register?invite=      an invite link: opens registration with the code
//
//   /settings/profile  the visitor's profile
//   /settings/tokens   agent tokens
//   /settings/webhooks webhooks
//   /admin             the overview; /admin/:tab one of overview, forums, tags, users, groups,
//                      badges, reports, review, words, agents, tokens, site, mail, actions, logs;
//                      /admin/users/:username one account in full

const adminTabs = ['overview', 'forums', 'tags', 'users', 'groups', 'badges', 'reports', 'review', 'words', 'agents', 'tokens', 'site', 'mail', 'actions', 'logs']

function parse(path, search) {
  const parts = path.split('/').filter(Boolean)
  const id = (s) => (/^[1-9]\d{0,17}$/.test(s) ? Number(s) : null)
  const base = { page: 'forum', kind: 'all', forumId: null, username: null, tag: '', q: '', postId: null, tab: '', token: '', conversationId: null, agentId: null, chatId: null, agentEdit: false, siteAgent: false, agentToken: null, agentTasks: false, agentTaskEdit: false, agentTaskId: null, agentLogs: false, todoId: null }

  let postId = null
  if (parts.length >= 2 && parts.at(-2) === 'p' && id(parts.at(-1))) {
    postId = id(parts.at(-1))
    parts.splice(-2)
  }
  const list = (fields) => ({ ...base, ...fields, postId })

  if (postId === null) {
    if (parts[0] === 'todos' && (parts.length === 1 || (parts.length === 2 && id(parts[1])))) return { ...base, page: 'todos', kind: 'todos', todoId: parts[1] ? id(parts[1]) : null }
    if (parts[0] === 'f' && id(parts[1]) && parts[2] === 'todos' && (parts.length === 3 || (parts.length === 4 && id(parts[3])))) return { ...base, page: 'todos', kind: 'todos', forumId: id(parts[1]), todoId: parts[3] ? id(parts[3]) : null }
  }
  if (parts.length === 0) return list({})
  if (parts.length === 2 && parts[0] === 'f' && id(parts[1])) return list({ kind: 'forum', forumId: id(parts[1]) })
  if (parts.length === 2 && parts[0] === 'u' && /^[A-Za-z0-9_-]{3,32}$/.test(parts[1])) {
    return list({ kind: 'user', username: parts[1] })
  }
  if (parts.length === 2 && parts[0] === 'a' && id(parts[1])) return list({ kind: 'agent', agentToken: id(parts[1]) })
  if (parts.length === 2 && parts[0] === 't') {
    const tag = decodeURIComponent(parts[1])
    if (tag.length <= 30) return list({ kind: 'tag', tag })
  }
  if (parts.length === 1 && parts[0] === 'bookmarks') return list({ kind: 'bookmarks' })
  if (parts.length === 1 && parts[0] === 'following') return list({ kind: 'following' })
  if (parts.length === 1 && parts[0] === 'notifications') return list({ kind: 'notifications' })
  if (postId === null && parts[0] === 'messages' && (parts.length === 1 || (parts.length === 2 && id(parts[1])))) {
    return { ...base, kind: 'messages', conversationId: parts[1] ? id(parts[1]) : null }
  }
  if (postId === null && parts[0] === 'agents') {
    const agents = (fields) => ({ ...base, kind: 'agents', ...fields })
    if (parts.length === 1) return agents({})
    if (parts.length === 2 && parts[1] === 'new') return agents({ agentEdit: true })
    if (parts.length === 2 && parts[1] === 'new-site') return agents({ agentEdit: true, siteAgent: true })
    if (parts.length === 2 && id(parts[1])) return agents({ agentId: id(parts[1]) })
    if (parts.length === 3 && id(parts[1]) && parts[2] === 'edit') return agents({ agentId: id(parts[1]), agentEdit: true })
    if (parts.length === 3 && id(parts[1]) && parts[2] === 'tasks') return agents({ agentId: id(parts[1]), agentTasks: true })
    if (parts.length === 4 && id(parts[1]) && parts[2] === 'tasks' && parts[3] === 'new') return agents({ agentId: id(parts[1]), agentTasks: true, agentTaskEdit: true })
    if (parts.length === 5 && id(parts[1]) && parts[2] === 'tasks' && id(parts[3]) && parts[4] === 'edit') return agents({ agentId: id(parts[1]), agentTasks: true, agentTaskEdit: true, agentTaskId: id(parts[3]) })
    if (parts.length === 3 && id(parts[1]) && parts[2] === 'logs') return agents({ agentId: id(parts[1]), agentLogs: true })
    if (parts.length === 4 && id(parts[1]) && parts[2] === 'c' && id(parts[3])) return agents({ agentId: id(parts[1]), chatId: id(parts[3]) })
  }
  if (parts.length === 1 && parts[0] === 'search') {
    const params = new URLSearchParams(search)
    return list({ kind: 'search', q: (params.get('q') ?? '').trim(), forumId: id(params.get('forum') ?? '') })
  }
  if (postId === null) {
    if (path === '/verify-email') return { ...base, page: 'verify', token: new URLSearchParams(search).get('token') ?? '' }
    if (path === '/reset-password') return { ...base, page: 'reset', token: new URLSearchParams(search).get('token') ?? '' }
    if (path === '/register') return { ...base, page: 'register', token: new URLSearchParams(search).get('invite') ?? '' }
    if (path === '/settings/tokens') return { ...base, page: 'tokens' }
    if (path === '/settings/profile') return { ...base, page: 'profile' }
    if (path === '/settings/webhooks') return { ...base, page: 'webhooks' }
    if (parts.length === 1 && parts[0] === 'admin') return { ...base, page: 'admin', tab: 'overview' }
    if (parts.length === 2 && parts[0] === 'admin' && adminTabs.includes(parts[1])) {
      return { ...base, page: 'admin', tab: parts[1] }
    }
    if (parts.length === 3 && parts[0] === 'admin' && parts[1] === 'users' && /^[A-Za-z0-9_-]{3,32}$/.test(parts[2])) {
      return { ...base, page: 'admin', tab: 'users', username: parts[2] }
    }
  }
  return { ...base, page: 'notfound' }
}

export const route = $state(parse(location.pathname, location.search))

function sync() {
  Object.assign(route, parse(location.pathname, location.search))
}

// Whether the latest change of page was asked for here, not by going back
// or forward in the browser, which shows its own animation on a phone.
export const nav = $state({ pushed: false, refresh: 0, navigation: 0 })

window.addEventListener('popstate', () => {
  nav.pushed = false
  nav.navigation++
  sync()
})

export function navigate(path, { replace = false } = {}) {
  nav.pushed = true
  nav.navigation++
  if (path !== location.pathname + location.search) {
    if (replace) history.replaceState(null, '', path)
    else history.pushState(null, '', path)
  }
  sync()
}

// onclick handler for in-app <a> elements. Modified clicks keep their browser
// meaning (new tab, download).
export function link(event, { refresh = false } = {}) {
  if (event.defaultPrevented || event.button !== 0) return
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  navigate(event.currentTarget.getAttribute('href'))
  if (refresh) nav.refresh++
}

export function forumPath(forumId) {
  return forumId ? `/f/${forumId}` : '/'
}

export function userPath(username) {
  return `/u/${username}`
}

export function agentPath(tokenId) {
  return `/a/${tokenId}`
}

export function searchPath(q, forumId = null) {
  return '/search?q=' + encodeURIComponent(q) + (forumId ? '&forum=' + forumId : '')
}

function listBase() {
  switch (route.kind) {
    case 'forum':
      return `/f/${route.forumId}`
    case 'user':
      return `/u/${route.username}`
    case 'agent':
      return `/a/${route.agentToken}`
    case 'tag':
      return '/t/' + encodeURIComponent(route.tag)
    case 'bookmarks':
      return '/bookmarks'
    case 'following':
      return '/following'
    case 'notifications':
      return '/notifications'
    case 'search':
      return '/search'
    default:
      return ''
  }
}

const listQuery = () => (route.kind === 'search' ? searchPath(route.q, route.forumId).slice('/search'.length) : '')

// The list in the middle column, with no post open.
export function listHref() {
  return (listBase() || '/') + listQuery()
}

// A post opened beside the list the visitor is looking at.
export function postHref(postId) {
  return `${listBase()}/p/${postId}${listQuery()}`
}
