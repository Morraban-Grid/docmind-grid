export interface SSEEvent {
  event: string
  data: string
}

/**
 * Incremental Server-Sent Events parser. Feed it decoded text chunks of any size; it returns the
 * complete events found so far and keeps the incomplete tail for the next call.
 */
export function createSSEParser(): (chunk: string) => SSEEvent[] {
  let buffer = ''
  return (chunk: string) => {
    buffer += chunk.replace(/\r\n/g, '\n')
    const events: SSEEvent[] = []
    let end: number
    while ((end = buffer.indexOf('\n\n')) !== -1) {
      const block = buffer.slice(0, end)
      buffer = buffer.slice(end + 2)
      let event = 'message'
      const data: string[] = []
      for (const line of block.split('\n')) {
        if (line.startsWith('event:')) event = line.slice(6).trim()
        else if (line.startsWith('data:')) data.push(line.slice(5).trimStart())
      }
      if (data.length > 0) events.push({ event, data: data.join('\n') })
    }
    return events
  }
}
