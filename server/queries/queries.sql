-- name: CountUsers :one
SELECT COUNT(*) FROM users;
-- name: CreateUser :execlastid
INSERT INTO users (username, password_hash, role) VALUES (?, ?, ?);
-- name: ListUsers :many
SELECT * FROM users ORDER BY username;
-- name: GetUser :one
SELECT * FROM users WHERE id = ?;
-- name: GetUserByName :one
SELECT * FROM users WHERE username = ?;
-- name: SetUserDisabled :exec
UPDATE users SET disabled = ? WHERE id = ?;
-- name: SetUserPassword :exec
UPDATE users SET password_hash = ? WHERE id = ?;

-- name: CreateUserSession :exec
INSERT INTO user_sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?);
-- name: GetSessionUser :one
SELECT u.* FROM user_sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = ? AND s.expires_at > NOW(3) AND NOT u.disabled;
-- name: DeleteUserSession :exec
DELETE FROM user_sessions WHERE token_hash = ?;
-- name: DeleteUserSessions :exec
DELETE FROM user_sessions WHERE user_id = ?;
-- name: DeleteOtherSessions :exec
DELETE FROM user_sessions WHERE user_id = ? AND token_hash <> ?;
-- name: SetTotpSecret :exec
UPDATE users SET totp_secret = ?, totp_step = 0 WHERE id = ? AND NOT totp_enabled;
-- name: EnableTotp :exec
UPDATE users SET totp_enabled = TRUE WHERE id = ?;
-- name: ClearTotp :exec
UPDATE users SET totp_enabled = FALSE, totp_secret = NULL, totp_step = 0 WHERE id = ?;
-- name: UseTotpStep :execrows
UPDATE users SET totp_step = sqlc.arg(step) WHERE id = sqlc.arg(id) AND totp_step < sqlc.arg(step);
-- name: CreateRecoveryCode :exec
INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?);
-- name: UseRecoveryCode :execrows
DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?;
-- name: DeleteRecoveryCodes :exec
DELETE FROM recovery_codes WHERE user_id = ?;
-- name: DeleteExpiredSessions :exec
DELETE FROM user_sessions WHERE expires_at < NOW(3);

-- name: CreateRunner :execlastid
INSERT INTO runners (name, token_hash) VALUES (?, ?);
-- name: ListRunners :many
SELECT * FROM runners ORDER BY name;
-- name: GetRunnerByToken :one
SELECT * FROM runners WHERE token_hash = ? AND NOT revoked;
-- name: RevokeRunner :exec
UPDATE runners SET revoked = TRUE WHERE id = ?;
-- name: TouchRunner :exec
UPDATE runners SET last_seen_at = NOW(3) WHERE id = ?;

-- name: CreateProject :execlastid
INSERT INTO projects (name, description, repo_path, runner_id, forge, repo, base_branch, import_issues, test_command, setup_command, sandbox, sandbox_image, sandbox_auto_approve) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
-- name: UpdateProject :exec
UPDATE projects SET name = ?, description = ?, repo_path = ?, runner_id = ?, archived = ?, forge = ?, repo = ?, base_branch = ?, import_issues = ?, test_command = ?, setup_command = ?, sandbox = ?, sandbox_image = ?, sandbox_auto_approve = ? WHERE id = ?;
-- name: ListProjects :many
SELECT * FROM projects ORDER BY archived, name;
-- name: GetProject :one
SELECT * FROM projects WHERE id = ?;
-- name: LockProject :one
SELECT * FROM projects WHERE id = ? FOR UPDATE;

-- name: CreateItem :execlastid
INSERT INTO items (project_id, type, title, description, status, priority, position) VALUES (?, ?, ?, ?, ?, ?, ?);
-- name: MaxPosition :one
SELECT CAST(COALESCE(MAX(position), 0) AS DOUBLE) AS max_position FROM items;
-- name: GetItem :one
SELECT * FROM items WHERE id = ?;
-- name: LockItem :one
SELECT * FROM items WHERE id = ? FOR UPDATE;
-- name: UpdateItem :exec
UPDATE items SET type = ?, title = ?, description = ?, status = ?, priority = ?, position = ? WHERE id = ?;

