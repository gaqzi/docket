import type { EventResult, PromptSubmitInput, SessionState } from 'claude-code'
import { mock, test } from 'claude-code/testing'
import * as rules from './register'

// Sociable: the mod loaded by the engine's own host, with the docket
// answered by a fake at the http.fetch boundary. The fake keeps only what
// the mod's polling depends on (a batch waits until claimed, a poll can
// fail first); the docket's own rules are pinned by its Go tests. An
// unrouted request fails, so every call the mod makes is one the test set up.
// The commands the mod runs, its waits between retries, are faked to end on a
// later turn of the event loop and recorded among the requests as they end, so
// a request sent before its wait is over shows out of order.

export const TOOL = 'mcp__docket__ask' as const
export const WITHDRAW = 'mcp__docket__withdraw' as const
export const LAND = 'mcp__docket__land' as const
export const FEED = 'mcp__docket__feed' as const
export const MERGE = 'mcp__docket__merge' as const
export const BASE = 'http://127.0.0.1:4747/'
export const POLL_MS = 3000
export const ANSWERS = 'c1: 8080\n'

export const ASK = {
  question: 'Which port?',
  options: ['8080', '9090'],
  recommendation: 'Use 8080',
  why: 'It is the port the other services already expect.',
  details: [{ title: 'Ports in use', body: '8080 is free on the dev box.' }],
}

export const call = (overrides: Record<string, unknown> = {}) => ({
  tool: TOOL,
  source: 'story-1',
  briefing: 'The server config waits; the docs carry on.',
  kind: 'security',
  asks: [ASK],
  ...overrides,
})

// A request to the docket, with its Docket-Change header and timeout, or a
// command run.
export type Request = {
  method: string
  url: string
  body: unknown
  change: string | undefined
  timeoutMs: number | undefined
}

export const SLEPT: Request = { method: 'RUN', url: 'sleep 5', body: undefined, change: undefined, timeoutMs: undefined }

// The ids the docket accepts: changePattern in internal/request/read.go.
export const CHANGE = /^[A-Za-z0-9:-]{1,80}$/

// A claim's reply: the answers the owner sent, or a message they wrote to the
// session, which alone has a kind.
export type Batch = { batch: string; text: string; kind?: 'message' }

// Or the name the owner gave the session on the page.
export type Rename = { kind: 'rename'; change: string; name: string }

// What the fake docket holds: a batch until s1 claims it, and the failing
// replies to give the next claims first (a thrown error, or a status).
export type Docket = { batch?: Batch | Rename; failures: Array<'throw' | number>; ids: string[] }

export const docket = (overrides: Partial<Docket> = {}): Docket => ({ failures: [], ids: ['c1'], ...overrides })

export const reply = (status: number, body?: unknown) => ({
  value: {
    status,
    ok: status < 300,
    headers: {},
    text: body === undefined ? '' : JSON.stringify(body),
  },
})

// What an env.set answers: made, held by the engine (which resolves), or
// refused by a hook (which rejects the caller).
export type SetReply = { value: { deny?: string } } | { deny: string }

type Reply = ReturnType<typeof reply>

// What answers a request, by its method and its path under the base.
type Routes = Record<string, (body: unknown) => Reply>

type ServeOptions = {
  state?: Docket
  // Takes each request and command run.
  seen?: Request[]
  env?: Record<string, string>
  base?: string
  // Answers a request in place of its route, unless it gives undefined.
  fetching?: (url: string, timeoutMs?: number) => Reply | Promise<Reply> | undefined
  lookingUp?: () => Promise<void> | void
  sessionId?: () => string
  setting?: (name: string, value: string | undefined) => SetReply | undefined
  sleeping?: () => Promise<void> | void
  // Laid over the default routes.
  routes?: Routes
}

