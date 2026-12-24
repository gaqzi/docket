declare module 'claude-code' {
  // The tool this mod registers, so a tool.call matcher may name it. Loose:
  // the hook checks what the model sent.
  interface McpToolInputs {
    mcp__docket__ask: { source?: unknown; asks?: unknown }
  }

  // Whether the docket is on in this session, unset being off, and the last
  // answer of its main turns, or the mark of one too long to keep.
  interface PluginState {
    docket: { on: boolean; lastMessage: string | { long: string } }
  }
}