-- name: CreateDecision :exec
INSERT INTO decisions (item_id, title, body, actor) VALUES (?, ?, ?, ?);
-- name: ListDecisions :many
SELECT * FROM decisions WHERE item_id = ? ORDER BY id DESC;

-- name: CreateEvent :exec
INSERT INTO events (project_id, item_id, actor_type, actor, kind, data) VALUES (?, ?, ?, ?, ?, ?);
-- name: ListItemEvents :many
SELECT * FROM events WHERE item_id = ? ORDER BY id DESC LIMIT 500;
-- name: ListEvents :many
SELECT e.*, p.name AS project_name, COALESCE(i.title, '') AS item_title
FROM events e JOIN projects p ON p.id = e.project_id LEFT JOIN items i ON i.id = e.item_id
WHERE (sqlc.arg(project_id) = 0 OR e.project_id = sqlc.arg(project_id))
  AND (sqlc.arg(before_id) = 0 OR e.id < sqlc.arg(before_id))
ORDER BY e.id DESC LIMIT 100;

-- name: CreateRun :exec
INSERT INTO runs (id, item_id, project_id, runner_id, profile, sdk_session_id, flow_id, role) VALUES (?, ?, ?, ?, ?, ?, ?, ?);
-- name: GetRun :one
SELECT * FROM runs WHERE id = ?;
-- name: ActiveRunInProject :one
SELECT * FROM runs WHERE project_id = ? AND state = 'running' LIMIT 1;
-- name: LastRun :one
SELECT * FROM runs WHERE item_id = ? ORDER BY started_at DESC LIMIT 1;
-- name: LastSessionRun :one
SELECT * FROM runs WHERE item_id = ? AND runner_id = ? AND sdk_session_id IS NOT NULL AND role IN (sqlc.slice(roles)) ORDER BY started_at DESC LIMIT 1;
-- name: RunningOnRunner :many
SELECT * FROM runs WHERE runner_id = ? AND state = 'running';
-- name: SetRunSession :exec
UPDATE runs SET sdk_session_id = ? WHERE id = ?;
-- name: EndRun :execrows
UPDATE runs SET state = ?, cost_usd = ?, error = ?, ended_at = NOW(3) WHERE id = ? AND state = 'running';

-- name: CreateMessage :execrows
INSERT IGNORE INTO messages (ext_id, item_id, run_id, role, body, actor) VALUES (?, ?, ?, ?, ?, ?);
-- name: ListMessages :many
SELECT * FROM messages WHERE item_id = ? AND id > ? ORDER BY id;

-- name: CreateRequest :execrows
INSERT IGNORE INTO requests (id, item_id, run_id, kind, payload) VALUES (?, ?, ?, ?, ?);
-- name: GetRequest :one
SELECT * FROM requests WHERE id = ?;
-- name: ListOpenRequests :many
SELECT r.*, i.title AS item_title, i.project_id, p.name AS project_name
FROM requests r JOIN items i ON i.id = r.item_id JOIN projects p ON p.id = i.project_id
WHERE r.state = 'open' ORDER BY r.created_at;
-- name: AnswerRequest :execrows
UPDATE requests SET state = 'answered', response = ?, answered_by = ?, answered_at = NOW(3) WHERE id = ? AND state = 'open';
-- name: CancelRunRequests :exec
UPDATE requests SET state = 'cancelled' WHERE run_id = ? AND state = 'open';
-- name: DismissItemNotices :exec
UPDATE requests SET state = 'cancelled' WHERE item_id = ? AND state = 'open' AND kind IN ('failure','finished','comment');

-- name: SetRunVerdict :exec
UPDATE runs SET verdict = ?, report = ? WHERE id = ?;
-- name: CancelPlanRequests :exec
UPDATE requests SET state = 'cancelled' WHERE item_id = ? AND state = 'open' AND kind = 'plan';

