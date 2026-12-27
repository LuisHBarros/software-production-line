The package reads durations, but cannot write them.

- Write a number of seconds as a duration.
- AC-01: The result is the shortest text that is read as the same seconds, and `0s` for zero.
- AC-02: Reading fails if any part of the text is not a duration.
- Writing seconds and reading them again gives the same seconds.
- `5 minutes` is refused, and not read as a wrong number.
- More than a day stays in hours: 90000 is `25h`.

Do you approve these requirements?
