What each agent prints in its format for programs. No session was started for these files, because it would
cost money. They have the fields that the documentation of each agent names, read in December 2026:

- `claude.jsonl`: `claude -p --output-format stream-json --verbose`, Claude Code 2.1.354. From
  <https://code.claude.com/docs/en/headless> and the types `SDKSystemMessage`, `SDKResultMessage` and
  `ModelUsage` in <https://code.claude.com/docs/en/agent-sdk/typescript>.
- `codex.jsonl`: `codex exec --json`. The documentation names no version. From
  <https://learn.chatgpt.com/docs/non-interactive-mode>, whose sample has the events and the usage, and the
  fields of the items in `codex-rs/exec/src/exec_events.rs` of <https://github.com/openai/codex>.

`events/` has what a session prints in more cases, as `<tool>-<case>.jsonl`, and beside it the lines that
`PL_SESSION_FILE` gets for that, as `<tool>-<case>.events`. No session was started for these either. The fields
and texts are from:

- Claude Code: the types `SDKAssistantMessage`, `SDKResultMessage` and `SDKRateLimitEvent` in the same
  documentation of its types, version 0.3.358 of `@anthropic-ai/claude-agent-sdk`, which has them too, and the
  texts in <https://code.claude.com/docs/en/errors>. `AskUserQuestion` is the tool with which it asks a person.
- Codex: the types of `@openai/codex-sdk` 0.180.0, and the texts in the program of `@openai/codex` 0.180.0. The
  documentation has no list of them. The one with the status 429 is as in
  <https://github.com/openai/codex/issues/9135>. The words after `unexpected status 401` and after the first
  sentence about the usage limit are made up. No event says that Codex waits for an answer: `codex exec` does not
  support questions.
