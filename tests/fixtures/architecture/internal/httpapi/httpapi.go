// Package httpapi answers the requests of the front desk.
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"example.com/library/internal/fees"
	"example.com/library/internal/loan"
)

type server struct {
	desk    *loan.Desk
	cashier *fees.Cashier
}

type loanBody struct {
	ID       int       `json:"id"`
	Book     string    `json:"book"`
	Member   string    `json:"member"`
	Due      time.Time `json:"due"`
	Returned bool      `json:"returned"`
}

// New returns the handler of all routes.
func New(desk *loan.Desk, cashier *fees.Cashier) http.Handler {
	s := &server{desk: desk, cashier: cashier}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /loans", s.list)
	mux.HandleFunc("POST /loans", s.lend)
	mux.HandleFunc("POST /renewals", s.renew)
	mux.HandleFunc("POST /returns", s.giveBack)
	mux.HandleFunc("GET /members/{member}/balance", s.balance)
	return mux
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	loans := s.desk.Loans()
	sort.Slice(loans, func(i, j int) bool { return loans[i].ID < loans[j].ID })
	type item struct {
		loanBody
		DaysLate int `json:"days_late"`
	}
	items := []item{}
	for _, l := range loans {
		items = append(items, item{toBody(l), l.DaysLate(time.Now())})
	}
	reply(w, http.StatusOK, items)
}

func (s *server) lend(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		refuse(w, http.StatusBadRequest, "the body is not a JSON object")
		return
	}
	book, _ := body["book"].(string)
	member, _ := body["member"].(string)
	if book == "" || member == "" {
		refuse(w, http.StatusBadRequest, "book and member are required")
		return
	}
	l, err := s.desk.Lend(book, member)
	if err != nil {
		refuse(w, status(err), err.Error())
		return
	}
	reply(w, http.StatusCreated, toBody(l))
}

func (s *server) renew(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		refuse(w, http.StatusBadRequest, "the body is not a JSON object")
		return
	}
	id, ok := body["loan"].(float64)
	if !ok {
		refuse(w, http.StatusBadRequest, "loan is required")
		return
	}
	l, err := s.desk.Renew(int(id))
	if err != nil {
		refuse(w, status(err), err.Error())
		return
	}
	reply(w, http.StatusOK, toBody(l))
}

func (s *server) giveBack(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		refuse(w, http.StatusBadRequest, "the body is not a JSON object")
		return
	}
	id, ok := body["loan"].(float64)
	if !ok {
		refuse(w, http.StatusBadRequest, "loan is required")
		return
	}
	l, err := s.desk.Return(int(id))
	if err != nil {
		refuse(w, status(err), err.Error())
		return
	}
	reply(w, http.StatusOK, map[string]int{"fee": s.cashier.Charge(l)})
}

func (s *server) balance(w http.ResponseWriter, r *http.Request) {
	reply(w, http.StatusOK, map[string]int{"cents": s.cashier.Balance(r.PathValue("member"))})
}

func toBody(l loan.Loan) loanBody {
	return loanBody{ID: l.ID, Book: l.Book, Member: l.Member, Due: l.Due, Returned: l.Returned}
}

func status(err error) int {
	switch {
	case errors.Is(err, loan.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, loan.ErrOnLoan), errors.Is(err, loan.ErrReturned):
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}

func refuse(w http.ResponseWriter, code int, message string) {
	reply(w, code, map[string]string{"error": message})
}

func reply(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
