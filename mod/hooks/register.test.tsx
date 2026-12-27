import type { EventResult, PromptSubmitInput, SessionState } from 'claude-code'
import { expect, mock, test } from 'claude-code/testing'
import * as rules from './register'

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
const LAND = 'mcp__docket__land' as const
const FEED = 'mcp__docket__feed' as const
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

// A claim's reply: the answers the owner sent, or a message they wrote to the
// session, which alone has a kind.
type Batch = { batch: string; text: string; kind?: 'message' }

// Or the name the owner gave the session on the page.
type Rename = { kind: 'rename'; change: string; name: string }

// What the fake docket holds: a batch until s1 claims it, and the failing
// replies to give the next claims first (a thrown error, or a status).
type Docket = { batch?: Batch | Rename; failures: Array<'throw' | number>; ids: string[] }

const docket = (overrides: Partial<Docket> = {}): Docket => ({ failures: [], ids: ['c1'], ...overrides })

const reply = (status: number, body?: unknown) => ({
  value: {
    status,
    ok: status < 300,
    headers: {},
    text: body === undefined ? '' : JSON.stringify(body),
  },
})

// What an env.set answers: made, held by the engine (which resolves), or
// refused by a hook (which rejects the caller).
type SetReply = { value: { deny?: string } } | { deny: string }

