# Project — <name>

- Status: PROPOSED
- Discovered at: <full SHA of the commit that was read>

<!-- Only a person changes the status to APPROVED. That also approves the commands below. -->

Every fact names its source in parentheses: a file with a line or a name in it, or a command that
was run.
What has no source goes only under Assumptions.

## Settings

<!-- The scripts read these lines: keep "- Key: value" on one line, lists separated by commas.
Paths are Git pathspecs, relative to the root of the repository. -->

- Check: <one command that runs every quality gate, without shell operators>
- Test report: <one command that writes the result of each test, without shell operators>
- Base branch: <branch that features start from and return to>
- Protected branches: <more branches that sessions must not work on; optional>
- Test paths: <files that contain only tests and their data, or none>
- Gate paths: <files that define the checks, which sessions must not change>
- Allowed commands: <beginnings of command lines, one or more words each, that run without asking>
- Sources: <files whose change usually alters the commands, gates or conventions>
- Features: <directory with one folder for each feature>
- Learnings: <path of LEARNINGS.md>
- Stage timeout: <longest time for a session; optional, 60m>
- Check timeout: <longest time for the check, and for the test report; optional, 30m>

## Languages and frameworks

- <language or framework, its version and what it is used for> (<source>)

## Architecture and boundaries

- <module, its responsibility and what it must not depend on> (<source>)

## Dependencies

- <package manager, lock file, and how a dependency is added> (<source>)

## Commands

| Purpose | Command | Source |
| --- | --- | --- |
| <install, build, format, test, one test, run> | <command> | <source> |

## Quality gates

- <gate, what it rejects and the tools it needs> (<source>)
- Last run: <exit code, time, and gates that were not run> (<command>)

## Tests

- Conventions: <where tests are, how they are named, which helpers to use> (<source>)

| Kind of change | Tests it needs | What they need to run |
| --- | --- | --- |
| <part of the project> | <kind of test> | <service or tool, or nothing> (<source>) |

## CI

- <what runs, when, and how it differs from the check> (<source>)

## External services

- <service, what uses it, and how tests replace it> (<source>)

## Git conventions

- <branch names, commit messages and how branches are merged> (<source>)
- Hooks: <hook and what it runs, or none> (<source>)

## Agent instructions

- <file with instructions, or skill of the project, and when to read it> (<source>)

## Change together

- <files or parts that must change in the same commit, and why> (<source>)

## Prevention mechanisms

- <lint rules, scripts, tests or instructions: where one is added and what runs it> (<source>)

## Assumptions

- <what could not be confirmed, and how a person can confirm it>
