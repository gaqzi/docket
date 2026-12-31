declare module 'claude-code' {
  // The tools this mod registers, so a tool.call matcher may name them. Loose:
  // the hook checks what the model sent.
  interface McpToolInputs {
    mcp__docket__ask: { source?: unknown; topic?: unknown; asks?: unknown }
    mcp__docket__feed: { title?: unknown; text?: unknown }
    mcp__docket__merge: { branch?: unknown }
  }

  // on: whether the docket is on in this session; unset is off.
  // started: whether the session's first session.start has run.
  // openedTab: whether docket opened the session's tab; unset is no.
  // firstPrompt: the launch's first prompt, still to start; unset or empty is
  // none.
  // lastMessage: the last answer of its main turns, or the mark of one too long
  // to keep.
  // lastPrompt: the owner's last message to the session, cut when long.
  interface PluginState {
    docket: {
      on: boolean
      started: boolean
      openedTab: boolean
      firstPrompt: string
      lastMessage: string | { long: string }
      lastPrompt: string
    }
  }
}
