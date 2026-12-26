What each agent prints in its format for programs. No session was started for these files, because it would
cost money. They have the fields that the documentation of each agent names, read in December 2026:

- `claude.jsonl`: `claude -p --output-format stream-json --verbose`, Claude Code 2.1.354. From
  <https://code.claude.com/docs/en/headless> and the types `SDKSystemMessage`, `SDKResultMessage` and
  `ModelUsage` in <https://code.claude.com/docs/en/agent-sdk/typescript>.
- `codex.jsonl`: `codex exec --json`. The documentation names no version. From
  <https://learn.chatgpt.com/docs/non-interactive-mode>, whose sample has the events and the usage, and the
  fields of the items in `codex-rs/exec/src/exec_events.rs` of <https://github.com/openai/codex>.
