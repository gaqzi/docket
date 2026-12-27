import { expect, mock, test } from 'claude-code/testing'
import {
  BASE,
  docket,
  engine,
  handMadeHost,
  lastPrompts,
  nextBatches,
  POLL_MS,
  run,
  session,
  toasting,
  type Docket,
  type Hooked,
  type Mod,
  type Rename,
  type Request,
  type Started,
} from './harness'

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
    const { prompts, clock, writes } = await session($, on, { state: docket({ batch: renameTo('r1', name) }), seen })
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
  const { prompts, clock, writes } = await session($, on, { state })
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
    const { clock } = await session($, on, { state, seen })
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
    const { clock } = await session($, on, { state, seen })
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
    const { prompts, clock } = await session($, on, { state })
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
    const { clock } = await session($, on, { state, seen })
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
    const { clock } = await session($, on, { state })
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
