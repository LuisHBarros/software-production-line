# Review — spl-testrepo

- Base: feature/terminal-diffs-metrics, 10823c1296d59a07a33909c090e84183d8e9b896
- Merge base: 10823c1296d59a07a33909c090e84183d8e9b896
- Reviewed commit: 8dad237916b6e263b410536f7c0cc6e36aad1f84
- Scope and limitations: only the report of SonarCloud on pull request 5, on the component
  `spl/internal/testrepo`. It is not the review of the feature terminal-diffs-metrics, which comes
  after its tasks. Changed gate paths: none. Tests removed, skipped or weakened: none.

## Acceptance criteria

| Criterion | Status | Evidence or gap |
| --- | --- | --- |
| Quality gate of SonarCloud: security rating A on new code | UNMET | R-001, rating B |

## Verification evidence

- CI: SonarCloud on the reviewed commit failed. On `7a0e3b1`, with the correction, it passed without a
  report.
- Executed: the regression tests of R-001. They fail in `fc4bab7` and pass in `bc1e1d1`.
- Inspection only: the page of the rule on sonarcloud.io, which could not be opened. Its title is in
  the annotation on GitHub.

## Findings

### R-001 — testrepo runs any program called git that comes first in PATH

- Severity: P3
- Confidence: High
- File: spl/internal/testrepo/testrepo.go:107
- Requirement: Quality gate of SonarCloud
- Decision: APPROVED
- Leads to: learning

**Problem** — `exec.Command("git", …)` takes the first `git` in `PATH`, also from a directory that a
group or everybody can write to. SonarCloud: "Make sure the "PATH" variable only contains fixed,
unwriteable directories."
**Impact** — Who can write to such a directory runs a program as the person who starts the tests. The
later tasks of `spl` run Git in the projects of its users, with the same pattern.
**Reproduction** — Put a program called `git` in a directory with the mode 0775 or 0757, first in
`PATH`, and call `testrepo.New`: that program runs.
**Expected behavior** — A directory that others can write to is skipped.
**Regression test** — `TestNewSkipsAGitThatOthersCanReplace` and `TestNewSaysThatNoGitIsSafe` in
`spl/internal/testrepo/testrepo_test.go`.

The code was corrected in `bc1e1d1`, at the request of Luis. What is left is that nothing stops
the next one, so the finding leads to a learning and not to a fix.

## Risks and optional improvements

- SonarCloud is not under Quality gates in `PROJECT.md`, so its failure was first reported as a
  warning that could be merged.

## Recommendation

APPROVE — for the code after the correction. The prevention is a separate decision, L-008.
