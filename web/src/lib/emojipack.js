// pack makes the picker's emoji list out of Emojibase's: by kind, in order,
// each as [characters, name, tags, shortcodes, version], tags and shortcodes
// joined by spaces, version the Emoji version that brought it.
// Skin tones and the parts emoji are made of are left out.
export function pack(data, messages, github) {
  const groups = messages.groups
    .filter((g) => g.key !== 'component')
    .sort((a, b) => a.order - b.order)
    .map((g) => ({ order: g.order, entry: [g.key, g.message, []] }))
  const byOrder = new Map(groups.map((g) => [g.order, g.entry]))
  for (const e of [...data].sort((a, b) => (a.order ?? 0) - (b.order ?? 0))) {
    const group = byOrder.get(e.group)
    if (!group) continue
    const codes = github[e.hexcode]
    group[2].push([e.emoji, e.label, (e.tags ?? []).join(' '), codes ? [codes].flat().join(' ') : '', e.version ?? 0])
  }
  return groups.map((g) => g.entry)
}
