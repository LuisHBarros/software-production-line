package fees

import (
	"fmt"

	"example.com/library/internal/loan"
)

// Calculator calculates the fee of a returned loan, in cents.
type Calculator interface {
	Calculate(l loan.Loan) int
}

// Factory creates a Calculator from its configuration.
type Factory interface {
	Create(c Config) Calculator
}

// Config has the parameters of a Calculator.
type Config struct {
	CentsPerDay int
}

// Registry knows the factories by name.
type Registry struct {
	factories map[string]Factory
}

// NewRegistry returns a registry with the built-in factories.
func NewRegistry() *Registry {
	r := &Registry{factories: map[string]Factory{}}
	r.Register("daily", dailyFactory{})
	return r
}

func (r *Registry) Register(name string, f Factory) {
	r.factories[name] = f
}

// Build creates the calculator with this name.
func (r *Registry) Build(name string, c Config) (Calculator, error) {
	f, ok := r.factories[name]
	if !ok {
		return nil, fmt.Errorf("unknown fee calculator %q", name)
	}
	return f.Create(c), nil
}

type dailyFactory struct{}

func (dailyFactory) Create(c Config) Calculator {
	return dailyCalculator{centsPerDay: c.CentsPerDay}
}

type dailyCalculator struct {
	centsPerDay int
}

func (d dailyCalculator) Calculate(l loan.Loan) int {
	return l.DaysLate(l.ReturnedAt) * d.centsPerDay
}
