import type { EngineInterface, PromptSubmitInput, Register, SessionState } from 'claude-code'

// The adapter between a session and the docket server: the ask tool posts
// the asks there and returns at once; a timer claims what the owner sent, and
// submits a batch of answers as one prompt or starts a message as if the owner
// had typed it. A claim also takes the name the owner gave the session on the
// page, which is run through /rename, and names the last rename run; why Claude
// refused one is read off the rows /rename prints. It also tells the docket what
// the session is doing, so the page can flag one that waits. While docket is on
// it refuses permission prompts, and it tells of a wait for one only once that
// has lasted.

const TOOL = 'mcp__docket__ask'
const WITHDRAW = 'mcp__docket__withdraw'
const LAND = 'mcp__docket__land'
const FEED = 'mcp__docket__feed'
const MERGE = 'mcp__docket__merge'
// How often answers and messages are claimed and an unanswered state or off post
// is sent again. Docket holds its reminder longer than this after its start:
// reminderGrace in internal/session/landing.
const POLL_MS = 3000
const RETRIES = 3
const RETRY_WAIT_SECONDS = 5
const POST_TIMEOUT_MS = 5000
// The docket answers a started or land post only once it is done with the tab,
// which it limits to 8 seconds.
const TAB_TIMEOUT_MS = 10000
// The docket answers a merge post only once it has asked git about the branch:
// up to five times, each limited to 5 seconds and 1 more for its output.
const MERGE_TIMEOUT_MS = 35000
// The engine gives session.end 1.5 seconds.
const END_TIMEOUT_MS = 1000
// How long a wait for a permission prompt is held before docket is told: a
// refused one ends well within it.
const PROMPT_HOLD_MS = 2000
const REFUSAL =
  'Permission prompts are refused while docket is on. Do not retry this call as it is. Do the step another way that needs no permission, or leave it out and say so in your answer.'
// Their permission requests are questions to the owner, so they are passed on.
const QUESTION_TOOLS = new Set(['AskUserQuestion', 'EnterPlanMode', 'ExitPlanMode'])
const DEFAULT_URL = 'http://127.0.0.1:4747/'
const ON_PROMPT =
  'From now on, put every ask for me on the docket with the ask tool, one ask per decision, instead of asking in chat, and don\'t repeat an ask in chat once it\'s on the docket. With no task yet, wait for one. I will only see what\'s on the docket.'
// For a session in a tab docket opened, which alone lands itself.
const TAB_ON_PROMPT =
  'From now on, put every ask for me on the docket with the ask tool, one ask per decision, instead of asking in chat, and don\'t repeat an ask in chat once it\'s on the docket. With no task yet, wait for one. After the landing, put the calls I might want changed on the feed. Once done, call the land tool. I will only see what\'s on the docket.'
const IS_OFF = 'The docket is off in this session. /docket on to turn it on.'
const IS_ON = 'The docket is on in this session. /docket off to turn it off.'
const USAGE = 'Usage: /docket [on|off]'

const SWITCH = { plugin: 'docket', key: 'on' } as const
const LAST_MESSAGE = { plugin: 'docket', key: 'lastMessage' } as const
// The engine refuses to keep a value of about 99,900 characters of JSON or more.
const KEPT_MAX = 99_500
const LAST_PROMPT = { plugin: 'docket', key: 'lastPrompt' } as const
// The owner's last message is cut to this many Unicode code points, which is
// always short enough to keep.
const PROMPT_MAX = 10_000
// In $.state so that a plugin reload, which reloads the module, keeps them, and
// written to last with the transcript so that a resume brings them back.
const STARTED = { plugin: 'docket', key: 'started' } as const
const FIRST_PROMPT = { plugin: 'docket', key: 'firstPrompt' } as const
const OPENED_TAB = { plugin: 'docket', key: 'openedTab' } as const

const text = { type: 'string' } as const

