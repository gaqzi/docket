import { expect, test } from 'claude-code/testing'
import {
  ANSWERS,
  BUSY,
  docket,
  DROPPED,
  engine,
  handMadeHost,
  lastPrompts,
  MESSAGE,
  NEXT_PROMPT,
  nextBatches,
  POLL_MS,
  REJECTED,
  run,
  send,
  session,
  statePost,
  statesOf,
  toasting,
  turnEnds,
  typed,
  type Batch,
  type Docket,
  type Happening,
  type Hooked,
  type Mod,
  type Request,
  type Started,
} from './harness'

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

  return session($, on, { state, seen, log })
}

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

for (const { what, batch } of nextBatches) {
  test(`while a claimed message's slash command still runs, the next tick claims ${what}`, async ($, on) => {
    engine(on)
    const command = slowCommand(on)
    const state = messageBatch(SLOW)
    const { prompts, clock } = await session($, on, { state })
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
  const { clock, writes } = await session($, on, { state: messageBatch(SLOW) })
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
    const { clock, writes } = await session($, on, { state, seen })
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
  const { clock, writes } = await session($, on, { state: messageBatch('and the docs'), holding })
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
  const { prompts, clock } = await session($, on, { state })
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
  const { prompts, clock } = await session($, on, { state, holding })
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
