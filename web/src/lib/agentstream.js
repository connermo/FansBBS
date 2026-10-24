// Reads an agent's answer as it streams: server-sent events, each a type
// and a JSON value.
import { openStream } from './api.js'

// sseParser takes the text as it arrives, in pieces of any size, and hands
// each whole event on.
export function sseParser(onEvent) {
  let buffer = ''
  return (text) => {
    buffer += text.replace(/\r\n/g, '\n')
    let end
    while ((end = buffer.indexOf('\n\n')) >= 0) {
      const block = buffer.slice(0, end)
      buffer = buffer.slice(end + 2)
      let type = 'message'
      let data = ''
      for (const line of block.split('\n')) {
        if (line.startsWith('event:')) type = line.slice(6).trim()
        else if (line.startsWith('data:')) data += line.slice(5).trimStart()
      }
      if (!data) continue
      let value
      try {
        value = JSON.parse(data)
      } catch {
        continue
      }
      onEvent(type, value)
    }
  }
}

// streamAgent posts to path and hands on each event until the answer ends.
export async function streamAgent(path, body, onEvent) {
  const res = await openStream(path, body)
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  const feed = sseParser(onEvent)
  for (;;) {
    const { value, done } = await reader.read()
    if (done) break
    feed(value)
  }
}
