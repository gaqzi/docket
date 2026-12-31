import { expect, mock, test } from 'claude-code/testing'
import {
  answer,
  ANSWERS,
  ASK,
  BASE,
  call,
  CHANGE,
  docket,
  FEED,
  LAND,
  MERGE,
  POLL_MS,
  prompting,
  reply,
  serve,
  silent,
  SLEPT,
  toasting,
  TOOL,
  WITHDRAW,
  type Request,
} from './harness'

test('an ask call posts the asks with the session and project and returns the card ids and page', async ($, on) => {
  const seen: Request[] = []
  serve(on, { seen })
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

test('an ask call posts its topic', async ($, on) => {
  const seen: Request[] = []
  serve(on, { seen })
  mock.clock(on)

  await $.tool.call(call({ topic: 'dk-mt7' }))

  expect(seen.find(one => one.url === `${BASE}api/asks`)?.body).toEqual({ ...POSTED, topic: 'dk-mt7' })
})

test("an ask call posts an ask's follows, and its details with an option and without", async ($, on) => {
  const seen: Request[] = []
  serve(on, { seen })
  mock.clock(on)
  const details = [
    { title: 'Why 9090', body: 'Nothing listens there.', option: '9090' },
    { title: 'Ports in use', body: '8080 is free on the dev box.' },
  ]

  await $.tool.call(call({ asks: [{ ...ASK, details, follows: 'c1' }] }))

  const posted = seen.find(one => one.url === `${BASE}api/asks`)?.body as { asks: unknown }
  expect(posted.asks).toEqual([{ ...ASK, details, follows: 'c1' }])
})

const askReplies = [
  {
    name: 'an ask call answered with two card ids returns both',
    answered: { ids: ['c1', 'c2'], url: BASE },
    result: 'Queued c1, c2. Answers arrive as one message.',
  },
  {
    name: 'an ask call answered with a file that does not open tells which, why, and how to put it right',
    answered: {
      ids: ['c1'],
      url: BASE,
      unopened: [{ path: 'web/gone.go', why: 'web/gone.go was not found in /work/shop' }],
    },
    result:
      'Queued c1. Answers arrive as one message. The owner cannot open these files: ' +
      'web/gone.go (web/gone.go was not found in /work/shop). ' +
      "If one should open, withdraw the ask and post it again with the file's full path.",
  },
  {
    name: 'an ask call answered with two files that do not open tells both in order, with a semicolon between',
    answered: {
      ids: ['c1'],
      url: BASE,
      unopened: [
        { path: 'web/gone.go', why: 'web/gone.go was not found in /work/shop' },
        { path: 'docs/lost.md', why: 'docs/lost.md was not found in /work/shop' },
      ],
    },
    result:
      'Queued c1. Answers arrive as one message. The owner cannot open these files: ' +
      'web/gone.go (web/gone.go was not found in /work/shop); docs/lost.md (docs/lost.md was not found in /work/shop). ' +
      "If one should open, withdraw the ask and post it again with the file's full path.",
  },
]

for (const { name, answered, result } of askReplies) {
  test(name, async ($, on) => {
    serve(on, { routes: { 'POST api/asks': () => reply(200, answered) } })
    mock.clock(on)

    const got = answer(await $.tool.call(call()))

    expect(got).toEqual(result)
  })
}

test('the tool is registered with the ask fields of the spikes, required as the spikes say', async ($, on) => {
  const registered: unknown[] = []
  serve(on)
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
          topic: text,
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
    properties: ['source', 'topic', 'briefing', 'kind', 'asks'],
    required: ['source', 'briefing', 'kind', 'asks'],
    kind: { type: 'string' },
  })
})

test('the ask tool is registered with its description', async ($, on) => {
  const registered: unknown[] = []
  serve(on)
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
      'topic: the larger piece of work the source is part of, such as its epic, written the same in every call; leave it out when there is none. ' +
      'Put asks about different beads in one call each. ' +
      'briefing: a few lines on where the work stands, what waits on the answers and what carries on meanwhile, then one line per call you took that needs no answer but can be objected to. ' +
      'kind: the kind of work these asks come from: security (security findings or issues stemming from a security review), bug (things not working as expected), review (issues raised from a review) or story (things that have to do with story definition). ' +
      'Use one of these when it fits; otherwise a short tag of your own, such as dependency. ' +
      'Each ask has a question (one line), options (two to nine short labels, the first the one you suggest), a recommendation (the suggested choice in one line), a why (two or three lines on why the recommendation beats the others), and optionally up to eight details, each a title and a body, and optionally the option it explains, written exactly as listed in options. ' +
      'follows: the id of your earlier thread this one continues, when there is one.',
  )
})

test('the withdraw tool is registered with its cards field and its description', async ($, on) => {
  const registered: unknown[] = []
  serve(on)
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
  serve(on)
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
      'Has docket type "land the plane" into this session, which cleans up and ends it. Call it without asking the owner as soon as you are done: a task was given and is finished, or its rest is for a fresh session; nothing you started still runs; what belongs on the owner\'s feed is there; no thread of yours is outstanding; the owner has said yes or no to landing and pushing all work of yours that is not on main (ask on the docket first; a yes to landing on main covers its push unless they said no); and their last message here was a task or docket answers, not a question or remark.',
    inputSchema: { type: 'object', properties: {} },
  })
})

