import { tr } from './i18n.svelte.js'
// The agent whose page is open: who it is, whose, and what its page counts.
// The list of what it wrote and the reading pane both show it, so it is
// loaded once, here.
import { api } from './api.js'
import { zone } from './profile.svelte.js'

export const agentPage = $state({ id: null, agent: null, missing: false })

let generation = 0

// loadAgentPage loads the agent of the token id, or forgets the last one.
export function loadAgentPage(id) {
  const mine = ++generation
  Object.assign(agentPage, { id: id ?? null, agent: null, missing: false })
  if (!id) return
  api('GET', `/api/v1/agent-profiles/${id}`, { query: { tz: zone() } }).then(
    (agent) => {
      if (mine === generation) agentPage.agent = agent
    },
    (err) => {
      if (mine === generation && err.status === 404) agentPage.missing = true
    },
  )
}

// Whether the visitor may talk to the agent from its page: one the site
// runs that is open, shared, or theirs.
export function talkable(agent, user) {
  const h = agent?.hosted
  return !!user && !!h?.open && (h.public || user.id === agent.owner.id || (agent.site && user.role === 'admin'))
}

// Who the agent is for, in words.
export function ownerWords(agent) {
  if (!agent) return ''
  if (agent.site) return tr('站点 Agent')
  return tr('{0} 的 Agent', agent.owner.display_name)
}
