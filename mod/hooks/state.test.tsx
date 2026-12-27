import { expect, test } from 'claude-code/testing'
import {
  BARE_TOKEN,
  BUSY,
  conversation,
  DROPPED,
  elapsed,
  engine,
  held,
  idle,
  MASKED_PROMPT,
  MESSAGE,
  NEXT_PROMPT,
  outage,
  PICTURE_AND_TOKEN,
  POLL_MS,
  PROMPT,
  received,
  reply,
  run,
  send,
  sent,
  session,
  stateIs,
  statePost,
  statesOf,
  TOKEN_PROMPT,
  turnEnds,
  typed,
  WAITING,
  waiting,
  type Request,
} from './harness'

// The session's state: what the engine says the session is doing, and the last
// message of its main loop, posted whole on each change while the docket is on.

// Long, and of several lines: the docket gets a message whole.
const LONG = `## Plan\n\n${'- migrate the next table\n'.repeat(500)}\nI'll run the migration now.`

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
    const { clock } = await session($, on, { seen })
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
  const { clock } = await session($, on, { seen })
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
    const { clock } = await session($, on, {
      seen,
      fetching: () =>
        new Promise(answered =>
          setTimeout(() => {
            isAnswered = true
            answered(reply(200, {}))
          }, 100),
        ),
    })
    await run($, 'on')
    await clock.settle()

    const got = await send($, one)
    const wasAnswered = isAnswered
    await clock.settle()

    expect({ got, wasAnswered, posts: seen.length }).toEqual({ got: result, wasAnswered: false, posts: 1 })
  })
}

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
    const { clock } = await session($, on, {
      seen,
      fetching: () => (requests++ === 0 ? answered() : undefined),
      lookingUp: () => (lookups++ === 0 ? lookedUp() : undefined),
    })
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

test('state posts go out in the order of the events, though the first is slower to prepare', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  let lookups = 0
  const { clock } = await session($, on, {
    seen,
    lookingUp: () =>
      lookups++ === 0 ? new Promise<void>(found => setTimeout(found, 50)) : undefined,
  })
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
  const { clock } = await session($, on, { seen })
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
    const { clock } = await session($, on, { seen })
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
    const { clock, writes } = await session($, on, { seen })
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
  const { clock } = await session($, on, { seen, held })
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
    const { clock, writes } = await session($, on, { seen, held })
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
  const { clock, writes } = await session($, on, { seen, held })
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
  const { clock, writes } = await session($, on, { seen, held })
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
  await session($, on, { held: conversation({ landing }) })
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
  const { clock } = await session($, on, {
    seen,
    lookingUp: () => (lookups.push('lookup') === 2 ? new Promise<void>(found => setTimeout(found, 50)) : undefined),
    held: conversation(),
  })
  await run($, 'on')
  await clock.settle()

  await send($, turnEnds(OVER))
  await received(lookups, 2)
  await send($, turnEnds(OVER_TOO))
  await received(seen, 2)

  expect(sent(seen)).toEqual([idle(OVER), idle(OVER_TOO)])
})

// A state the docket has not answered is sent again until it is, or a newer one
// takes its place.

test('a state the docket does not answer is sent again every 3 s until it does, and then no more', async ($, on) => {
  engine(on)
  const seen: Request[] = []
  const server = outage()
  const { clock } = await session($, on, { seen, fetching: server.fetching })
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
    const { clock } = await session($, on, {
      seen,
      fetching: server.fetching,
      lookingUp: () => {
        if (isFailing) throw new Error('no session')
      },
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
  const { clock } = await session($, on, {
    seen,
    fetching: url => {
      if (!url.endsWith('/state')) return undefined
      attempts += 1
      if (attempts === 1) throw new Error('connection refused')

      return attempts === 2 ? resend.pending : undefined
    },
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