// Answers the mod's requests as the docket would, recording each. Returns the
// process's environment, which the mod's env.set changes unless `setting`
// answers in its place.
function serve(
  on: Parameters<Parameters<typeof test>[1]>[1],
  state: Docket,
  seen: Request[],
  env: Record<string, string> = {},
  base = BASE,
  fetching: (
    url: string,
    timeoutMs?: number,
  ) => ReturnType<typeof reply> | Promise<ReturnType<typeof reply>> | undefined = () => undefined,
  lookingUp: () => Promise<void> | void = () => undefined,
  sessionId: () => string = () => 's1',
  setting: (name: string, value: string | undefined) => SetReply | undefined = () => undefined,
  sleeping: () => Promise<void> | void = () => undefined,
) {
  const variables = { ...env }
  on('env.get', (_, e) => ({ value: variables[e.name] }))
  on('env.set', (_, e) => {
    const forced = setting(e.name, e.value)
    if (forced !== undefined) return forced
    if (e.value === undefined) delete variables[e.name]
    else variables[e.name] = e.value

    return { value: {} }
  })
  on('session.id', async () => {
    await lookingUp()

    return { value: sessionId() }
  })
  on('session.root', async () => {
    await lookingUp()

    return { value: '/work/shop' }
  })
  on('process.run', async (_, e) => {
    await sleeping()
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
    // Only the off post's content type is recorded: it has no body to show it.
    const type = e.url.endsWith('/off') ? { type: headers?.['content-type'] } : {}
    seen.push({ method, url: e.url, body, change: headers?.['Docket-Change'], timeoutMs: e.init?.timeoutMs, ...type })
    const forced = fetching(e.url, e.init?.timeoutMs)
    if (forced !== undefined) return forced
    switch (`${method} ${e.url.slice(base.length)}`) {
      case 'POST api/sessions/s1/state':
      case 'POST api/sessions/s2/state':
        return reply(200, {})
      case 'POST api/asks':
        return reply(200, { ids: state.ids, url: base })
      case 'POST api/feed':
        return reply(200, { id: 'f1' })
      case 'POST api/sessions/s1/withdraw':
        return reply(200, { withdrawn: (body as { cards: string[] }).cards })
      case 'POST api/sessions/s1/started':
        return reply(200, {})
      case 'POST api/sessions/s1/land':
        return reply(200, {})
      case 'POST api/sessions/s1/ended':
      case 'POST api/sessions/s1/off':
      case 'POST api/sessions/s2/off':
        return reply(200, {})
      case 'POST api/sessions/s2/claim':
        return reply(204)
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

  return variables
}

// What the mod starts in the session: a prompt it submits, or a slash
// command it runs.
type Started = { text: string; asUser: unknown } | { command: string; args: string }

// A prompt with this text is refused entry beneath the mod.
const DROPPED = 'Deploy it now'

// Submitting this one fails: the hook beneath throws, so the host skips it and
// the mod's call rejects. Of several lines, and longer than a kept message.
const REJECTED = `Run it all\n${'a'.repeat(10_001)}`

// A plugin hooked beneath the mod rewrites these prompts on their way in.
const TOKEN_PROMPT = 'Log in with tok-4f9a'
const MASKED_PROMPT = 'Log in with [masked]'
const BARE_TOKEN = 'tok-4f9a'
const PICTURE_AND_TOKEN = '[Image #1] tok-4f9a'
const REWRITTEN = new Map([
  [TOKEN_PROMPT, MASKED_PROMPT],
  [BARE_TOKEN, ''],
  [PICTURE_AND_TOKEN, '[Image #1] '],
])

// Records each prompt that enters the session, as it entered. It enters once
// `holding` has let it.
function prompting(
  on: Parameters<Parameters<typeof test>[1]>[1],
  prompts: Started[] = [],
  holding: (text: string) => Promise<void> | void = () => undefined,
) {
  on('prompt.submit', (_, e): EventResult<'prompt.submit'> | Promise<EventResult<'prompt.submit'>> => {
    if (e.text === DROPPED) return { drop: 'not now' }
    if (e.text === REJECTED) throw new Error('refused')
    const enter = () => {
      const entered = REWRITTEN.get(`${e.text}`) ?? `${e.text}`
      prompts.push({ text: entered, asUser: 'asUser' in e.origin ? e.origin.asUser : undefined })

      return { text: entered }
    }
    const held = holding(`${e.text}`)

    return held === undefined ? enter() : held.then(enter)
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

test("an ask call posts an ask's follows, and its details with an option and without", async ($, on) => {
  const seen: Request[] = []
  serve(on, docket(), seen)
  mock.clock(on)
  const details = [
    { title: 'Why 9090', body: 'Nothing listens there.', option: '9090' },
    { title: 'Ports in use', body: '8080 is free on the dev box.' },
  ]

  await $.tool.call(call({ asks: [{ ...ASK, details, follows: 'c1' }] }))

  const posted = seen.find(one => one.url === `${BASE}api/asks`)?.body as { asks: unknown }
  expect(posted.asks).toEqual([{ ...ASK, details, follows: 'c1' }])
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
                follows: text,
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
  const schema = (registered[0] as { inputSchema: { properties: { kind?: unknown }; required: string[] } }).inputSchema
  // Compared whole: an enum on kind would refuse the owner's other tags.
  expect({ properties: Object.keys(schema.properties), required: schema.required, kind: schema.properties.kind }).toEqual({
    properties: ['source', 'briefing', 'kind', 'asks'],
    required: ['source', 'briefing', 'kind', 'asks'],
    kind: { type: 'string' },
  })
})

test('the ask tool is registered with its description', async ($, on) => {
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

  const ask = registered.find(spec => (spec as { name: string }).name === 'ask') as { description: string } | undefined
  expect(ask?.description).toBe(
    'Puts asks to the owner on the docket page, where they answer in their own time. ' +
      'Only for a real ask: a decision that is theirs to make. ' +
      'Each decision is its own ask: several decisions at once, such as eight themes, are that many asks in one call, never one ask with parts. ' +
      'The owner cannot grant tool permissions from the docket; never ask for one there. ' +
      'One call per source of work, with every ask that source has now; several asks per call are fine. ' +
      "The call returns at once; the answers arrive later as one user message with one line per thread id: a picked option as its letter in that ask's options, a for the first, b for the second and so on, and a typed answer as the owner's words, in double quotes when it is one of those letters. " +
      'Any answer closes its thread, a question back included: put your reply up as a new ask, with the decision that is still open. ' +
      'Carry on meanwhile with work that does not depend on them. ' +
      'source: where the asks come from (epic, story, agent). ' +
      'briefing: a few lines on where the work stands, what waits on the answers and what carries on meanwhile, then one line per call you took that needs no answer but can be objected to. ' +
      'kind: the kind of work these asks come from: security (security findings or issues stemming from a security review), bug (things not working as expected), review (issues raised from a review) or story (things that have to do with story definition). ' +
      'Use one of these when it fits; otherwise a short tag of your own, such as dependency. ' +
      'Each ask has a question (one line), options (two to nine short labels, the first the one you suggest), a recommendation (the suggested choice in one line), a why (two or three lines on why the recommendation beats the others), and optionally up to eight details, each a title and a body, and optionally the option it explains, written exactly as listed in options. ' +
      'follows: the id of your earlier thread this one continues, when there is one.',
  )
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
      "Withdraws asks this session put on the docket that it no longer needs answered, such as asks made stale by a fix or a change of plan. cards: the thread ids, as the ask tool returned them. Only this session's threads that the owner has not yet sent can be withdrawn; a call withdraws all of them or none. The owner no longer sees them, and their answers never arrive.",
    inputSchema: {
      type: 'object',
      properties: { cards: { type: 'array', items: { type: 'string' }, minItems: 1 } },
      required: ['cards'],
    },
  })
})

test('the land tool is registered with its description and no input fields', async ($, on) => {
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

  const land = registered.find(spec => (spec as { name: string }).name === 'land') as
    | { description: string; inputSchema: unknown }
    | undefined
  expect({ description: land?.description, inputSchema: land?.inputSchema }).toEqual({
    description:
      'Has docket type "land the plane" into this session, which cleans up and ends it. Call it without asking the owner as soon as you are done: a task was given and is finished, or its rest is for a fresh session; nothing you started still runs; no thread of yours is outstanding; the owner has said yes or no to landing and pushing all work of yours that is not on main (ask on the docket first; a yes to landing on main covers its push unless they said no); and their last message here was a task or docket answers, not a question or remark.',
    inputSchema: { type: 'object', properties: {} },
  })
})

test('the feed tool is registered with its description, requiring a title and a text', async ($, on) => {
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

  const feed = registered.find(spec => (spec as { name: string }).name === 'feed') as
    | { description: string; inputSchema: unknown }
    | undefined
  expect({ description: feed?.description, inputSchema: feed?.inputSchema }).toEqual({
    description:
      "Puts one entry on the owner's feed: something that has happened that they should know about and need not answer, such as a landing. It stays there after this session is gone, until they mark it read. Not for progress, and not for anything they must answer: that is an ask. title: what happened, in one line. text: what they should know of it, in markdown.",
    inputSchema: {
      type: 'object',
      properties: { title: { type: 'string' }, text: { type: 'string' } },
      required: ['title', 'text'],
    },
  })
})

const ENTRY = {
  title: 'Landed shop-12 on main',
  text: '- **20 px** headings over 18 px, because the mockup has them',
}
const feedRequest = {
  method: 'POST',
  url: `${BASE}api/feed`,
  body: { session: 's1', project: '/work/shop', ...ENTRY },
  timeoutMs: 5000,
}
const ON_FEED = "On the owner's feed."

test('a feed call posts the entry with the session and project, nothing else, and says it is on the feed', async ($, on) => {
  const seen: Request[] = []
  serve(on, docket(), seen)
  mock.clock(on)

  const result = answer(await $.tool.call({ tool: FEED, ...ENTRY }))

  expect({ result, seen }).toEqual({ result: ON_FEED, seen: [{ ...feedRequest, change: seen[0]?.change }] })
  expect(seen[0]?.change, 'the post should carry a Docket-Change id the docket accepts').toMatch(CHANGE)
})

// A land post is never sent again, as a second one could have the docket type
// its message twice, and is given longer than the server takes to answer, 8 s.
const landRequest = { method: 'POST', url: `${BASE}api/sessions/s1/land`, body: {}, timeoutMs: 10000 }

test("a land call posts the session's land and returns what docket will send next", async ($, on) => {
  const seen: Request[] = []
  serve(on, docket(), seen)
  mock.clock(on)

  const result = answer(await $.tool.call({ tool: LAND }))

  expect({ result, seen }).toEqual({
    result: 'Docket will send you "land the plane" next.',
    seen: [{ ...landRequest, change: seen[0]?.change }],
  })
})

test('a land call that gets no answer is denied, telling how to start the docket, and is not sent again', async ($, on) => {
  const seen: Request[] = []
  serve(on, docket(), seen, {}, BASE, silent(1))
  mock.clock(on)

  const got = answer(await $.tool.call({ tool: LAND }))

  expect({ got, seen }).toEqual({
    got: 'docket is not running at http://127.0.0.1:4747/. Start it with `docket`, then call land again.',
    seen: [{ ...landRequest, change: seen[0]?.change }],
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
  {
    name: 'a feed call whose answer is lost is sent again 5 s later with the same change id',
    input: { tool: FEED, ...ENTRY },
    failures: 1,
    request: feedRequest,
    result: ON_FEED,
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
    name: 'a feed call to a docket that stays down is denied after the third retry, telling how to start it',
    input: { tool: FEED, ...ENTRY },
    env: {},
    base: BASE,
    request: feedRequest,
    denial: 'docket is not running at http://127.0.0.1:4747/. Start it with `docket`, then call feed again.',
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
    body: { error: 'thread c3 was posted by another session' },
    denial: 'thread c3 was posted by another session',
  },
  {
    name: "a land call answered 409 is denied with the docket's message and not retried",
    input: { tool: LAND },
    path: 'api/sessions/s1/land',
    status: 409,
    body: { error: 'Already landing.' },
    denial: 'Already landing.',
  },
  {
    name: "a feed call answered 400 is denied with the docket's message and not retried",
    input: { tool: FEED, ...ENTRY },
    path: 'api/feed',
    status: 400,
    body: { error: 'title is 201 bytes; the limit is 200.' },
    denial: 'title is 201 bytes; the limit is 200.',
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

// The engine's side of one conversation: its session id, and the values it keeps
// for the mod's last message (`kept`) and the owner's (`keptPrompt`). The engine
// restores, rewinds or drops those; the test's own host never does, so a test
// that needs it sets them itself.
// A write lands once `landing` resolves. `isOn`, when set, is the switch the
// engine holds in place of the one the mod wrote.
type Conversation = { id: string; kept: unknown; keptPrompt?: unknown; isOn?: boolean; landing: Promise<void> }

const conversation = (overrides: Partial<Conversation> = {}): Conversation => ({
  id: 's1',
  kept: undefined,
  landing: Promise.resolve(),
  ...overrides,
})

type Wire = {
  seen?: Request[]
  base?: string
  fetching?: Parameters<typeof serve>[5]
  setting?: Parameters<typeof serve>[8]
  sleeping?: Parameters<typeof serve>[9]
}

// A session with the mod loaded, started, and the docket answering claims.
async function session(
  $: Mod,
  on: Hooked,
  state: Docket = docket(),
  seen: Request[] = [],
  fetching?: Parameters<typeof serve>[5],
  lookingUp?: Parameters<typeof serve>[6],
  held?: Conversation,
  launch: Wire & { env?: Record<string, string>; log?: Started[]; holding?: Parameters<typeof prompting>[2] } = {},
) {
  const prompts = prompting(on, launch.log, launch.holding)
  const variables = serve(
    on,
    state,
    launch.seen ?? seen,
    launch.env ?? {},
    launch.base,
    launch.fetching ?? fetching,
    lookingUp,
    held && (() => held.id),
    launch.setting,
    launch.sleeping,
  )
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
  on('state.set', async (_, e, next) => {
    writes.push({ key: e.key, value: e.value, lasts: e.lasts })
    if (held !== undefined && `${e.key}` === 'lastPrompt') {
      await held.landing
      held.keptPrompt = e.value

      return { value: { isSet: true, version: 1 } }
    }
    if (held === undefined || `${e.key}` !== 'lastMessage') return next(e)
    await held.landing
    held.kept = e.value

    return { value: { isSet: true, version: 1 } }
  })
  on('state.get', (_, e, next) => {
    if (held?.isOn !== undefined && `${e.key}` === 'on') return { value: { value: held.isOn, version: 1 } }

    if (held !== undefined && `${e.key}` === 'lastPrompt') return { value: { value: held.keptPrompt, version: 1 } }

    return held === undefined || `${e.key}` !== 'lastMessage' ? next(e) : { value: { value: held.kept, version: 1 } }
  })
  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })

  return { prompts, clock, invalidated, writes, variables }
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
  const seen: Request[] = []
  const { prompts, clock, invalidated, writes } = await session($, on, docket(), seen)
  writes.splice(0)

  const text = await run($, 'on')
  await clock.settle()

  expect({ text, offer: await offered($), prompts, invalidated, writes, seen }).toEqual({
    text: IS_ON,
    offer: OFFERED,
    prompts: [{ text: ON_PROMPT, asUser: true }],
    invalidated: [TOOL_OFFER],
    writes: [{ key: 'on', value: true, lasts: 'transcript' }],
    seen: [],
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

const offerOf = ($: Mod, tool: typeof WITHDRAW | typeof LAND | typeof FEED) =>
  $.tool.offer({ tool, provider: { plugin: 'engine', tier: 'core' }, for: 'list' })

const allOffers = async ($: Mod) => ({
  ask: await offered($),
  withdraw: await offerOf($, WITHDRAW),
  land: await offerOf($, LAND),
  feed: await offerOf($, FEED),
})

test('in a session started by hand, the withdraw and feed tools are offered exactly when the ask tool is, and the land tool never', async ($, on) => {
  const { clock } = await session($, on)
  const off = await allOffers($)
  await run($, 'on')
  await clock.settle()
  const turnedOn = await allOffers($)
  await run($, 'off')
  await clock.settle()
  const turnedOff = await allOffers($)

  expect({ off, turnedOn, turnedOff }).toEqual({
    off: { ask: WITHDRAWN, withdraw: WITHDRAWN, land: WITHDRAWN, feed: WITHDRAWN },
    turnedOn: { ask: OFFERED, withdraw: OFFERED, land: WITHDRAWN, feed: OFFERED },
    turnedOff: { ask: WITHDRAWN, withdraw: WITHDRAWN, land: WITHDRAWN, feed: WITHDRAWN },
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

test('each claim says whether the docket is on: not before /docket on, so after it, and not after /docket off', async ($, on) => {
  const seen: Request[] = []
  const { clock } = await session($, on, docket(), seen)

  await clock.advance(POLL_MS)
  await run($, 'on')
  await clock.advance(POLL_MS)
  await run($, 'off')
  await clock.advance(POLL_MS)

  const claimed = seen.filter(one => one.url === `${BASE}api/sessions/s1/claim`).map(one => one.body)
  expect(claimed).toEqual([
    { on: false, renames: true },
    { on: true, renames: true },
    { on: false, renames: true },
  ])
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
  test(`/docket ${args} with the docket ${state} shows the line, submits no prompt and posts nothing`, async ($, on) => {
    const seen: Request[] = []
    const { prompts, clock, invalidated } = await session($, on, docket(), seen)
    if (state === 'on') await run($, 'on')
    await clock.settle()
    prompts.splice(0)
    invalidated.splice(0)

    const text = await run($, args)
    await clock.settle()

    expect({ text, prompts, invalidated, seen }).toEqual({ text: message, prompts: [], invalidated: [], seen: [] })
  })
}
// The session's state: what the engine says the session is doing, and the last
// message of its main loop, posted whole on each change while the docket is on.

const MESSAGE = "I'll run the migration now."
// Long, and of several lines: the docket gets a message whole.
const LONG = `## Plan\n\n${'- migrate the next table\n'.repeat(500)}\nI'll run the migration now.`

const stateIs = (input: SessionState) => ({ event: 'session.state' as const, input })

const turnEnds = (answer: string, agentId?: string) => ({
  event: 'turn.complete' as const,
  input: {
    answer,
    durationMs: 1000,
    isAborted: false,
    turnId: 't1',
    reason: 'answer' as const,
    ...(agentId !== undefined && { agentId }),
  },
})

// A prompt reaching the session, by default one the owner typed in its terminal.
const typed = (text: string, over: Partial<PromptSubmitInput> = {}) => ({
  event: 'prompt.submit' as const,
  input: { text, origin: { kind: 'composer' as const }, ...over },
})

type Happening = ReturnType<typeof stateIs> | ReturnType<typeof turnEnds> | ReturnType<typeof typed>

const BUSY = stateIs({ status: 'busy' })
const WAITING = stateIs({ status: 'waiting', waitingFor: 'permission prompt' })

const send = ($: Mod, one: Happening) => {
  if (one.event === 'prompt.submit') return $.prompt.submit(one.input)

  return one.event === 'session.state' ? $.session.state(one.input) : $.turn.complete(one.input)
}

// Stands in for the engine's own end of the two events, recording what the mod
// passed on to it.
function engine(on: Hooked) {
  const passed: unknown[] = []
  on('session.state', (_, e) => {
    passed.push({ event: 'session.state', input: e })

    return { status: e.status }
  })
  on('turn.complete', (_, e) => {
    passed.push({ event: 'turn.complete', input: e })

    return { text: e.answer }
  })

  return passed
}

const statePost = (body: Record<string, unknown>, id = 's1') => ({
  method: 'POST',
  url: `${BASE}api/sessions/${id}/state`,
  body: { ...body, project: '/work/shop' },
})

const sent = (seen: Request[]) => seen.map(({ method, url, body }) => ({ method, url, body }))

const idle = (lastMessage: string) => statePost({ status: 'idle', lastMessage })
const waiting = { status: 'waiting', waitingFor: 'permission prompt' }

// The owner's last message: what they last wrote to the session, posted as
// lastPrompt beside the last message.
const PROMPT = 'Make the headings smaller'
const NEXT_PROMPT = 'Now the footer'

const reports = [
  {
    name: 'a session that waits before any turn ended posts what it waits for and no last message',
    events: [WAITING],
    posts: [statePost(waiting)],
  },
  {
    name: 'a turn that ends before any state was told posts idle with its whole answer',
    events: [turnEnds(LONG)],
    posts: [idle(LONG)],
  },
  {
    name: 'a turn that ends while the session waits posts the wait with its answer',
    events: [WAITING, turnEnds(MESSAGE)],
    posts: [statePost(waiting), statePost({ ...waiting, lastMessage: MESSAGE })],
  },
  {
    name: 'a session that goes busy after a wait posts no waitingFor and keeps the last message',
    events: [turnEnds(MESSAGE), stateIs({ status: 'waiting', waitingFor: 'input needed' }), BUSY],
    posts: [
      idle(MESSAGE),
      statePost({ status: 'waiting', waitingFor: 'input needed', lastMessage: MESSAGE }),
      statePost({ status: 'busy', lastMessage: MESSAGE }),
    ],
  },
  {
    name: 'a later answer replaces the last message',
    events: [turnEnds(MESSAGE), turnEnds('The migration ran.')],
    posts: [idle(MESSAGE), idle('The migration ran.')],
  },
  {
    name: 'a turn with an empty answer and none before it posts no last message',
    events: [turnEnds('')],
    posts: [statePost({ status: 'idle' })],
  },
  {
    name: 'a turn with an empty answer leaves the last message',
    events: [turnEnds(MESSAGE), turnEnds(''), WAITING],
    posts: [idle(MESSAGE), idle(MESSAGE), statePost({ ...waiting, lastMessage: MESSAGE })],
  },
  {
    name: "a subagent's turn posts nothing and leaves the last message",
    events: [turnEnds(MESSAGE), turnEnds('found 3 files', 'a1'), WAITING],
    posts: [idle(MESSAGE), statePost({ ...waiting, lastMessage: MESSAGE })],
  },
]

for (const { name, events, posts } of reports) {
  test(name, async ($, on) => {
    const passed = engine(on)
    const seen: Request[] = []
    const { clock } = await session($, on, docket(), seen)
    await run($, 'on')
    await clock.settle()

    for (const one of events) {
      await send($, one)
      await clock.settle()
    }

    expect({ posted: sent(seen), passed }).toEqual({ posted: posts, passed: events })
  })
}

test('with the docket off no state is posted, and both last messages are still there once it is on', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const { clock } = await session($, on, docket(), seen)
  await send($, typed(PROMPT))
  await send($, turnEnds(MESSAGE))
  await send($, BUSY)
  await clock.settle()
  await run($, 'on')
  await clock.settle()

  await send($, WAITING)
  await clock.settle()

  expect(sent(seen)).toEqual([statePost({ ...waiting, lastMessage: MESSAGE, lastPrompt: PROMPT })])
})

const slow = [
  { name: 'a state change does not wait for the docket to answer', one: WAITING, result: { status: 'waiting' } },
  { name: "a turn's end does not wait for the docket to answer", one: turnEnds(MESSAGE), result: { text: MESSAGE } },
  { name: "a typed prompt's submit does not wait for the docket to answer", one: typed(PROMPT), result: { text: PROMPT } },
]

for (const { name, one, result } of slow) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    let isAnswered = false
    const { clock } = await session($, on, docket(), seen, () =>
      new Promise(answered =>
        setTimeout(() => {
          isAnswered = true
          answered(reply(200, {}))
        }, 100),
      ),
    )
    await run($, 'on')
    await clock.settle()

    const got = await send($, one)
    const wasAnswered = isAnswered
    await clock.settle()

    expect({ got, wasAnswered, posts: seen.length }).toEqual({ got: result, wasAnswered: false, posts: 1 })
  })
}

// The requests of one kind: a tick of the clock also makes claims.
const statesOf = (seen: Request[]) => sent(seen.filter(one => one.url.endsWith('/state')))

// The first turn's post fails, at the request or at the session lookup before
// it; `answered` and `lookedUp` say what the first of each does.
const failedPosts = [
  {
    name: 'a state post that gets no answer is sent again once, and the next one carries the whole state',
    answered: () => {
      throw new Error('connection refused')
    },
    lookedUp: () => undefined,
    posts: [idle(MESSAGE), idle(MESSAGE), statePost({ ...waiting, lastMessage: MESSAGE })],
  },
  {
    name: 'a state post answered 500 is not sent again, and the next one carries the whole state',
    answered: () => reply(500, { error: 'broken' }),
    lookedUp: () => undefined,
    posts: [idle(MESSAGE), statePost({ ...waiting, lastMessage: MESSAGE })],
  },
  {
    name: 'a state whose session lookup fails is not posted, and the next one carries the whole state',
    answered: () => undefined,
    lookedUp: () => {
      throw new Error('no session')
    },
    posts: [statePost({ ...waiting, lastMessage: MESSAGE })],
  },
]

for (const { name, answered, lookedUp, posts } of failedPosts) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    let requests = 0
    let lookups = 0
    const { clock } = await session(
      $,
      on,
      docket(),
      seen,
      () => (requests++ === 0 ? answered() : undefined),
      () => (lookups++ === 0 ? lookedUp() : undefined),
    )
    await run($, 'on')
    await clock.settle()
    await send($, turnEnds(MESSAGE))
    await clock.settle()
    await clock.advance(POLL_MS)
    await clock.advance(POLL_MS)

    await send($, WAITING)
    await clock.settle()

    expect(statesOf(seen)).toEqual(posts)
  })
}

// Resolves once the docket has had that many requests, or after a second.
async function received(seen: unknown[], count: number) {
  for (let waits = 0; waits < 100 && seen.length < count; waits++) {
    await new Promise(waited => setTimeout(waited, 10))
  }
}

test('state posts go out in the order of the events, though the first is slower to prepare', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  let lookups = 0
  const { clock } = await session($, on, docket(), seen, undefined, () =>
    lookups++ === 0 ? new Promise<void>(found => setTimeout(found, 50)) : undefined,
  )
  await run($, 'on')
  await clock.settle()

  await send($, BUSY)
  await send($, WAITING)
  await received(seen, 2)

  expect(sent(seen)).toEqual([statePost({ status: 'busy' }), statePost(waiting)])
})

test("each new message of the owner is posted at once with the last response, and a subagent's turn changes neither", async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const { clock } = await session($, on, docket(), seen)
  await run($, 'on')
  await clock.settle()

  for (const one of [typed(PROMPT), turnEnds(MESSAGE), turnEnds('found 3 files', 'a1'), WAITING]) {
    await send($, one)
    await clock.settle()
  }

  expect(sent(seen)).toEqual([
    statePost({ status: 'idle', lastPrompt: PROMPT }),
    statePost({ status: 'idle', lastPrompt: PROMPT, lastMessage: MESSAGE }),
    statePost({ ...waiting, lastPrompt: PROMPT, lastMessage: MESSAGE }),
  ])
})

const reaching = [
  { what: 'a prompt the owner types', one: typed(NEXT_PROMPT), last: NEXT_PROMPT },
  { what: 'a prompt the owner sends through Remote Control', one: typed(NEXT_PROMPT, { origin: { kind: 'bridge' } }), last: NEXT_PROMPT },
  {
    what: 'a command the owner types',
    one: typed('/review the footer', { command: { name: 'review', args: 'the footer' } }),
    last: '/review the footer',
  },
  { what: 'the /docket command', one: typed('/docket off', { command: { name: 'docket', args: 'off' } }), last: PROMPT },
  {
    what: "docket's submitted answers",
    one: typed('c3: a', { origin: { kind: 'plugin', name: 'docket', asUser: true } }),
    last: PROMPT,
  },
  {
    what: "a background task's notification",
    one: typed('The build finished.', { origin: { kind: 'task-notification' } }),
    last: PROMPT,
  },
  { what: "another Claude session's message", one: typed(NEXT_PROMPT, { origin: { kind: 'peer' } }), last: PROMPT },
  { what: 'a scheduled prompt', one: typed('Check the deploy', { origin: { kind: 'scheduled-trigger' } }), last: PROMPT },
  { what: "an SDK host's prompt", one: typed(NEXT_PROMPT, { origin: { kind: 'sdk' } }), last: PROMPT },
  { what: 'a prompt the owner does not see as typed', one: typed(NEXT_PROMPT, { isMeta: true }), last: PROMPT },
  // A picture's place in the text is taken by its placeholder.
  { what: 'a picture with no words', one: typed('[Image #1]', { attachments: [{ type: 'image' }] }), last: PROMPT },
  {
    what: 'two pictures with only spaces and line breaks around them',
    one: typed(' [Image #1] [Image #2]\n', { attachments: [{ type: 'image' }, { type: 'image' }] }),
    last: PROMPT,
  },
  {
    what: 'a picture with words',
    one: typed('[Image #1] Now the footer', { attachments: [{ type: 'image' }] }),
    last: '[Image #1] Now the footer',
  },
  { what: 'typed words like a placeholder, with no picture', one: typed('[Image #1]'), last: '[Image #1]' },
  { what: 'a typed prompt that does not enter the session', one: typed(DROPPED), last: PROMPT },
  { what: 'a typed prompt that is rewritten on its way in', one: typed(TOKEN_PROMPT), last: MASKED_PROMPT },
  { what: 'a typed prompt that is rewritten to nothing on its way in', one: typed(BARE_TOKEN), last: PROMPT },
  {
    what: 'a picture whose words are removed on its way in',
    one: typed(PICTURE_AND_TOKEN, { attachments: [{ type: 'image' }] }),
    last: PROMPT,
  },
]

for (const { what, one, last } of reaching) {
  test(`after ${what}, the owner's last message is "${last}"`, async ($, on) => {
    const seen: Request[] = []
    engine(on)
    const { clock } = await session($, on, docket(), seen)
    await run($, 'on')
    await clock.settle()
    await send($, typed(PROMPT))
    await clock.settle()
    await send($, one)
    await clock.settle()
    seen.splice(0)

    await send($, WAITING)
    await clock.settle()

    expect(sent(seen)).toEqual([statePost({ ...waiting, lastPrompt: last })])
  })
}

// The mod keeps and posts the first 10,000 characters of an owner's message,
// counted as Unicode code points, then "…" when there were more. The emoji is
// one character of two UTF-16 units.
const BEFORE_CUT = `${'a'.repeat(9_999)}\u{1F600}`
const cuts = [
  {
    name: "an owner's message of 10,000 characters, one of them an emoji, is kept and posted as it is",
    prompt: BEFORE_CUT,
    held: BEFORE_CUT,
  },
  {
    name: "an owner's message of 10,001 characters is cut to its first 10,000, a last emoji whole, and an ellipsis",
    prompt: `${BEFORE_CUT}b`,
    held: `${BEFORE_CUT}…`,
  },
]

for (const { name, prompt, held } of cuts) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    const { clock, writes } = await session($, on, docket(), seen)
    await run($, 'on')
    await clock.settle()
    writes.splice(0)

    await send($, typed(prompt))
    await clock.settle()

    expect({ writes, posted: sent(seen) }).toEqual({
      writes: [{ key: 'lastPrompt', value: held, lasts: 'transcript' }],
      posted: [statePost({ status: 'idle', lastPrompt: held })],
    })
  })
}

test("a wait in a resumed conversation posts the owner's message, though the mod saw no prompt of it", async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const held = conversation({ keptPrompt: PROMPT })
  const { clock } = await session($, on, docket(), seen, undefined, undefined, held)
  await run($, 'on')
  await clock.settle()

  await send($, WAITING)
  await clock.settle()

  expect(sent(seen)).toEqual([statePost({ ...waiting, lastPrompt: PROMPT })])
})

// The last message is the conversation's, not the process's: the mod writes it
// to a value the engine keeps with the transcript, and posts what it reads back.

// The mod keeps an answer as it is up to 99,500 characters of JSON, quotes
// included: the engine refuses a value of about 99,900 or more, since it counts
// what it stores around the value too.
const AT_MAX = 'a'.repeat(99_498)
const PAST_MAX = 'a'.repeat(99_499)
const OVER = 'a'.repeat(100_000)
const OVER_TOO = 'b'.repeat(100_000)
const MARK = { long: expect.any(String) }

const kept = [
  { name: 'an answer is kept with the conversation, though the docket is off', answer: MESSAGE, value: MESSAGE },
  { name: 'an answer of 99,500 characters as JSON is kept as it is', answer: AT_MAX, value: AT_MAX },
  { name: 'an answer of 99,501 characters as JSON is kept as a mark', answer: PAST_MAX, value: MARK },
  { name: 'an answer over the limit only once escaped is kept as a mark', answer: '\n'.repeat(50_000), value: MARK },
]

for (const { name, answer, value } of kept) {
  test(name, async ($, on) => {
    engine(on)
    const { clock, writes } = await session($, on)
    writes.splice(0)

    await send($, turnEnds(answer))
    await clock.settle()

    expect(writes).toEqual([{ key: 'lastMessage', value, lasts: 'transcript' }])
  })
}

// What the engine holds for the value by the time of the wait, of what the mod
// wrote before.
const latest = (written: unknown[]) => written.at(-1)
const first = (written: unknown[]) => written[0]
const nothing = () => undefined
const earlier = (value: unknown) => () => value

const conversations = [
  {
    name: 'a wait after /clear posts no message of the conversation before',
    answers: [MESSAGE],
    id: 's2',
    holds: nothing,
    posted: {},
  },
  {
    name: 'a wait in a resumed conversation posts its message, though the mod saw no turn of it',
    answers: [],
    id: 's1',
    holds: earlier(MESSAGE),
    posted: { lastMessage: MESSAGE },
  },
  {
    name: 'a wait after a rewind posts the message the rewind restored',
    answers: [MESSAGE, 'The migration ran.'],
    id: 's1',
    holds: first,
    posted: { lastMessage: MESSAGE },
  },
  {
    name: 'a message over the limit is posted whole in its own session',
    answers: [OVER],
    id: 's1',
    holds: latest,
    posted: { lastMessage: OVER },
  },
  {
    name: 'a mark carried into another session posts no last message',
    answers: [OVER],
    id: 's2',
    holds: latest,
    posted: {},
  },
  {
    name: 'a rewind to the mark of an older long message posts no last message',
    answers: [OVER, OVER_TOO],
    id: 's1',
    holds: first,
    posted: {},
  },
  {
    name: 'a mark left by a process that has ended posts no last message',
    answers: [],
    id: 's1',
    holds: earlier({ long: 'mark-of-another-process' }),
    posted: {},
  },
  {
    name: 'a rewind from a long message to a short one posts the short one',
    answers: [MESSAGE, OVER],
    id: 's1',
    holds: first,
    posted: { lastMessage: MESSAGE },
  },
]

for (const { name, answers, id, holds, posted } of conversations) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const held = conversation()
    const { clock, writes } = await session($, on, docket(), seen, undefined, undefined, held)
    await run($, 'on')
    await clock.settle()
    writes.splice(0)
    for (const one of answers) {
      await send($, turnEnds(one))
      await clock.settle()
    }
    held.id = id
    held.kept = holds(writes.map(one => (one as { value: unknown }).value))
    seen.splice(0)

    await send($, WAITING)
    await clock.settle()

    expect(sent(seen)).toEqual([statePost({ ...waiting, ...posted }, id)])
  })
}