-- name: CreateFlow :execlastid
INSERT INTO flows (item_id, stage, stages, accept_edits, guidance, plan, feedback) VALUES (?, ?, ?, ?, ?, '', '');
-- name: GetFlow :one
SELECT * FROM flows WHERE id = ?;
-- name: LockFlow :one
SELECT * FROM flows WHERE id = ? FOR UPDATE;
-- name: LastFlow :one
SELECT * FROM flows WHERE item_id = ? ORDER BY id DESC LIMIT 1;
-- name: UpdateFlow :exec
UPDATE flows SET state = ?, stage = ?, round = ?, plan = ?, feedback = ?, guidance = ? WHERE id = ?;
-- name: ListStalledFlows :many
SELECT f.id FROM flows f JOIN items i ON i.id = f.item_id JOIN projects p ON p.id = i.project_id
WHERE p.runner_id = ? AND f.state = 'running'
  AND NOT EXISTS (SELECT 1 FROM runs r WHERE r.item_id = f.item_id AND r.state = 'running');

-- name: ActiveRunOnItem :one
SELECT * FROM runs WHERE item_id = ? AND state = 'running' LIMIT 1;
-- name: ListForgeProjects :many
SELECT * FROM projects WHERE forge <> 'none' AND NOT archived;
-- name: CountLinkedItems :one
SELECT COUNT(*) FROM items WHERE project_id = ? AND (issue_number IS NOT NULL OR pr_number IS NOT NULL);
-- name: ListLinkedItems :many
SELECT * FROM items WHERE project_id = ? AND issue_number IS NOT NULL;
-- name: ListOpenPRItems :many
SELECT * FROM items WHERE project_id = ? AND pr_state = 'open';
-- name: LinkIssue :exec
UPDATE items SET issue_number = ?, issue_url = ? WHERE id = ?;
-- name: SetItemBranch :exec
UPDATE items SET branch = ? WHERE id = ?;
-- name: SetItemPR :exec
UPDATE items SET pr_number = ?, pr_url = ?, pr_state = ?, pr_comments = ? WHERE id = ?;

-- name: CreateTurn :exec
INSERT INTO assistant_turns (id, user_id, runner_id, profile, sdk_session_id) VALUES (?, ?, ?, ?, ?);
-- name: GetTurn :one
SELECT * FROM assistant_turns WHERE id = ?;
-- name: LastTurn :one
SELECT * FROM assistant_turns WHERE user_id = ? AND NOT archived ORDER BY created_at DESC LIMIT 1;
-- name: TurnsOnRunner :many
SELECT * FROM assistant_turns WHERE state = 'running' AND runner_id = ?;
-- name: SetTurnSession :exec
UPDATE assistant_turns SET sdk_session_id = ? WHERE id = ?;
-- name: EndTurn :execrows
UPDATE assistant_turns SET state = ?, cost_usd = ?, error = ? WHERE id = ? AND state = 'running';
-- name: ArchiveTurns :exec
UPDATE assistant_turns SET archived = TRUE WHERE user_id = ?;

-- name: CreateTurnMessage :exec
INSERT IGNORE INTO assistant_messages (ext_id, turn_id, role, body) VALUES (?, ?, ?, ?);
-- name: ListTurnMessages :many
SELECT m.* FROM assistant_messages m JOIN assistant_turns t ON t.id = m.turn_id
WHERE t.user_id = ? AND NOT t.archived ORDER BY m.id;

