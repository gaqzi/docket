---
paths: [e2e/**]
---

# Where a browser test goes

- Browser tests: `e2e/<section>`. Each act there is once, in the file
  named after it. Look there before you write one.
- **A new act** gets one browser test. **A changed rule or case** gets
  none: it goes to `web/tests` or the Go tests.
- **An act that shows in two sections** lives where you act. Going
  between sections is `e2e/page`.
- **What you do in a section** is a helper in its `you.ts`, the one
  place that knows its markup. What docket, a session, a project, Rex,
  the connection or your eye does is in `e2e/helpers`.
- Find a thread by its question. Only a test of how something looks may
  use the markup: the `look` files, `e2e/kit` and
  `e2e/page/style-guide.spec.ts`.
- A lost reply is tested once for each way the page sends to docket:
  your changes, priorities, starts, reports, the service worker. For any
  other act the Elm and Go tests show it (dk-sp8). A second button for
  the same act is tested in Elm.
- A full docket is generated: `e2e/helpers/full-docket.ts` (dk-2q5).
- **Check a value of the page** with `expect.poll(() => read())`, never
  `expect(await read())`: a slow machine reads too early. To check that
  the page did not move, poll `restingY`. Give the answer of something
  the test did a name first, and check that. Wait for what happens, not
  for a time. `e2e/helpers/waits.test.ts` checks this in
  `script/test --target=node`.
- **On a full docket,** poll a value the page records itself and look
  with a locator once: while a locator's check is not met, Playwright
  takes a snapshot of the whole page on each try.