// Answers the mod's requests as the docket would, recording each. Returns the
// process's environment, which the mod's env.set changes unless `setting`
// answers in its place.
export function serve(on: Hooked, options: ServeOptions = {}) {
  const {
    state = docket(),
    seen = [],
    env = {},
    base = BASE,
    fetching = () => undefined,
    lookingUp = () => undefined,
    sessionId = () => 's1',
    setting = () => undefined,
    sleeping = () => undefined,
    routes = {},
  } = options
  const variables = { ...env }
  const ok = () => reply(200, {})
  // Only what a started session may post by itself, or several test files call.
  const table: Routes = {
    'POST api/sessions/s1/state': ok,
    'POST api/sessions/s2/state': ok,
    'POST api/asks': () => reply(200, { ids: state.ids, url: base }),
    'POST api/sessions/s1/started': ok,
    'POST api/sessions/s1/ended': ok,
    'POST api/sessions/s1/off': ok,
    'POST api/sessions/s2/off': ok,
    'POST api/sessions/s2/claim': () => reply(204),
    'POST api/sessions/s1/claim': () => {
      const failure = state.failures.shift()
      if (failure === 'throw') throw new Error('connection refused')
      if (failure !== undefined) return reply(failure, { error: 'broken' })
      const batch = state.batch
      state.batch = undefined
      return batch === undefined ? reply(204) : reply(200, batch)
    },
    ...routes,
  }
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
    const route = table[`${method} ${e.url.slice(base.length)}`]
    if (route !== undefined) return route(body)
    throw new Error(`unrouted ${method} ${e.url}`)
  })

  return variables
}

// What the mod starts in the session: a prompt it submits, or a slash
// command it runs.
export type Started = { text: string; asUser: unknown } | { command: string; args: string }

// A prompt with this text is refused entry beneath the mod.
export const DROPPED = 'Deploy it now'

// Submitting this one fails: the hook beneath throws, so the host skips it and
// the mod's call rejects. Of several lines, and longer than a kept message.
export const REJECTED = `Run it all\n${'a'.repeat(10_001)}`

// A plugin hooked beneath the mod rewrites these prompts on their way in.
export const TOKEN_PROMPT = 'Log in with tok-4f9a'
export const MASKED_PROMPT = 'Log in with [masked]'
export const BARE_TOKEN = 'tok-4f9a'
export const PICTURE_AND_TOKEN = '[Image #1] tok-4f9a'
const REWRITTEN = new Map([
  [TOKEN_PROMPT, MASKED_PROMPT],
  [BARE_TOKEN, ''],
  [PICTURE_AND_TOKEN, '[Image #1] '],
])

type PromptingOptions = {
  prompts?: Started[]
  holding?: (text: string) => Promise<void> | void
}

// Records each prompt that enters the session, as it entered. It enters once
// `holding` has let it.
export function prompting(on: Hooked, options: PromptingOptions = {}) {
  const { prompts = [], holding = () => undefined } = options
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

export const answer = (one: { deny: string } | { result: unknown }) =>
  'deny' in one ? one.deny : one.result

export const ON_PROMPT =
  'From now on, put every ask for me on the docket with the ask tool, one ask per decision, instead of asking in chat, and don\'t repeat an ask in chat once it\'s on the docket. With no task yet, wait for one. I will only see what\'s on the docket.'
export const IS_OFF = 'The docket is off in this session. /docket on to turn it on.'
export const IS_ON = 'The docket is on in this session. /docket off to turn it off.'
export const USAGE = 'Usage: /docket [on|off]'

export type Hooked = Parameters<Parameters<typeof test>[1]>[1]
export type Mod = Parameters<Parameters<typeof test>[1]>[0]

// The engine's side of one conversation: its session id, and the values it keeps
// for the mod's last message (`kept`) and the owner's (`keptPrompt`). The engine
// restores, rewinds or drops those; the test's own host never does, so a test
// that needs it sets them itself.
// A write lands once `landing` resolves. `isOn`, when set, is the switch the
// engine holds in place of the one the mod wrote.
export type Conversation = { id: string; kept: unknown; keptPrompt?: unknown; isOn?: boolean; landing: Promise<void> }

export const conversation = (overrides: Partial<Conversation> = {}): Conversation => ({
  id: 's1',
  kept: undefined,
  landing: Promise.resolve(),
  ...overrides,
})

type SessionOptions = Omit<ServeOptions, 'sessionId'> & {
  // The conversation the engine holds, whose id is the session's.
  held?: Conversation
  // Takes each prompt that enters and each command run.
  log?: Started[]
  holding?: PromptingOptions['holding']
  // Answers a read of docket's switch in the engine's place, unless it gives
  // undefined; a deny fails the read.
  readingSwitch?: () => { deny: string } | undefined
}

// A session with the mod loaded, started, and the docket answering claims.
export async function session($: Mod, on: Hooked, options: SessionOptions = {}) {
  const { held, log, holding, readingSwitch = () => undefined, ...served } = options
  const prompts = prompting(on, { prompts: log, holding })
  const variables = serve(on, { ...served, sessionId: held && (() => held.id) })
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
    const forced = `${e.key}` === 'on' ? readingSwitch() : undefined
    if (forced !== undefined) return forced

    if (held?.isOn !== undefined && `${e.key}` === 'on') return { value: { value: held.isOn, version: 1 } }

    if (held !== undefined && `${e.key}` === 'lastPrompt') return { value: { value: held.keptPrompt, version: 1 } }

    return held === undefined || `${e.key}` !== 'lastMessage' ? next(e) : { value: { value: held.kept, version: 1 } }
  })
  await $.session.start({ cwd: '/work/shop', surface: 'terminal', isInteractive: true })

  return { prompts, clock, invalidated, writes, variables }
}

