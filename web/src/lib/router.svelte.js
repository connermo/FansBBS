// Every column's state lives in the URL, so a reload or a shared link restores
// the same forum and post.
//
//   /                  all posts
//   /p/:post           all posts, one post open
//   /f/:forum          one forum
//   /f/:forum/p/:post  one forum, one post open
//   /settings/tokens   agent tokens
//   /admin/forums      forum management (administrators)

function parse(path) {
  const parts = path.split('/').filter(Boolean)
  const id = (s) => (/^[1-9]\d{0,17}$/.test(s) ? Number(s) : null)
  const forum = { page: 'forum', forumId: null, postId: null }

  if (parts.length === 0) return forum
  if (parts.length === 2 && parts[0] === 'p' && id(parts[1])) {
    return { ...forum, postId: id(parts[1]) }
  }
  if (parts[0] === 'f' && id(parts[1])) {
    if (parts.length === 2) return { ...forum, forumId: id(parts[1]) }
    if (parts.length === 4 && parts[2] === 'p' && id(parts[3])) {
      return { ...forum, forumId: id(parts[1]), postId: id(parts[3]) }
    }
  }
  if (path === '/settings/tokens') return { page: 'tokens', forumId: null, postId: null }
  if (path === '/admin/forums') return { page: 'admin', forumId: null, postId: null }
  return { page: 'notfound', forumId: null, postId: null }
}

export const route = $state(parse(location.pathname))

function sync() {
  Object.assign(route, parse(location.pathname))
}

window.addEventListener('popstate', sync)

export function navigate(path, { replace = false } = {}) {
  if (path !== location.pathname) {
    if (replace) history.replaceState(null, '', path)
    else history.pushState(null, '', path)
  }
  sync()
}

// onclick handler for in-app <a> elements. Modified clicks keep their browser
// meaning (new tab, download).
export function link(event) {
  if (event.defaultPrevented || event.button !== 0) return
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  navigate(event.currentTarget.getAttribute('href'))
}

export function forumPath(forumId) {
  return forumId ? `/f/${forumId}` : '/'
}

// A post opened from "all posts" keeps that list beside it.
export function postPath(forumId, postId) {
  return forumId ? `/f/${forumId}/p/${postId}` : `/p/${postId}`
}
