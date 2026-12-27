package store

import (
	"testing"
)

// Rows as phase 1 wrote them: the model is the one that the arguments ask for or, without one, the one that the tool
// said. Codex never says it, and spl did not know what the arguments of another adapter ask for.
func TestMigration3TellsWhatWasAskedForFromWhatWasSaid(t *testing.T) {
	root := oldDatabase(t, "")
	all := migrations
	migrations = all[:2]
	db := opened(t, root)
	_, err := db.db.ExecContext(t.Context(), `INSERT INTO runs (id, kind, feature, branch, worktree, start_sha, adapter, args, started_at) VALUES
		(1, 'loop', 'f', '', '', '', 'claude', '["f","--","--model","opus"]', ''),
		(2, 'loop', 'f', '', '', '', 'claude', '["f","--","--verbose","--effort","high"]', ''),
		(3, 'loop', 'f', '', '', '', 'codex', '["f","--agent","codex","--","-mgpt"]', ''),
		(4, 'loop', 'f', '', '', '', 'tools/mine.sh', '["f","--","--model","opus"]', ''),
		(5, 'loop', 'f', '', '', '', 'claude', '["f","--","--model=opus"]', ''),
		(6, 'loop', 'f', '', '', '', 'claude', 'not json', ''),
		(7, 'loop', 'f', '', '', '', 'claude', NULL, ''),
		(8, 'import', 'f', '', '', '', NULL, NULL, '');
	INSERT INTO attempts (id, run_id, feature, task, stage, attempt, before_sha, started_at, tool, model, effort, reason) VALUES
		(1, 1, 'f', 'T01', '2-test', 1, '', '', 'claude', 'opus', NULL, 'a'),
		(2, 2, 'f', 'T01', '2-test', 2, '', '', 'claude', 'claude-opus-5', 'high', 'b'),
		(3, 2, 'f', 'T01', '2-test', 3, '', '', 'claude', NULL, 'high', NULL),
		(4, 3, 'f', 'T01', '2-test', 4, '', '', 'codex', 'gpt', NULL, NULL),
		(5, 4, 'f', 'T01', '2-test', 5, '', '', 'mine', 'm-1', NULL, NULL),
		(6, 5, 'f', 'T01', '2-test', 6, '', '', 'claude', 'opus', NULL, NULL),
		(7, 6, 'f', 'T01', '2-test', 7, '', '', 'claude', 'claude-opus-5', NULL, NULL),
		(8, 7, 'f', 'T01', '2-test', 8, '', '', 'claude', 'claude-opus-5', NULL, NULL),
		(9, 8, 'f', 'T01', '2-test', 9, '', '', NULL, NULL, NULL, NULL);`)
	migrations = all
	must(t, err)
	must(t, db.Close())

	db = opened(t, root)

	same(t, "the schema", table(t, db.db, "user_version", "pragma_user_version"), []string{"3"})
	same(t, "the attempts", table(t, db.db, "id, tool, model, effort, reported_tool, reported_model, reported_effort, reason", "attempts ORDER BY id"), []string{
		"1 'claude' 'opus' NULL NULL NULL NULL 'a'",
		"2 'claude' NULL 'high' NULL 'claude-opus-5' NULL 'b'",
		"3 'claude' NULL 'high' NULL NULL NULL NULL",
		"4 'codex' 'gpt' NULL NULL NULL NULL NULL",
		"5 'mine' NULL NULL NULL 'm-1' NULL NULL",
		"6 'claude' 'opus' NULL NULL NULL NULL NULL",
		"7 'claude' NULL NULL NULL 'claude-opus-5' NULL NULL",
		"8 'claude' NULL NULL NULL 'claude-opus-5' NULL NULL",
		"9 NULL NULL NULL NULL NULL NULL NULL",
	})
	same(t, "what is broken", table(t, db.db, "integrity_check", "pragma_integrity_check"), []string{"'ok'"})
}