const SPEC = {
  name: 'ask',
  description:
    'Puts asks to the owner on the docket page, where they answer in their own time. Only for a real ask: a decision that is theirs to make. Each decision is its own ask: several decisions at once, such as eight themes, are that many asks in one call, never one ask with parts. The owner cannot grant tool permissions from the docket; never ask for one there. One call per source of work, with every ask that source has now; several asks per call are fine. The call returns at once; the answers arrive later as one user message with one line per thread id: a picked option as its letter in that ask\'s options, a for the first, b for the second and so on, and a typed answer as the owner\'s words, in double quotes when it is one of those letters. Any answer closes its thread, a question back included: put your reply up as a new ask, with the decision that is still open. Carry on meanwhile with work that does not depend on them. source: where the asks come from (epic, story, agent). topic: the larger piece of work the source is part of, such as its epic, written the same in every call; leave it out when there is none. Put asks about different beads in one call each. briefing: a few lines on where the work stands, what waits on the answers and what carries on meanwhile, then one line per call you took that needs no answer but can be objected to. kind: the kind of work these asks come from: security (security findings or issues stemming from a security review), bug (things not working as expected), review (issues raised from a review) or story (things that have to do with story definition). Use one of these when it fits; otherwise a short tag of your own, such as dependency. Each ask has a question (one line), options (two to nine short labels, the first the one you suggest), a recommendation (the suggested choice in one line), a why (two or three lines on why the recommendation beats the others), and optionally up to eight details, each a title and a body, and optionally the option it explains, written exactly as listed in options. follows: the id of your earlier thread this one continues, when there is one.',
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
  isDeferred: false,
} as const

const WITHDRAW_SPEC = {
  name: 'withdraw',
  description:
    "Withdraws asks this session put on the docket that it no longer needs answered, such as asks made stale by a fix or a change of plan. cards: the thread ids, as the ask tool returned them. Only this session's threads that the owner has not yet sent can be withdrawn; a call withdraws all of them or none. The owner no longer sees them, and their answers never arrive.",
  inputSchema: {
    type: 'object',
    properties: { cards: { type: 'array', items: text, minItems: 1 } },
    required: ['cards'],
  },
  isDeferred: false,
} as const

const LAND_SPEC = {
  name: 'land',
  description:
    'Has docket type "land the plane" into this session, which cleans up and ends it. Call it without asking the owner as soon as you are done: a task was given and is finished, or its rest is for a fresh session; nothing you started still runs; what belongs on the owner\'s feed is there; no thread of yours is outstanding; the owner has said yes or no to landing and pushing all work of yours that is not on main (ask on the docket first; a yes to landing on main covers its push unless they said no); and their last message here was a task or docket answers, not a question or remark.',
  inputSchema: { type: 'object', properties: {} },
  isDeferred: false,
} as const

const FEED_SPEC = {
  name: 'feed',
  description:
    "Puts one entry on the owner's feed: only what they have not seen in an ask and might want changed, such as a call you took without them on what the work does, covers, keeps or loses, or a result that differs from what they agreed to. When you land, also what only they can do, such as a restart, in an entry of its own. Work that landed as agreed gets no entry, nor does a detail such as 20 px over 18 px. A call on how something looks, is placed or opens on the screen gets none either, however large: the feed shows no images. What they must answer is an ask. Call it once, after the landing. title: the choice or difference, in one line. text: for each, in a sentence or two: what you chose, over what, why, and what they will notice. Leave out commits, checks, reviews and cleanup.",
  inputSchema: {
    type: 'object',
    properties: { title: text, text },
    required: ['title', 'text'],
  },
  isDeferred: false,
} as const

const MERGE_SPEC = {
  name: 'merge',
  description:
    "Lands a finished branch on the project's main. Docket rebases it, runs script/test on it, moves main and pushes. Use it instead of merging to main yourself, once the owner's yes to landing the branch holds, its reviews are clean and its commits are final. Do not rebase it or run the full script/test for the landing first. The call returns at once; the outcome arrives as a message. branch: the branch's name.",
  inputSchema: { type: 'object', properties: { branch: text }, required: ['branch'] },
  isDeferred: false,
} as const

async function base($: EngineInterface): Promise<string> {
  const set = await $.env.get('DOCKET_URL')
  if (typeof set !== 'string' || set === '') return DEFAULT_URL

  return set.endsWith('/') ? set : `${set}/`
}

async function post(
  $: EngineInterface,
  path: string,
  body?: unknown,
  change?: string,
  timeoutMs = POST_TIMEOUT_MS,
): Promise<{ status: number; text: string }> {
  const res = await $.http.fetch(`${await base($)}${path}`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...(change !== undefined && { 'Docket-Change': change }) },
    body: body === undefined ? undefined : JSON.stringify(body),
    timeoutMs,
  })

  return { status: res.status, text: res.text }
}

// Posts until the docket answers, with any status, or the retries are spent, so
// a call made while the server restarts goes through. Every attempt carries the
// same change id, which lets the server apply it once. The waits run `sleep`:
// $.clock waits would count against the hook's own time. After a wait, a caller
// that now gives up gets the last failure and nothing more is sent.
async function postUntilAnswered(
  $: EngineInterface,
  path: string,
  body: unknown,
  change: string,
  timeoutMs = POST_TIMEOUT_MS,
  givesUp?: () => boolean,
): Promise<{ status: number; text: string }> {
  for (let retry = 0; retry < RETRIES; retry++) {
    try {
      return await post($, path, body, change, timeoutMs)
    } catch (err) {
      // No answer: the request failed or timed out.
      await $.process.run(['sleep', String(RETRY_WAIT_SECONDS)])
      if (givesUp?.()) throw err
    }
  }

  return post($, path, body, change, timeoutMs)
}

