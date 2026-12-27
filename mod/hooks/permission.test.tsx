import { expect, test } from 'claude-code/testing'
import {
  elapsed,
  engine,
  held,
  outage,
  POLL_MS,
  run,
  send,
  session,
  stateIs,
  statePost,
  statesOf,
  turnEnds,
  typed,
  type Happening,
  type Hooked,
  type Mod,
  type Request,
} from './harness'

// A session with docket on refuses permission prompts, and tells docket of a
// wait for one only once it has lasted 2 s.

const REFUSAL =
  'Permission prompts are refused while docket is on. Do not retry this call as it is. Do the step another way that needs no permission, or leave it out and say so in your answer.'
const REFUSED = { decision: { behavior: 'deny', message: REFUSAL } }
const HELD_MS = 2000

const BUSY = stateIs({ status: 'busy' })
const PROMPTED = stateIs({ status: 'waiting', waitingFor: 'permission prompt' })
const busy = statePost({ status: 'busy' })
const prompted = statePost({ status: 'waiting', waitingFor: 'permission prompt' })

type Asked = Parameters<Mod['classic']['PermissionRequest']>[0]

const touch: Asked = { tool_name: 'Bash', tool_input: { command: 'touch probe' }, permission_mode: 'default' }

// Stands in for the engine's end of a permission request, which gives no
// answer, recording the tool of each request passed on to it.
function asking(on: Hooked) {
  const passed: string[] = []
  on('classic.PermissionRequest', (_, e) => {
    passed.push(e.tool_name)

    return {}
  })

  return passed
}

// A session started by hand, with docket on, that last said it is busy. `seen`
// holds only what is sent from then on.
async function atWork($: Mod, on: Hooked, options: Parameters<typeof session>[2] = {}) {
  engine(on)
  on('session.end', (_, e) => ({ sessionId: e.sessionId }))
  const passed = asking(on)
  const seen: Request[] = []
  const started = await session($, on, { ...options, seen })
  await run($, 'on')
  await started.clock.settle()
  await send($, BUSY)
  await started.clock.settle()
  seen.splice(0)
  const happen = async (one: Happening) => {
    await send($, one)
    await started.clock.settle()
  }
  const pass = async (ms: number) => {
    await started.clock.advance(ms)
    await started.clock.settle()
  }

  return { ...started, seen, passed, happen, pass }
}

test('a prompt is refused and nobody is told of a wait', async ($, on) => {
  const { seen, happen, pass } = await atWork($, on)

  const got = await $.classic.PermissionRequest(touch)
  await happen(PROMPTED)
  await pass(200)
  await happen(BUSY)
  await pass(HELD_MS)

  expect({ got, posted: statesOf(seen) }).toEqual({ got: REFUSED, posted: [busy] })
})

const refused: Array<{ what: string; asked: Asked; env: Record<string, string> }> = [
  {
    what: 'an edit in mode acceptEdits',
    asked: { tool_name: 'Edit', tool_input: { file_path: '/work/shop/a.txt' }, permission_mode: 'acceptEdits' },
    env: {},
  },
  {
    what: "an MCP tool's call in mode auto",
    asked: { tool_name: 'mcp__github__create_issue', tool_input: { title: 'Broken' }, permission_mode: 'auto' },
    env: {},
  },
  {
    what: "a subagent's command in mode bypassPermissions",
    asked: { tool_name: 'Bash', tool_input: { command: 'rm /x' }, permission_mode: 'bypassPermissions', agent_id: 'a1' },
    env: {},
  },
  {
    what: 'a fetch in mode plan',
    asked: { tool_name: 'WebFetch', tool_input: { url: 'https://example.com' }, permission_mode: 'plan' },
    env: {},
  },
  {
    what: 'a write in mode dontAsk',
    asked: { tool_name: 'Write', tool_input: { file_path: '/work/shop/b.txt' }, permission_mode: 'dontAsk' },
    env: {},
  },
  { what: 'a command in a tab docket opened', asked: touch, env: { DOCKET_TAB: 't1' } },
]

for (const { what, asked, env } of refused) {
  test(`${what} is refused with docket's text, neither allowed nor interrupted`, async ($, on) => {
    const { clock } = await atWork($, on, { env })

    const got = await $.classic.PermissionRequest(asked)
    await clock.settle()

    expect(got).toEqual(REFUSED)
  })
}

