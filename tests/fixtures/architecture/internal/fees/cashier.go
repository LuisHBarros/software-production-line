// Package fees charges members for books that come back late.
package fees

import (
	"example.com/library/internal/ledger"
	"example.com/library/internal/loan"
)

// Cashier charges fees and knows what each member owes.
type Cashier struct {
	calculator Calculator
	ledger     *ledger.Ledger
}

func NewCashier(calculator Calculator) *Cashier {
	return &Cashier{calculator: calculator, ledger: ledger.New()}
}

// Charge adds the fee of a returned loan to the balance of its member.
func (c *Cashier) Charge(l loan.Loan) int {
	fee := c.calculator.Calculate(l)
	if fee > 0 {
		c.ledger.Add(l.Member, fee)
	}
	return fee
}

// Balance is what a member owes, in cents.
func (c *Cashier) Balance(member string) int {
	return c.ledger.Balance(member)
}
