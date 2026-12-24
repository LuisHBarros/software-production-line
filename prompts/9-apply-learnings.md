Paths that start with ../ are relative to this file,
all others to the root of the project.

Implement only the following approved engineering
learnings:

[LEARNING_IDS]

Read docs/LEARNINGS.md, existing project instructions,
quality gates and relevant tool configurations.

For each approved learning:

1. Confirm the original problem and evidence.
2. Run baseline checks.
3. Implement the smallest effective prevention, in
   the first of these that can catch it:
   lint/rules.go or .golangci.yml, a script in
   scripts/, a test, .claude/rules/.
   After editing lint/rules.go, run
   golangci-lint cache clean.
4. Verify that the prevention detects a
   representative example of the original mistake.
5. Verify that valid implementations still pass.
6. Run ../scripts/check.sh from the project.
7. Document the implemented prevention.

Constraints:

- Do not weaken existing quality gates.
- Do not introduce broad exceptions.
- Do not introduce unrelated refactoring.
- Do not duplicate existing rules.
- Do not modify unrelated production code.
- Do not introduce unapproved dependencies.
- Keep project instructions concise.

If a new rule introduces widespread violations,
report them and propose a migration strategy
instead of silently suppressing them.

Update docs/LEARNINGS.md to reflect the actual
implementation and verification status.

Mark a learning as ENFORCED only after its
prevention mechanism has been validated.

Commit each independent improvement separately.

Report:

- Implemented learnings.
- Modified files.
- Validation evidence.
- Remaining limitations.
- Quality gate results.
