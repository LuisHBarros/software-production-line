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
	Import RunKind = "import" // read from the commits later, without a session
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

// CostSource is where a cost comes from.
type CostSource string

const (
	Reported  CostSource = "reported"  // the provider says that it charged this
	Estimated CostSource = "estimated" // worked out from tokens and prices, also if the tool did that
)

// InterventionKind is what a person did, or seems to have done.
type InterventionKind string

const (
	ManualCommit InterventionKind = "manual_commit"
	Restart      InterventionKind = "restart"
	Decision     InterventionKind = "decision"
	Cancel       InterventionKind = "cancel"
)

// InterventionSource is how sure it is that a person did it.
type InterventionSource string

const (
	Explicit InterventionSource = "explicit" // only a person may do this
	Inferred InterventionSource = "inferred" // a program can have done it too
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
	Adapter      *string // nil only for an import
	Args         *string // without secrets
	StartedAt    time.Time
	EndedAt      *time.Time
	Outcome      *RunOutcome // nil while it runs, and for an import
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
	Number    int     // 1 for the first attempt of a task and stage in all runs of the feature
	Risk      *string
	BeforeSHA string
	AfterSHA  *string
	// What was asked for: by the route or, without one, by the arguments of the loop. Nil leaves it to the tool.
	Tool      *string
	Model     *string
	Effort    *string
	RouteRule *string // that chose the tool, like "risk High", and nil without a route
	// What the tool said that it used.
	ReportedTool   *string
	ReportedModel  *string
	ReportedEffort *string
	StartedAt      time.Time
	EndedAt        *time.Time
	Outcome        *AttemptOutcome // nil while it runs, and if Git does not say it for an import
	Reason         *string
	TokensIn       *int64
	TokensOut      *int64
	// Billionths of a US dollar, so that sums are exact. It is known only together with its source.
	CostNanoUSD *int64
	CostSource  *CostSource
	LogPath     *string // of a file without secrets, from the Directory of the store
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

// Intervention is something that a person did to a feature between or during its sessions. The database has
// one for each Feature, Kind and Ref.
type Intervention struct {
	ID       int64 // AddIntervention sets it
	Feature  string
	At       time.Time
	Kind     InterventionKind
	Source   InterventionSource
	Evidence string  // what shows it, without secrets
	Ref      string  // the commit, run or decision that it is about
	SHA      *string // nil if it is about no commit
}
