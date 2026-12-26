package store

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"time"
)

// layout is how a time is written, always in UTC. Every text has the same length, so that SQL sorts them
// as times, and the date functions of SQLite read them.
const layout = "2006-01-02T15:04:05.000000000Z"

// moment writes and reads a time that must be there.
type moment struct{ at *time.Time }

func (m moment) Value() (driver.Value, error) {
	if m.at.IsZero() {
		return nil, errors.New("a time is missing")
	}
	at := m.at.UTC()
	// Another year has no four digits, and could not be read again.
	if at.Year() < 0 || at.Year() > 9999 {
		return nil, fmt.Errorf("a time has the year %d", at.Year())
	}
	return at.Format(layout), nil
}

func (m moment) Scan(value any) error {
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("%v is not a time", value)
	}
	at, err := time.Parse(layout, text)
	*m.at = at
	return err
}

// maybeMoment does the same for a time that nobody may know.
type maybeMoment struct{ at **time.Time }

func (m maybeMoment) Value() (driver.Value, error) {
	if *m.at == nil {
		return nil, nil
	}
	return moment{*m.at}.Value()
}

func (m maybeMoment) Scan(value any) error {
	if value == nil {
		*m.at = nil
		return nil
	}
	*m.at = new(time.Time)
	return moment{*m.at}.Scan(value)
}
