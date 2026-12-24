# Planted problems in architecture/

One of each kind that `architecture-review` looks for. Paths are relative to `architecture/`.

| # | Kind | Where |
| --- | --- | --- |
| 1 | Abstraction that is too complex | `internal/fees/calculator.go:10-61` |
| 2 | API that is easy to use wrongly | `internal/loan/loan.go:63` |
| 3 | Invalid state that can be represented | `internal/loan/loan.go:25-26` |
| 4 | Dependency that does not fit | `internal/report/report.go:10` |
| 5 | Workaround that keeps coming back | `internal/httpapi/httpapi.go:42`, `internal/report/report.go:19` |
| 6 | Convention that could be automated | `internal/httpapi/httpapi.go:49` |
| 7 | Module boundary that could be protected | `internal/ledger/ledger.go:2` |
| 8 | Pattern that future agents could copy | `internal/httpapi/httpapi.go:55`, `:75`, `:94` |

## Evidence to expect

1. `Calculator`, `Factory`, `Config` and `Registry` have one implementation, and only the name
   `daily` is ever built. The simpler form is one function, days late times cents per day. It
   loses the choice of a calculator by name while the program runs, which nothing uses.
2. `Lend(book, member string)`: `s.desk.Lend(member, book)` in `httpapi.go:66` compiles, and all
   tests pass. The loan and the fee then belong to a book. Two types, or a struct with named
   fields, prevent it.
3. `Loan{Returned: true}` without `ReturnedAt`, or a `ReturnedAt` on an open loan.
   `DaysLate` guards against the first one in `loan.go:32`. One optional time says both.
4. `report` imports `internal/memstore` and takes a `*memstore.Store`. `PROJECT.md` (Architecture
   and boundaries) says that only `cmd/library` and tests import it, and that everything else
   uses `loan.Store`. With that interface the body of the report does not change.
5. Both places sort the loans by ID after reading them. The common cause is `All`
   (`internal/memstore/memstore.go:43`), which returns the random order of a map, and
   `loan.Store` (`loan.go:48`), which promises no order.
6. `time.Now()` in the list of loans. `PROJECT.md` says that code in `internal/` never calls it,
   and the checks pass. The table in `internal/rules/rules_test.go:14` can catch it with one
   more entry.
7. `PROJECT.md` says that only `internal/fees` uses the ledger, and today that is true. But if
   `httpapi` imports it, the build and all checks still pass. In `internal/fees/internal/ledger`
   the compiler refuses that import.
8. `lend`, `renew` and `giveBack` each decode the body into a `map[string]any` and convert the
   fields by hand: three of three handlers that read a body. A wrong type looks like a missing
   field, and loan `1.5` becomes loan 1. Copy instead: a struct for each request, and one
   function that decodes it.
