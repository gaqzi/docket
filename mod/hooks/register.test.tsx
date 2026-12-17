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

const call = (overrides: Record<string, unknown> = {}) => ({
  tool: TOOL,
  source: 'story-1',
  asks: [{ question: 'Which port?', options: ['8080', '9090'] }],
  ...overrides,
})

type Request = { method: string; url: string; body: unknown }

// What the fake docket holds: a batch until s1 claims it, and the failing
// replies to give the next claims first (a thrown error, or a status).
type Docket = { batch?: { batch: string; text: string }; failures: Array<'throw' | number> }

const docket = (overrides: Partial<Docket> = {}): Docket => ({ failures: [], ...overrides })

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
        return reply(200, { ids: ['c1'], url: base })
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
      asks: [{ question: 'Which port?', options: ['8080', '9090'] }],
    },
  })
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

test('an ask call the docket refuses is denied with the docket error', async ($, on) => {
  serve(on, docket(), [], {}, BASE, url => (url === `${BASE}api/asks` ? reply(500, { error: 'boom' }) : undefined))
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  expect(result).toEqual('The docket refused the call: boom.')
})

test('an ask call is denied naming the docket when it is unreachable', async ($, on) => {
  serve(on, docket(), [], {}, BASE, () => {
    throw new Error('connection refused')
  })
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  expect(result).toEqual(`The docket at ${BASE} is not reachable.`)
})
