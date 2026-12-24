Paths that start with ../ are relative to this file,
all others to the root of the project.

Propose engineering learnings from the feature in
[FEATURE_DIR].

Read its REVIEW.md, TASKS.md and VERIFICATION.md,
then docs/LEARNINGS.md, .claude/rules/,
lint/rules.go and scripts/.

For each finding confirmed by a human or by the
verification:

1. Identify why the mistake was made and why no
   check caught it.
2. Look for the same root cause in earlier reviews
   (docs/*review.md) and learnings.
3. If a learning already covers it, add the evidence
   and update its occurrences. If that learning is
   ENFORCED, report why its prevention failed.
4. Otherwise propose a new learning with the next
   free ID. Never reuse an ID.
5. Choose the strongest prevention that is practical:
   lint rule, script, test, then written instruction.

Constraints:
- Cite the finding of each learning.
- Do not turn a one-off mistake into a rule unless
  its severity justifies it.
- Do not propose what a rule already enforces.
- Do not implement any prevention yet.
- Modify only docs/LEARNINGS.md.

Use ../templates/LEARNINGS.md as the structure.
New learnings start as PROPOSED. Only a human may set
APPROVED, REJECTED or DEFERRED.

Stop for human approval.