test('a wait told before the answer is written still posts after the turn, with the new message', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  let land = () => {}
  const landing = new Promise<void>(landed => {
    land = landed
  })
  const held = conversation({ kept: 'The migration ran.', landing })
  const { clock, writes } = await session($, on, docket(), seen, undefined, undefined, held)
  await run($, 'on')
  await clock.settle()
  writes.splice(0)
  const turn = send($, turnEnds(MESSAGE))
  await received(writes, 1)

  await send($, WAITING)
  await clock.settle()
  land()
  await turn
  await received(seen, 2)

  expect(sent(seen)).toEqual([idle(MESSAGE), statePost({ ...waiting, lastMessage: MESSAGE })])
})

test("a wait told before the owner's message is written posts after it, with that message, and the submit waits", async ($, on) => {
  engine(on)
  const seen: Request[] = []
  let land = () => {}
  const landing = new Promise<void>(landed => {
    land = landed
  })
  const held = conversation({ keptPrompt: PROMPT, landing })
  const { clock, writes } = await session($, on, docket(), seen, undefined, undefined, held)
  await run($, 'on')
  await clock.settle()
  writes.splice(0)
  let isSubmitted = false
  const submit = send($, typed(NEXT_PROMPT)).then(() => {
    isSubmitted = true
  })
  await received(writes, 1)

  await send($, WAITING)
  await clock.settle()
  await new Promise(waited => setTimeout(waited, 100))
  const submittedBeforeTheWrite = isSubmitted
  land()
  await submit
  await received(seen, 2)

  expect({ submittedBeforeTheWrite, posted: sent(seen) }).toEqual({
    submittedBeforeTheWrite: false,
    posted: [
      statePost({ status: 'idle', lastPrompt: NEXT_PROMPT }),
      statePost({ ...waiting, lastPrompt: NEXT_PROMPT }),
    ],
  })
})

// The engine adds a kept value to the transcript once per turn, so the write
// has to land before the turn ends.
test("a turn's end waits for a slow write of its answer to land", async ($, on) => {
  engine(on)
  let land = () => {}
  const landing = new Promise<void>(landed => {
    land = landed
  })
  await session($, on, docket(), [], undefined, undefined, conversation({ landing }))
  let isEnded = false
  const turn = send($, turnEnds(MESSAGE)).then(got => {
    isEnded = true

    return got
  })

  await new Promise(waited => setTimeout(waited, 100))
  const endedBeforeTheWrite = isEnded
  land()
  const got = await turn

  expect({ endedBeforeTheWrite, got }).toEqual({ endedBeforeTheWrite: false, got: { text: MESSAGE } })
})

test("a long answer's post keeps its own text, though a later long answer is written while it is prepared", async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const lookups: unknown[] = []
  // The write of a long answer looks the session up first, so the second
  // lookup is the first post's.
  const { clock } = await session(
    $,
    on,
    docket(),
    seen,
    undefined,
    () => (lookups.push('lookup') === 2 ? new Promise<void>(found => setTimeout(found, 50)) : undefined),
    conversation(),
  )
  await run($, 'on')
  await clock.settle()

  await send($, turnEnds(OVER))
  await received(lookups, 2)
  await send($, turnEnds(OVER_TOO))
  await received(seen, 2)

  expect(sent(seen)).toEqual([idle(OVER), idle(OVER_TOO)])
})

// A conversation swapped in the running process: /resume, /branch and /clear
// all end the old session, and the process goes on under a new id.

// Stands in for the engine's end of `session.end`: the session id and what is
// held with the conversation change once the mod has passed the event on.
// Records what the mod passed on to it.
function ending(on: Hooked, held: Conversation, bound: Partial<Conversation>) {
  const passed: unknown[] = []
  on('session.end', (_, e) => {
    passed.push(e)
    const { sessionId } = e
    Object.assign(held, bound)

    return { sessionId }
  })

  return passed
}

const endOf = (reason: 'resume' | 'clear' | 'prompt_input_exit' | 'logout' | 'other' | 'unload') => ({
  reason,
  sessionId: 's1',
  resume: { id: 's1' },
})

const OTHER = 'The other conversation.'
const DIALOG = { status: 'waiting', waitingFor: 'dialog open' } as const
const leftIdle = statePost({ status: 'idle', lastMessage: MESSAGE })

// The end of a session is told once, with a limit that fits in the 1.5 s the
// engine gives session.end.
const ENDED_URL = `${BASE}api/sessions/s1/ended`
const endedPost = { method: 'POST', url: ENDED_URL, body: undefined, timeoutMs: 1000 }
const endedSent = { method: 'POST', url: ENDED_URL, body: undefined }

// Every request but the state posts, with its limit.
const besidesStates = (seen: Request[]) =>
  seen
    .filter(one => !one.url.endsWith('/state'))
    .map(({ method, url, body, timeoutMs }) => ({ method, url, body, timeoutMs }))

const swaps = [
  {
    name: 'a session that waits on a dialog and ends by a resume is posted idle, and the next state is the resumed one',
    before: [turnEnds(MESSAGE), stateIs(DIALOG)],
    input: endOf('resume'),
    bound: { id: 's2', kept: OTHER },
    posted: [
      idle(MESSAGE),
      statePost({ ...DIALOG, lastMessage: MESSAGE }),
      leftIdle,
      endedSent,
      statePost({ ...waiting, lastMessage: OTHER }, 's2'),
    ],
  },
  {
    name: 'a session cleared while busy is posted idle last, and the next state is the new one',
    before: [turnEnds(MESSAGE), typed(PROMPT), BUSY],
    input: endOf('clear'),
    bound: { id: 's2', kept: undefined, keptPrompt: undefined },
    posted: [
      idle(MESSAGE),
      statePost({ status: 'idle', lastMessage: MESSAGE, lastPrompt: PROMPT }),
      statePost({ status: 'busy', lastMessage: MESSAGE, lastPrompt: PROMPT }),
      statePost({ status: 'idle', lastMessage: MESSAGE, lastPrompt: PROMPT }),
      endedSent,
      statePost(waiting, 's2'),
    ],
  },
  {
    name: 'a session left for one with the docket off is still posted idle, and the other posts nothing',
    before: [turnEnds(MESSAGE), stateIs(DIALOG)],
    input: endOf('resume'),
    bound: { id: 's2', kept: OTHER, isOn: false },
    posted: [idle(MESSAGE), statePost({ ...DIALOG, lastMessage: MESSAGE }), leftIdle, endedSent],
  },
]

for (const { name, before, input, bound, posted } of swaps) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const held = conversation()
    const passed = ending(on, held, bound)
    const { clock } = await session($, on, docket(), seen, undefined, undefined, held)
    await run($, 'on')
    await clock.settle()
    for (const one of before) {
      await send($, one)
      await clock.settle()
    }

    const got = await $.session.end(input)
    await clock.settle()
    await send($, WAITING)
    await clock.settle()

    expect({ got, passed, posted: sent(seen) }).toEqual({ got: { sessionId: 's1' }, passed: [input], posted })
  })
}

const quietEnds = [
  { name: 'a swap with the docket off posts nothing', args: 'off', input: endOf('resume') },
  { name: 'a session the person leaves with the docket off posts nothing', args: 'off', input: endOf('prompt_input_exit') },
  { name: 'a session the mod is unloaded from goes on, and posts nothing', args: 'on', input: endOf('unload') },
]

for (const { name, args, input } of quietEnds) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const held = conversation()
    const passed = ending(on, held, {})
    const { clock } = await session($, on, docket(), seen, undefined, undefined, held)
    await run($, args)
    await clock.settle()
    await send($, stateIs(DIALOG))
    await clock.settle()
    seen.splice(0)

    const got = await $.session.end(input)
    await clock.settle()

    expect({ got, passed, posted: sent(seen) }).toEqual({ got: { sessionId: 's1' }, passed: [input], posted: [] })
  })
}

const answeredEnds = [
  { name: 'a session the person leaves posts that it ended, and waits for the answer', input: endOf('prompt_input_exit'), bound: {}, waits: true, posts: 1 },
  { name: 'a session ended by a logout posts that it ended, and waits for the answer', input: endOf('logout'), bound: {}, waits: true, posts: 1 },
  { name: 'a session ended for another reason posts that it ended, and waits for the answer', input: endOf('other'), bound: {}, waits: true, posts: 1 },
  { name: 'a cleared session posts that it ended, not the new one, and does not wait', input: endOf('clear'), bound: { id: 's2' }, waits: false, posts: 2 },
  { name: 'a session left by a resume posts that it ended, not the resumed one, and does not wait', input: endOf('resume'), bound: { id: 's2' }, waits: false, posts: 2 },
]

// Every post is slow to be answered, the idle one of a swap too; `posts` is how
// many the end makes.
for (const { name, input, bound, waits, posts } of answeredEnds) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    const asked: string[] = []
    let isAnswered = false
    const held = conversation()
    ending(on, held, bound)
    const { clock } = await session(
      $,
      on,
      docket(),
      seen,
      url => {
        asked.push(url)

        return new Promise(answered =>
          setTimeout(() => {
            isAnswered = true
            answered(reply(200, {}))
          }, 100),
        )
      },
      undefined,
      held,
    )
    await run($, 'on')
    await clock.settle()
    seen.splice(0)

    const got = await $.session.end(input)
    const wasAnswered = isAnswered
    await clock.settle()
    await received(asked, posts)

    expect({ got, wasAnswered, others: besidesStates(seen) }).toEqual({
      got: { sessionId: 's1' },
      wasAnswered: waits,
      others: [endedPost],
    })
  })
}