// How a tool's post waits for the docket, where that differs from a post given
// POST_TIMEOUT_MS and sent again until answered. One sent once has no change id.
type Posting = { timeoutMs?: number; isSentOnce?: boolean }

async function call(
  $: EngineInterface,
  path: string,
  body: unknown,
  { timeoutMs, isSentOnce }: Posting,
): Promise<{ status: number; body: any }> {
  const res = isSentOnce
    ? await post($, path, body, undefined, timeoutMs)
    : await postUntilAnswered($, path, body, crypto.randomUUID(), timeoutMs)

  return { status: res.status, body: res.text === '' ? undefined : JSON.parse(res.text) }
}

// A file named in an ask that the page cannot open, and why.
type Unopened = { path: string; why: string }

function unopenedNote(unopened: Unopened[] | undefined): string {
  if (unopened === undefined) return ''
  const files = unopened.map(({ path, why }) => `${path} (${why})`).join('; ')

  return ` The owner cannot open these files: ${files}. If one should open, withdraw the ask and post it again with the file's full path.`
}

// Posts a tool's body to the docket and turns the reply into the tool's result:
// the docket's own error when it refuses, a start-it hint when it is down.
async function relay(
  $: EngineInterface,
  tool: string,
  path: string,
  body: () => Promise<unknown>,
  succeeded: (body: unknown) => string,
  posting: Posting = {},
): Promise<{ result: string } | { deny: string }> {
  try {
    const posted = await call($, path, await body(), posting)
    if (posted.status !== 200) {
      const message = posted.body?.error
      return { deny: typeof message === 'string' ? message : `The docket refused the call: ${posted.status}.` }
    }

    return { result: succeeded(posted.body) }
  } catch {
    return { deny: `docket is not running at ${await base($)}. Start it with \`docket\`, then call ${tool} again.` }
  }
}

let timer: { cancel: () => void } | undefined
let busy = false

// The name the owner gave the session on the page, under its change id.
type Rename = { kind: 'rename'; change: string; name: string }

// The change ids of the last rename claimed and of the last one run.
let claimedRename: string | undefined
let ranRename: string | undefined
// Ends when every claimed rename has run.
let renames: Promise<void> = Promise.resolve()
// The name the last command row ran /rename with, so that the next one is its
// output.
let namePrintedNext: string | undefined
// The runs still waiting for what /rename prints for their name, oldest first.
type Waiter = { name: string; hear: (printed: string) => void }
const waiting = new Set<Waiter>()

function couldNotRename(why: unknown, name: string): string {
  return `The docket could not rename this session (${why}). The name was: ${name}`
}

// A row escapes a closing tag in a name, so names are compared unescaped.
function unescapeTags(name: string): string {
  return name.replaceAll('&lt;', '<')
}

function nameRenamedBy(row: string): string | undefined {
  if (!row.includes('<command-name>/rename</command-name>')) return undefined
  const args = /<command-args>([\s\S]*)<\/command-args>/.exec(row)?.[1]
  return args === undefined ? undefined : unescapeTags(args)
}

function tellWaiter(name: string, printed: string) {
  const waiter = [...waiting].find(one => unescapeTags(one.name) === name)
  if (!waiter) return
  waiting.delete(waiter)
  waiter.hear(printed)
}

function readCommandRow(row: string) {
  const printed = /<local-command-stdout>([\s\S]*)<\/local-command-stdout>/.exec(row)?.[1]
  if (namePrintedNext !== undefined && printed !== undefined) tellWaiter(namePrintedNext, printed)
  namePrintedNext = nameRenamedBy(row)
}

// Runs one /rename, which waits until the session is idle. A refused one counts
// as run, so that docket stops giving it.
async function runRename($: EngineInterface, { change, name }: Rename) {
  let hear!: Waiter['hear']
  const printed = new Promise<string>(resolve => {
    hear = resolve
  })
  const waiter = { name, hear }
  waiting.add(waiter)
  try {
    const { context } = await $.command.run({ command: 'rename', args: name })
    // Claude gives only a taken rename a context. A refusal's rows can come
    // after the run, so they are not waited for.
    if (context?.length) waiting.delete(waiter)
    else void printed.then(why => $.ui.toast(couldNotRename(why, name)))
  } catch (err) {
    waiting.delete(waiter)
    void $.ui.toast(couldNotRename(err, name))
  }
  ranRename = change
}

