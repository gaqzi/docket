import type { EventResult } from 'claude-code'
import { expect, mock, test } from 'claude-code/testing'

// Sociable: the mod loaded by the engine's own host, with the docket
// answered by a fake at the http.fetch boundary. The fake keeps only what
// the mod's polling depends on (a batch waits until claimed, a poll can
// fail first); the docket's own rules are pinned by its Go tests. An
// unrouted request fails, so every call the mod makes is one the test set up.

const TOOL = 'mcp__docket__ask' as const
const BASE = 'http://127.0.0.1:4747/'
const POLL_MS = 3000
const ANSWERS = 'My answers to your asks, by card id:\n\nFrom story-1:\n- c1 (Which port?): 8080\n'

const ASK = {
  question: 'Which port?',
  options: ['8080', '9090'],
  recommendation: 'Use 8080',
  why: 'It is the port the other services already expect.',
  details: [{ title: 'Ports in use', body: '8080 is free on the dev box.' }],
}

const call = (overrides: Record<string, unknown> = {}) => ({
  tool: TOOL,
  source: 'story-1',
  blocks: 'The server config waits; the docs carry on.',
  asks: [ASK],
  ...overrides,
})

type Request = { method: string; url: string; body: unknown }

// What the fake docket holds: a batch until s1 claims it, and the failing
// replies to give the next claims first (a thrown error, or a status).
type Docket = { batch?: { batch: string; text: string }; failures: Array<'throw' | number>; ids: string[] }

const docket = (overrides: Partial<Docket> = {}): Docket => ({ failures: [], ids: ['c1'], ...overrides })

const reply = (status: number, body?: unknown) => ({
  value: {
    status,
    ok: status < 300,
    headers: {},
    text: body === undefined ? '' : JSON.stringify(body),
  },
})

// Answers the mod's requests as the docket would, recording each.
function serve(
  on: Parameters<Parameters<typeof test>[1]>[1],
  state: Docket,
  seen: Request[],
  env: Record<string, string> = {},
  base = BASE,
  fetching: (url: string) => ReturnType<typeof reply> | undefined = () => undefined,
) {
  mock.env(on, env)
  on('session.id', () => ({ value: 's1' }))
  on('session.root', () => ({ value: '/work/shop' }))
  on('http.fetch', (_, e) => {
    const method = e.init?.method ?? 'GET'
    const body = typeof e.init?.body === 'string' ? JSON.parse(e.init.body) : undefined
    seen.push({ method, url: e.url, body })
    const forced = fetching(e.url)
    if (forced !== undefined) return forced
    switch (`${method} ${e.url.slice(base.length)}`) {
      case 'POST api/asks':
        return reply(200, { ids: state.ids, url: base })
      case 'POST api/sessions/s1/claim': {
        const failure = state.failures.shift()
        if (failure === 'throw') throw new Error('connection refused')
        if (failure !== undefined) return reply(failure, { error: 'broken' })
        const batch = state.batch
        state.batch = undefined
        return batch === undefined ? reply(204) : reply(200, batch)
      }
    }
    throw new Error(`unrouted ${method} ${e.url}`)
  })
}

// Records each prompt the mod submits to the session.
function prompting(on: Parameters<Parameters<typeof test>[1]>[1]) {
  const prompts: Array<{ text: string; asUser: unknown }> = []
  on('prompt.submit', (_, e): EventResult<'prompt.submit'> => {
    prompts.push({ text: `${e.text}`, asUser: 'asUser' in e.origin ? e.origin.asUser : undefined })

    return { text: e.text }
  })

  return prompts
}

const answer = (one: { deny: string } | { result: unknown }) =>
  'deny' in one ? one.deny : one.result

test('an ask call posts the asks with the session and project and returns the card ids and page', async ($, on) => {
  const seen: Request[] = []
  serve(on, docket(), seen)
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  // The post leaves the mod as a request, not as anything it returns, so
  // the request the fake recorded is read back as part of the outcome.
  expect({ result, posted: seen.find(one => one.url === `${BASE}api/asks`)?.body }).toEqual({
    result: `Queued c1. The owner answers on the docket at ${BASE}; the answers arrive as one user message naming each id. Do not ask these again in chat.`,
    posted: {
      session: 's1',
      project: '/work/shop',
      source: 'story-1',
      blocks: 'The server config waits; the docs carry on.',
      asks: [ASK],
    },
  })
})

test('an ask call of two asks returns every card id', async ($, on) => {
  serve(on, docket({ ids: ['c1', 'c2'] }), [])
  mock.clock(on)

  const result = answer(await $.tool.call(call({ asks: [ASK, ASK] })))

  expect(result).toEqual(
    `Queued c1, c2. The owner answers on the docket at ${BASE}; the answers arrive as one user message naming each id. Do not ask these again in chat.`,
  )
})

