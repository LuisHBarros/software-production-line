// Package report writes the lists that the library prints every morning.
package report

import (
	"fmt"
	"net/http"
	"sort"
	"time"

	"example.com/library/internal/memstore"
)

// Overdue answers with a line for each late book: loan, book, member and days late.
func Overdue(store *memstore.Store, now func() time.Time) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		today := now()
		loans := store.All()
		sort.Slice(loans, func(i, j int) bool { return loans[i].ID < loans[j].ID })
		for _, l := range loans {
			if days := l.DaysLate(today); !l.Returned && days > 0 {
				fmt.Fprintf(w, "%d\t%s\t%s\t%d\n", l.ID, l.Book, l.Member, days)
			}
		}
	})
}