// A state the docket has not answered is sent again until it is, or a newer one
// takes its place.

// A docket that answers nothing, claims included, while it is down.
const outage = () => {
  const server = {
    isDown: false,
    fetching: () => {
      if (server.isDown) throw new Error('connection refused')

      return undefined
    },
  }

  return server
}

// A request the docket leaves open until the test answers it or says it timed
// out.
const held = () => {
  let answer = () => {}
  let timeOut = () => {}
  const pending = new Promise<ReturnType<typeof reply>>((resolve, reject) => {
    answer = () => resolve(reply(200, {}))
    timeOut = () => reject(new Error('timed out'))
  })
  // A test can time out a request the mod never made.
  pending.catch(() => {})

  return { pending, answer: () => answer(), timeOut: () => timeOut() }
}

const elapsed = () => new Promise(passed => setTimeout(passed, 50))

test('a state the docket does not answer is sent again every 3 s until it does, and then no more', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const server = outage()
  const { clock } = await session($, on, docket(), seen, server.fetching)
  await run($, 'on')
  await clock.settle()
  const counts: number[] = []
  const tick = async () => {
    await clock.advance(POLL_MS)
    await clock.settle()
    counts.push(statesOf(seen).length)
  }

  server.isDown = true
  await send($, WAITING)
  await clock.settle()
  await tick()
  await tick()
  server.isDown = false
  await tick()
  await tick()

  expect({ counts, posted: statesOf(seen) }).toEqual({
    counts: [2, 3, 4, 4],
    posted: Array.from({ length: 4 }, () => statePost(waiting)),
  })
})

const newer = [
  {
    name: 'a newer state that gets no answer either is the only one sent again',
    isStillDown: true,
    isLookupFailing: false,
    posted: [statePost({ status: 'busy' }), statePost(waiting), statePost(waiting)],
  },
  {
    name: 'a newer state answered at once leaves the older one never sent again',
    isStillDown: false,
    isLookupFailing: false,
    posted: [statePost({ status: 'busy' }), statePost(waiting)],
  },
  {
    name: 'a newer state that could not be read leaves the older one never sent again',
    isStillDown: false,
    isLookupFailing: true,
    posted: [statePost({ status: 'busy' })],
  },
]

for (const { name, isStillDown, isLookupFailing, posted } of newer) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const server = outage()
    let isFailing = false
    const { clock } = await session($, on, docket(), seen, server.fetching, () => {
      if (isFailing) throw new Error('no session')
    })
    await run($, 'on')
    await clock.settle()
    server.isDown = true
    await send($, BUSY)
    await clock.settle()

    server.isDown = isStillDown
    isFailing = isLookupFailing
    await send($, WAITING)
    await clock.settle()
    isFailing = false
    server.isDown = false
    await clock.advance(POLL_MS)
    await clock.advance(POLL_MS)

    expect(statesOf(seen)).toEqual(posted)
  })
}

test('a state told while an older one is being sent again goes out after it, and the older one is not sent again', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const resend = held()
  let attempts = 0
  const { clock } = await session($, on, docket(), seen, url => {
    if (!url.endsWith('/state')) return undefined
    attempts += 1
    if (attempts === 1) throw new Error('connection refused')

    return attempts === 2 ? resend.pending : undefined
  })
  await run($, 'on')
  await clock.settle()
  await send($, BUSY)
  await clock.settle()

  const ticked = clock.advance(POLL_MS)
  await elapsed()
  await send($, WAITING)
  await elapsed()
  const whileOpen = statesOf(seen)
  resend.timeOut()
  await ticked
  await elapsed()
  await clock.advance(POLL_MS)

  const busy = statePost({ status: 'busy' })
  expect({ whileOpen, posted: statesOf(seen) }).toEqual({
    whileOpen: [busy, busy],
    posted: [busy, busy, statePost(waiting)],
  })
})

// The off post tells the docket the session's docket was turned off. It is not a
// state: it has a JSON content type and no body.
const offPost = { method: 'POST', url: `${BASE}api/sessions/s1/off`, body: undefined }

const butClaims = (seen: Request[]) =>
  seen
    .filter(one => !one.url.endsWith('/claim'))
    .map(({ method, url, body, ...rest }) => ({ method, url, body, ...('type' in rest && { type: rest.type }) }))

const offSent = { ...offPost, type: 'application/json' }

test('each /docket off that turns the docket off posts to the session\'s off, once', async ($, on) => {
  const seen: Request[] = []
  const { clock } = await session($, on, docket(), seen)

  for (const args of ['on', 'off', 'off', 'on', 'off']) {
    await run($, args)
    await clock.settle()
  }

  expect(butClaims(seen)).toEqual([offSent, offSent])
})

test('the off post goes out after the state posts already queued', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const first = held()
  let states = 0
  const { clock } = await session($, on, docket(), seen, url =>
    url.endsWith('/state') && states++ === 0 ? first.pending : undefined,
  )
  await run($, 'on')
  await clock.settle()
  await send($, BUSY)
  await elapsed()
  await send($, WAITING)
  await elapsed()

  const turnedOff = run($, 'off')
  await elapsed()
  const whileOpen = butClaims(seen)
  first.timeOut()
  await turnedOff
  await received(seen, 3)

  const busy = statePost({ status: 'busy' })
  expect({ whileOpen, posted: butClaims(seen) }).toEqual({
    whileOpen: [busy],
    posted: [busy, statePost(waiting), offSent],
  })
})

// An off post the docket has not answered is sent again until it is, or the
// docket is turned on again in its session.

const offsOf = (seen: Request[]) => butClaims(seen).filter(one => one.url.endsWith('/off'))

const offAnswers = [
  { name: 'an off post the docket does not answer is sent again every 3 s until it does, and then no more', status: 200 },
  { name: 'an off post sent again and answered 500 is not sent any more', status: 500 },
]

for (const { name, status } of offAnswers) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    let isDown = false
    const { clock } = await session($, on, docket(), seen, url => {
      if (isDown) throw new Error('connection refused')

      return url.endsWith('/off') ? reply(status, {}) : undefined
    })
    await run($, 'on')
    await clock.settle()
    const counts: number[] = []
    const tick = async () => {
      await clock.advance(POLL_MS)
      await clock.settle()
      counts.push(offsOf(seen).length)
    }

    isDown = true
    await run($, 'off')
    await clock.settle()
    await tick()
    await tick()
    isDown = false
    await tick()
    await tick()

    expect({ counts, posted: butClaims(seen) }).toEqual({
      counts: [2, 3, 4, 4],
      posted: [offSent, offSent, offSent, offSent],
    })
  })
}

// `isOpen` leaves the off post open until the docket is on again.
const onAgain = [
  { name: 'an off post that got no answer is not sent again once the docket is on again, and later states are posted', isOpen: false },
  { name: 'an off post that gets no answer only after the docket is on again is not sent again', isOpen: true },
]

for (const { name, isOpen } of onAgain) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const open = held()
    let offs = 0
    const { clock } = await session($, on, docket(), seen, url => {
      if (!url.endsWith('/off') || offs++ > 0) return undefined
      if (isOpen) return open.pending
      throw new Error('connection refused')
    })
    await run($, 'on')
    await clock.settle()

    await run($, 'off')
    await elapsed()
    await run($, 'on')
    await clock.settle()
    open.timeOut()
    await elapsed()
    await clock.advance(POLL_MS)
    await clock.advance(POLL_MS)
    await send($, WAITING)
    await clock.settle()

    expect(butClaims(seen)).toEqual([offSent, statePost(waiting)])
  })
}

test('an off post still waiting behind a state post is sent, though the docket is on again before it goes out', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const first = held()
  let states = 0
  const { clock } = await session($, on, docket(), seen, url =>
    url.endsWith('/state') && states++ === 0 ? first.pending : undefined,
  )
  await run($, 'on')
  await clock.settle()
  await send($, BUSY)
  await elapsed()

  await run($, 'off')
  await run($, 'on')
  await clock.settle()
  first.timeOut()
  await elapsed()
  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)

  expect(offsOf(seen)).toEqual([offSent])
})

// The engine's switch stands for one brought back by a rewind: states are
// posted again while the off post is still owed.
test('an off post due to be sent again behind an open state post is not sent once the docket is turned on', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const open = held()
  let offs = 0
  let states = 0
  const kept = conversation()
  const fetching = (url: string) => {
    if (url.endsWith('/off') && offs++ === 0) throw new Error('connection refused')

    return url.endsWith('/state') && states++ === 0 ? open.pending : undefined
  }
  const { clock } = await session($, on, docket(), seen, fetching, undefined, kept)
  await run($, 'on')
  await clock.settle()
  await run($, 'off')
  await clock.settle()
  kept.isOn = true
  await send($, BUSY)
  await elapsed()

  const ticked = clock.advance(POLL_MS)
  await elapsed()
  const whileOpen = butClaims(seen)
  kept.isOn = undefined
  await run($, 'on')
  open.timeOut()
  await ticked
  await elapsed()
  await clock.advance(POLL_MS)

  expect({ whileOpen, offs: offsOf(seen) }).toEqual({
    whileOpen: [offSent, statePost({ status: 'busy' })],
    offs: [offSent],
  })
})

// A tick is shorter than a post's timeout, so ticks pass while a post is open.
test('an off post still open through two ticks is not queued again, and is sent once more at the tick after it fails', async ($, on) => {
  const seen: Request[] = []
  const open = held()
  const { clock } = await session($, on, docket(), seen, url => (url.endsWith('/off') ? open.pending : undefined))
  await run($, 'on')
  await clock.settle()
  await run($, 'off')
  await elapsed()

  const firstTick = clock.advance(POLL_MS)
  await elapsed()
  const secondTick = clock.advance(POLL_MS)
  await elapsed()
  open.timeOut()
  await Promise.all([firstTick, secondTick])
  await elapsed()
  const onceFailed = offsOf(seen)
  await clock.advance(POLL_MS)
  await elapsed()

  expect({ onceFailed, afterNextTick: offsOf(seen) }).toEqual({
    onceFailed: [offSent],
    afterNextTick: [offSent, offSent],
  })
})

// The second off post waits behind the first. Turning the docket on dropped the
// first, so its answer must not count for the second.
test('after off, on and off again, the answer to the first off post does not stop the second from being sent again', async ($, on) => {
  const seen: Request[] = []
  let answerFirst = () => {}
  const first = new Promise<ReturnType<typeof reply>>(resolve => {
    answerFirst = () => resolve(reply(200, {}))
  })
  let offs = 0
  const { clock } = await session($, on, docket(), seen, url => {
    if (!url.endsWith('/off')) return undefined
    offs += 1
    if (offs === 2) throw new Error('connection refused')

    return offs === 1 ? first : undefined
  })
  await run($, 'on')
  await clock.settle()
  await run($, 'off')
  await elapsed()
  await run($, 'on')
  await run($, 'off')
  await elapsed()

  answerFirst()
  await elapsed()
  await clock.advance(POLL_MS)
  await clock.settle()
  await clock.advance(POLL_MS)
  await clock.settle()

  expect(offsOf(seen)).toEqual([offSent, offSent, offSent])
})

const newOffSent = { ...offSent, url: `${BASE}api/sessions/s2/off` }

const owedAcrossSwaps = [
  {
    name: 'after a clear, turning the docket on in the new session does not stop the off post owed to the old one',
    then: ['on'],
    newOffs: [],
  },
  {
    name: 'after a clear, an off post owed by the old session and one owed by the new are each sent until answered',
    then: ['on', 'off'],
    newOffs: [newOffSent, newOffSent],
  },
]

for (const { name, then, newOffs } of owedAcrossSwaps) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const server = outage()
    const kept = conversation()
    ending(on, kept, { id: 's2' })
    const { clock } = await session($, on, docket(), seen, server.fetching, undefined, kept)
    await run($, 'on')
    await clock.settle()
    server.isDown = true
    await run($, 'off')
    await clock.settle()
    await $.session.end(endOf('clear'))
    await clock.settle()

    for (const args of then) {
      await run($, args)
      await clock.settle()
    }
    server.isDown = false
    await clock.advance(POLL_MS)
    await clock.settle()
    await clock.advance(POLL_MS)
    await clock.settle()

    const offs = offsOf(seen)
    expect({
      old: offs.filter(one => one.url === offSent.url),
      new: offs.filter(one => one.url === newOffSent.url),
    }).toEqual({ old: [offSent, offSent], new: newOffs })
  })
}

// A swap leaves the process running, so an ended post that got no answer is
// made up for by the off post of the session that ended.
const noAnswer = () => {
  throw new Error('connection refused')
}

const lostEnds = [
  {
    name: 'after a clear whose ended post got no answer, the old session\'s off is posted from the next tick until answered',
    input: endOf('clear'),
    ended: noAnswer,
    counts: [0, 1, 2, 2],
    offs: [offSent, offSent],
  },
  {
    name: 'after a resume whose ended post got no answer, the old session\'s off is posted from the next tick until answered',
    input: endOf('resume'),
    ended: noAnswer,
    counts: [0, 1, 2, 2],
    offs: [offSent, offSent],
  },
  {
    name: 'after a clear whose ended post was answered 500, no off is posted',
    input: endOf('clear'),
    ended: () => reply(500, { error: 'broken' }),
    counts: [0, 0, 0, 0],
    offs: [],
  },
  {
    name: 'after the person leaves and the ended post gets no answer, neither it nor an off is posted again',
    input: endOf('prompt_input_exit'),
    ended: noAnswer,
    counts: [0, 0, 0, 0],
    offs: [],
  },
]

for (const { name, input, ended, counts, offs } of lostEnds) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const kept = conversation()
    const passed = ending(on, kept, { id: 's2' })
    let offAttempts = 0
    const fetching = (url: string) => {
      if (url.endsWith('/off') && offAttempts++ === 0) return noAnswer()

      return url.endsWith('/ended') ? ended() : undefined
    }
    const { clock } = await session($, on, docket(), seen, fetching, undefined, kept)
    await run($, 'on')
    await clock.settle()
    seen.splice(0)

    const got = await $.session.end(input)
    await elapsed()
    const counted = [offsOf(seen).length]
    for (let tick = 0; tick < 3; tick += 1) {
      await clock.advance(POLL_MS)
      await clock.settle()
      counted.push(offsOf(seen).length)
    }

    expect({ got, passed, counted, posted: butClaims(seen).filter(one => !one.url.endsWith('/state')) }).toEqual({
      got: { sessionId: 's1' },
      passed: [input],
      counted: counts,
      posted: [endedSent, ...offs],
    })
  })
}

// What turns the docket off, or ends the session, while a state waits for an
// answer. `isOpen` leaves the state's post open until after that.
const busyPost = statePost({ status: 'busy' })
const leftBusy = statePost({ status: 'idle' })
const stops: Array<{
  name: string
  isOpen: boolean
  stop: ($: Mod, conversation: Conversation) => unknown
  states: unknown[]
  others: unknown[]
}> = [
  {
    name: 'after /docket off a state that got no answer is not sent again',
    isOpen: false,
    stop: $ => run($, 'off'),
    states: [busyPost],
    others: [offSent, offSent],
  },
  {
    name: 'a state whose post gets no answer only after /docket off is not sent again',
    isOpen: true,
    stop: $ => run($, 'off'),
    states: [busyPost],
    others: [offSent, offSent],
  },
  {
    name: 'a state that got no answer is not sent again once the engine holds the docket off',
    isOpen: false,
    stop: (_, conversation) => {
      conversation.isOn = false
    },
    states: [busyPost],
    others: [],
  },
  {
    name: 'after the person leaves the session, a state that got no answer is not sent again',
    isOpen: false,
    stop: $ => $.session.end(endOf('prompt_input_exit')),
    states: [busyPost],
    others: [endedSent],
  },
  {
    name: 'after a clear, neither the old state nor the idle one that got no answer is sent again',
    isOpen: false,
    stop: $ => $.session.end(endOf('clear')),
    states: [busyPost, leftBusy],
    others: [endedSent, offSent],
  },
  {
    name: 'a state whose post gets no answer only after a resume is not sent again, nor is the idle one',
    isOpen: true,
    stop: $ => $.session.end(endOf('resume')),
    states: [busyPost, leftBusy],
    others: [endedSent, offSent],
  },
]

