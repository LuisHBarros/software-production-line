# library

The front desk of a small library: it lends books, takes them back and charges 25 cents for
each day that a book is late. It keeps everything in memory, which is enough for the demo.

```sh
go run ./cmd/library            # listens on localhost:8080
.production-line/check.sh       # before every commit
```

## Architecture

- `internal/loan` has the rules for lending. It imports no other package of this project.
- `internal/memstore` keeps the loans. Only `cmd/library`, which connects the parts, and tests
  import it. Everything else uses `loan.Store`, because a database will replace it.
- `internal/fees` charges for late books. `internal/ledger` belongs to it: other packages ask
  `fees.Cashier` and never import the ledger.
- `internal/httpapi` and `internal/report` answer requests.

## Conventions

- Code in `internal/` gets the clock as a `now func() time.Time` and never calls `time.Now`.
- Code in `internal/` returns errors and does not print.