// Queues a claimed rename behind the earlier ones, once however often docket
// gives it.
function queueRename($: EngineInterface, rename: Rename) {
  if (rename.change === claimedRename) return
  claimedRename = rename.change
  renames = renames.then(() => runRename($, rename))
}

async function poll($: EngineInterface) {
  if (busy) return
  busy = true
  let claimed: { status: number; text: string }
  try {
    const id = await $.session.id()
    const body = { on: await isOn($), renames: true, renamed: ranRename }
    claimed = await post($, `api/sessions/${encodeURIComponent(id)}/claim`, body)
  } catch {
    // The docket is down or restarting, or the session's id or switch could not
    // be read; the next tick tries again.
    busy = false
    return
  }
  let answers = claimed.text
  try {
    if (claimed.status !== 200) return
    const batch = JSON.parse(claimed.text) as { text: string; kind?: 'message' } | Rename
    // Not waited for: it can wait as long as a turn.
    if (batch.kind === 'rename') return queueRename($, batch)
    answers = batch.text
    // Awaited, so that the next batch is not claimed before this one has started.
    if (batch.kind !== 'message') await $.prompt.submit({ text: answers, asUser: true })
    else if (slashCommand(batch.text) === undefined) await startAsTyped($, batch.text, MESSAGE)
    // A slash command can run for as long as a turn, so it is not waited for.
    else void startAsTyped($, batch.text, MESSAGE).catch(err => $.ui.toast(notStarted(MESSAGE, err, batch.text)))
  } catch (err) {
    await $.ui.toast(`The docket's answers could not be submitted (${err}). They were: ${answers}`)
  } finally {
    busy = false
  }
}

function watch($: EngineInterface) {
  if (timer !== undefined) return
  timer = $.clock.every(POLL_MS, () => {
    void poll($)
    resend($)
    resendOffs($)
  })
}

async function isOn($: EngineInterface): Promise<boolean> {
  return (await $.state.get(SWITCH)).value === true
}

// Whether docket opened the tab this session is in.
async function isInDocketTab($: EngineInterface): Promise<boolean> {
  return (await $.state.get(OPENED_TAB)).value === true
}

let state: SessionState = { status: 'idle' }
// The wait for a permission prompt that is not yet part of `state`.
let heldWait: { cancel: () => void } | undefined
// The text behind a mark, for an answer too long to keep with the conversation.
let long: { session: string; mark: string; text: string } | undefined
let written: Promise<unknown> = Promise.resolve()
// The turns given to prompts so far, and the turn of the one last kept.
let givenTurns = 0
let keptTurn = 0
let reported: Promise<void> = Promise.resolve()
// The newest state the docket has not answered, kept to be sent again.
let unanswered: Awaited<ReturnType<typeof gather>>
// Counts the drops, so that a post queued before one is not kept after it.
let drops = 0
// The off posts the docket has not answered, by session. One is open while it
// waits on `reported` or for its answer.
type OffPost = { isOpen: boolean }
const unansweredOffs = new Map<string, OffPost>()
// The sessions that have ended in this process.
const endedSessions = new Set<string>()

// Keeps the answer with the transcript, so it follows the conversation through
// a clear, a resume or a rewind.
async function keep($: EngineInterface, answer: string) {
  if (JSON.stringify(answer).length <= KEPT_MAX) {
    await $.state.set(LAST_MESSAGE, answer, { lasts: 'transcript' })
    return
  }
  const session = await $.session.id()
  const mark = crypto.randomUUID()
  await $.state.set(LAST_MESSAGE, { long: mark }, { lasts: 'transcript' })
  long = { session, mark, text: answer }
}

// Later reports wait for this write and every earlier one.
function holdReportsFor(writing: Promise<unknown>) {
  // A refused write leaves the value as it was; the turn goes on.
  const write = writing.catch(() => {})
  written = Promise.all([written, write])

  return write
}

// Starts the write at once.
function remember($: EngineInterface, answer: string) {
  return holdReportsFor(keep($, answer))
}

function cutPrompt(prompt: string): string {
  const codePoints = Array.from(prompt)
  if (codePoints.length <= PROMPT_MAX) return prompt

  return `${codePoints.slice(0, PROMPT_MAX).join('')}…`
}

// Keeps the owner's message with the transcript, starting the write at once.
// Its turn is its place in the order the prompts were given: one given before a
// prompt already kept is left out.
function rememberPrompt($: EngineInterface, prompt: string, turn: number) {
  if (turn < keptTurn) return
  keptTurn = turn

  return holdReportsFor($.state.set(LAST_PROMPT, cutPrompt(prompt), { lasts: 'transcript' }))
}

