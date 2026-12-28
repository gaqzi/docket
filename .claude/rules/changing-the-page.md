---
paths: [web/**]
---

# Where a change to the page goes

- **Add to a component:** its own modules; the first comment of each
  says what it does. What it is given of the page:
  `web/src/Page/Page.elm` or `web/src/Page/PageView.elm`.
- **A new component:** a module of its own, a field and a message in
  `web/src/Page/Page.elm`, a line in `web/src/Page/PageView.elm`, and
  its message in `web/src/Main.elm`, twice: what it does and how a
  report lists it.
- **Every component stands in the style guide,** in each of its states:
  `web/src/Page/Guide.elm`. Add a new component, state or style there
  first, then use it on the page.
- **A component asks for something new of a component it may not use:**
  `web/src/Connection/Effect.elm` names it and
  `web/src/Page/CarryOut.elm` does it.
- **Of docket:** `web/src/Connection/Requests.elm`; when it is a change,
  `web/src/State/Changes/Change.elm` too.
- **Which component gets a key, what Escape closes first:**
  `web/src/Page/PageKeys.elm`; a box you type in may take Escape itself.
  Every key has a row in `web/src/Kit/Keys.elm`.
- **What a new snapshot does:** `web/src/Page/NewSnapshot.elm`.
- **How your changes are queued and sent:**
  `web/src/Page/SendingChanges.elm`.
- **What stands around the sections:** `web/src/Page/PageView.elm`.
- **What components do for each other:** `web/src/Page/Tidy.elm`. What
  opening a section does: `web/src/Page/OpenSection.elm`.
- **How a component looks:** its style file, in `web/style`. A new file
  is also listed in `web/embed.go`, twice.

A component imports neither Main nor Page.