for (const { name, isOpen, stop, states, others } of stops) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const server = outage()
    const open = held()
    let posts = 0
    const kept = conversation()
    ending(on, kept, {})
    const fetching = (url: string) =>
      isOpen && url.endsWith('/state') && posts++ === 0 ? open.pending : server.fetching()
    const { clock } = await session($, on, docket(), seen, fetching, undefined, kept)
    await run($, 'on')
    await clock.settle()
    server.isDown = true
    await send($, BUSY)
    await elapsed()

    await stop($, kept)
    await elapsed()
    open.timeOut()
    await elapsed()
    server.isDown = false
    await clock.advance(POLL_MS)
    await clock.advance(POLL_MS)

    expect({ states: statesOf(seen), others: butClaims(seen).filter(one => !one.url.endsWith('/state')) }).toEqual({
      states,
      others,
    })
  })
}

// The docket takes an ended session's state away, so a state post that lands
// after the ended one would bring it back.
const openAtSwaps: Array<{
  name: string
  input: ReturnType<typeof endOf>
  openPost: number
  close: (open: ReturnType<typeof held>) => void
  whileOpen: unknown[]
}> = [
  {
    name: 'a clear while an earlier state post is open posts ended only after that one and the idle one are answered',
    input: endOf('clear'),
    openPost: 0,
    close: open => open.answer(),
    whileOpen: [busyPost],
  },
  {
    name: 'a resume whose idle post is open posts ended only after that post has failed',
    input: endOf('resume'),
    openPost: 1,
    close: open => open.timeOut(),
    whileOpen: [busyPost, leftBusy],
  },
]

for (const { name, input, openPost, close, whileOpen } of openAtSwaps) {
  test(name, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const open = held()
    let posts = 0
    const kept = conversation()
    ending(on, kept, { id: 's2' })
    const fetching = (url: string) => (url.endsWith('/state') && posts++ === openPost ? open.pending : undefined)
    const { clock } = await session($, on, docket(), seen, fetching, undefined, kept)
    await run($, 'on')
    await clock.settle()
    await send($, BUSY)
    await elapsed()

    let hasReturned = false
    const ended = $.session.end(input).then(() => {
      hasReturned = true
    })
    await elapsed()
    const before = { hasReturned, posted: sent(seen) }
    close(open)
    await ended
    await elapsed()

    expect({ before, posted: sent(seen) }).toEqual({
      before: { hasReturned: true, posted: whileOpen },
      posted: [busyPost, leftBusy, endedSent],
    })
  })
}

test('after a swap, a state of the new session that gets no answer is sent again', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const server = outage()
  const kept = conversation()
  ending(on, kept, { id: 's2' })
  const { clock } = await session($, on, docket(), seen, server.fetching, undefined, kept)
  await run($, 'on')
  await clock.settle()
  await $.session.end(endOf('clear'))
  await clock.settle()
  seen.splice(0)

  server.isDown = true
  await send($, WAITING)
  await clock.settle()
  server.isDown = false
  await clock.advance(POLL_MS)

  expect(statesOf(seen)).toEqual([statePost(waiting, 's2'), statePost(waiting, 's2')])
})

// Start-on: a session docket launched turns the docket on as its first turn,
// then starts the first prompt it was given as its second.

const FIRST_PROMPT = '/workflow:majordomo fix the flaky test'
const ON_TURN = { text: ON_PROMPT, asUser: true }

const launchEnv = (overrides: Record<string, string> = {}): Record<string, string> => ({
  DOCKET_START_ON: '1',
  DOCKET_FIRST_PROMPT: FIRST_PROMPT,
  ...overrides,
})

const turnEnd = { answer: 'Waiting for a task.', durationMs: 1000, isAborted: false, turnId: 't1', reason: 'answer' } as const

// A session started with this environment, its start settled. Beneath the
// mod, only workflow:majordomo runs. For any other name the host skips the
// throwing hook, so the mod's call rejects with "no implementation for
// command.run": a failure that is not the host saying there is no such command.
async function launched(
  $: Mod,
  on: Hooked,
  env: Record<string, string> = launchEnv(),
  wire: Wire = {},
) {
  const log: Started[] = []
  on('command.run', (_, e) => {
    if (e.command !== 'workflow:majordomo') throw new Error(`unknown command ${e.command}`)
    log.push({ command: e.command, args: e.args })

    return { text: '' }
  })
  on('turn.complete', (_, e) => ({ text: e.answer }))
  const started = await session($, on, docket(), [], undefined, undefined, undefined, { env, log, ...wire })
  await started.clock.settle()
  const complete = async (end: Parameters<Mod['turn']['complete']>[0] = turnEnd) => {
    await $.turn.complete(end)
    await started.clock.settle()
  }

  return { ...started, complete }
}

const bothOffered = async ($: Mod) => ({
  ask: await offered($),
  withdraw: await offerOf($, WITHDRAW),
})

test('a session started with DOCKET_START_ON 1 has the docket on as its first turn, and submits nothing else before it ends', async ($, on) => {
  const { prompts } = await launched($, on)

  expect({ started: prompts, offers: await bothOffered($) }).toEqual({
    started: [ON_TURN],
    offers: { ask: OFFERED, withdraw: OFFERED },
  })
})

const secondTurns: Array<{ when: string; firstPrompt: Record<string, string>; second: Started[] }> = [
  {
    when: 'a slash command with arguments runs as if the owner typed it',
    firstPrompt: { DOCKET_FIRST_PROMPT: FIRST_PROMPT },
    second: [{ command: 'workflow:majordomo', args: 'fix the flaky test' }],
  },
  {
    when: 'a slash command with no arguments runs bare',
    firstPrompt: { DOCKET_FIRST_PROMPT: '/workflow:majordomo' },
    second: [{ command: 'workflow:majordomo', args: '' }],
  },
  {
    when: "a first prompt with no slash is submitted as the owner's words",
    firstPrompt: { DOCKET_FIRST_PROMPT: 'fix the flaky test' },
    second: [{ text: 'fix the flaky test', asUser: true }],
  },
  {
    when: 'a slash followed by a space is submitted whole after a lead-in',
    firstPrompt: { DOCKET_FIRST_PROMPT: '/ nosuch' },
    second: [{ text: 'First prompt: / nosuch', asUser: true }],
  },
  {
    when: 'a slash command after leading spaces runs as if the owner typed it',
    firstPrompt: { DOCKET_FIRST_PROMPT: `  ${FIRST_PROMPT}` },
    second: [{ command: 'workflow:majordomo', args: 'fix the flaky test' }],
  },
  {
    when: 'a slash command after a newline runs as if the owner typed it',
    firstPrompt: { DOCKET_FIRST_PROMPT: `\n${FIRST_PROMPT}` },
    second: [{ command: 'workflow:majordomo', args: 'fix the flaky test' }],
  },
  {
    when: 'a slash followed by a space, after leading spaces, is submitted unchanged after a lead-in',
    firstPrompt: { DOCKET_FIRST_PROMPT: '  / nosuch' },
    second: [{ text: 'First prompt:   / nosuch', asUser: true }],
  },
  { when: 'an empty first prompt starts no second turn', firstPrompt: { DOCKET_FIRST_PROMPT: '' }, second: [] },
  { when: 'an unset first prompt starts no second turn', firstPrompt: {}, second: [] },
]

for (const { when, firstPrompt, second } of secondTurns) {
  test(`when the first turn of a docket-launched session ends, ${when}`, async ($, on) => {
    const { prompts, complete } = await launched($, on, { DOCKET_START_ON: '1', ...firstPrompt })

    await complete()

    expect({ started: prompts, offer: await offered($) }).toEqual({ started: [ON_TURN, ...second], offer: OFFERED })
  })
}

// Only a value kept with the transcript comes back on a resume, in a new
// process that still has the launch environment.
test('a docket-launched session keeps with its transcript that it has started, and its first prompt until and after it is run', async ($, on) => {
  const { writes, complete } = await launched($, on)

  await complete()

  // The last message, also written as the turn ends, is pinned by its own tests.
  const startOnWrites = (writes as Array<{ key: string }>).filter(one => one.key !== 'lastMessage')

  expect(startOnWrites).toEqual([
    { key: 'started', value: true, lasts: 'transcript' },
    { key: 'firstPrompt', value: FIRST_PROMPT, lasts: 'transcript' },
    { key: 'on', value: true, lasts: 'transcript' },
    { key: 'firstPrompt', value: '', lasts: 'transcript' },
    { key: 'lastPrompt', value: FIRST_PROMPT, lasts: 'transcript' },
  ])
})

// What docket's first prompt leaves as the owner's last message.
const firstPrompts = [
  { when: 'a slash command that runs', prompt: FIRST_PROMPT, posted: { lastPrompt: FIRST_PROMPT }, kept: [FIRST_PROMPT] },
  { when: 'words that are submitted', prompt: 'fix the flaky test', posted: { lastPrompt: 'fix the flaky test' }, kept: ['fix the flaky test'] },
  { when: 'words submitted after a lead-in', prompt: '/ nosuch', posted: { lastPrompt: '/ nosuch' }, kept: ['/ nosuch'] },
  { when: 'longer than 10,000 characters', prompt: 'a'.repeat(10_001), posted: { lastPrompt: `${'a'.repeat(10_000)}…` }, kept: [`${'a'.repeat(10_000)}…`] },
  { when: 'a command that could not be started', prompt: '/broken fix it', posted: {}, kept: [] },
  { when: 'words that do not enter the session', prompt: DROPPED, posted: {}, kept: [] },
]

for (const { when, prompt, posted, kept } of firstPrompts) {
  test(`the state posted after a first prompt that is ${when} has the owner's message ${'lastPrompt' in posted ? 'as they wrote it' : 'absent'}`, async ($, on) => {
    toasting(on)
    const seen: Request[] = []
    const { complete, writes } = await launched($, on, launchEnv({ DOCKET_FIRST_PROMPT: prompt }), { seen })

    await complete()

    const prompts = (writes as Array<{ key: string; value: unknown }>).filter(one => one.key === 'lastPrompt')
    expect({ posted: statesOf(seen).at(-1), kept: prompts.map(one => one.value) }).toEqual({
      posted: statePost({ status: 'idle', lastMessage: turnEnd.answer, ...posted }),
      kept,
    })
  })
}

test('when a command fails for another reason than not existing, nothing is submitted and a toast gives the failure and the first prompt', async ($, on) => {
  const toasts = toasting(on)
  const { prompts, complete } = await launched($, on, launchEnv({ DOCKET_FIRST_PROMPT: '/broken fix it' }))

  await complete()

  const told = toasts.map(text => ({
    failure: text.includes('no implementation for command.run'),
    prompt: text.includes('/broken fix it'),
  }))
  expect({ started: prompts, told }).toEqual({ started: [ON_TURN], told: [{ failure: true, prompt: true }] })
})

// The test host cannot reject a command.run with a message of the test's
// choosing, so what the mod does with the real host's "no command named" is
// pinned on the rule, the words to submit for a first prompt whose run
// failed, or none when the command may exist, and by the hand-made host below.
const noCommand = (name: string) => new Error(`$.command.run: no command named /${name}`)

const rejections: Array<{
  when: string
  prompt: string
  failure: Error
  words: string | undefined
}> = [
  {
    when: 'a name the host says is no command is submitted whole after a lead-in',
    prompt: '/nosuch fix it',
    failure: noCommand('nosuch'),
    words: 'First prompt: /nosuch fix it',
  },
  {
    when: 'a file path is submitted whole after a lead-in',
    prompt: '/home/ba/x is broken',
    failure: noCommand('home/ba/x'),
    words: 'First prompt: /home/ba/x is broken',
  },
  {
    when: "a rejection the host prefixes with the mod's name still gets the lead-in",
    prompt: '/nosuch fix it',
    failure: new Error('docket: $.command.run: no command named /nosuch'),
    words: 'First prompt: /nosuch fix it',
  },
  {
    when: 'a command that failed for another reason gets no words',
    prompt: '/nosuch fix it',
    failure: new Error('no implementation for command.run'),
    words: undefined,
  },
]

for (const { when, prompt, failure, words } of rejections) {
  test(`after a first prompt's command is rejected, ${when}`, () => {
    expect(rules.leadInFor(prompt, failure)).toEqual(words)
  })
}

// register called with a hand-made on and $, for what the test host cannot set
// up: a command.run that rejects as the real host does, and a module loaded
// over state an earlier load left. Only what the two hooks need is there, and
// the deferred callbacks run when the test says.
type Hook = ($: unknown, e: unknown, next: (e: unknown) => unknown) => Promise<unknown>

// `unreachable` fails every request, `landing` holds each write of the last
// message until it resolves, and
// `refused` rejects the read of the first prompt, or the write that clears it.
// `env` is the process's environment, a docket launch with no tab by default,
// and `batch` is what the next claim gets.
type Holding = {
  landing?: Promise<void>
  refused?: 'read' | 'clear'
  unreachable?: boolean
  env?: Record<string, string>
  batch?: Batch | Rename
  // Takes the body of each claim.
  claims?: unknown[]
}

// The mod starts its timer once in this process, on the first hand-made host to
// start a session, so every such host is this one object, filled anew.
const HOST = {}
let tick = () => {}

function handMadeHost(firstPrompt: string, state: Record<string, unknown> = {}, holding: Holding = {}) {
  const prompts: Array<{ text: string; asUser: boolean }> = []
  const toasts: string[] = []
  const hooks: Record<string, Hook> = {}
  const deferred: Array<() => void> = []
  const env = holding.env ?? launchEnv({ DOCKET_FIRST_PROMPT: firstPrompt })
  let { batch } = holding
  const $ = Object.assign(HOST, {
    session: { id: async () => 's1', root: async () => '/work/shop' },
    env: {
      get: async (name: string) => env[name],
      set: async (name: string) => {
        delete env[name]

        return {}
      },
    },
    state: {
      get: async ({ key }: { key: string }) => {
        if (holding.refused === 'read' && key === 'firstPrompt') throw new Error('refused')

        return { value: state[key] }
      },
      set: async ({ key }: { key: string }, value: unknown) => {
        if (holding.refused === 'clear' && key === 'firstPrompt') throw new Error('refused')
        if (key === 'lastMessage') await holding.landing
        state[key] = value
      },
    },
    http: {
      fetch: async (url: string, init?: { body?: string }) => {
        if (holding.unreachable) throw new Error('connection refused')
        if (!url.endsWith('/claim')) return reply(200, {})
        holding.claims?.push(JSON.parse(init!.body!))
        const claimed = batch
        batch = undefined

        return reply(claimed === undefined ? 204 : 200, claimed).value
      },
    },
    tool: { register: async () => {} },
    ui: { invalidate: async () => {}, toast: async (text: string) => void toasts.push(text) },
    clock: {
      every: (_: number, run: () => void) => {
        tick = run

        return { cancel: () => {} }
      },
      after: (_: number, run: () => void) => void deferred.push(run),
    },
    command: {
      register: async () => {},
      run: async ({ command }: { command: string }) => {
        throw noCommand(command)
      },
    },
    prompt: { submit: async (prompt: { text: string; asUser: boolean }) => void prompts.push(prompt) },
  })
  // A tool.offer hook is kept by its tool, as each tool has its own.
  rules.register(((event: string, ...rest: unknown[]) => {
    const name = event === 'tool.offer' ? `${event} ${(rest[0] as { tool: string }).tool}` : event
    hooks[name] = rest.at(-1) as Hook
  }) as never)
  // Runs what the mod deferred and lets its chain of resolved calls finish.
  const settle = async () => {
    for (const run of deferred.splice(0)) run()
    for (let tick = 0; tick < 100; tick += 1) await null
  }
  const fire = async (event: 'session.start' | 'session.end' | 'turn.complete', input: object = {}) => {
    await hooks[event]!($, input, e => e)
    await settle()
  }
  // One poll of the docket, as the mod's timer makes it.
  const poll = async () => {
    tick()
    await settle()
  }

  const offer = (tool: string) => hooks[`tool.offer ${tool}`]!($, {}, e => e)

  const turn = async (args: 'on' | 'off') => {
    await hooks['command.run']!($, { command: 'docket', args }, e => e)
    await settle()
  }

  return { prompts, toasts, state, fire, poll, offer, turn }
}

