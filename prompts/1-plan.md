Feature directory: [FEATURE_DIR]

Paths that start with ../ are relative to this file,
all others to the root of the project.

Create a technical implementation plan for
the approved requirements.

Before planning:

- Inspect the existing codebase.
- Read project conventions and architecture.
- Identify reusable components.
- Identify affected contracts and dependencies.
- Inspect relevant tests.
- Check "What must change together" in CLAUDE.md
  and plan every item that applies.

Use ../templates/PLAN.md and
../templates/TASKS.md as the output structure.

Prefer the simplest design compatible with
existing architecture and approved requirements.

Consider alternatives only when they involve
meaningful engineering trade-offs.

Assign stable IDs to acceptance criteria.

Break the implementation into small,
independently verifiable tasks.

Each task must reference its acceptance criteria,
dependencies, risk and verification strategy.

Write PLAN.md and TASKS.md.

Do not implement production code.
Do not write tests yet.

Stop for human approval before implementation.
