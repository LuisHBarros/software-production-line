---
name: architecture-review
description: Review the design of a branch, a component or a plan for what makes the next mistake easy, such as APIs that are easy to misuse, representable invalid states, wrong dependencies, needless complexity, repeated workarounds and unprotected module boundaries. Use it together with a code review, on code that keeps producing the same defects, or before a plan is approved.
---

# Architecture review

A code review asks if the change does what was asked and what it breaks. This review asks what
makes the next mistake easy, for a person or an agent that knows only what the code shows. The
code can be correct today and still have a finding here. Change nothing.

## What to review

- **A branch,** in stage 4: what the branch introduces, spreads or makes worse. The findings go
  into the report of the code review, with its IDs in one sequence. If both reviews see the
  same problem, it is one finding.
- **A component,** alone: all of its code at one commit, with its callers. Write a `REVIEW.md`
  in `architecture-<component>/` under `Features`, a setting in `PROJECT.md`, with the
  structure of [the review template](../../templates/REVIEW.md). Write "Unavailable" for the
  base and the merge base. That is no reason for `BLOCK`. Under Acceptance criteria list the
  design rules that you checked. If the file already has decisions, leave it and return the new
  report separately. Approved findings with `Leads to: learning` go to stage 8. The others become a new
  request for stage 0.
- **A plan** that is not approved yet: its design, together with the code that it will touch.
  Answer in the chat and write no file.

## How to work

1. Read the written design rules: in `PROJECT.md` Architecture and boundaries, Change together
   and Prevention mechanisms, and in `PLAN.md` the design. Without those files, look for the
   instructions and decision records of the project.
2. List the modules in scope, what each one is responsible for, and what it depends on. Take
   that from the imports, not from the names of the folders.
3. Go through the eight kinds below one by one over the whole scope. Do not stop at the first
   finding of a kind.
4. Collect the evidence for each candidate. If you cannot, it is no finding: put it under Risks
   and optional improvements as a suggestion, or leave it out. If no code contains
   the wrong call or the invalid value yet, it is a finding only if code outside the module can
   produce it. Otherwise it is a suggestion.
5. If one problem fits more than one kind, make it one finding under the kind of its cause.
6. In the report, say for each kind without a finding that you looked and found none.

## The eight kinds

The evidence is what makes a finding more than a matter of taste. Cite files and lines.

### Abstractions that are too complex

- **Look for:** interfaces with one implementation, parameters and options that no caller uses,
  layers that only pass a call on, a general mechanism for one case, and code where you have to
  open many files to follow one step.
- **Evidence:** the simpler form, concretely enough to write it, and what would be lost with it.
- **Not a finding:** a layer that a written rule asks for, or that the tests really need.

### APIs that are easy to use wrongly

- **Look for:** neighboring parameters of the same type, flags whose meaning the call does not
  show, calls that need a certain order or a cleanup, results or errors that are easy to
  ignore, units and defaults that only a comment explains, and shared data that a caller can
  change.
- **Evidence:** a wrong call, written out, that the compiler or type checker and the tests
  accept, and what happens then. Try it in a copy outside the project if you can.
- **Not a finding:** a wrong call that fails at once with a clear message.

### Invalid states that can be represented

- **Look for:** fields that exclude or require each other, a status as free text, an empty or
  zero value that means nothing valid, a value that is stored and also derived, and objects
  that are usable before they are complete.
- **Evidence:** such a value, written out, and the code that has to guard against it or that
  goes wrong because it does not.
- **Not a finding:** a value from outside before it is validated at the boundary.

### Dependencies that do not fit the architecture

- **Look for:** imports against the documented direction, cycles, business rules that know the
  transport, the storage or the user interface, a module that uses the internals of another,
  and a dependency that is hidden in global state or in a shared table.
- **Evidence:** the dependency, with the line that creates it, and the rule in `PROJECT.md` or
  `PLAN.md` that it breaks. Quote the rule.
- **Not a finding:** a direction that you would choose differently but no rule names. That is a
  suggestion to write the rule. A broken rule that is not about a dependency belongs to
  Conventions that could be automated.

### Workarounds that keep coming back

- **Look for:** the same special case, conversion, retry, delay, cleanup or ignored error in
  several places, comments that apologize or explain a detour, and helpers that repair the
  result of another function.
- **Evidence:** at least two places, and the common cause that makes each of them necessary.
- **Not a finding:** code that only looks alike but has different reasons.

### Conventions that could be automated

- **Look for:** rules in instructions, comments or reviews that depend on somebody remembering
  them, lists that must be kept in step by hand, and code that nearly always follows a pattern.
- **Evidence:** a violation in the code that nothing caught, and the mechanism in `PROJECT.md`,
  Prevention mechanisms, that could catch it.
- **Not a finding:** a convention that nobody breaks, or that needs judgment.

### Module boundaries that could be protected

- **Look for:** boundaries that exist only in a text or in the names of folders, internals that
  every module can import, and modules that share a data structure which one of them owns.
- **Evidence:** the boundary and where it is described, and that nothing fails when it is
  crossed. Look for a rule, a test or a language feature that checks it. If you can, cross it in
  a copy outside the project and run the checks.
- **Not a finding:** a boundary that a check already protects. If the code crosses it now, that
  is a wrong dependency as well: report the crossing there and the missing protection here.

### Patterns that future agents could copy

- **Look for:** an outdated or unsafe way of doing something that is still the most frequent
  one, two ways for the same task without a sign which one is right, tests that check nothing,
  and generated or temporary code that looks like an example. An agent copies what it finds
  next to its task.
- **Evidence:** where the pattern is, how often it occurs, with the search that counted it, and
  what to copy instead, with a place in the code if there is one.
- **Not a finding:** a single place that nobody would take as an example.

## Findings

- Begin the problem of each finding with its kind. Describe the wrong call, the invalid value or
  the crossed boundary as its reproduction.
- Follow Findings and Report in [code-review](../code-review/SKILL.md) for severities, IDs, order
  and the report itself. Rate the harm of the mistake that the design makes easy and how likely
  it is, not how much the design displeases you.
- Every finding starts as `PENDING`. If it is solved by a rule, a test or an instruction, and
  not by a correction of this code, add the line `- Leads to: learning`.
- If it needs both, leave the line out, so that it gets a fix. Stage 8 takes it anyway, like every
  confirmed finding. If the fix itself has to add the rule, say so: its task then names the gate
  path under `May change`.
- Propose the smallest change that removes the problem, not a new architecture.

## Recommendation

Ask for changes (`REQUEST_CHANGES`) only if the branch or component breaks a rule that is
written in `PROJECT.md` or `PLAN.md`, and quote it. All other design findings, whatever their
severity, leave the recommendation of the code review as it is: a person decides on them. For a
component alone it is then `APPROVE`.