// This must stay the first test to call handMadeHost. A reload loses module
// variables, and only the first of those tests finds them as a new load does.
test('a session.start after a plugin reload turns nothing on and submits nothing', async () => {
  const { prompts, state, fire } = handMadeHost(FIRST_PROMPT, { started: true })

  await fire('session.start')

  expect({ prompts, state }).toEqual({ prompts: [], state: { started: true } })
})

test('a resume with the first prompt not yet run runs it once, after the next completed turn, with the docket still off', async () => {
  const { prompts, state, fire } = handMadeHost(FIRST_PROMPT, { started: true, firstPrompt: 'fix it', on: false })

  await fire('session.start')
  const beforeTurn = [...prompts]
  await fire('turn.complete')
  await fire('turn.complete')

  expect({ beforeTurn, prompts, on: state.on }).toEqual({
    beforeTurn: [],
    prompts: [{ text: 'fix it', asUser: true }],
    on: false,
  })
})

const noSuchCommands = [
  { what: 'an unknown name', firstPrompt: '/nosuch fix it' },
  { what: 'a file path', firstPrompt: '/home/ba/x is broken' },
  { what: 'an unknown name after leading spaces', firstPrompt: '  /nosuch fix it' },
]

for (const { what, firstPrompt } of noSuchCommands) {
  test(`when the host says ${what} is no command, the second turn submits it after a lead-in as the owner's words`, async () => {
    const { prompts, toasts, fire } = handMadeHost(firstPrompt)

    await fire('session.start')
    await fire('turn.complete')

    expect({ prompts, toasts }).toEqual({
      prompts: [ON_TURN, { text: `First prompt: ${firstPrompt}`, asUser: true }],
      toasts: [],
    })
  })
}

const otherEnds: Array<{ how: string; end: Parameters<Mod['turn']['complete']>[0] }> = [
  { how: 'interrupted', end: { ...turnEnd, isAborted: true, reason: 'aborted' } },
  { how: 'refused', end: { ...turnEnd, reason: 'refusal', refusal: { category: null, explanation: null } } },
  { how: 'ended by an API error', end: { ...turnEnd, reason: 'error' } },
  { how: 'ended with an empty answer', end: { ...turnEnd, answer: '' } },
]

for (const { how, end } of otherEnds) {
  test(`a first turn that was ${how} still starts the first prompt`, async ($, on) => {
    const { prompts, complete } = await launched($, on)

    await complete(end)

    expect(prompts).toEqual([ON_TURN, { command: 'workflow:majordomo', args: 'fix the flaky test' }])
  })
}

test("a subagent's turn ending does not start the first prompt, and the session's own still does", async ($, on) => {
  const { prompts, complete } = await launched($, on)

  await complete({ ...turnEnd, agentId: 'a1' })
  const afterSubagent = [...prompts]
  await complete()

  expect({ afterSubagent, started: prompts }).toEqual({
    afterSubagent: [ON_TURN],
    started: [ON_TURN, { command: 'workflow:majordomo', args: 'fix the flaky test' }],
  })
})

test('after the second turn, later turns start nothing, and /docket off then on submits only the on prompt', async ($, on) => {
  const { prompts, clock, complete } = await launched($, on)
  await complete()
  const before = prompts.splice(0)

  await complete()
  await run($, 'off')
  await run($, 'on')
  await clock.settle()
  await complete()

  expect({ before, after: prompts }).toEqual({
    before: [ON_TURN, { command: 'workflow:majordomo', args: 'fix the flaky test' }],
    after: [ON_TURN],
  })
})

test('/docket off after a start-on turns the docket off', async ($, on) => {
  const { prompts, clock } = await launched($, on)
  const before = await offered($)

  const text = await run($, 'off')
  await clock.settle()

  expect({ before, text, offers: await bothOffered($), started: prompts }).toEqual({
    before: OFFERED,
    text: IS_OFF,
    offers: { ask: WITHDRAWN, withdraw: WITHDRAWN },
    started: [ON_TURN],
  })
})

// The second session.start alone: module variables keep their values here. The
// reload test above loads the module over the state a reload finds.
test('a second session.start turns nothing on and starts nothing', async ($, on) => {
  const { prompts, clock, complete } = await launched($, on)
  await complete()
  await run($, 'off')
  const before = [...prompts]
  prompts.splice(0)

  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })
  await clock.settle()
  await complete()

  expect({ before, after: prompts, offer: await offered($) }).toEqual({
    before: [ON_TURN, { command: 'workflow:majordomo', args: 'fix the flaky test' }],
    after: [],
    offer: WITHDRAWN,
  })
})

const notLaunched: Array<{ startOn: string; env: Record<string, string> }> = [
  { startOn: 'unset', env: { DOCKET_FIRST_PROMPT: FIRST_PROMPT } },
  { startOn: '0', env: launchEnv({ DOCKET_START_ON: '0' }) },
  { startOn: 'true', env: launchEnv({ DOCKET_START_ON: 'true' }) },
]

for (const { startOn, env } of notLaunched) {
  test(`with DOCKET_START_ON ${startOn} the docket stays off and nothing is started`, async ($, on) => {
    const { prompts, complete } = await launched($, on, env)

    await complete()

    expect({ started: prompts, offer: await offered($) }).toEqual({ started: [], offer: WITHDRAWN })
  })
}

const refusedFirstPrompts = [
  { what: 'reading the first prompt', refused: 'read' as const },
  { what: 'clearing the first prompt', refused: 'clear' as const },
]

// The test host cannot show a test that a hook was skipped, so the hand-made
// host shows the refusal as the rejection the engine would report.
for (const { what, refused } of refusedFirstPrompts) {
  test(`when ${what} is refused, the turn's end still waits for the answer's write to land, then reports the refusal`, async () => {
    let land = () => {}
    const landing = new Promise<void>(landed => {
      land = landed
    })
    const { fire } = handMadeHost(FIRST_PROMPT, { started: true, firstPrompt: 'fix it', on: false }, { landing, refused })
    let ended = 'not yet'
    const turn = fire('turn.complete', turnEnd).then(
      () => void (ended = 'without a failure'),
      (failure: unknown) => void (ended = String(failure)),
    )

    await new Promise(waited => setTimeout(waited, 0))
    const beforeTheWrite = ended
    land()
    await turn

    expect({ beforeTheWrite, ended }).toEqual({ beforeTheWrite: 'not yet', ended: 'Error: refused' })
  })
}

// The engine passes on an event whose hook throws, so only the hand-made host
// shows whether the failed ended post stays inside the mod.
test('an ended post that fails does not fail the end of the session', async () => {
  const { fire } = handMadeHost(FIRST_PROMPT, { on: true }, { unreachable: true })

  const ended = fire('session.end', endOf('prompt_input_exit'))

  await expect(ended).resolves.toBeUndefined()
})

test("a turn's end starts the first prompt though the write of its answer has not landed", async ($, on) => {
  engine(on)
  let land = () => {}
  const landing = new Promise<void>(landed => {
    land = landed
  })
  const env = launchEnv({ DOCKET_FIRST_PROMPT: 'fix the flaky test' })
  const { prompts, clock } = await session($, on, docket(), [], undefined, undefined, conversation({ landing }), { env })
  await clock.settle()
  const turn = $.turn.complete(turnEnd)

  await new Promise(waited => setTimeout(waited, 100))
  await clock.settle()
  const beforeTheWrite = [...prompts]
  land()
  await turn

  expect(beforeTheWrite).toEqual([ON_TURN, { text: 'fix the flaky test', asUser: true }])
})

// A session docket opened a tab for, which alone lands itself.

const TAB_ON_PROMPT =
  'From now on, put every ask for me on the docket with the ask tool, one ask per decision, instead of asking in chat, and don\'t repeat an ask in chat once it\'s on the docket. With no task yet, wait for one. Once done, call the land tool. I will only see what\'s on the docket.'
const TAB_ON_TURN = { text: TAB_ON_PROMPT, asUser: true }

test('a session docket opened a tab for is told to land once done and offered the land tool, again after /docket off then on', async ($, on) => {
  const { prompts, clock, complete } = await launched($, on, launchEnv({ DOCKET_TAB: 'dk-b59ae005' }))
  const atStart = { started: prompts.splice(0), offers: await allOffers($) }
  await complete()
  prompts.splice(0)

  await run($, 'off')
  await clock.settle()
  const turnedOff = await allOffers($)
  await run($, 'on')
  await clock.settle()

  const all = { ask: OFFERED, withdraw: OFFERED, land: OFFERED, feed: OFFERED }
  expect({ atStart, turnedOff, again: { started: prompts, offers: await allOffers($) } }).toEqual({
    atStart: { started: [TAB_ON_TURN], offers: all },
    turnedOff: { ask: WITHDRAWN, withdraw: WITHDRAWN, land: WITHDRAWN, feed: WITHDRAWN },
    again: { started: [TAB_ON_TURN], offers: all },
  })
})

// The reloaded mod is the hand-made host's: it has only what the first load
// kept with the transcript, and no launch variables. A compaction leaves the
// same kept values.
test('a session docket opened a tab for still has the land tool and its sentence after a reload of the mod', async ($, on) => {
  const { writes } = await launched($, on, launchEnv({ DOCKET_TAB: 'dk-b59ae005' }))
  const transcript = (writes as Array<{ key: string; value: unknown; lasts: unknown }>).filter(
    one => one.lasts === 'transcript',
  )
  const kept = Object.fromEntries(transcript.map(one => [one.key, one.value]))
  const reloaded = handMadeHost('', kept, { env: {} })

  await reloaded.fire('session.start')
  const offer = await reloaded.offer(LAND)
  await reloaded.turn('off')
  await reloaded.turn('on')

  expect({ offer, prompts: reloaded.prompts }).toEqual({ offer: OFFERED, prompts: [TAB_ON_TURN] })
})

// A docket session that was running before the mod kept openedTab: only a
// docket launch kept a first prompt, emptied once it was run.
test('a docket-launched session with no openedTab kept still has the land tool and its sentence after a reload of the mod', async () => {
  const reloaded = handMadeHost('', { started: true, firstPrompt: '', on: true }, { env: {} })

  await reloaded.fire('session.start')
  const atReload = await reloaded.offer(LAND)
  await reloaded.turn('off')
  await reloaded.turn('on')
  const again = await reloaded.offer(LAND)

  expect({ atReload, prompts: reloaded.prompts, again }).toEqual({
    atReload: OFFERED,
    prompts: [TAB_ON_TURN],
    again: OFFERED,
  })
})

// Messages: what the owner wrote to the session on the page, claimed like
// answers and started as a first prompt is.

const messageBatch = (text: string): Docket => docket({ batch: { batch: 'b1', text, kind: 'message' } })

// A started session whose docket holds this. Beneath the mod only /review runs;
// for any other name the mod's call rejects, though not as for no such command.
async function claiming($: Mod, on: Hooked, state: Docket, seen: Request[] = []) {
  const log: Started[] = []
  on('command.run', (_, e) => {
    if (e.command !== 'review') throw new Error(`unknown command ${e.command}`)
    log.push({ command: e.command, args: e.args })

    return { text: '' }
  })

  return session($, on, state, seen, undefined, undefined, undefined, { log })
}

const lastPrompts = (writes: unknown[]) =>
  (writes as Array<{ key: string; value: unknown }>).filter(one => one.key === 'lastPrompt').map(one => one.value)

const messages: Array<{ when: string; message: string; started: Started }> = [
  { when: 'of words is submitted as it is', message: 'c3: a', started: { text: 'c3: a', asUser: true } },
  {
    when: 'that is a slash command runs it',
    message: '/review the footer',
    started: { command: 'review', args: 'the footer' },
  },
  {
    when: 'with a slash and no name is submitted after a lead-in',
    message: '/ nosuch',
    started: { text: 'Message: / nosuch', asUser: true },
  },
]

for (const { when, message, started } of messages) {
  test(`a claimed message ${when}, and is posted as the owner's last message`, async ($, on) => {
    engine(on)
    const seen: Request[] = []
    const { prompts, clock } = await claiming($, on, messageBatch(message), seen)
    await run($, 'on')
    await clock.settle()
    prompts.splice(0)

    await clock.advance(POLL_MS)
    await send($, turnEnds(MESSAGE))
    await clock.settle()

    expect({ prompts, posted: statesOf(seen).at(-1) }).toEqual({
      prompts: [started],
      posted: statePost({ status: 'idle', lastMessage: MESSAGE, lastPrompt: message }),
    })
  })
}

const unready: Array<{ when: string; events: Happening[] }> = [
  { when: 'idle', events: [] },
  { when: 'busy', events: [BUSY] },
]

for (const { when, events } of unready) {
  test(`a session that is ${when} with the docket off claims a message and starts it`, async ($, on) => {
    engine(on)
    const { prompts, clock } = await claiming($, on, messageBatch('/review the footer'))
    for (const one of events) await send($, one)

    await clock.advance(POLL_MS)

    expect(prompts).toEqual([{ command: 'review', args: 'the footer' }])
  })
}

const unsubmitted = [
  { when: 'whose submit is rejected', message: REJECTED },
  { when: 'whose submit is dropped', message: DROPPED },
  { when: 'whose command fails', message: '/broken fix it' },
]

for (const { when, message } of unsubmitted) {
  test(`a claimed message ${when} is given whole in a toast that says it is a message, and is not kept`, async ($, on) => {
    const toasts = toasting(on)
    const { prompts, clock, writes } = await claiming($, on, messageBatch(message))

    await clock.advance(POLL_MS)

    const told = toasts.map(toast => ({ saysMessage: /message/i.test(toast), holdsIt: toast.includes(message) }))
    expect({ prompts, told, kept: lastPrompts(writes) }).toEqual({
      prompts: [],
      told: [{ saysMessage: true, holdsIt: true }],
      kept: [],
    })
  })
}

