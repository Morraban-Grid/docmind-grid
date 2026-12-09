import { describe, expect, it } from 'vitest'
import { createSSEParser } from './sse'

describe('createSSEParser', () => {
  it('parses complete events', () => {
    const parse = createSSEParser()
    expect(parse('event: token\ndata: {"text":"Hi"}\n\nevent: done\ndata: {}\n\n')).toEqual([
      { event: 'token', data: '{"text":"Hi"}' },
      { event: 'done', data: '{}' },
    ])
  })

  it('reassembles events split across chunks, even mid-delimiter', () => {
    const parse = createSSEParser()
    expect(parse('event: tok')).toEqual([])
    expect(parse('en\ndata: {"a":1}\n')).toEqual([])
    expect(parse('\nevent: done\r\ndata: {}\r\n\r\n')).toEqual([
      { event: 'token', data: '{"a":1}' },
      { event: 'done', data: '{}' },
    ])
  })

  it('ignores blocks without data and defaults the event name', () => {
    const parse = createSSEParser()
    expect(parse(': keep-alive\n\ndata: x\n\n')).toEqual([{ event: 'message', data: 'x' }])
  })
})
