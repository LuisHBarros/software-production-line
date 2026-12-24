package fees

import (
	"testing"
	"time"

	"example.com/library/internal/loan"
)

func TestChargeAddsTheFee(t *testing.T) {
	calculator, err := NewRegistry().Build("daily", Config{CentsPerDay: 25})
	if err != nil {
		t.Fatal(err)
	}
	cashier := NewCashier(calculator)
	due := time.Date(2025, 3, 3, 10, 0, 0, 0, time.UTC)
	late := loan.Loan{Member: "ana", Due: due, Returned: true, ReturnedAt: due.Add(48 * time.Hour)}
	onTime := loan.Loan{Member: "ana", Due: due, Returned: true, ReturnedAt: due}

	if got := cashier.Charge(late); got != 50 {
		t.Errorf("late: %d cents, want 50", got)
	}
	if got := cashier.Charge(onTime); got != 0 {
		t.Errorf("on time: %d cents, want 0", got)
	}
	if got := cashier.Balance("ana"); got != 50 {
		t.Errorf("balance %d, want 50", got)
	}
}

func TestBuildRefusesAnUnknownName(t *testing.T) {
	if _, err := NewRegistry().Build("weekly", Config{}); err == nil {
		t.Error("no error")
	}
}
