import type { EventResult } from 'claude-code'
import { expect, mock, test } from 'claude-code/testing'

// Sociable: the mod loaded by the engine's own host, with the docket
// answered by a fake at the http.fetch boundary. The fake keeps only what
// the mod's polling depends on (a batch waits until claimed, a poll can
// fail first); the docket's own rules are pinned by its Go tests. An
// unrouted request fails, so every call the mod makes is one the test set up.
// The commands the mod runs, its waits between retries, are faked to end on a
// later turn of the event loop and recorded among the requests as they end, so
// a request sent before its wait is over shows out of order.

const TOOL = 'mcp__docket__ask' as const
const WITHDRAW = 'mcp__docket__withdraw' as const
const BASE = 'http://127.0.0.1:4747/'
const POLL_MS = 3000
const ANSWERS = 'c1: 8080\n'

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
  briefing: 'The server config waits; the docs carry on.',
  kind: 'security',
  asks: [ASK],
  ...overrides,
})

// A request to the docket, with its Docket-Change header and timeout, or a
// command run.
type Request = {
  method: string
  url: string
  body: unknown
  change: string | undefined
  timeoutMs: number | undefined
}

const SLEPT: Request = { method: 'RUN', url: 'sleep 5', body: undefined, change: undefined, timeoutMs: undefined }

// The ids the docket accepts: changePattern in internal/server/guards.go.
const CHANGE = /^[A-Za-z0-9:-]{1,80}$/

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
  on('process.run', async (_, e) => {
    await new Promise(ended => setTimeout(ended, 0))
    seen.push({ ...SLEPT, url: e.argv.join(' ') })

    return {
      value: { exitCode: 0, stdout: '', stderr: '', isStdoutTruncated: false, isStderrTruncated: false },
    }
  })
  on('http.fetch', (_, e) => {
    const method = e.init?.method ?? 'GET'
    const body = typeof e.init?.body === 'string' ? JSON.parse(e.init.body) : undefined
    const headers = e.init?.headers as Record<string, string> | undefined
    seen.push({ method, url: e.url, body, change: headers?.['Docket-Change'], timeoutMs: e.init?.timeoutMs })
    const forced = fetching(e.url)
    if (forced !== undefined) return forced
    switch (`${method} ${e.url.slice(base.length)}`) {
      case 'POST api/asks':
        return reply(200, { ids: state.ids, url: base })
      case 'POST api/sessions/s1/withdraw':
        return reply(200, { withdrawn: (body as { cards: string[] }).cards })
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
    result: 'Queued c1. Answers arrive as one message.',
    posted: {
      session: 's1',
      project: '/work/shop',
      source: 'story-1',
      briefing: 'The server config waits; the docs carry on.',
      kind: 'security',
      asks: [ASK],
    },
  })
})

test('an ask call posts a detail with its option, and one without', async ($, on) => {
  const seen: Request[] = []
  serve(on, docket(), seen)
  mock.clock(on)
  const details = [
    { title: 'Why 9090', body: 'Nothing listens there.', option: '9090' },
    { title: 'Ports in use', body: '8080 is free on the dev box.' },
  ]

  await $.tool.call(call({ asks: [{ ...ASK, details }] }))

  const posted = seen.find(one => one.url === `${BASE}api/asks`)?.body as { asks: Array<{ details: unknown }> }
  expect(posted.asks[0].details).toEqual(details)
})