test('two requests at once are both refused, and the one wait that covers them is not posted', async ($, on) => {
  const { seen, happen, pass } = await atWork($, on)

  const got = await Promise.all([
    $.classic.PermissionRequest(touch),
    $.classic.PermissionRequest({ ...touch, agent_id: 'a1' }),
  ])
  await happen(PROMPTED)
  await pass(200)
  await happen(BUSY)
  await pass(HELD_MS)

  expect({ got, posted: statesOf(seen) }).toEqual({ got: [REFUSED, REFUSED], posted: [busy] })
})

for (const tool of ['AskUserQuestion', 'EnterPlanMode', 'ExitPlanMode']) {
  test(`a request for ${tool} is passed on and gets no answer from docket`, async ($, on) => {
    const { passed } = await atWork($, on)

    const got = await $.classic.PermissionRequest({ ...touch, tool_name: tool, tool_input: {} })

    expect({ got, passed }).toEqual({ got: {}, passed: [tool] })
  })
}

test('with docket turned off a request is passed on and gets no answer from docket', async ($, on) => {
  const { clock, passed } = await atWork($, on)
  await run($, 'off')
  await clock.settle()

  const got = await $.classic.PermissionRequest(touch)

  expect({ got, passed }).toEqual({ got: {}, passed: ['Bash'] })
})

test("a request is refused though docket's server does not answer", async ($, on) => {
  const server = outage()
  const { clock } = await atWork($, on, { fetching: server.fetching })
  server.isDown = true

  const got = await $.classic.PermissionRequest(touch)
  await clock.settle()

  expect(got).toEqual(REFUSED)
})

test("when docket's switch cannot be read, the request is passed on once and gets no answer from docket", async ($, on) => {
  let isUnreadable = false
  const { passed } = await atWork($, on, {
    readingSwitch: () => (isUnreadable ? { deny: 'no switch' } : undefined),
  })
  isUnreadable = true

  const got = await $.classic.PermissionRequest(touch)

  expect({ got, passed }).toEqual({ got: {}, passed: ['Bash'] })
})

test('a wait for a permission prompt that ends after 1.99 s is never posted', async ($, on) => {
  const { seen, happen, pass } = await atWork($, on)

  await happen(PROMPTED)
  await pass(1990)
  await happen(BUSY)
  await pass(HELD_MS)

  expect(statesOf(seen)).toEqual([busy])
})

test('a wait for a permission prompt that lasts 2.01 s is posted once, 2 s after it began, and then the session is busy', async ($, on) => {
  const { seen, happen, pass } = await atWork($, on)

  await happen(PROMPTED)
  await pass(1990)
  const before = statesOf(seen)
  await pass(10)
  const at = statesOf(seen)
  await pass(10)
  await happen(BUSY)
  await pass(HELD_MS)

  expect({ before, at, posted: statesOf(seen) }).toEqual({ before: [], at: [prompted], posted: [prompted, busy] })
})

test('a second wait for a permission prompt within the 2 s does not start them again', async ($, on) => {
  const { seen, happen, pass } = await atWork($, on)

  await happen(PROMPTED)
  await pass(1500)
  await happen(PROMPTED)
  await pass(500)
  const at = statesOf(seen)
  await pass(HELD_MS)

  expect({ at, posted: statesOf(seen) }).toEqual({ at: [prompted], posted: [prompted] })
})

test('a repeated wait for a permission prompt that ends within the 2 s is never posted', async ($, on) => {
  const { seen, happen, pass } = await atWork($, on)

  await happen(PROMPTED)
  await pass(100)
  await happen(PROMPTED)
  await pass(100)
  await happen(BUSY)
  await pass(2 * HELD_MS)

  expect(statesOf(seen)).toEqual([busy])
})

test('a wait for a permission prompt that begins after an ended one is held for its own 2 s', async ($, on) => {
  const { seen, happen, pass } = await atWork($, on)

  await happen(PROMPTED)
  await pass(1000)
  await happen(BUSY)
  await happen(PROMPTED)
  await pass(1990)
  const before = statesOf(seen)
  await pass(10)

  expect({ before, posted: statesOf(seen) }).toEqual({ before: [busy], posted: [busy, prompted] })
})

const duringTheHold = [
  { what: 'a turn that ends', one: turnEnds('Done.'), said: { lastMessage: 'Done.' } },
  { what: 'a message the owner writes', one: typed('Now the footer'), said: { lastPrompt: 'Now the footer' } },
]

