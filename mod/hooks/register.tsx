import type { EngineInterface, Register } from 'claude-code'

// The adapter between a session and the docket server: the ask tool posts
// the asks there and returns at once; a timer claims the answers the owner
// sent and submits each batch as one prompt.

const TOOL = 'mcp__docket__ask'
const POLL_MS = 3000
const DEFAULT_URL = 'http://127.0.0.1:4747/'

const text = { type: 'string' } as const

const SPEC = {
  name: 'ask',
  description:
    'Puts asks to the owner on the docket page, where they answer in their own time. Only for a real ask: a decision that is theirs to make. One call per source of work, with every ask that source has now. The call returns at once; the answers arrive later as one user message that names each card id, so carry on with work that does not depend on them. source: where the asks come from (epic, story, agent). Each ask has a question (one line) and options (short labels).',
  inputSchema: {
    type: 'object',
    properties: {
      source: text,
      asks: {
        type: 'array',
        minItems: 1,
        items: {
          type: 'object',
          properties: {
            question: text,
            options: { type: 'array', items: text },
          },
          required: ['question', 'options'],
        },
      },
    },
    required: ['source', 'asks'],
  },
  isDeferred: false,
} as const

async function base($: EngineInterface): Promise<string> {
  const set = await $.env.get('DOCKET_URL')
  if (typeof set !== 'string' || set === '') return DEFAULT_URL

  return set.endsWith('/') ? set : `${set}/`
}

async function call(
  $: EngineInterface,
  path: string,
  body?: unknown,
): Promise<{ status: number; body: any }> {
  const res = await $.http.fetch(`${await base($)}${path}`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    timeoutMs: 5000,
  })

  return { status: res.status, body: res.text === '' ? undefined : JSON.parse(res.text) }
}

let timer: { cancel: () => void } | undefined
let busy = false

async function poll($: EngineInterface) {
  if (busy) return
  busy = true
  try {
    const id = await $.session.id()
    const claimed = await call($, `api/sessions/${encodeURIComponent(id)}/claim`)
    if (claimed.status !== 200) return
    await $.prompt.submit({ text: claimed.body.text, asUser: true })
  } catch {
    // The docket is down or restarting; the next tick tries again.
  } finally {
    busy = false
  }
}

function watch($: EngineInterface) {
  if (timer === undefined) timer = $.clock.every(POLL_MS, () => void poll($))
}

export const register: Register = on => {
  on('session.start', async ($, e, next) => {
    await $.tool.register(SPEC)
    watch($)

    return next(e)
  })

  on('tool.call', { tool: TOOL }, async ($, e) => {
    const input = e as unknown as { source?: unknown; asks?: unknown }
    try {
      const posted = await call($, 'api/asks', {
        session: await $.session.id(),
        project: await $.session.root(),
        source: input.source,
        asks: input.asks,
      })
      if (posted.status !== 200) {
        return { deny: `The docket refused the call: ${posted.body?.error ?? posted.status}.` }
      }
      watch($)
      const { ids, url } = posted.body as { ids: string[]; url: string }

      return {
        result: `Queued ${ids.join(', ')}. The owner answers on the docket at ${url}; the answers arrive as one user message naming each id. Do not ask these again in chat.`,
      }
    } catch {
      return { deny: `The docket at ${await base($)} is not reachable.` }
    }
  })
}