test('an ask call of two asks returns every card id', async ($, on) => {
  serve(on, docket({ ids: ['c1', 'c2'] }), [])
  mock.clock(on)

  const result = answer(await $.tool.call(call({ asks: [ASK, ASK] })))

  expect(result).toEqual(
    'Queued c1, c2. Answers arrive as one message.',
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
  expect(registered.filter(spec => (spec as { name: string }).name === 'ask')).toMatchObject([
    {
      description: expect.stringContaining(
        'briefing: a few lines on where the work stands, what waits on the answers and what carries on meanwhile, then one line per call you took that needs no answer but can be objected to.',
      ),
      inputSchema: {
        type: 'object',
        properties: {
          source: text,
          briefing: text,
          kind: text,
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
                    properties: { title: text, body: text, option: text },
                    required: ['title', 'body'],
                  },
                },
              },
              required: ['question', 'options', 'recommendation', 'why'],
            },
          },
        },
        required: ['source', 'briefing', 'kind', 'asks'],
      },
    },
  ])
  expect(
    (registered[0] as { description: string }).description,
    'the tool description should say which kinds of work there are',
  ).toContain(
    'kind: the kind of work these asks come from: security (security findings or issues stemming from a security review), bug (things not working as expected), review (issues raised from a review) or story (things that have to do with story definition). Use one of these when it fits; otherwise a short tag of your own, such as dependency.',
  )
  expect(
    (registered[0] as { description: string }).description,
    'the tool description should tell a session a detail can name the option it explains',
  ).toMatch(/details?[^.]*\boption\b/)
  expect(
    (registered[0] as { description: string }).description,
    'the tool description should tell a session each decision is its own ask',
  ).toContain(
    'Only for a real ask: a decision that is theirs to make. Each decision is its own ask: several decisions at once, such as eight themes, are that many asks in one call, never one ask with parts.',
  )
  expect(
    (registered[0] as { description: string }).description,
    'the tool description should say how a pick and a typed answer arrive',
  ).toContain(
    "The call returns at once; the answers arrive later as one user message with one line per card id: a picked option as its letter in that ask's options, a for the first, b for the second and so on, and a typed answer as the owner's words, in double quotes when it is one of those letters. Carry on meanwhile with work that does not depend on them.",
  )
  expect(
    (registered[0] as { description: string }).description,
    'the tool description should no longer hold the old sentence',
  ).not.toContain('one user message that names each card id, so carry on with work that does not depend on them.')
  const schema = (registered[0] as { inputSchema: { properties: { kind?: unknown }; required: string[] } }).inputSchema
  // Compared whole: an enum on kind would refuse the owner's other tags.
  expect({ properties: Object.keys(schema.properties), required: schema.required, kind: schema.properties.kind }).toEqual({
    properties: ['source', 'briefing', 'kind', 'asks'],
    required: ['source', 'briefing', 'kind', 'asks'],
    kind: { type: 'string' },
  })
})

test('the withdraw tool is registered with its cards field and its description', async ($, on) => {
  const registered: unknown[] = []
  serve(on, docket(), [])
  mock.clock(on)
  on('session.start', (_, e) => ({ cwd: e.cwd }))
  on('tool.register', (_, e) => {
    registered.push((e as unknown as { spec?: unknown }).spec ?? e)

    return { value: { tool: TOOL } }
  })
  on('command.register', () => ({ value: { command: 'docket' } }))

  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })

  const withdraw = registered.find(spec => (spec as { name: string }).name === 'withdraw') as
    | { description: string; inputSchema: unknown }
    | undefined
  expect({ description: withdraw?.description, inputSchema: withdraw?.inputSchema }).toEqual({
    description:
      "Withdraws asks this session put on the docket that it no longer needs answered, such as asks made stale by a fix or a change of plan. cards: the card ids, as the ask tool returned them. Only this session's cards that the owner has not yet sent can be withdrawn; a call withdraws all of them or none. The owner no longer sees them, and their answers never arrive.",
    inputSchema: {
      type: 'object',
      properties: { cards: { type: 'array', items: { type: 'string' }, minItems: 1 } },
      required: ['cards'],
    },
  })
})

test("the withdraw tool posts the session's cards and returns what was withdrawn", async ($, on) => {
  const seen: Request[] = []
  serve(on, docket(), seen)
  mock.clock(on)

  const result = answer(await $.tool.call({ tool: WITHDRAW, cards: ['c1', 'c2'] }))

  expect({ result, posted: seen.find(one => one.url === `${BASE}api/sessions/s1/withdraw`)?.body }).toEqual({
    result: 'Withdrew c1, c2. The owner no longer sees them, and their answers never arrive.',
    posted: { cards: ['c1', 'c2'] },
  })
})