test('the tool is registered with the ask fields of the spikes, required as the spikes say', async ($, on) => {
  const registered: unknown[] = []
  serve(on, docket(), [])
  mock.clock(on)
  on('session.start', (_, e) => ({ cwd: e.cwd }))
  on('tool.register', (_, e) => {
    registered.push((e as unknown as { spec?: unknown }).spec ?? e)

    return { value: { tool: TOOL } }
  })

  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })

  const text = { type: 'string' }
  expect(registered).toMatchObject([
    {
      inputSchema: {
        type: 'object',
        properties: {
          source: text,
          blocks: text,
          asks: {
            type: 'array',
            minItems: 1,
            items: {
              type: 'object',
              properties: {
                question: text,
                options: { type: 'array', items: text, minItems: 2, maxItems: 9 },
                recommendation: text,
                why: text,
                details: {
                  type: 'array',
                  maxItems: 8,
                  items: {
                    type: 'object',
                    properties: { title: text, body: text },
                    required: ['title', 'body'],
                  },
                },
              },
              required: ['question', 'options', 'recommendation', 'why'],
            },
          },
        },
        required: ['source', 'blocks', 'asks'],
      },
    },
  ])
})

test('an ask call goes to DOCKET_URL when it is set', async ($, on) => {
  const other = 'http://127.0.0.1:5959/'
  const seen: Request[] = []
  serve(on, docket(), seen, { DOCKET_URL: other }, other)
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  expect({ result, posted: seen.map(one => one.url) }).toEqual({
    result: `Queued c1. The owner answers on the docket at ${other}; the answers arrive as one user message naming each id. Do not ask these again in chat.`,
    posted: [`${other}api/asks`],
  })
})

test('the answers the owner sent are submitted as one prompt at the next poll', async ($, on) => {
  const prompts = prompting(on)
  serve(on, docket({ batch: { batch: 'b1', text: ANSWERS } }), [])
  const clock = mock.clock(on)
  await $.tool.call(call())

  await clock.advance(POLL_MS)

  expect(prompts).toEqual([{ text: ANSWERS, asUser: true }])
})

test('a claim with nothing waiting submits nothing', async ($, on) => {
  const prompts = prompting(on)
  serve(on, docket(), [])
  const clock = mock.clock(on)
  await $.tool.call(call())

  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)

  expect(prompts).toEqual([])
})

test('a failing claim is ignored and retried, and the later answers are submitted once', async ($, on) => {
  const prompts = prompting(on)
  serve(on, docket({ batch: { batch: 'b1', text: ANSWERS }, failures: ['throw', 500, 404] }), [])
  const clock = mock.clock(on)
  await $.tool.call(call())

  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)
  expect(prompts).toEqual([])

  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)

  expect(prompts).toEqual([{ text: ANSWERS, asUser: true }])
})

test('the answers are submitted at the poll after the session starts, with no ask call made', async ($, on) => {
  const prompts = prompting(on)
  serve(on, docket({ batch: { batch: 'b1', text: ANSWERS } }), [])
  const clock = mock.clock(on)
  on('session.start', (_, e) => ({ cwd: e.cwd }))
  on('tool.register', () => ({ value: { tool: TOOL } }))
  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })

  await clock.advance(POLL_MS)

  expect(prompts).toEqual([{ text: ANSWERS, asUser: true }])
})

test('an ask call the docket refuses with a 400 is denied with the docket message exactly', async ($, on) => {
  const message = 'Ask 1 needs a why: two or three lines on why the recommendation beats the others.'
  serve(on, docket(), [], {}, BASE, url => (url === `${BASE}api/asks` ? reply(400, { error: message }) : undefined))
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  expect(result).toEqual(message)
})

test('an ask call the docket refuses without an error message is denied naming the status', async ($, on) => {
  serve(on, docket(), [], {}, BASE, url => (url === `${BASE}api/asks` ? reply(500) : undefined))
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  expect(result).toEqual('The docket refused the call: 500.')
})

test('an ask call is denied telling how to start the docket when it is unreachable', async ($, on) => {
  serve(on, docket(), [], {}, BASE, () => {
    throw new Error('connection refused')
  })
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  expect(result).toEqual(
    'docket is not running at http://127.0.0.1:4747/. Start it with `docket`, then call ask again.',
  )
})

test('the unreachable denial names DOCKET_URL with a trailing slash', async ($, on) => {
  serve(on, docket(), [], { DOCKET_URL: 'http://127.0.0.1:5959' }, 'http://127.0.0.1:5959/', () => {
    throw new Error('connection refused')
  })
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  expect(result).toEqual(
    'docket is not running at http://127.0.0.1:5959/. Start it with `docket`, then call ask again.',
  )
})