export const offered = ($: Mod) =>
  $.tool.offer({ tool: TOOL, provider: { plugin: 'engine', tier: 'core' }, for: 'list' })

export const OFFERED = { isOffered: true, breakPromptCache: true }
export const WITHDRAWN = { isOffered: false, breakPromptCache: true }
export const TOOL_OFFER = { event: 'tool.offer' }

export const run = async ($: Mod, args?: string) => (await $.command.run({ command: 'docket', args })).text

// Records each toast the mod shows the person: how a poll failure past the
// claim is reported, since a timer has no caller to throw to.
export function toasting(on: Hooked) {
  const toasts: string[] = []
  on('ui.toast', (_, e) => {
    toasts.push(e.text)

    return { value: undefined }
  })

  return toasts
}

const offerOf = ($: Mod, tool: typeof WITHDRAW | typeof LAND | typeof FEED | typeof MERGE) =>
  $.tool.offer({ tool, provider: { plugin: 'engine', tier: 'core' }, for: 'list' })

export const allOffers = async ($: Mod) => ({
  ask: await offered($),
  withdraw: await offerOf($, WITHDRAW),
  land: await offerOf($, LAND),
  feed: await offerOf($, FEED),
  merge: await offerOf($, MERGE),
})

export const stateIs = (input: SessionState) => ({ event: 'session.state' as const, input })