test('an ask call goes to DOCKET_URL when it is set', async ($, on) => {
  const other = 'http://127.0.0.1:5959/'
  const seen: Request[] = []
  serve(on, docket(), seen, { DOCKET_URL: other }, other)
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  expect({ result, posted: seen.map(one => one.url) }).toEqual({
    result: 'Queued c1. Answers arrive as one message.',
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

// Records each toast the mod shows the person: how a poll failure past the
// claim is reported, since a timer has no caller to throw to.
function toasting(on: Parameters<Parameters<typeof test>[1]>[1]) {
  const toasts: string[] = []
  on('ui.toast', (_, e) => {
    toasts.push(e.text)

    return { value: undefined }
  })

  return toasts
}

test('a claim answered 200 with a body that is not JSON shows a toast, and the next tick claims again', async ($, on) => {
  const prompts = prompting(on)
  const toasts = toasting(on)
  const seen: Request[] = []
  const state = docket()
  let claims = 0
  serve(on, state, seen, {}, BASE, url => {
    if (url !== `${BASE}api/sessions/s1/claim` || claims++ > 0) return undefined

    return { value: { status: 200, ok: true, headers: {}, text: 'not json{' } }
  })
  const clock = mock.clock(on)
  await $.tool.call(call())

  await clock.advance(POLL_MS)
  const afterBroken = toasts.length
  state.batch = { batch: 'b1', text: ANSWERS }
  await clock.advance(POLL_MS)

  expect({ afterBroken, prompts }).toEqual({ afterBroken: 1, prompts: [{ text: ANSWERS, asUser: true }] })
})

test('a docket that is down, by a thrown fetch or a status, shows no toast', async ($, on) => {
  const toasts = toasting(on)
  serve(on, docket({ failures: ['throw', 500, 404] }), [])
  const clock = mock.clock(on)
  await $.tool.call(call())

  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)

  expect(toasts).toEqual([])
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

// A restart: the docket gives no answer to the first requests, then is back.
// A request that passes its timeout rejects, as a refused connection does.
const silent = (failures: number) => () => {
  if (failures-- > 0) throw new Error('connection refused')

  return undefined
}

const POSTED = {
  session: 's1',
  project: '/work/shop',
  source: 'story-1',
  briefing: 'The server config waits; the docs carry on.',
  kind: 'security',
  asks: [ASK],
}

const askRequest = { method: 'POST', url: `${BASE}api/asks`, body: POSTED, timeoutMs: 5000 }
const withdrawRequest = {
  method: 'POST',
  url: `${BASE}api/sessions/s1/withdraw`,
  body: { cards: ['c1'] },
  timeoutMs: 5000,
}

const restarts = [
  {
    name: 'an ask call that gets no answer once goes through 5 s later',
    input: call(),
    failures: 1,
    request: askRequest,
    result: 'Queued c1. Answers arrive as one message.',
  },
  {
    name: 'an ask call that gets no answer three times goes through on the third retry',
    input: call(),
    failures: 3,
    request: askRequest,
    result: 'Queued c1. Answers arrive as one message.',
  },
  {
    name: 'a withdraw call that gets no answer three times goes through on the third retry',
    input: { tool: WITHDRAW, cards: ['c1'] },
    failures: 3,
    request: withdrawRequest,
    result: 'Withdrew c1. The owner no longer sees them, and their answers never arrive.',
  },
]

for (const { name, input, failures, request, result } of restarts) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    serve(on, docket(), seen, {}, BASE, silent(failures))
    mock.clock(on)

    const got = answer(await $.tool.call(input))

    const attempt = { ...request, change: seen[0]?.change }
    const retried = Array.from({ length: failures }, () => [attempt, SLEPT]).flat()
    expect({ got, seen }).toEqual({ got: result, seen: [...retried, attempt] })
    expect(attempt.change, 'every attempt should carry a Docket-Change id the docket accepts').toMatch(CHANGE)
  })
}

const downs = [
  {
    name: 'an ask call to a docket that stays down is denied after the third retry, telling how to start it',
    input: call(),
    env: {},
    base: BASE,
    request: askRequest,
    denial: 'docket is not running at http://127.0.0.1:4747/. Start it with `docket`, then call ask again.',
  },
  {
    name: 'a withdraw call to a docket that stays down is denied after the third retry, telling how to start it',
    input: { tool: WITHDRAW, cards: ['c1'] },
    env: {},
    base: BASE,
    request: withdrawRequest,
    denial: 'docket is not running at http://127.0.0.1:4747/. Start it with `docket`, then call withdraw again.',
  },
  {
    name: 'the denial for a docket that stays down names DOCKET_URL with a trailing slash',
    input: call(),
    env: { DOCKET_URL: 'http://127.0.0.1:5959' },
    base: 'http://127.0.0.1:5959/',
    request: { ...askRequest, url: 'http://127.0.0.1:5959/api/asks' },
    denial: 'docket is not running at http://127.0.0.1:5959/. Start it with `docket`, then call ask again.',
  },
]

for (const { name, input, env, base, request, denial } of downs) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    serve(on, docket(), seen, env, base, silent(Infinity))
    mock.clock(on)

    const got = answer(await $.tool.call(input))

    const attempt = { ...request, change: seen[0]?.change }
    expect({ got, seen }).toEqual({ got: denial, seen: [attempt, SLEPT, attempt, SLEPT, attempt, SLEPT, attempt] })
  })
}