for (const { what, one, said } of duringTheHold) {
  test(`${what} during the 2 s is posted with the state from before the wait`, async ($, on) => {
    const { seen, happen, pass } = await atWork($, on)

    await happen(PROMPTED)
    await happen(one)
    const whileHeld = statesOf(seen)
    await pass(HELD_MS)

    const before = statePost({ status: 'busy', ...said })
    expect({ whileHeld, posted: statesOf(seen) }).toEqual({
      whileHeld: [before],
      posted: [before, statePost({ status: 'waiting', waitingFor: 'permission prompt', ...said })],
    })
  })
}

for (const waitingFor of ['input needed', 'dialog open', 'goal proposal', 'sandbox request', 'worker request'] as const) {
  test(`a wait for "${waitingFor}" is posted at once`, async ($, on) => {
    const { seen, happen } = await atWork($, on)

    await happen(stateIs({ status: 'waiting', waitingFor }))

    expect(statesOf(seen)).toEqual([statePost({ status: 'waiting', waitingFor })])
  })
}

test('another wait within the 2 s is posted at once, and the held one never', async ($, on) => {
  const { seen, happen, pass } = await atWork($, on)

  await happen(PROMPTED)
  await pass(1990)
  await happen(stateIs({ status: 'waiting', waitingFor: 'input needed' }))
  const at = statesOf(seen)
  await pass(HELD_MS)

  const needed = statePost({ status: 'waiting', waitingFor: 'input needed' })
  expect({ at, posted: statesOf(seen) }).toEqual({ at: [needed], posted: [needed] })
})

const endOf = (reason: 'resume' | 'clear' | 'prompt_input_exit') => ({ reason, sessionId: 's1', resume: { id: 's1' } })

const idle = statePost({ status: 'idle' })

const stops: Array<{ what: string; stop: ($: Mod) => Promise<unknown>; posted: unknown[] }> = [
  { what: 'a session the person leaves', stop: $ => $.session.end(endOf('prompt_input_exit')), posted: [] },
  { what: 'a session that is cleared', stop: $ => $.session.end(endOf('clear')), posted: [idle] },
  { what: 'a session replaced by a resumed one', stop: $ => $.session.end(endOf('resume')), posted: [idle] },
  { what: 'a session in which docket is turned off', stop: $ => run($, 'off'), posted: [] },
  {
    what: 'a session in which docket is turned off and on again',
    stop: async $ => {
      await run($, 'off')
      await run($, 'on')
    },
    posted: [],
  },
]

for (const { what, stop, posted } of stops) {
  test(`${what} within the 2 s posts no wait for a permission prompt`, async ($, on) => {
    const { seen, clock, happen, pass } = await atWork($, on)

    await happen(PROMPTED)
    await pass(1000)
    await stop($)
    await clock.settle()
    await pass(HELD_MS)

    expect(statesOf(seen)).toEqual(posted)
  })
}

test('a held wait whose post gets no answer is sent again', async ($, on) => {
  const server = outage()
  const { seen, happen, pass } = await atWork($, on, { fetching: server.fetching })
  server.isDown = true

  await happen(PROMPTED)
  await pass(1990)
  const before = statesOf(seen)
  await pass(10)
  server.isDown = false
  await pass(POLL_MS)

  expect({ before, posted: statesOf(seen) }).toEqual({ before: [], posted: [prompted, prompted] })
})

test('a held wait goes out after an earlier post that is still unanswered', async ($, on) => {
  const first = held()
  let isOpening = false
  const { clock, seen, happen } = await atWork($, on, {
    fetching: url => {
      if (!isOpening || !url.endsWith('/state')) return undefined
      isOpening = false

      return first.pending
    },
  })
  await happen(PROMPTED)
  isOpening = true
  await send($, turnEnds('Done.'))
  await elapsed()

  const advanced = clock.advance(HELD_MS)
  await elapsed()
  const whileOpen = statesOf(seen)
  first.answer()
  await advanced
  await elapsed()

  const ended = statePost({ status: 'busy', lastMessage: 'Done.' })
  expect({ whileOpen, posted: statesOf(seen) }).toEqual({
    whileOpen: [ended],
    posted: [ended, statePost({ status: 'waiting', waitingFor: 'permission prompt', lastMessage: 'Done.' })],
  })
})
