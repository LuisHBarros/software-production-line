Feature directory: [FEATURE_DIR]

Paths that start with ../ are relative to this file,
all others to the root of the project.

Implement task [TASK_ID].

Read the approved plan, acceptance criteria,
project conventions and existing implementation.

Requirements:
- Make the approved tests pass.
- Preserve existing public contracts.
- Follow existing architectural patterns.
- Keep the diff focused on the task.
- Avoid unrelated refactoring.
- Do not introduce dependencies unless approved.
- Do not modify tests or quality gates.
- Do not suppress errors or verification tools.

If the implementation requires changing the
approved design, stop and explain why.

Run ../scripts/check.sh from the project.

Mark the task as completed in TASKS.md only after
all required checks pass. Commit the implementation
and TASKS.md, if git tracks it.

Report changed files, verification results
and any remaining risks.