const refusals = [
  {
    name: "an ask call answered 400 is denied with the docket's message and not retried",
    input: call(),
    path: 'api/asks',
    status: 400,
    body: { error: 'broken' },
    denial: 'broken',
  },
  {
    name: "an ask call answered 500 is denied with the docket's message and not retried",
    input: call(),
    path: 'api/asks',
    status: 500,
    body: { error: 'broken' },
    denial: 'broken',
  },
  {
    name: 'an ask call refused without an error message is denied naming the status and not retried',
    input: call(),
    path: 'api/asks',
    status: 500,
    body: undefined,
    denial: 'The docket refused the call: 500.',
  },
  {
    name: "a withdraw call answered 409 is denied with the docket's message and not retried",
    input: { tool: WITHDRAW, cards: ['c3'] },
    path: 'api/sessions/s1/withdraw',
    status: 409,
    body: { error: 'card c3 was posted by another session' },
    denial: 'card c3 was posted by another session',
  },
]

for (const { name, input, path, status, body, denial } of refusals) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    serve(on, docket(), seen, {}, BASE, () => reply(status, body))
    mock.clock(on)

    const got = answer(await $.tool.call(input))

    expect({ got, sent: seen.map(one => one.url) }).toEqual({ got: denial, sent: [`${BASE}${path}`] })
  })
}

test('two identical ask calls and a withdraw call each carry a Docket-Change id of their own', async ($, on) => {
  const seen: Request[] = []
  serve(on, docket(), seen)
  mock.clock(on)

  await $.tool.call(call())
  await $.tool.call(call())
  await $.tool.call({ tool: WITHDRAW, cards: ['c1'] })

  const ids = seen.map(one => one.change)
  expect(ids).toEqual([expect.stringMatching(CHANGE), expect.stringMatching(CHANGE), expect.stringMatching(CHANGE)])
  expect(new Set(ids).size, `each call should have its own id, got ${ids.join(', ')}`).toBe(3)
})

test('a claim that gets no answer is left to the next poll, with no retry and no wait', async ($, on) => {
  const seen: Request[] = []
  serve(on, docket({ failures: ['throw'] }), seen)
  const clock = mock.clock(on)
  await $.tool.call(call())
  seen.splice(0)

  await clock.advance(POLL_MS)

  expect(seen.map(one => one.url)).toEqual([`${BASE}api/sessions/s1/claim`])
})

// The switch: off in a new session, turned by /docket, held for the session.

const ON_PROMPT =
  'From now on, put every ask for me on the docket with the ask tool, one ask per decision, instead of asking in chat, and don\'t repeat an ask in chat once it\'s on the docket. With no task yet, wait for one. I will only see what\'s on the docket.'
const IS_OFF = 'The docket is off in this session. /docket on to turn it on.'
const IS_ON = 'The docket is on in this session. /docket off to turn it off.'
const USAGE = 'Usage: /docket [on|off]'

type Hooked = Parameters<Parameters<typeof test>[1]>[1]
type Mod = Parameters<Parameters<typeof test>[1]>[0]

// A session with the mod loaded, started, and the docket answering claims.
async function session($: Mod, on: Hooked, state: Docket = docket()) {
  const prompts = prompting(on)
  serve(on, state, [])
  const clock = mock.clock(on)
  on('session.start', (_, e) => ({ cwd: e.cwd }))
  on('tool.register', () => ({ value: { tool: TOOL } }))
  on('command.register', () => ({ value: { command: 'docket' } }))
  const invalidated: unknown[] = []
  on('ui.invalidate', (_, e) => {
    invalidated.push(e)

    return { value: undefined }
  })
  // Claude Code brings a kept value back on a restart, and drops it on /clear
  // or a rewind to before it, so the test records what the mod asks of each
  // write.
  const writes: unknown[] = []
  on('state.set', (_, e, next) => {
    writes.push({ key: e.key, value: e.value, lasts: e.lasts })

    return next(e)
  })
  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })

  return { prompts, clock, invalidated, writes }
}