export const turnEnds = (answer: string, agentId?: string) => ({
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
export const typed = (text: string, over: Partial<PromptSubmitInput> = {}) => ({
  event: 'prompt.submit' as const,
  input: { text, origin: { kind: 'composer' as const }, ...over },
})

export type Happening = ReturnType<typeof stateIs> | ReturnType<typeof turnEnds> | ReturnType<typeof typed>

export const send = ($: Mod, one: Happening) => {
  if (one.event === 'prompt.submit') return $.prompt.submit(one.input)

  return one.event === 'session.state' ? $.session.state(one.input) : $.turn.complete(one.input)
}

// Stands in for the engine's own end of the two events, recording what the mod
// passed on to it.
export function engine(on: Hooked) {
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

export const statePost = (body: Record<string, unknown>, id = 's1') => ({
  method: 'POST',
  url: `${BASE}api/sessions/${id}/state`,
  body: { ...body, project: '/work/shop' },
})

export const sent = (seen: Request[]) => seen.map(({ method, url, body }) => ({ method, url, body }))

// The requests of one kind: a tick of the clock also makes claims.
export const statesOf = (seen: Request[]) => sent(seen.filter(one => one.url.endsWith('/state')))

// Resolves once the docket has had that many requests, or after a second.
export async function received(seen: unknown[], count: number) {
  for (let waits = 0; waits < 100 && seen.length < count; waits++) {
    await new Promise(waited => setTimeout(waited, 10))
  }
}

// A docket that answers nothing, claims included, while it is down.
export const outage = () => {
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
export const held = () => {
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

export const elapsed = () => new Promise(passed => setTimeout(passed, 50))

export const FIRST_PROMPT = '/workflow:majordomo fix the flaky test'

export const launchEnv = (overrides: Record<string, string> = {}): Record<string, string> => ({
  DOCKET_START_ON: '1',
  DOCKET_FIRST_PROMPT: FIRST_PROMPT,
  ...overrides,
})

export const turnEnd = { answer: 'Waiting for a task.', durationMs: 1000, isAborted: false, turnId: 't1', reason: 'answer' } as const

// A session started with this environment, its start settled. Beneath the
// mod, only workflow:majordomo runs. For any other name the host skips the
// throwing hook, so the mod's call rejects with "no implementation for
// command.run": a failure that is not the host saying there is no such command.
export async function launched($: Mod, on: Hooked, options: Omit<SessionOptions, 'log'> = {}) {
  const { env = launchEnv() } = options
  const log: Started[] = []
  on('command.run', (_, e) => {
    if (e.command !== 'workflow:majordomo') throw new Error(`unknown command ${e.command}`)
    log.push({ command: e.command, args: e.args })

    return { text: '' }
  })
  on('turn.complete', (_, e) => ({ text: e.answer }))
  const started = await session($, on, { ...options, env, log })
  await started.clock.settle()
  const complete = async (end: Parameters<Mod['turn']['complete']>[0] = turnEnd) => {
    await $.turn.complete(end)
    await started.clock.settle()
  }

  return { ...started, complete }
}

export const bothOffered = async ($: Mod) => ({
  ask: await offered($),
  withdraw: await offerOf($, WITHDRAW),
})

export const noCommand = (name: string) => new Error(`$.command.run: no command named /${name}`)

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

export function handMadeHost(firstPrompt: string, state: Record<string, unknown> = {}, holding: Holding = {}) {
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

// A restart: the docket gives no answer to the first requests, then is back.
// A request that passes its timeout rejects, as a refused connection does.
export const silent = (failures: number) => () => {
  if (failures-- > 0) throw new Error('connection refused')

  return undefined
}

export const MESSAGE = "I'll run the migration now."

export const BUSY = stateIs({ status: 'busy' })

export const WAITING = stateIs({ status: 'waiting', waitingFor: 'input needed' })

export const idle = (lastMessage: string) => statePost({ status: 'idle', lastMessage })

export const waiting = { status: 'waiting', waitingFor: 'input needed' }

// The owner's last message: what they last wrote to the session, posted as
// lastPrompt beside the last message.
export const PROMPT = 'Make the headings smaller'

export const NEXT_PROMPT = 'Now the footer'

// Stands in for the engine's end of `session.end`: the session id and what is
// held with the conversation change once the mod has passed the event on.
// Records what the mod passed on to it.
export function ending(on: Hooked, held: Conversation, bound: Partial<Conversation>) {
  const passed: unknown[] = []
  on('session.end', (_, e) => {
    passed.push(e)
    const { sessionId } = e
    Object.assign(held, bound)

    return { sessionId }
  })

  return passed
}

export const endOf = (reason: 'resume' | 'clear' | 'prompt_input_exit' | 'logout' | 'other' | 'unload') => ({
  reason,
  sessionId: 's1',
  resume: { id: 's1' },
})

export const lastPrompts = (writes: unknown[]) =>
  (writes as Array<{ key: string; value: unknown }>).filter(one => one.key === 'lastPrompt').map(one => one.value)

export const nextBatches: Array<{ what: string; batch: Batch }> = [
  { what: 'a second message', batch: { batch: 'b2', text: 'and the docs', kind: 'message' } },
  { what: "the owner's answers", batch: { batch: 'b2', text: ANSWERS } },
]
