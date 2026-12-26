package store

import "time"

// In every type here, nil is a value that nobody knows. The database has NULL for it, never 0 or an
// empty text.

// RunKind is what started the sessions of a run.
type RunKind string

const (
	Loop   RunKind = "loop"
	Stage  RunKind = "stage" // one stage without the loop
	Eval   RunKind = "eval"
	Replay RunKind = "replay"
)

// RunOutcome is how a run ended.
type RunOutcome string

const (
	RunDone      RunOutcome = "DONE"
	RunLimit     RunOutcome = "LIMIT"
	RunFailed    RunOutcome = "FAILED"
	RunUsage     RunOutcome = "USAGE" // the loop refused its arguments
	RunCancelled RunOutcome = "CANCELLED"
	RunUnknown   RunOutcome = "UNKNOWN" // the run ended and did not say how
)

// AttemptOutcome is how an attempt ended.
type AttemptOutcome string

const (
	Accepted    AttemptOutcome = "accepted"
	RedValid    AttemptOutcome = "red_valid" // the tests fail as they should
	RedRejected AttemptOutcome = "red_rejected"
	Failed      AttemptOutcome = "failed"
	Cancelled   AttemptOutcome = "cancelled"
	TimedOut    AttemptOutcome = "timeout"
)

// Run is one start of the loop, or of something else that starts sessions.
type Run struct {
	ID           int64 // AddRun sets it
	Kind         RunKind
	Feature      string
	Branch       string // empty if HEAD was detached
	Worktree     string
	StartSHA     string
	EndSHA       *string
	FrameworkSHA *string
	Adapter      string
	Args         *string // without secrets
	StartedAt    time.Time
	EndedAt      *time.Time
	Outcome      *RunOutcome // nil while it runs
	ResultLine   *string
	ExitCode     *int
	ParentRunID  *int64
}

// Attempt is one session of a run.
type Attempt struct {
	ID        int64 // AddAttempt sets it
	RunID     int64
	Task      *string // T01 or FIX-001, and nil for a stage that has no task
	Stage     string  // like 2-test
	Number    int     // 1 for the first attempt of a task and stage
	Risk      *string
	BeforeSHA string
	AfterSHA  *string
	Tool      *string
	Model     *string
	Effort    *string
	RouteRule *string
	StartedAt time.Time
	EndedAt   *time.Time
	Outcome   *AttemptOutcome // nil while it runs
	Reason    *string
	TokensIn  *int64
	TokensOut *int64
	CostUSD   *float64
	LogPath   *string // of a file without secrets, from the Directory of the store
}

// RedVerdict says if the tests of an attempt failed as they should before the code was there.
type RedVerdict struct {
	AttemptID int64
	Valid     bool
	Reasons   *string // why it is not valid
	Evidence  string  // the text of the file that the loop wrote for a person
}

// Event is something that a run said or did.
type Event struct {
	ID        int64 // AddEvent sets it
	RunID     int64
	AttemptID *int64 // nil if it belongs to no attempt
	At        time.Time
	Kind      string
	Text      string
}
