declare module 'claude-code' {
  // The tool this mod registers, so a tool.call matcher may name it. Loose:
  // the hook checks what the model sent.
  interface McpToolInputs {
    mcp__docket__ask: { source?: unknown; asks?: unknown }
  }
}
