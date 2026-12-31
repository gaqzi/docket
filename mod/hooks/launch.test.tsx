import { expect, test } from 'claude-code/testing'
import {
  allOffers,
  BASE,
  bothOffered,
  CHANGE,
  conversation,
  DROPPED,
  elapsed,
  ending,
  endOf,
  engine,
  FIRST_PROMPT,
  handMadeHost,
  IS_OFF,
  LAND,
  launched,
  launchEnv,
  noCommand,
  offered,
  OFFERED,
  ON_PROMPT,
  POLL_MS,
  reply,
  run,
  session,
  silent,
  SLEPT,
  statePost,
  statesOf,
  toasting,
  turnEnd,
  WITHDRAWN,
  type Conversation,
  type Mod,
  type Request,
  type SetReply,
  type Started,
} from './harness'
import * as rules from './register'

// Start-on: a session docket launched turns the docket on as its first turn,
// then starts the first prompt it was given as its second.

const ON_TURN = { text: ON_PROMPT, asUser: true }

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
    const { prompts, complete } = await launched($, on, { env: { DOCKET_START_ON: '1', ...firstPrompt } })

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
    const { complete, writes } = await launched($, on, { env: launchEnv({ DOCKET_FIRST_PROMPT: prompt }), seen })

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
  const { prompts, complete } = await launched($, on, { env: launchEnv({ DOCKET_FIRST_PROMPT: '/broken fix it' }) })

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
    const { prompts, complete } = await launched($, on, { env })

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

test("a turn's end starts the first prompt though the write of its answer has not landed", async ($, on) => {
  engine(on)
  let land = () => {}
  const landing = new Promise<void>(landed => {
    land = landed
  })
  const env = launchEnv({ DOCKET_FIRST_PROMPT: 'fix the flaky test' })
  const { prompts, clock } = await session($, on, { held: conversation({ landing }), env })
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
  'From now on, put every ask for me on the docket with the ask tool, one ask per decision, instead of asking in chat, and don\'t repeat an ask in chat once it\'s on the docket. With no task yet, wait for one. After the landing, put the calls I might want changed on the feed. Once done, call the land tool. I will only see what\'s on the docket.'
const TAB_ON_TURN = { text: TAB_ON_PROMPT, asUser: true }

test('a session docket opened a tab for is told to land once done and offered the land tool, again after /docket off then on', async ($, on) => {
  const { prompts, clock, complete } = await launched($, on, { env: launchEnv({ DOCKET_TAB: 'dk-b59ae005' }) })
  const atStart = { started: prompts.splice(0), offers: await allOffers($) }
  await complete()
  prompts.splice(0)

  await run($, 'off')
  await clock.settle()
  const turnedOff = await allOffers($)
  await run($, 'on')
  await clock.settle()

  const all = { ask: OFFERED, withdraw: OFFERED, land: OFFERED, feed: OFFERED, merge: OFFERED }
  expect({ atStart, turnedOff, again: { started: prompts, offers: await allOffers($) } }).toEqual({
    atStart: { started: [TAB_ON_TURN], offers: all },
    turnedOff: { ask: WITHDRAWN, withdraw: WITHDRAWN, land: WITHDRAWN, feed: WITHDRAWN, merge: WITHDRAWN },
    again: { started: [TAB_ON_TURN], offers: all },
  })
})

// The reloaded mod is the hand-made host's: it has only what the first load
// kept with the transcript, and no launch variables. A compaction leaves the
// same kept values.
test('a session docket opened a tab for still has the land tool and its sentence after a reload of the mod', async ($, on) => {
  const { writes } = await launched($, on, { env: launchEnv({ DOCKET_TAB: 'dk-b59ae005' }) })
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

// The started post: a session in a tab docket opened tells docket, at its
// start, which tab it is.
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

    const { clock } = await session($, on, { seen, env, base })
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

  const { clock } = await session($, on, { seen, fetching: silent(1), env: { DOCKET_TAB: TAB } })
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

    const { prompts, clock } = await session($, on, { seen, fetching, env: launchEnv({ DOCKET_TAB: TAB }) })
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
    const { clock } = await session($, on, {
      seen,
      fetching,
      held: kept,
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

  const { clock } = await session($, on, { fetching, env: { DOCKET_TAB: TAB } })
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
  const { prompts, variables, complete } = await launched($, on, { env: tabEnv(), seen })

  await complete()

  expect({ variables, started: prompts, posted: butStatePosts(seen) }).toEqual({
    variables: INHERITED,
    started: FIRST_TURNS,
    posted: attemptsOfOne([tabPost], seen),
  })
})

test('a start of a session already marked started, with the launch variables set again, unsets them and starts nothing', async ($, on) => {
  const { prompts, clock, variables, complete } = await launched($, on, { env: tabEnv() })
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
    const { prompts, complete } = await launched($, on, { env: tabEnv(), seen, setting })

    await complete()

    expect({ asked: asked.map(one => `${one.name}=${one.value}`).sort(), started: prompts, posted: butStatePosts(seen) }).toEqual({
      asked: LAUNCH_NAMES.map(name => `${name}=undefined`),
      started: FIRST_TURNS,
      posted: attemptsOfOne([tabPost], seen),
    })
  })
}