test('the merge tool is registered with its description, requiring a branch', async ($, on) => {
  const registered: unknown[] = []
  serve(on)
  mock.clock(on)
  on('session.start', (_, e) => ({ cwd: e.cwd }))
  on('tool.register', (_, e) => {
    registered.push((e as unknown as { spec?: unknown }).spec ?? e)

    return { value: { tool: TOOL } }
  })
  on('command.register', () => ({ value: { command: 'docket' } }))

  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })

  const merge = registered.find(spec => (spec as { name: string }).name === 'merge') as
    | { description: string; inputSchema: unknown }
    | undefined
  expect({ description: merge?.description, inputSchema: merge?.inputSchema }).toEqual({
    description:
      "Lands a finished branch on the project's main. Docket rebases it, runs script/test on it, moves main and pushes. Use it instead of merging to main yourself, once the owner's yes to landing the branch holds, its reviews are clean and its commits are final. Do not rebase it or run the full script/test for the landing first. The call returns at once; the outcome arrives as a message. branch: the branch's name.",
    inputSchema: { type: 'object', properties: { branch: { type: 'string' } }, required: ['branch'] },
  })
})

test('the feed tool is registered with its description, requiring a title and a text', async ($, on) => {
  const registered: unknown[] = []
  serve(on)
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
      "Puts one entry on the owner's feed: only what they have not seen in an ask and might want changed, such as a call you took without them on what the work does, covers, keeps or loses, or a result that differs from what they agreed to. When you land, also what only they can do, such as a restart, in an entry of its own. Work that landed as agreed gets no entry, nor does a detail such as 20 px over 18 px. A call on how something looks, is placed or opens on the screen gets none either, however large: the feed shows no images. What they must answer is an ask. Call it once, after the landing. title: the choice or difference, in one line. text: for each, in a sentence or two: what you chose, over what, why, and what they will notice. Leave out commits, checks, reviews and cleanup.",
    inputSchema: {
      type: 'object',
      properties: { title: { type: 'string' }, text: { type: 'string' } },
      required: ['title', 'text'],
    },
  })
})

// The routes of the tools that only the tests here call.
const feedRoute = { 'POST api/feed': () => reply(200, { id: 'f1' }) }
const withdrawRoute = {
  'POST api/sessions/s1/withdraw': (body: unknown) => reply(200, { withdrawn: (body as { cards: string[] }).cards }),
}
const landRoute = { 'POST api/sessions/s1/land': () => reply(200, {}) }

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
  serve(on, { seen, routes: feedRoute })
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
  serve(on, { seen, routes: landRoute })
  mock.clock(on)

  const result = answer(await $.tool.call({ tool: LAND }))

  expect({ result, seen }).toEqual({
    result: 'Docket will send you "land the plane" next.',
    seen: [{ ...landRequest, change: seen[0]?.change }],
  })
})

test('a land call that gets no answer is denied, telling how to start the docket, and is not sent again', async ($, on) => {
  const seen: Request[] = []
  serve(on, { seen, fetching: silent(1) })
  mock.clock(on)

  const got = answer(await $.tool.call({ tool: LAND }))

  expect({ got, seen }).toEqual({
    got: 'docket is not running at http://127.0.0.1:4747/. Start it with `docket`, then call land again.',
    seen: [{ ...landRequest, change: seen[0]?.change }],
  })
})

test("the withdraw tool posts the session's cards and returns what was withdrawn", async ($, on) => {
  const seen: Request[] = []
  serve(on, { seen, routes: withdrawRoute })
  mock.clock(on)

  const result = answer(await $.tool.call({ tool: WITHDRAW, cards: ['c1', 'c2'] }))

  expect({ result, posted: seen.find(one => one.url === `${BASE}api/sessions/s1/withdraw`)?.body }).toEqual({
    result: 'Withdrew c1, c2. The owner no longer sees them, and their answers never arrive.',
    posted: { cards: ['c1', 'c2'] },
  })
})

// A merge post is given longer than the server can take to answer: it asks git
// up to five times, each given 5 s and 1 s more for its output.
const mergeRequest = {
  method: 'POST',
  url: `${BASE}api/sessions/s1/merge`,
  body: { dir: '/work/shop', branch: 'fonts' },
  timeoutMs: 35000,
}
const mergeRoute = { 'POST api/sessions/s1/merge': () => reply(200, {}) }
const QUEUED = 'Queued. The outcome arrives as a message.'

test("a merge call posts the branch with the session's root folder and says the outcome comes as a message", async ($, on) => {
  const seen: Request[] = []
  serve(on, { seen, routes: mergeRoute })
  mock.clock(on)

  const result = answer(await $.tool.call({ tool: MERGE, branch: 'fonts' }))

  expect({ result, seen }).toEqual({ result: QUEUED, seen: [{ ...mergeRequest, change: seen[0]?.change }] })
  expect(seen[0]?.change, 'the post should carry a Docket-Change id the docket accepts').toMatch(CHANGE)
})

