import { expect, test } from 'claude-code/testing'
import {
  BASE,
  BUSY,
  conversation,
  elapsed,
  ending,
  endOf,
  engine,
  FIRST_PROMPT,
  handMadeHost,
  held,
  idle,
  MESSAGE,
  outage,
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
  turnEnds,
  typed,
  WAITING,
  waiting,
  type Conversation,
  type Mod,
  type Request,
} from './harness'

// A conversation swapped in the running process: /resume, /branch and /clear
// all end the old session, and the process goes on under a new id.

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
    const { clock } = await session($, on, { seen, held })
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
    const { clock } = await session($, on, { seen, held })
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
    const { clock } = await session($, on, {
      seen,
      fetching: url => {
        asked.push(url)

        return new Promise(answered =>
          setTimeout(() => {
            isAnswered = true
            answered(reply(200, {}))
          }, 100),
        )
      },
      held,
    })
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
  const { clock } = await session($, on, { seen })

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
  const { clock } = await session($, on, {
    seen,
    fetching: url =>
      url.endsWith('/state') && states++ === 0 ? first.pending : undefined,
  })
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
    const { clock } = await session($, on, {
      seen,
      fetching: url => {
        if (isDown) throw new Error('connection refused')

        return url.endsWith('/off') ? reply(status, {}) : undefined
      },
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
    const { clock } = await session($, on, {
      seen,
      fetching: url => {
        if (!url.endsWith('/off') || offs++ > 0) return undefined
        if (isOpen) return open.pending
        throw new Error('connection refused')
      },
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
  const { clock } = await session($, on, {
    seen,
    fetching: url =>
      url.endsWith('/state') && states++ === 0 ? first.pending : undefined,
  })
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
  const { clock } = await session($, on, { seen, fetching, held: kept })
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
  const { clock } = await session($, on, { seen, fetching: url => (url.endsWith('/off') ? open.pending : undefined) })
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
  const { clock } = await session($, on, {
    seen,
    fetching: url => {
      if (!url.endsWith('/off')) return undefined
      offs += 1
      if (offs === 2) throw new Error('connection refused')

      return offs === 1 ? first : undefined
    },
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
    const { clock } = await session($, on, { seen, fetching: server.fetching, held: kept })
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
    const { clock } = await session($, on, { seen, fetching, held: kept })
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
    const { clock } = await session($, on, { seen, fetching, held: kept })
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
    const { clock } = await session($, on, { seen, fetching, held: kept })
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
  const { clock } = await session($, on, { seen, fetching: server.fetching, held: kept })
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

// The engine passes on an event whose hook throws, so only the hand-made host
// shows whether the failed ended post stays inside the mod.
test('an ended post that fails does not fail the end of the session', async () => {
  const { fire } = handMadeHost(FIRST_PROMPT, { on: true }, { unreachable: true })

  const ended = fire('session.end', endOf('prompt_input_exit'))

  await expect(ended).resolves.toBeUndefined()
})
