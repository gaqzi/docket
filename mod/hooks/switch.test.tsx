import { expect, test } from 'claude-code/testing'
import {
  allOffers,
  ANSWERS,
  BASE,
  call,
  docket,
  IS_OFF,
  IS_ON,
  offered,
  OFFERED,
  ON_PROMPT,
  POLL_MS,
  run,
  session,
  TOOL_OFFER,
  USAGE,
  WITHDRAWN,
  type Request,
} from './harness'

// The switch: off in a new session, turned by /docket, held for the session.

test('a new session does not offer the ask tool', async ($, on) => {
  await session($, on)

  expect(await offered($)).toEqual(WITHDRAWN)
})

test('turning the docket on offers the tool and submits the prompt as the user', async ($, on) => {
  const seen: Request[] = []
  const { prompts, clock, invalidated, writes } = await session($, on, { seen })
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

test('in a session started by hand, the withdraw, feed and merge tools are offered exactly when the ask tool is, and the land tool never', async ($, on) => {
  const { clock } = await session($, on)
  const off = await allOffers($)
  await run($, 'on')
  await clock.settle()
  const turnedOn = await allOffers($)
  await run($, 'off')
  await clock.settle()
  const turnedOff = await allOffers($)

  expect({ off, turnedOn, turnedOff }).toEqual({
    off: { ask: WITHDRAWN, withdraw: WITHDRAWN, land: WITHDRAWN, feed: WITHDRAWN, merge: WITHDRAWN },
    turnedOn: { ask: OFFERED, withdraw: OFFERED, land: WITHDRAWN, feed: OFFERED, merge: OFFERED },
    turnedOff: { ask: WITHDRAWN, withdraw: WITHDRAWN, land: WITHDRAWN, feed: WITHDRAWN, merge: WITHDRAWN },
  })
})

test('with the docket off, a claim still delivers the batch as one prompt', async ($, on) => {
  const { prompts, clock } = await session($, on, { state: docket({ batch: { batch: 'b1', text: ANSWERS } }) })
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
  const { clock } = await session($, on, { seen })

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
    const { prompts, clock, invalidated } = await session($, on, { seen })
    if (state === 'on') await run($, 'on')
    await clock.settle()
    prompts.splice(0)
    invalidated.splice(0)

    const text = await run($, args)
    await clock.settle()

    expect({ text, prompts, invalidated, seen }).toEqual({ text: message, prompts: [], invalidated: [], seen: [] })
  })
}