test('an ask call goes to DOCKET_URL when it is set', async ($, on) => {
  const other = 'http://127.0.0.1:5959/'
  const seen: Request[] = []
  serve(on, { seen, env: { DOCKET_URL: other }, base: other })
  mock.clock(on)

  const result = answer(await $.tool.call(call()))

  expect({ result, posted: seen.map(one => one.url) }).toEqual({
    result: 'Queued c1. Answers arrive as one message.',
    posted: [`${other}api/asks`],
  })
})

test('the answers the owner sent are submitted as one prompt at the next poll', async ($, on) => {
  const prompts = prompting(on)
  serve(on, { state: docket({ batch: { batch: 'b1', text: ANSWERS } }) })
  const clock = mock.clock(on)
  await $.tool.call(call())

  await clock.advance(POLL_MS)

  expect(prompts).toEqual([{ text: ANSWERS, asUser: true }])
})

test('a claim with nothing waiting submits nothing', async ($, on) => {
  const prompts = prompting(on)
  serve(on)
  const clock = mock.clock(on)
  await $.tool.call(call())

  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)

  expect(prompts).toEqual([])
})

test('a failing claim is ignored and retried, and the later answers are submitted once', async ($, on) => {
  const prompts = prompting(on)
  serve(on, { state: docket({ batch: { batch: 'b1', text: ANSWERS }, failures: ['throw', 500, 404] }) })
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

test('a claim answered 200 with a body that is not JSON shows a toast, and the next tick claims again', async ($, on) => {
  const prompts = prompting(on)
  const toasts = toasting(on)
  const seen: Request[] = []
  const state = docket()
  let claims = 0
  serve(on, {
    state,
    seen,
    fetching: url => {
      if (url !== `${BASE}api/sessions/s1/claim` || claims++ > 0) return undefined

      return { value: { status: 200, ok: true, headers: {}, text: 'not json{' } }
    },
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
  serve(on, { state: docket({ failures: ['throw', 500, 404] }) })
  const clock = mock.clock(on)
  await $.tool.call(call())

  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)
  await clock.advance(POLL_MS)

  expect(toasts).toEqual([])
})

test('the answers are submitted at the poll after the session starts, with no ask call made', async ($, on) => {
  const prompts = prompting(on)
  serve(on, { state: docket({ batch: { batch: 'b1', text: ANSWERS } }) })
  const clock = mock.clock(on)
  on('session.start', (_, e) => ({ cwd: e.cwd }))
  on('tool.register', () => ({ value: { tool: TOOL } }))
  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })

  await clock.advance(POLL_MS)

  expect(prompts).toEqual([{ text: ANSWERS, asUser: true }])
})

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
  {
    name: 'a merge call that gets no answer once goes through 5 s later with the same change id',
    input: { tool: MERGE, branch: 'fonts' },
    failures: 1,
    request: mergeRequest,
    result: QUEUED,
  },
]

for (const { name, input, failures, request, result } of restarts) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    serve(on, { seen, fetching: silent(failures), routes: { ...feedRoute, ...withdrawRoute, ...mergeRoute } })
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
  {
    name: 'a merge call to a docket that stays down is denied after the third retry, telling how to start it',
    input: { tool: MERGE, branch: 'fonts' },
    env: {},
    base: BASE,
    request: mergeRequest,
    denial: 'docket is not running at http://127.0.0.1:4747/. Start it with `docket`, then call merge again.',
  },
]

for (const { name, input, env, base, request, denial } of downs) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    serve(on, { seen, env, base, fetching: silent(Infinity) })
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
  {
    name: "a merge call answered 400 is denied with the docket's message and not retried",
    input: { tool: MERGE, branch: 'fonts' },
    path: 'api/sessions/s1/merge',
    status: 400,
    body: { error: 'there is no branch fonts' },
    denial: 'there is no branch fonts',
  },
]

for (const { name, input, path, status, body, denial } of refusals) {
  test(name, async ($, on) => {
    const seen: Request[] = []
    serve(on, { seen, fetching: () => reply(status, body) })
    mock.clock(on)

    const got = answer(await $.tool.call(input))

    expect({ got, sent: seen.map(one => one.url) }).toEqual({ got: denial, sent: [`${BASE}${path}`] })
  })
}

test('two identical ask calls and a withdraw call each carry a Docket-Change id of their own', async ($, on) => {
  const seen: Request[] = []
  serve(on, { seen, routes: withdrawRoute })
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
  serve(on, { state: docket({ failures: ['throw'] }), seen })
  const clock = mock.clock(on)
  await $.tool.call(call())
  seen.splice(0)

  await clock.advance(POLL_MS)

  expect(seen.map(one => one.url)).toEqual([`${BASE}api/sessions/s1/claim`])
})