const offered = ($: Mod) =>
  $.tool.offer({ tool: TOOL, provider: { plugin: 'engine', tier: 'core' }, for: 'list' })

const OFFERED = { isOffered: true, breakPromptCache: true }
const WITHDRAWN = { isOffered: false, breakPromptCache: true }
const TOOL_OFFER = { event: 'tool.offer' }

const run = async ($: Mod, args?: string) => (await $.command.run({ command: 'docket', args })).text

test('a new session does not offer the ask tool', async ($, on) => {
  await session($, on)

  expect(await offered($)).toEqual(WITHDRAWN)
})

test('turning the docket on offers the tool and submits the prompt as the user', async ($, on) => {
  const { prompts, clock, invalidated, writes } = await session($, on)

  const text = await run($, 'on')
  await clock.settle()

  expect({ text, offer: await offered($), prompts, invalidated, writes }).toEqual({
    text: IS_ON,
    offer: OFFERED,
    prompts: [{ text: ON_PROMPT, asUser: true }],
    invalidated: [TOOL_OFFER],
    writes: [{ key: 'on', value: true, lasts: 'transcript' }],
  })
})

test('turning the docket off withdraws the tool and submits no prompt', async ($, on) => {
  const { prompts, clock, invalidated, writes } = await session($, on)
  await run($, 'on')
  await clock.settle()
  prompts.splice(0)
  invalidated.splice(0)
  writes.splice(0)

  const text = await run($, 'off')
  await clock.settle()

  expect({ text, offer: await offered($), prompts, invalidated, writes }).toEqual({
    text: IS_OFF,
    offer: WITHDRAWN,
    prompts: [],
    invalidated: [TOOL_OFFER],
    writes: [{ key: 'on', value: false, lasts: 'transcript' }],
  })
})

test('the withdraw tool is offered exactly when the ask tool is', async ($, on) => {
  const { clock } = await session($, on)
  const withdrawOffer = () =>
    $.tool.offer({ tool: WITHDRAW, provider: { plugin: 'engine', tier: 'core' }, for: 'list' })
  const off = { ask: await offered($), withdraw: await withdrawOffer() }
  await run($, 'on')
  await clock.settle()
  const turnedOn = { ask: await offered($), withdraw: await withdrawOffer() }
  await run($, 'off')
  await clock.settle()
  const turnedOff = { ask: await offered($), withdraw: await withdrawOffer() }

  expect({ off, turnedOn, turnedOff }).toEqual({
    off: { ask: WITHDRAWN, withdraw: WITHDRAWN },
    turnedOn: { ask: OFFERED, withdraw: OFFERED },
    turnedOff: { ask: WITHDRAWN, withdraw: WITHDRAWN },
  })
})

test('with the docket off, a claim still delivers the batch as one prompt', async ($, on) => {
  const { prompts, clock } = await session($, on, docket({ batch: { batch: 'b1', text: ANSWERS } }))
  await run($, 'on')
  await clock.settle()
  await $.tool.call(call())
  await run($, 'off')
  prompts.splice(0)

  await clock.advance(POLL_MS)

  expect({ offer: await offered($), prompts }).toEqual({
    offer: WITHDRAWN,
    prompts: [{ text: ANSWERS, asUser: true }],
  })
})

test('/docket says where the session stands', async ($, on) => {
  const { clock, invalidated } = await session($, on)
  const off = await run($)
  await run($, 'on')
  await clock.settle()
  invalidated.splice(0)

  const onText = await run($)

  expect({ off, on: onText, invalidated }).toEqual({ off: IS_OFF, on: IS_ON, invalidated: [] })
})

const noChange = [
  { state: 'on', args: 'on', message: IS_ON },
  { state: 'off', args: 'off', message: IS_OFF },
  { state: 'off', args: 'foo', message: USAGE },
]

for (const { state, args, message } of noChange) {
  test(`/docket ${args} with the docket ${state} shows the line and submits no prompt`, async ($, on) => {
    const { prompts, clock, invalidated } = await session($, on)
    if (state === 'on') await run($, 'on')
    await clock.settle()
    prompts.splice(0)
    invalidated.splice(0)

    const text = await run($, args)
    await clock.settle()

    expect({ text, prompts, invalidated }).toEqual({ text: message, prompts: [], invalidated: [] })
  })
}