// Whether a prompt's text holds words of its own. A picture sent with it stands
// in the text as a placeholder, such as "[Image #1]".
function hasWords(text: string, attachments: PromptSubmitInput['attachments']): boolean {
  if (!attachments?.length) return text !== ''

  return text.replace(/\[Image #\d+\]/g, '').trim() !== ''
}

// Whether a prompt is one the owner wrote to the session. Docket's own submits
// come from a plugin, so they are not. `entered` is the prompt's text as it
// entered the session, which a plugin hooked beneath may have rewritten.
function isOwnersMessage(e: PromptSubmitInput, entered: string): boolean {
  const isFromOwner = e.origin.kind === 'composer' || e.origin.kind === 'bridge'

  return isFromOwner && !e.isMeta && e.command?.name !== 'docket' && hasWords(entered, e.attachments)
}

// What a post says of the session, or nothing while the docket is off.
async function gather($: EngineInterface, current: SessionState) {
  // Read before any wait, so that a later turn's write does not replace it.
  const held = long
  const [isDocketOn, kept, prompt] = await Promise.all([
    isOn($),
    $.state.get(LAST_MESSAGE),
    $.state.get(LAST_PROMPT),
  ])
  if (!isDocketOn) return
  const id = await $.session.id()
  const project = await $.session.root()

  const lastMessage = messageOf(kept.value, held, id)

  return { id, body: { ...current, lastMessage, lastPrompt: prompt.value, project } }
}

function messageOf(kept: string | { long: string } | undefined, held: typeof long, session: string) {
  if (typeof kept !== 'object') return kept

  return held?.mark === kept.long && held.session === session ? held.text : undefined
}

// Queues a state, by default the session's current one, for the docket without
// making the caller wait for the post, one post after the other so they arrive
// in the order of the events. Resolves once what the post says has been read.
function report($: EngineInterface, current: SessionState = { status: state.status, waitingFor: state.waitingFor }) {
  // A failed lookup drops this state; a post that gets no answer is kept for
  // resend.
  const gathered = written.then(() => gather($, current)).catch(() => undefined)
  const queuedAt = drops
  reported = reported.then(async () => postState($, await gathered, queuedAt))

  return gathered
}

async function postState($: EngineInterface, gathered: Awaited<ReturnType<typeof gather>>, queuedAt: number) {
  // Even a state that could not be read replaces the older one.
  unanswered = undefined
  if (gathered === undefined) return
  try {
    await post($, `api/sessions/${encodeURIComponent(gathered.id)}/state`, gathered.body)
  } catch {
    if (queuedAt === drops) unanswered = gathered
  }
}

function dropHeldWait() {
  heldWait?.cancel()
  heldWait = undefined
}

function takeState($: EngineInterface, current: SessionState) {
  state = current
  report($)
}

// Takes the state at once, dropping any held wait, unless it is a wait for a
// permission prompt: that one is taken only if nothing drops it first.
function takeOrHoldState($: EngineInterface, current: SessionState) {
  if (current.waitingFor !== 'permission prompt') {
    dropHeldWait()
    takeState($, current)
    return
  }
  // A repeated wait does not start the hold again.
  heldWait ??= $.clock.after(PROMPT_HOLD_MS, () => {
    heldWait = undefined
    takeState($, current)
  })
}

function dropUnanswered() {
  drops += 1
  unanswered = undefined
}

// Queues the unanswered state again. A post clears `unanswered` once it has
// begun, so an open resend is not queued a second time. One waiting behind an
// open off post may be queued more than once; the extra ones send nothing once
// the docket has answered.
function resend($: EngineInterface) {
  if (unanswered === undefined) return
  const queuedAt = drops
  reported = reported.then(async () => {
    try {
      if (await isOn($)) await postState($, unanswered, queuedAt)
      else dropUnanswered()
    } catch {
      // The switch could not be read; the next tick tries again.
    }
  })
}

// Tells docket the docket was turned off, after the states already queued.
async function reportOff($: EngineInterface) {
  dropUnanswered()
  const session = await $.session.id()
  const off = { isOpen: true }
  unansweredOffs.set(session, off)
  reported = reported.then(() => postOff($, session, off))
}

// Queues each unanswered off post that is not open again. One dropped or
// replaced while it waits is not sent.
function resendOffs($: EngineInterface) {
  for (const [session, off] of unansweredOffs) {
    if (off.isOpen) continue
    off.isOpen = true
    reported = reported.then(async () => {
      if (unansweredOffs.get(session) === off) await postOff($, session, off)
    })
  }
}

async function postOff($: EngineInterface, session: string, off: OffPost) {
  try {
    await post($, `api/sessions/${encodeURIComponent(session)}/off`)
    if (unansweredOffs.get(session) === off) unansweredOffs.delete(session)
  } catch {
    // No answer: the next tick queues it again.
    off.isOpen = false
  }
}

// Tells docket the session ended, and returns whether it answered. Sent once:
// the end leaves no time to retry.
async function postEnded($: EngineInterface, session: string): Promise<boolean> {
  try {
    await post($, `api/sessions/${encodeURIComponent(session)}/ended`, undefined, undefined, END_TIMEOUT_MS)
    return true
  } catch {
    return false
  }
}

// Turns the docket on or off; turning it on submits the on prompt, deferred, and
// turning it off tells docket. Turning it on stops this session's off post from
// being sent again.
async function turnDocket($: EngineInterface, on: boolean) {
  await $.state.set(SWITCH, on, { lasts: 'transcript' })
  await $.ui.invalidate('tool.offer')
  if (on) {
    if (unansweredOffs.size > 0) unansweredOffs.delete(await $.session.id())
    const prompt = (await isInDocketTab($)) ? TAB_ON_PROMPT : ON_PROMPT
    $.clock.after(0, () => void $.prompt.submit({ text: prompt, asUser: true }))
  } else {
    dropHeldWait()
    await reportOff($)
  }
}

type Launch = { startOn: string | undefined; firstPrompt: string | undefined; tab: string | undefined }

// Reads what docket launched this process with, then unsets it, so that a
// claude started inside this session does not inherit it. An unset that is
// refused leaves its variable set and does not stop the start.
async function takeLaunch($: EngineInterface): Promise<Launch> {
  const launch = {
    startOn: await $.env.get('DOCKET_START_ON'),
    firstPrompt: await $.env.get('DOCKET_FIRST_PROMPT'),
    tab: await $.env.get('DOCKET_TAB'),
  }
  await $.env.set('DOCKET_START_ON', undefined).catch(() => {})
  await $.env.set('DOCKET_FIRST_PROMPT', undefined).catch(() => {})
  await $.env.set('DOCKET_TAB', undefined).catch(() => {})

  return launch
}

// Keeps that docket opened the tab of a session started before openedTab was
// kept: it has a kept first prompt, even an emptied one, which only a docket
// launch keeps.
async function keepEarlierTab($: EngineInterface) {
  if ((await $.state.get(FIRST_PROMPT)).value === undefined) return
  await $.state.set(OPENED_TAB, true, { lasts: 'transcript' })
}

// On the session's first start, keeps whether docket opened its tab, and turns
// the docket on in a session launched with DOCKET_START_ON=1, keeping its first
// prompt for when that turn ends. It does
// not run /docket on: the mod's own command.run hook does not hear a deferred
// call, and a direct one is documented to reject during session.start.
async function startOn($: EngineInterface, launch: Launch) {
  if ((await $.state.get(STARTED)).value === true) return keepEarlierTab($)
  await $.state.set(STARTED, true, { lasts: 'transcript' })
  if (launch.tab) await $.state.set(OPENED_TAB, true, { lasts: 'transcript' })
  if (launch.startOn !== '1') return
  await $.state.set(FIRST_PROMPT, launch.firstPrompt ?? '', { lasts: 'transcript' })
  await turnDocket($, true)
}

// Tells docket which of the tabs it opened this session is in; a session in
// any other tab posts nothing.
async function postStartedTab($: EngineInterface, tab: string | undefined) {
  if (!tab) return
  try {
    const id = await $.session.id()
    const path = `api/sessions/${encodeURIComponent(id)}/started`
    // An ended session is no longer in the tab, so it is not sent again.
    await postUntilAnswered($, path, { tab }, crypto.randomUUID(), TAB_TIMEOUT_MS, () => endedSessions.has(id))
  } catch {
    // The docket did not answer before the retries were spent or the session
    // ended.
  }
}

// The command name and arguments of a prompt that, after any leading
// whitespace, begins with a slash directly followed by a name.
function slashCommand(prompt: string): { command: string; args: string } | undefined {
  const slash = /^\/(\S+)\s*(.*)$/s.exec(prompt.trimStart())

  return slash === null ? undefined : { command: slash[1]!, args: slash[2]! }
}

// What a prompt the mod starts for the owner is: its name in a toast, the
// lead-in it goes in after when it cannot run as a command, and whether the
// owner is told of a dropped submit.
type Typed = { name: string; leadIn: string; tellsDrop: boolean }

const FIRST: Typed = { name: 'first prompt', leadIn: 'First prompt: ', tellsDrop: false }
const MESSAGE: Typed = { name: 'message', leadIn: 'Message: ', tellsDrop: true }

/**
 * The words to submit for a prompt whose command.run was rejected with
 * failure: the prompt after leadIn when the host says there is no such
 * command, else undefined, as the command may exist.
 */
export function leadInFor(prompt: string, failure: unknown, leadIn = FIRST.leadIn): string | undefined {
  const name = slashCommand(prompt)?.command
  if (name === undefined) return undefined
  if (!String(failure).includes(`$.command.run: no command named /${name}`)) return undefined

  return `${leadIn}${prompt}`
}

// Runs a slash command, or submits anything else as the owner's words. Leading
// whitespace is ignored in telling which. A prompt that begins with a slash but
// names no command goes in whole after leadIn. Resolves false when the submit
// was dropped.
async function runOrSubmit($: EngineInterface, prompt: string, leadIn: string): Promise<boolean> {
  const submit = async (words: string) => (await $.prompt.submit({ text: words, asUser: true }))?.drop === undefined
  if (!prompt.trimStart().startsWith('/')) return submit(prompt)
  const slash = slashCommand(prompt)
  if (slash === undefined) return submit(`${leadIn}${prompt}`)
  try {
    await $.command.run(slash)
  } catch (err) {
    const words = leadInFor(prompt, err, leadIn)
    if (words === undefined) throw err

    return submit(words)
  }

  return true
}

function notStarted(typed: Typed, why: unknown, prompt: string): string {
  return `The docket could not start the ${typed.name} (${why}). It was: ${prompt}`
}

// Starts a prompt as if the owner typed it and keeps it as their last one, unless
// one given after it is kept already, and tells them when it could not be
// started; of a dropped submit only when typed says so.
async function startAsTyped($: EngineInterface, prompt: string, typed: Typed) {
  const turn = ++givenTurns
  let hasStarted: boolean
  try {
    hasStarted = await runOrSubmit($, prompt, typed.leadIn)
  } catch (err) {
    await $.ui.toast(notStarted(typed, err, prompt))
    return
  }
  if (!hasStarted) {
    if (typed.tellsDrop) await $.ui.toast(notStarted(typed, 'the submit was dropped', prompt))
    return
  }
  // Submitted by this mod, so the prompt.submit hook does not count it.
  const write = rememberPrompt($, prompt, turn)
  report($)
  await write
}

// Starts the kept first prompt, once. Deferred for the same reason as above:
// the turn waits on its turn.complete hooks.
async function startFirstPrompt($: EngineInterface) {
  const { value: prompt } = await $.state.get(FIRST_PROMPT)
  if (prompt === undefined || prompt === '') return
  await $.state.set(FIRST_PROMPT, '', { lasts: 'transcript' })
  $.clock.after(0, () => void startAsTyped($, prompt, FIRST))
}

export const register: Register = on => {
  on('session.start', async ($, e, next) => {
    await $.tool.register(SPEC)
    await $.tool.register(WITHDRAW_SPEC)
    await $.tool.register(LAND_SPEC)
    await $.tool.register(FEED_SPEC)
    await $.tool.register(MERGE_SPEC)
    watch($)
    await $.command.register({
      name: 'docket',
      description: 'Put the session\'s asks on the docket',
      argumentHint: '[on|off]',
    })
    const launch = await takeLaunch($)
    await startOn($, launch)
    // Deferred: the reply can take as long as the tab's start.
    $.clock.after(0, () => void postStartedTab($, launch.tab))

    return next(e)
  })

  on('session.state', async ($, e, next) => {
    takeOrHoldState($, e)

    return next(e)
  })

  on('classic.PermissionRequest', async ($, e, next) => {
    if (QUESTION_TOOLS.has(e.tool_name) || !(await isOn($))) return next(e)

    return { decision: { behavior: 'deny', message: REFUSAL } }
  })

  on('prompt.submit', async ($, e, next) => {
    const turn = ++givenTurns
    const result = await next(e)
    if (!('drop' in result) && isOwnersMessage(e, result.text)) {
      const write = rememberPrompt($, result.text, turn)
      report($)
      await write
    }

    return result
  })

  on('session.append', { door: 'command' }, async ($, e, next) => {
    readCommandRow(e.message.content.map(block => (block.type === 'text' ? block.text : '')).join(''))

    return next(e)
  })

  on('turn.complete', async ($, e, next) => {
    // A turn with an agentId is a subagent's.
    if (e.agentId === undefined) {
      const write = e.answer === '' ? undefined : remember($, e.answer)
      report($)
      try {
        await startFirstPrompt($)
      } finally {
        // The engine adds a kept value to the transcript once per turn, so the
        // write has to land before the turn ends, even a turn whose first
        // prompt could not be started.
        await write
      }
    }

    return next(e)
  })

  on('session.end', async ($, e, next) => {
    // An unloaded mod leaves the session running.
    if (e.reason === 'unload') return next(e)
    endedSessions.add(e.sessionId)
    dropHeldWait()
    // A swapped conversation gets no more events under its id, so it is told
    // idle now, read before the swap changes the id and what is kept.
    const isSwap = e.reason === 'clear' || e.reason === 'resume'
    const toldIdle = isSwap ? report($, { status: 'idle' }) : undefined
    // No state of the ended conversation is sent again, that idle one included.
    dropUnanswered()
    await toldIdle
    if (await isOn($)) {
      if (isSwap) {
        // Queued behind the states, which would undo the end if they arrived
        // after it. Not awaited: the process goes on.
        reported = reported.then(async () => {
          // The process keeps running, so an off post, sent from the next tick,
          // can stand in for an ended post that got no answer.
          if (!(await postEnded($, e.sessionId))) unansweredOffs.set(e.sessionId, { isOpen: false })
        })
      } else {
        // Not queued, as waiting for the states would eat into the 1.5 s the
        // engine gives session.end, so one still in flight can arrive after the end.
        await postEnded($, e.sessionId)
      }
    }

    return next(e)
  })

  for (const tool of [TOOL, WITHDRAW, FEED, MERGE]) {
    on('tool.offer', { tool }, async $ => ({ isOffered: await isOn($), breakPromptCache: true }))
  }
  on('tool.offer', { tool: LAND }, async $ => ({
    isOffered: (await isOn($)) && (await isInDocketTab($)),
    breakPromptCache: true,
  }))

  on('command.run', { command: 'docket' }, async ($, e) => {
    const was = await isOn($)
    const arg = (e.args ?? '').trim()
    if (arg !== '' && arg !== 'on' && arg !== 'off') return { text: USAGE }
    const now = arg === '' ? was : arg === 'on'
    if (now !== was) {
      await turnDocket($, now)
    }

    return { text: now ? IS_ON : IS_OFF }
  })

  on('tool.call', { tool: TOOL }, async ($, e) => {
    const input = e as unknown as { source?: unknown; topic?: unknown; briefing?: unknown; kind?: unknown; asks?: unknown }

    return relay(
      $,
      'ask',
      'api/asks',
      async () => ({
        session: await $.session.id(),
        project: await $.session.root(),
        source: input.source,
        topic: input.topic,
        briefing: input.briefing,
        kind: input.kind,
        asks: input.asks,
      }),
      body => {
        const { ids, unopened } = body as { ids: string[]; unopened?: Unopened[] }
        watch($)

        return `Queued ${ids.join(', ')}. Answers arrive as one message.${unopenedNote(unopened)}`
      },
    )
  })

  on('tool.call', { tool: WITHDRAW }, async ($, e) => {
    const { cards } = e as unknown as { cards: string[] }

    return relay(
      $,
      'withdraw',
      `api/sessions/${encodeURIComponent(await $.session.id())}/withdraw`,
      async () => ({ cards }),
      () => `Withdrew ${cards.join(', ')}. The owner no longer sees them, and their answers never arrive.`,
    )
  })

  on('tool.call', { tool: FEED }, async ($, e) => {
    const input = e as unknown as { title?: unknown; text?: unknown }

    return relay(
      $,
      'feed',
      'api/feed',
      async () => ({
        session: await $.session.id(),
        project: await $.session.root(),
        title: input.title,
        text: input.text,
      }),
      () => "On the owner's feed.",
    )
  })

  on('tool.call', { tool: LAND }, async $ =>
    relay(
      $,
      'land',
      `api/sessions/${encodeURIComponent(await $.session.id())}/land`,
      async () => ({}),
      () => 'Docket will send you "land the plane" next.',
      // Never sent again: after a lost answer, a second land could have the
      // docket type its message twice.
      { timeoutMs: TAB_TIMEOUT_MS, isSentOnce: true },
    ),
  )

  on('tool.call', { tool: MERGE }, async ($, e) => {
    const { branch } = e as unknown as { branch?: unknown }

    return relay(
      $,
      'merge',
      `api/sessions/${encodeURIComponent(await $.session.id())}/merge`,
      async () => ({ dir: await $.session.root(), branch }),
      () => 'Queued. The outcome arrives as a message.',
      { timeoutMs: MERGE_TIMEOUT_MS },
    )
  })
}
