---
name: engineering-learn
description: Turn confirmed findings into engineering learnings, each with its evidence, its root cause and the strongest practical prevention. Use it after a review, a verification or an incident, to find out why no check caught a mistake and how to stop it from coming back, and also to implement learnings that a person has approved.
---

# Engineering learnings

A learning answers two questions: why was the mistake made, and why did no check catch it?
This file proposes learnings. To implement approved ones, follow
[applying a learning](references/apply.md) instead.

## Before you start

- Read the findings, how they were fixed and how that was verified.
- Read all existing learnings. In the production line that is the `LEARNINGS.md` in the setting
  `Learnings` of `PROJECT.md`. For a new file use
  [the learnings template](../../templates/LEARNINGS.md).
- Read Prevention mechanisms in `PROJECT.md`, and the rules, scripts and instructions that it
  names. If there is no such list, look for them in the project.

## Which findings count

- Take a finding only if a person approved it or the verification confirmed it. One that was
  rejected or turned out `INVALID` teaches nothing here.
- Skip a finding that a learning already cites, whatever the status of that learning.
- A finding under `## Without a learning` stays there, unless you have new evidence, such as the
  same root cause in another feature. Then name that evidence, and move the finding from there
  to the evidence of the learning.

## For each finding

1. Identify why the mistake was made, and why no check caught it.
2. Look for the same root cause in the existing learnings and in earlier reviews: each
   `REVIEW.md` under `Features`. The same symptom is not enough.
3. If a learning already covers the root cause, add the finding to its evidence. Its
   status stays as it is, even `REJECTED` or `DEFERRED`. If it is `ENFORCED`, count the
   recurrence and report why its prevention failed.
4. Otherwise propose a new learning with the next ID that was never used and `Status: PROPOSED`.
   Cite the finding, and those with the same root cause from earlier reviews.
5. Choose the strongest prevention that is practical: first a lint rule, then a script, a test,
   and last a written instruction. Name the mechanism of the project that would hold it.

Do not turn a one-off mistake into a rule unless its severity justifies it, or a person approved
the finding with `Leads to: learning`. Do not propose what a rule already enforces. Write each
confirmed finding that gets no learning under `## Without a learning` at the end of the file,
in one line: `- <feature>/<R-001>: <reason>`.

## Evidence and counts

- Each piece of evidence is one line, `- <feature>/<R-001>`. A finding is only once in the
  whole file, as evidence or under `## Without a learning`.
- `Occurrences` is the number of these lines. Count them, do not add one to the old number.
- `First observed` and `Last observed` are the commit dates of the `Reviewed commit` of the oldest
  and the newest review that is cited, not today's date.
- A second run without new findings changes nothing, not even the wording of a learning.

## Finish

Do not implement a prevention yet. Report the new learnings, the changed ones, and the findings
without a learning. A person decides on each proposal.
