// Shared by Agent page instances, but never persisted to browser storage.
export function createAgentMemory(limit = 8, maxAge = 10 * 60_000) {
  const chats = new Map(), agents = new Map(), lists = new Map()
  function put(map, id, value) {
    map.delete(id)
    map.set(id, { value, savedAt: Date.now() })
    while (map.size > limit) map.delete(map.keys().next().value)
  }
  function get(map, id) {
    const entry = map.get(id)
    if (!entry) return null
    if (Date.now() - entry.savedAt >= maxAge) { map.delete(id); return null }
    map.delete(id)
    map.set(id, entry)
    return structuredClone(entry.value)
  }
  return {
    getChat: (id) => get(chats, id),
    putChat: (id, page) => put(chats, id, page),
    deleteChat: (id) => chats.delete(id),
    getAgent: (id) => get(agents, id),
    putAgent: (id, data) => put(agents, id, data),
    deleteAgent: (id) => agents.delete(id),
    getList: (key) => get(lists, key),
    putList: (key, data) => put(lists, key, data),
    clear() { chats.clear(); agents.clear(); lists.clear() },
  }
}

export const agentMemory = createAgentMemory()
export const clearAgentMemory = () => agentMemory.clear()