// A slash command can run for as long as a turn, so the next claim does not
// wait for it. Beneath the mod this one ends when the test says.
function slowCommand(on: Hooked) {
  let end = () => {}
  let fail = (_: Error) => {}
  const running = new Promise<{ text: string }>((resolve, reject) => {
    end = () => resolve({ text: '' })
    fail = reject
  })
  running.catch(() => {})
  const started: Started[] = []
  on('command.run', (_, e, next) => {
    if (e.command !== 'review') return next(e)
    started.push({ command: e.command, args: e.args })

    return running
  })

  return { started, end: () => end(), fail: (why: string) => fail(new Error(why)) }
}

const SLOW = '/review the footer\nand the header'
const SLOW_STARTED = { command: 'review', args: 'the footer\nand the header' }

const nextBatches: Array<{ what: string; batch: Batch }> = [
  { what: 'a second message', batch: { batch: 'b2', text: 'and the docs', kind: 'message' } },
  { what: "the owner's answers", batch: { batch: 'b2', text: ANSWERS } },
]

for (const { what, batch } of nextBatches) {
  test(`while a claimed message's slash command still runs, the next tick claims ${what}`, async ($, on) => {
    engine(on)
    const command = slowCommand(on)
    const state = messageBatch(SLOW)
    const { prompts, clock } = await session($, on, state)
    await clock.advance(POLL_MS)
    state.batch = batch

    await clock.advance(POLL_MS)

    expect({ commands: command.started, prompts }).toEqual({
      commands: [SLOW_STARTED],
      prompts: [{ text: batch.text, asUser: true }],
    })
    command.end()
  })
}

test("a claimed message's slash command that ends later is then kept as the owner's last message", async ($, on) => {
  engine(on)
  const command = slowCommand(on)
  const { clock, writes } = await session($, on, messageBatch(SLOW))
  await clock.advance(POLL_MS)
  const keptWhileRunning = lastPrompts(writes)

  command.end()
  await clock.settle()

  expect({ keptWhileRunning, kept: lastPrompts(writes) }).toEqual({ keptWhileRunning: [], kept: [SLOW] })
})

const givenMeanwhile: Array<{
  what: string
  give: ($: Mod, state: Docket, poll: () => Promise<unknown>) => Promise<unknown>
  last: string
}> = [
  {
    what: 'a message claimed and submitted',
    give: (_, state, poll) => {
      state.batch = { batch: 'b2', text: NEXT_PROMPT, kind: 'message' }

      return poll()
    },
    last: NEXT_PROMPT,
  },
  { what: 'a prompt the owner typed', give: $ => send($, typed(NEXT_PROMPT)), last: NEXT_PROMPT },
  {
    what: 'a message whose submit is dropped',
    give: (_, state, poll) => {
      state.batch = { batch: 'b2', text: DROPPED, kind: 'message' }

      return poll()
    },
    last: SLOW,
  },
]

for (const { what, give, last } of givenMeanwhile) {
  test(`when a claimed message's slash command ends after ${what}, the owner's last message is the one given last that started`, async ($, on) => {
    engine(on)
    toasting(on)
    const command = slowCommand(on)
    const state = messageBatch(SLOW)
    const seen: Request[] = []
    const { clock, writes } = await session($, on, state, seen)
    await run($, 'on')
    await clock.settle()
    await clock.advance(POLL_MS)
    await give($, state, () => clock.advance(POLL_MS))
    await clock.settle()

    command.end()
    await clock.settle()
    await send($, turnEnds(MESSAGE))
    await clock.settle()

    expect({ kept: lastPrompts(writes).at(-1), posted: statesOf(seen).at(-1) }).toEqual({
      kept: last,
      posted: statePost({ status: 'idle', lastMessage: MESSAGE, lastPrompt: last }),
    })
  })
}

test("a typed prompt whose submit finishes after a later message was kept does not become the owner's last message", async ($, on) => {
  engine(on)
  let enter = () => {}
  const entering = new Promise<void>(entered => {
    enter = entered
  })
  const holding = (text: string) => (text === NEXT_PROMPT ? entering : undefined)
  const { clock, writes } = await session($, on, messageBatch('and the docs'), [], undefined, undefined, undefined, { holding })
  const submitting = send($, typed(NEXT_PROMPT))
  await clock.advance(POLL_MS)

  enter()
  await submitting
  await clock.settle()

  expect(lastPrompts(writes)).toEqual(['and the docs'])
})

test("a claimed message's slash command that fails later is told in the terminal with the whole message", async ($, on) => {
  engine(on)
  const toasts = toasting(on)
  const command = slowCommand(on)
  const state = messageBatch(SLOW)
  const { prompts, clock } = await session($, on, state)
  await clock.advance(POLL_MS)
  state.batch = { batch: 'b2', text: ANSWERS }
  await clock.advance(POLL_MS)

  command.fail('broken')
  await clock.settle()

  const told = toasts.map(toast => ({ saysMessage: /message/i.test(toast), holdsIt: toast.includes(SLOW) }))
  expect({ prompts, told }).toEqual({
    prompts: [{ text: ANSWERS, asUser: true }],
    told: [{ saysMessage: true, holdsIt: true }],
  })
})

test('a claimed message of words is still waited for before the next claim', async ($, on) => {
  engine(on)
  let enter = () => {}
  const entering = new Promise<void>(entered => {
    enter = entered
  })
  const holding = (text: string) => (text === 'Continue' ? entering : undefined)
  const state = messageBatch('Continue')
  const { prompts, clock } = await session($, on, state, [], undefined, undefined, undefined, { holding })
  await clock.advance(POLL_MS)
  const second: Batch = { batch: 'b2', text: 'and the docs', kind: 'message' }
  state.batch = second

  await clock.advance(POLL_MS)
  const unclaimed = state.batch
  enter()
  await clock.settle()
  await clock.advance(POLL_MS)

  expect({ unclaimed, prompts }).toEqual({
    unclaimed: second,
    prompts: [
      { text: 'Continue', asUser: true },
      { text: 'and the docs', asUser: true },
    ],
  })
})

// By the hand-made host, as only it can say there is no such command.
test("a claimed message naming no command is submitted whole after a lead-in, and kept as the owner's last message", async () => {
  const { prompts, toasts, state, fire, poll } = handMadeHost(
    '',
    { started: true },
    { batch: { batch: 'b1', text: '/nosuch fix it', kind: 'message' } },
  )
  await fire('session.start')

  await poll()

  expect({ prompts, toasts, kept: state.lastPrompt }).toEqual({
    prompts: [{ text: 'Message: /nosuch fix it', asUser: true }],
    toasts: [],
    kept: '/nosuch fix it',
  })
})

// The real host refuses to submit a text beginning with a slash, so only the
// hand-made one shows that answers are not read as a command.
test('claimed answers that begin with a slash are submitted as they are, and are not the last message', async () => {
  const text = '/review the footer'
  const { prompts, toasts, state, fire, poll } = handMadeHost('', { started: true }, { batch: { batch: 'b1', text } })
  await fire('session.start')

  await poll()

  expect({ prompts, toasts, kept: state.lastPrompt }).toEqual({
    prompts: [{ text, asUser: true }],
    toasts: [],
    kept: undefined,
  })
})

// The started post: a session in a tab docket opened tells docket, at its
// start, which tab it is.

// Renames: the mod runs /rename with the name, and its claims name the last one
// it has run.

const renameTo = (change: string, name: string): Rename => ({ kind: 'rename', change, name })

// Beneath the mod each /rename waits, as for an idle session, until the test
// ends it. As on Claude Code 2.1.358, a /rename taken resolves with a context,
// one Claude refuses resolves with nothing, and `refuse` is a run that rejects.
function renaming(on: Hooked) {
  const started: Started[] = []
  const runs: Array<{ take: () => void; decline: () => void; refuse: () => void }> = []
  on('command.run', (_, e, next) => {
    if (e.command !== 'rename') return next(e)
    started.push({ command: e.command, args: e.args })
    const running = new Promise<{ context?: string[] }>((resolve, reject) => {
      const named = `<system-reminder>\nThe user named this session "${e.args}". This may indicate the session's focus or intent.\n</system-reminder>`
      runs.push({
        take: () => resolve({ context: [named] }),
        decline: () => resolve({}),
        refuse: () => reject(new Error('refused')),
      })
    })
    running.catch(() => {})

    return running
  })

  return { started, runs }
}

const claimsOf = (seen: Request[]) =>
  seen.filter(one => one.url === `${BASE}api/sessions/s1/claim`).map(one => one.body)

const NONE_RUN = { on: false, renames: true }
const hasRun = (change: string) => ({ ...NONE_RUN, renamed: change })
const renameRun = (name: string): Started => ({ command: 'rename', args: name })

const names = [
  { what: 'words with a space', name: 'Beads order' },
  { what: 'what reads as a slash command', name: '/review the footer' },
  { what: 'what reads as a flag', name: '--help' },
  { what: 'quotes, a shell substitution and an emoji', name: 'the "old" $(x) \u{1F41D}' },
]

for (const { what, name } of names) {
  test(`a claimed rename to ${what} runs /rename with it as it is, and the claims name it only once it has run`, async ($, on) => {
    const command = renaming(on)
    const toasts = toasting(on)
    const seen: Request[] = []
    const { prompts, clock, writes } = await session($, on, docket({ batch: renameTo('r1', name) }), seen)
    await clock.advance(POLL_MS)
    await clock.advance(POLL_MS)

    command.runs[0]?.take()
    await clock.settle()
    await clock.advance(POLL_MS)

    expect({ commands: command.started, claims: claimsOf(seen), prompts, kept: lastPrompts(writes), toasts }).toEqual({
      commands: [renameRun(name)],
      claims: [NONE_RUN, NONE_RUN, hasRun('r1')],
      prompts: [],
      kept: [],
      toasts: [],
    })
  })
}

test("with the docket on a claimed rename is run, and is neither submitted nor the owner's last message", async ($, on) => {
  engine(on)
  const command = renaming(on)
  const state = docket()
  const { prompts, clock, writes } = await session($, on, state)
  await run($, 'on')
  await clock.settle()
  prompts.splice(0)
  state.batch = renameTo('r1', 'Beads order')

  await clock.advance(POLL_MS)
  command.runs[0]?.take()
  await clock.settle()

  expect({ commands: command.started, prompts, kept: lastPrompts(writes) }).toEqual({
    commands: [renameRun('Beads order')],
    prompts: [],
    kept: [],
  })
})

const repeats: Array<{ when: string; before: (command: ReturnType<typeof renaming>) => void }> = [
  { when: 'while it still waits to run', before: () => {} },
  { when: 'after it has run', before: command => command.runs[0]?.take() },
]

for (const { when, before } of repeats) {
  test(`a rename the docket gives again ${when} is run once`, async ($, on) => {
    const command = renaming(on)
    const seen: Request[] = []
    const state = docket({ batch: renameTo('r1', 'Beads order') })
    const { clock } = await session($, on, state, seen)
    await clock.advance(POLL_MS)
    before(command)
    await clock.settle()
    state.batch = renameTo('r1', 'Beads order')

    await clock.advance(POLL_MS)
    command.runs.forEach(one => one.take())
    await clock.settle()
    await clock.advance(POLL_MS)

    expect({ commands: command.started, last: claimsOf(seen).at(-1) }).toEqual({
      commands: [renameRun('Beads order')],
      last: hasRun('r1'),
    })
  })
}

const firstEnds: Array<{ how: string; end: 'take' | 'decline' | 'refuse' }> = [
  { how: 'takes', end: 'take' },
  { how: 'refuses and prints nothing for', end: 'decline' },
  { how: 'rejects', end: 'refuse' },
]

for (const { how, end } of firstEnds) {
  test(`a second rename claimed while the first waits is run after it, when Claude ${how} the first`, async ($, on) => {
    toasting(on)
    const command = renaming(on)
    const seen: Request[] = []
    const state = docket({ batch: renameTo('r1', 'Beads order') })
    const { clock } = await session($, on, state, seen)
    await clock.advance(POLL_MS)
    state.batch = renameTo('r2', 'Scheduler')
    await clock.advance(POLL_MS)

    command.runs[0]?.[end]()
    await clock.settle()
    await clock.advance(POLL_MS)
    command.runs[1]?.take()
    await clock.settle()
    await clock.advance(POLL_MS)

    expect({ commands: command.started, claims: claimsOf(seen) }).toEqual({
      commands: [renameRun('Beads order'), renameRun('Scheduler')],
      claims: [NONE_RUN, NONE_RUN, hasRun('r1'), hasRun('r2')],
    })
  })
}

for (const { what, batch } of nextBatches) {
  test(`while a claimed rename still waits to run, the next tick claims ${what}`, async ($, on) => {
    engine(on)
    const command = renaming(on)
    const state = docket({ batch: renameTo('r1', 'Beads order') })
    const { prompts, clock } = await session($, on, state)
    await clock.advance(POLL_MS)
    state.batch = batch

    await clock.advance(POLL_MS)

    expect({ commands: command.started, prompts }).toEqual({
      commands: [renameRun('Beads order')],
      prompts: [{ text: batch.text, asUser: true }],
    })
    command.runs[0]?.take()
  })
}

// The rows Claude appends for a slash command: what was run, then what it
// printed. /rename's refusal is told only there.
type Row = Parameters<Mod['session']['append']>[0]

const commandRow = (uuid: string, text: string): Row => ({
  message: { type: 'system', name: 'local_command', role: 'user', content: [{ type: 'text', text }] },
  door: 'command',
  origin: { kind: 'engine' },
  uuid,
})

const commandRows = (command: string, args: string, printed: string): Row[] => [
  commandRow(
    `${command}-run`,
    `<command-name>/${command}</command-name>\n            <command-message>${command}</command-message>\n            <command-args>${args}</command-args>`,
  ),
  commandRow(`${command}-printed`, `<local-command-stdout>${printed}</local-command-stdout>`),
]

const EMPTY_NAME = 'That name is empty once invisible characters are removed. Usage: /rename <name>'
const REFUSED_ROWS = commandRows('rename', 'Beads order', EMPTY_NAME)
const TAKEN_ROWS = commandRows('rename', 'Beads order', 'Session renamed to: Beads order')
const OTHER_ROWS = commandRows('cost', '', 'Total cost: $0.10')

async function appendAll($: Mod, rows: Row[]) {
  for (const one of rows) await $.session.append(one)
}

type Renaming = ReturnType<typeof renaming>

const toldRefusal = (printed: string, name: string) =>
  `The docket could not rename this session (${printed}). The name was: ${name}`

const RESERVED = 'That name is reserved.'
// A closing tag in a name is escaped in the row that says what was run.
const TAG_NAME = 'a </command-args> b'
const TAG_ROWS = commandRows('rename', 'a &lt;/command-args> b', RESERVED)

// The docket gives a second rename while the first still waits to run.
async function claimsSecond(state: Docket, clock: ReturnType<typeof mock.clock>) {
  state.batch = renameTo('r2', 'Scheduler')
  await clock.advance(POLL_MS)
}

const ONE_RUN = [NONE_RUN, hasRun('r1')]
const BOTH_RUN = [NONE_RUN, NONE_RUN, hasRun('r2')]