-- name: CreateAction :execlastid
INSERT INTO assistant_actions (turn_id, kind, args, result) VALUES (?, ?, ?, '');
-- name: ListActions :many
SELECT a.* FROM assistant_actions a JOIN assistant_turns t ON t.id = a.turn_id
WHERE t.user_id = ? AND NOT t.archived ORDER BY a.id;
-- name: CountPendingActions :one
SELECT COUNT(*) FROM assistant_actions a JOIN assistant_turns t ON t.id = a.turn_id
WHERE t.user_id = ? AND NOT t.archived AND a.state IN ('open','running');
-- name: LockAction :one
SELECT a.* FROM assistant_actions a JOIN assistant_turns t ON t.id = a.turn_id
WHERE a.id = ? AND t.user_id = ? AND NOT t.archived FOR UPDATE;
-- name: EarlierPendingActions :one
SELECT COUNT(*) FROM assistant_actions WHERE turn_id = ? AND id < ? AND state IN ('open','running');
-- name: SetActionState :exec
UPDATE assistant_actions SET state = ?, result = ? WHERE id = ?;
-- name: CancelLaterActions :exec
UPDATE assistant_actions SET state = 'cancelled' WHERE turn_id = ? AND id > ? AND state = 'open';
-- name: CancelUserActions :exec
UPDATE assistant_actions a JOIN assistant_turns t ON t.id = a.turn_id SET a.state = 'cancelled'
WHERE t.user_id = ? AND a.state = 'open';
-- name: MarkActionReported :exec
UPDATE assistant_actions SET reported = TRUE WHERE id = ?;
-- name: FailInterruptedActions :exec
UPDATE assistant_actions SET state = 'failed', result = 'o servidor foi reiniciado durante a ação; confira se ela chegou a acontecer'
WHERE state = 'running';

-- name: ListVariables :many
SELECT * FROM variables ORDER BY name, project_id;
-- name: ListProjectVariables :many
SELECT * FROM variables WHERE project_id IN (0, sqlc.arg(project_id)) ORDER BY project_id, name;
-- name: GetVariable :one
SELECT * FROM variables WHERE id = ?;
-- name: CreateVariable :execlastid
INSERT INTO variables (project_id, name, value, secret, description, updated_by) VALUES (?, ?, ?, ?, ?, ?);
-- name: UpdateVariable :exec
UPDATE variables SET project_id = ?, name = ?, value = ?, secret = ?, description = ?, updated_by = ? WHERE id = ?;
-- name: DeleteVariable :exec
DELETE FROM variables WHERE id = ?;

-- name: SetPushAddress :exec
UPDATE user_sessions SET push_address = ? WHERE token_hash = ?;
-- name: SetWebPush :exec
UPDATE user_sessions SET web_push = ? WHERE token_hash = ?;
-- name: DeleteWebPush :exec
UPDATE user_sessions SET web_push = NULL WHERE web_push = ?;
-- name: ListPushTargets :many
SELECT s.user_id, s.push_address, s.web_push FROM user_sessions s JOIN users u ON u.id = s.user_id
WHERE (s.push_address IS NOT NULL OR s.web_push IS NOT NULL) AND s.expires_at > NOW(3) AND u.disabled = FALSE;
-- As pendências antigas ficam de fora: elas não são novidade quando as notificações são ligadas ou voltam de uma falha.
-- name: ListRequestsToPush :many
SELECT r.id, r.kind, r.item_id, i.title AS item_title, p.name AS project_name
FROM requests r JOIN items i ON i.id = r.item_id JOIN projects p ON p.id = i.project_id
WHERE r.state = 'open' AND r.pushed = FALSE AND r.created_at >= sqlc.arg(since) AND r.created_at <= sqlc.arg(until) ORDER BY r.created_at;
-- name: MarkRequestPushed :exec
UPDATE requests SET pushed = TRUE WHERE id = ?;
-- name: ListActionsToPush :many
SELECT a.id, t.user_id FROM assistant_actions a JOIN assistant_turns t ON t.id = a.turn_id
WHERE a.state = 'open' AND a.pushed = FALSE AND a.created_at >= sqlc.arg(since) AND a.created_at <= sqlc.arg(until) ORDER BY a.id;
-- name: MarkActionPushed :exec
UPDATE assistant_actions SET pushed = TRUE WHERE id = ?;