const printedRefusals: Array<{
  when: string
  name: string
  happens: ($: Mod, command: Renaming, clock: ReturnType<typeof mock.clock>, state: Docket) => Promise<void>
  told: string[]
  claims: unknown[]
}> = [
  {
    when: "a refused rename's rows are appended after its run has ended",
    name: 'Beads order',
    happens: async ($, command, clock) => {
      command.runs[0]?.decline()
      await clock.settle()
      await appendAll($, REFUSED_ROWS)
    },
    told: [toldRefusal(EMPTY_NAME, 'Beads order')],
    claims: ONE_RUN,
  },
  {
    when: "a refused rename's rows are appended before its run ends",
    name: 'Beads order',
    happens: async ($, command) => {
      await appendAll($, REFUSED_ROWS)
      command.runs[0]?.decline()
    },
    told: [toldRefusal(EMPTY_NAME, 'Beads order')],
    claims: ONE_RUN,
  },
  {
    when: "a refused rename's rows are appended after another command's rows",
    name: 'Beads order',
    happens: async ($, command, clock) => {
      command.runs[0]?.decline()
      await clock.settle()
      await appendAll($, [...OTHER_ROWS, ...REFUSED_ROWS])
    },
    told: [toldRefusal(EMPTY_NAME, 'Beads order')],
    claims: ONE_RUN,
  },
  {
    when: 'the refused name holds a closing tag, which its row shows escaped',
    name: TAG_NAME,
    happens: async ($, command, clock) => {
      command.runs[0]?.decline()
      await clock.settle()
      await appendAll($, TAG_ROWS)
    },
    told: [toldRefusal(RESERVED, TAG_NAME)],
    claims: ONE_RUN,
  },
  {
    when: "a refused rename's rows are appended after a second one, which Claude takes, has ended",
    name: 'Beads order',
    happens: async ($, command, clock, state) => {
      await claimsSecond(state, clock)
      command.runs[0]?.decline()
      await clock.settle()
      command.runs[1]?.take()
      await clock.settle()
      await appendAll($, [...REFUSED_ROWS, ...commandRows('rename', 'Scheduler', 'Session renamed to: Scheduler')])
    },
    told: [toldRefusal(EMPTY_NAME, 'Beads order')],
    claims: BOTH_RUN,
  },
  {
    when: "a refused rename's rows are appended after a second one, refused too, has started",
    name: 'Beads order',
    happens: async ($, command, clock, state) => {
      await claimsSecond(state, clock)
      command.runs[0]?.decline()
      await clock.settle()
      await appendAll($, REFUSED_ROWS)
      command.runs[1]?.decline()
      await clock.settle()
      await appendAll($, commandRows('rename', 'Scheduler', RESERVED))
    },
    told: [toldRefusal(EMPTY_NAME, 'Beads order'), toldRefusal(RESERVED, 'Scheduler')],
    claims: BOTH_RUN,
  },
  {
    when: 'the owner types a /rename while one from the page waits, which Claude then refuses',
    name: 'Beads order',
    happens: async ($, command, clock) => {
      await appendAll($, commandRows('rename', 'Typed', 'Session renamed to: Typed'))
      await clock.settle()
      command.runs[0]?.decline()
      await clock.settle()
      await appendAll($, REFUSED_ROWS)
    },
    told: [toldRefusal(EMPTY_NAME, 'Beads order')],
    claims: ONE_RUN,
  },
]

for (const { when, name, happens, told, claims } of printedRefusals) {
  test(`when ${when}, each refusal is told in the terminal with what /rename printed for it and its name, and the last run is named in the next claim`, async ($, on) => {
    const command = renaming(on)
    const toasts = toasting(on)
    const seen: Request[] = []
    mock.session(on)
    const state = docket({ batch: renameTo('r1', name) })
    const { clock } = await session($, on, state, seen)
    await clock.advance(POLL_MS)

    await happens($, command, clock, state)
    await clock.settle()
    await clock.advance(POLL_MS)

    expect({ toasts, claims: claimsOf(seen) }).toEqual({ toasts: told, claims })
  })
}

// A rename from the page that Claude takes, with its rows.
async function takenFromThePage($: Mod, state: Docket, command: Renaming, clock: ReturnType<typeof mock.clock>) {
  state.batch = renameTo('r1', 'Beads order')
  await clock.advance(POLL_MS)
  command.runs[0]?.take()
  await clock.settle()
  await appendAll($, TAKEN_ROWS)
}

const untold: Array<{
  what: string
  before: typeof takenFromThePage | (() => void)
  rows: Row[]
  stored: Row[]
}> = [
  { what: 'a /rename the owner types that Claude refuses', before: () => {}, rows: REFUSED_ROWS, stored: REFUSED_ROWS },
  { what: 'a /rename the owner types that Claude takes', before: () => {}, rows: TAKEN_ROWS, stored: TAKEN_ROWS },
  { what: 'a rename from the page that Claude takes', before: takenFromThePage, rows: [], stored: TAKEN_ROWS },
  {
    what: 'a /rename the owner types that Claude refuses, after one from the page was taken,',
    before: takenFromThePage,
    rows: REFUSED_ROWS,
    stored: [...TAKEN_ROWS, ...REFUSED_ROWS],
  },
]

for (const { what, before, rows, stored } of untold) {
  test(`${what} is not told in a toast, and its rows are stored as they are`, async ($, on) => {
    const command = renaming(on)
    const toasts = toasting(on)
    const kept = mock.session(on)
    const state = docket()
    const { clock } = await session($, on, state)
    await before($, state, command, clock)

    await appendAll($, rows)
    await clock.settle()
    await clock.advance(POLL_MS)

    expect({ toasts, stored: kept.appended() }).toEqual({ toasts: [], stored })
  })
}

// The hand-made host, as the test host cannot reject a command.run with a
// message of the test's.
test('a rename Claude refuses is told in the terminal with the reason and the name, and is named in the next claim', async () => {
  const claims: unknown[] = []
  const batch = renameTo('r9', 'Beads order')
  const { prompts, toasts, fire, poll } = handMadeHost('', { started: true }, { env: {}, batch, claims })
  await fire('session.start')

  await poll()
  await poll()

  expect({ prompts, toasts, claims }).toEqual({
    prompts: [],
    toasts: [
      'The docket could not rename this session (Error: $.command.run: no command named /rename). The name was: Beads order',
    ],
    claims: [NONE_RUN, hasRun('r9')],
  })
})

const TAB = 'dk-b59ae005'
const startedPost = (url: string): Request => ({
  method: 'POST',
  url,
  body: { tab: TAB },
  change: undefined,
  timeoutMs: 10000,
})

// Every attempt at one post carries the first one's Docket-Change id, which
// differs per run.
const attemptsOfOne = (expected: Request[], seen: Request[]) =>
  expected.map(one => (one.method === 'RUN' ? one : { ...one, change: seen[0]?.change }))

const startPosts: Array<{ when: string; env: Record<string, string>; base: string; posted: Request[] }> = [
  {
    when: 'with DOCKET_TAB set posts its tab to the docket',
    env: { DOCKET_TAB: TAB },
    base: BASE,
    posted: [startedPost('http://127.0.0.1:4747/api/sessions/s1/started')],
  },
  {
    when: 'with DOCKET_URL ending in a slash posts its tab there',
    env: { DOCKET_TAB: TAB, DOCKET_URL: 'http://127.0.0.1:5959/' },
    base: 'http://127.0.0.1:5959/',
    posted: [startedPost('http://127.0.0.1:5959/api/sessions/s1/started')],
  },
  {
    when: 'with DOCKET_URL ending in no slash posts its tab there',
    env: { DOCKET_TAB: TAB, DOCKET_URL: 'http://127.0.0.1:5959' },
    base: 'http://127.0.0.1:5959/',
    posted: [startedPost('http://127.0.0.1:5959/api/sessions/s1/started')],
  },
  { when: 'with DOCKET_TAB unset posts nothing', env: {}, base: BASE, posted: [] },
  { when: 'with DOCKET_TAB empty posts nothing', env: { DOCKET_TAB: '' }, base: BASE, posted: [] },
]

for (const { when, env, base, posted } of startPosts) {
  test(`a session starting ${when}`, async ($, on) => {
    const seen: Request[] = []

    const { clock } = await session($, on, docket(), [], undefined, undefined, undefined, { env, seen, base })
    await clock.settle()

    expect(seen).toEqual(attemptsOfOne(posted, seen))
    expect(
      seen.map(one => one.change),
      'the post should carry a Docket-Change id the docket accepts',
    ).toEqual(posted.map(() => expect.stringMatching(CHANGE)))
  })
}

test('a started post that gets no answer goes through 5 s later with the same Docket-Change id', async ($, on) => {
  const seen: Request[] = []
  const attempt = startedPost(`${BASE}api/sessions/s1/started`)

  const { clock } = await session($, on, docket(), seen, silent(1), undefined, undefined, { env: { DOCKET_TAB: TAB } })
  await clock.settle()

  expect(seen).toEqual(attemptsOfOne([attempt, SLEPT, attempt], seen))
  expect(seen[0]?.change).toMatch(CHANGE)
})

const lost = startedPost(`${BASE}api/sessions/s1/started`)

const lostPosts: Array<{ how: string; fetching: () => ReturnType<typeof reply>; posted: Request[] }> = [
  {
    how: 'gets no answer through the retries',
    fetching: () => {
      throw new Error('connection refused')
    },
    posted: [lost, SLEPT, lost, SLEPT, lost, SLEPT, lost],
  },
  {
    how: 'is refused',
    fetching: () => reply(404, { error: `no session was started as tab ${TAB}` }),
    posted: [lost],
  },
]

for (const { how, fetching, posted } of lostPosts) {
  test(`a docket-launched session whose started post ${how} still has the docket turned on`, async ($, on) => {
    const seen: Request[] = []

    const { prompts, clock } = await session($, on, docket(), seen, fetching, undefined, undefined, { env: launchEnv({ DOCKET_TAB: TAB }) })
    await clock.settle()

    expect({ posted: seen, started: prompts, offer: await offered($) }).toEqual({
      posted: attemptsOfOne(posted, seen),
      started: [TAB_ON_TURN],
      offer: OFFERED,
    })
  })
}

// A session that has ended is in its tab no more, so its started post is not
// sent again. An unloaded mod leaves the session running.
const endsDuringRetry: Array<{
  name: string
  args: 'on' | 'off'
  input: ReturnType<typeof endOf>
  bound: Partial<Conversation>
  posted: Request[]
}> = [
  {
    name: 'a started post waiting for its retry is not sent again once the session is cleared',
    args: 'on',
    input: endOf('clear'),
    bound: { id: 's2' },
    posted: [lost, SLEPT],
  },
  {
    name: 'a started post waiting for its retry is not sent again once the session is left by a resume',
    args: 'on',
    input: endOf('resume'),
    bound: { id: 's2' },
    posted: [lost, SLEPT],
  },
  {
    name: 'a started post waiting for its retry is not sent again once the person leaves the session',
    args: 'on',
    input: endOf('prompt_input_exit'),
    bound: {},
    posted: [lost, SLEPT],
  },
  {
    name: 'a started post waiting for its retry is not sent again after a clear with the docket off',
    args: 'off',
    input: endOf('clear'),
    bound: { id: 's2' },
    posted: [lost, SLEPT],
  },
  {
    name: 'a started post waiting for its retry is still sent after the mod is unloaded, as the session goes on',
    args: 'on',
    input: endOf('unload'),
    bound: {},
    posted: [lost, SLEPT, lost],
  },
]

for (const { name, args, input, bound, posted } of endsDuringRetry) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    const kept = conversation()
    ending(on, kept, bound)
    let wake = () => {}
    const asleep = new Promise<void>(woken => {
      wake = woken
    })
    const first = silent(1)
    const fetching = (url: string) => (url.endsWith('/started') ? first() : undefined)
    const attempts = () => seen.filter(one => one.method === 'RUN' || one.url.endsWith('/started'))
    const { clock } = await session($, on, docket(), seen, fetching, undefined, kept, {
      env: { DOCKET_TAB: TAB },
      sleeping: () => asleep,
    })
    await clock.settle()
    await run($, args)
    await clock.settle()
    await elapsed()
    const atEnd = attempts()

    await $.session.end(input)
    await elapsed()
    wake()
    await elapsed()

    expect({ atEnd, posted: attempts() }).toEqual({
      atEnd: attemptsOfOne([lost], atEnd),
      posted: attemptsOfOne(posted, atEnd),
    })
  })
}

// The server answers a started post only once the tab's start has ended, which
// its deadline of 8 s bounds.
test('the started post is given longer than the server takes to end a start, and a claim is not', async ($, on) => {
  const limits: Record<string, number | undefined> = {}
  const fetching = (url: string, timeoutMs?: number) => {
    limits[url.slice(BASE.length)] = timeoutMs

    return undefined
  }

  const { clock } = await session($, on, docket(), [], fetching, undefined, undefined, { env: { DOCKET_TAB: TAB } })
  await clock.advance(POLL_MS)

  const started = limits['api/sessions/s1/started'] ?? 0
  expect({ startedOutlastsTheServer: started > 8000, claim: limits['api/sessions/s1/claim'] }).toEqual({
    startedOutlastsTheServer: true,
    claim: 5000,
  })
})

// What a session docket launched is started with. A process it starts later
// must inherit none of the three, and keeps the rest.
const LAUNCH_NAMES = ['DOCKET_FIRST_PROMPT', 'DOCKET_START_ON', 'DOCKET_TAB']
const INHERITED = { DOCKET_URL: BASE }
const tabEnv = () => launchEnv({ DOCKET_TAB: TAB, ...INHERITED })
const tabPost = startedPost(`${BASE}api/sessions/s1/started`)
const FIRST_TURNS: Started[] = [TAB_ON_TURN, { command: 'workflow:majordomo', args: 'fix the flaky test' }]
// The requests but the state posts, which a turn's end also makes and their own
// tests pin.
const butStatePosts = (seen: Request[]) => seen.filter(one => one.url !== `${BASE}api/sessions/s1/state`)

test('a docket-launched session unsets its launch variables once it has read them', async ($, on) => {
  const seen: Request[] = []
  const { prompts, variables, complete } = await launched($, on, tabEnv(), { seen })

  await complete()

  expect({ variables, started: prompts, posted: butStatePosts(seen) }).toEqual({
    variables: INHERITED,
    started: FIRST_TURNS,
    posted: attemptsOfOne([tabPost], seen),
  })
})

test('a start of a session already marked started, with the launch variables set again, unsets them and starts nothing', async ($, on) => {
  const { prompts, clock, variables, complete } = await launched($, on, tabEnv())
  await complete()
  prompts.splice(0)
  // As a new process resuming the session finds its environment.
  Object.assign(variables, tabEnv())

  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })
  await clock.settle()
  await complete()

  expect({ variables, started: prompts }).toEqual({ variables: INHERITED, started: [] })
})

const refusedUnsets: Array<{ how: string; refusal: SetReply }> = [
  { how: 'held by the engine', refusal: { value: { deny: 'launch-only' } } },
  { how: 'refused by a hook, which rejects the call', refusal: { deny: 'launch-only' } },
]

for (const { how, refusal } of refusedUnsets) {
  test(`when each unset of a launch variable is ${how}, the session still starts as launched`, async ($, on) => {
    const seen: Request[] = []
    const asked: Array<{ name: string; value: string | undefined }> = []
    const setting = (name: string, value: string | undefined) => {
      asked.push({ name, value })

      return refusal
    }
    const { prompts, complete } = await launched($, on, tabEnv(), { seen, setting })

    await complete()

    expect({ asked: asked.map(one => `${one.name}=${one.value}`).sort(), started: prompts, posted: butStatePosts(seen) }).toEqual({
      asked: LAUNCH_NAMES.map(name => `${name}=undefined`),
      started: FIRST_TURNS,
      posted: attemptsOfOne([tabPost], seen),
    })
  })
}
