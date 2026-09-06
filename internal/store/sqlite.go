package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"nocode_go/internal/domain"

	"gopkg.in/yaml.v3"
	_ "modernc.org/sqlite"
)

// SQLiteStore 使用本地 SQLite 文件保存运行时状态，配置仍保存到 YAML。
type SQLiteStore struct {
	db         *sql.DB
	configPath string
	settings   domain.Settings
}

// NewSQLiteStoreWithConfig 创建 SQLite store。
func NewSQLiteStoreWithConfig(path string, configPath string) (*SQLiteStore, error) {
	if strings.TrimSpace(path) == "" {
		path = "state.db"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &SQLiteStore{
		db:         db,
		configPath: configPath,
		settings:   domain.DefaultSettings(),
	}
	if err := store.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.loadSettings(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.migrateEmployeeRuntimeConfigs(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// Close 关闭数据库连接。
func (s *SQLiteStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *SQLiteStore) init() error {
	statements := []string{
		`PRAGMA journal_mode = WAL`,
		`PRAGMA synchronous = NORMAL`,
		`CREATE TABLE IF NOT EXISTS conversations (
			id TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			workspace_path TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS employees (
			id TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			status TEXT NOT NULL,
			role TEXT NOT NULL,
			team_id TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			id TEXT PRIMARY KEY,
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			role TEXT NOT NULL,
			run_id TEXT NOT NULL,
			value_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS conversation_turns (
			id TEXT PRIMARY KEY,
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			status TEXT NOT NULL,
			value_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS conversation_items (
			sequence INTEGER PRIMARY KEY AUTOINCREMENT,
			id TEXT NOT NULL UNIQUE,
			conversation_id TEXT NOT NULL,
			turn_id TEXT NOT NULL,
			run_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			value_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS agent_context_compactions (
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			value_json TEXT NOT NULL,
			compacted_at TEXT NOT NULL,
			PRIMARY KEY (conversation_id, agent_id)
		)`,
		`CREATE TABLE IF NOT EXISTS agent_inbox_messages (
			id TEXT PRIMARY KEY,
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			employee_id TEXT NOT NULL,
			role TEXT NOT NULL,
			source TEXT NOT NULL,
			mode TEXT NOT NULL,
			value_json TEXT NOT NULL,
			available_at TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS mailbox_messages (
			id TEXT PRIMARY KEY,
			source_message_id TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			group_id TEXT NOT NULL,
			scope TEXT NOT NULL,
			value_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS mailbox_receipts (
			message_id TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			state TEXT NOT NULL,
			claim_id TEXT NOT NULL,
			claimed_at TEXT NOT NULL,
			read_at TEXT NOT NULL,
			PRIMARY KEY (message_id, agent_id)
		)`,
		`CREATE TABLE IF NOT EXISTS runs (
			id TEXT PRIMARY KEY,
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			status TEXT NOT NULL,
			value_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS permission_records (
			id TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			status TEXT NOT NULL,
			run_id TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			resolved_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS message_notices (
			id TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			status TEXT NOT NULL,
			scope TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			target_type TEXT NOT NULL,
			target_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS chairman_todos (
			id TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			status TEXT NOT NULL,
			priority TEXT NOT NULL,
			assignee_employee_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS team_tasks (
			id TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			team_id TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			status TEXT NOT NULL,
			priority TEXT NOT NULL,
			assignee_employee_id TEXT NOT NULL,
			revision INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS team_task_agent_plans (
			task_id TEXT NOT NULL,
			employee_id TEXT NOT NULL,
			value_json TEXT NOT NULL,
			revision INTEGER NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY(task_id, employee_id)
		)`,
		`CREATE TABLE IF NOT EXISTS reminder_tasks (
			id TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			status TEXT NOT NULL,
			schedule_type TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			target_agent_id TEXT NOT NULL,
			target_employee_id TEXT NOT NULL,
			next_remind_at TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS audio_recordings (
			id TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			status TEXT NOT NULL,
			started_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS audio_recording_segments (
			id TEXT PRIMARY KEY,
			recording_id TEXT NOT NULL,
			segment_index INTEGER NOT NULL,
			value_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS events (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			type TEXT NOT NULL,
			value_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS observability_cleanup_outbox (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL,
			turn_id TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS friend_messages (
			id TEXT PRIMARY KEY,
			account_user_id TEXT NOT NULL,
			friend_user_id TEXT NOT NULL,
			direction TEXT NOT NULL,
			content TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS social_group_messages (
			id TEXT PRIMARY KEY,
			account_user_id TEXT NOT NULL,
			group_id TEXT NOT NULL,
			sender_kind TEXT NOT NULL,
			sender_id TEXT NOT NULL,
			sender_owner_user_id TEXT NOT NULL,
			sender_name TEXT NOT NULL,
			target_agent_id TEXT NOT NULL,
			direction TEXT NOT NULL,
			content TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS social_attachments (
			id TEXT NOT NULL,
			account_user_id TEXT NOT NULL,
			message_id TEXT NOT NULL,
			message_kind TEXT NOT NULL,
			target_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			name TEXT NOT NULL,
			media_type TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			sha256 TEXT NOT NULL,
			local_path TEXT NOT NULL,
			status TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (account_user_id, id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_conversation_created ON messages(conversation_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_agent_created ON messages(conversation_id, agent_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_inbox_target_available ON agent_inbox_messages(conversation_id, agent_id, available_at, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_mailbox_messages_conversation_created ON mailbox_messages(conversation_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_mailbox_receipts_agent_state ON mailbox_receipts(conversation_id, agent_id, state, message_id)`,
		`CREATE INDEX IF NOT EXISTS idx_mailbox_receipts_claim ON mailbox_receipts(claim_id)`,
		`CREATE INDEX IF NOT EXISTS idx_conversation_turns_page ON conversation_turns(conversation_id, agent_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_conversation_items_stream ON conversation_items(conversation_id, sequence)`,
		`CREATE INDEX IF NOT EXISTS idx_conversation_items_turn_sequence ON conversation_items(conversation_id, turn_id, sequence)`,
		`CREATE INDEX IF NOT EXISTS idx_employees_team_role ON employees(team_id, role, status)`,
		`CREATE INDEX IF NOT EXISTS idx_employees_conversation ON employees(conversation_id)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_conversation_created ON runs(conversation_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_agent_created ON runs(conversation_id, agent_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_status_created ON runs(status, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_permission_records_status_created ON permission_records(status, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_message_notices_status_target ON message_notices(status, target_type, target_id, conversation_id)`,
		`CREATE INDEX IF NOT EXISTS idx_message_notices_conversation ON message_notices(conversation_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_chairman_todos_status ON chairman_todos(status, priority, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_chairman_todos_assignee ON chairman_todos(assignee_employee_id, status, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_team_tasks_team_status ON team_tasks(team_id, status, priority, updated_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_team_tasks_conversation ON team_tasks(conversation_id, status, updated_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_team_tasks_assignee ON team_tasks(assignee_employee_id, status, updated_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_team_task_agent_plans_task ON team_task_agent_plans(task_id, updated_at, employee_id)`,
		`CREATE INDEX IF NOT EXISTS idx_reminder_tasks_due ON reminder_tasks(status, next_remind_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_reminder_tasks_target ON reminder_tasks(conversation_id, target_agent_id, target_employee_id, status)`,
		`CREATE INDEX IF NOT EXISTS idx_audio_recordings_status_started ON audio_recordings(status, started_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_audio_recording_segments_recording ON audio_recording_segments(recording_id, segment_index, id)`,
		`CREATE INDEX IF NOT EXISTS idx_events_run_created ON events(run_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_friend_messages_friend_created ON friend_messages(account_user_id, friend_user_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_social_group_messages_group_created ON social_group_messages(account_user_id, group_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_social_attachments_message ON social_attachments(account_user_id, message_kind, message_id, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_social_attachments_pending ON social_attachments(status, expires_at, id)`,
	}
	for _, statement := range statements {
		if _, err := s.db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) UpsertFriendMessage(ctx context.Context, message domain.FriendMessage) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO friend_messages (id, account_user_id, friend_user_id, direction, content, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			account_user_id = excluded.account_user_id,
			friend_user_id = excluded.friend_user_id,
			direction = excluded.direction,
			content = excluded.content,
			status = excluded.status,
			updated_at = excluded.updated_at
	`, message.ID, message.AccountUserID, message.FriendUserID, message.Direction, message.Content, message.Status,
		message.CreatedAt.UTC().Format(time.RFC3339Nano), message.UpdatedAt.UTC().Format(time.RFC3339Nano))
	return err
}

func (s *SQLiteStore) UpdateFriendMessageStatus(ctx context.Context, messageID string, status domain.FriendMessageStatus) error {
	result, err := s.db.ExecContext(ctx, `UPDATE friend_messages SET status = ?, updated_at = ? WHERE id = ?`,
		status, time.Now().UTC().Format(time.RFC3339Nano), messageID)
	return sqliteRequireAffected(result, err)
}

func (s *SQLiteStore) ListFriendMessages(ctx context.Context, accountUserID, friendUserID string) ([]domain.FriendMessage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, account_user_id, friend_user_id, direction, content, status, created_at, updated_at
		FROM friend_messages
		WHERE account_user_id = ? AND friend_user_id = ?
		ORDER BY created_at, id
	`, accountUserID, friendUserID)
	if err != nil {
		return nil, err
	}
	messages := make([]domain.FriendMessage, 0)
	for rows.Next() {
		var message domain.FriendMessage
		var createdAt, updatedAt string
		if err := rows.Scan(&message.ID, &message.AccountUserID, &message.FriendUserID, &message.Direction, &message.Content, &message.Status, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		message.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
		if err != nil {
			return nil, err
		}
		message.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
		if err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for index := range messages {
		attachments, err := s.listSocialAttachmentsForMessage(ctx, accountUserID, "friend", messages[index].ID)
		if err != nil {
			return nil, err
		}
		messages[index].Attachments = attachments
	}
	return messages, nil
}

func (s *SQLiteStore) UpsertSocialGroupMessage(ctx context.Context, message domain.SocialGroupMessage) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO social_group_messages (
			id, account_user_id, group_id, sender_kind, sender_id, sender_owner_user_id,
			sender_name, target_agent_id, direction, content, status, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			account_user_id = excluded.account_user_id,
			group_id = excluded.group_id,
			sender_kind = excluded.sender_kind,
			sender_id = excluded.sender_id,
			sender_owner_user_id = excluded.sender_owner_user_id,
			sender_name = excluded.sender_name,
			target_agent_id = CASE WHEN excluded.target_agent_id <> '' THEN excluded.target_agent_id ELSE social_group_messages.target_agent_id END,
			direction = excluded.direction,
			content = excluded.content,
			status = excluded.status,
			updated_at = excluded.updated_at
	`, message.ID, message.AccountUserID, message.GroupID, message.SenderKind, message.SenderID,
		message.SenderOwnerUserID, message.SenderName, message.TargetAgentID, message.Direction, message.Content, message.Status,
		message.CreatedAt.UTC().Format(time.RFC3339Nano), message.UpdatedAt.UTC().Format(time.RFC3339Nano))
	return err
}

func (s *SQLiteStore) UpdateSocialGroupMessageStatus(ctx context.Context, messageID string, status domain.FriendMessageStatus) error {
	result, err := s.db.ExecContext(ctx, `UPDATE social_group_messages SET status = ?, updated_at = ? WHERE id = ?`,
		status, time.Now().UTC().Format(time.RFC3339Nano), messageID)
	return sqliteRequireAffected(result, err)
}

func (s *SQLiteStore) ListSocialGroupMessages(ctx context.Context, accountUserID, groupID string) ([]domain.SocialGroupMessage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, account_user_id, group_id, sender_kind, sender_id, sender_owner_user_id,
			sender_name, target_agent_id, direction, content, status, created_at, updated_at
		FROM social_group_messages
		WHERE account_user_id = ? AND group_id = ?
		ORDER BY created_at, id
	`, accountUserID, groupID)
	if err != nil {
		return nil, err
	}
	messages := make([]domain.SocialGroupMessage, 0)
	for rows.Next() {
		message, err := scanSocialGroupMessage(rows)
		if err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for index := range messages {
		attachments, err := s.listSocialAttachmentsForMessage(ctx, accountUserID, "group", messages[index].ID)
		if err != nil {
			return nil, err
		}
		messages[index].Attachments = attachments
	}
	return messages, nil
}

func (s *SQLiteStore) GetSocialGroupMessageForAgent(ctx context.Context, messageID, agentID string) (domain.SocialGroupMessage, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, account_user_id, group_id, sender_kind, sender_id, sender_owner_user_id,
			sender_name, target_agent_id, direction, content, status, created_at, updated_at
		FROM social_group_messages WHERE id = ? AND target_agent_id = ?
	`, messageID, agentID)
	message, err := scanSocialGroupMessage(row)
	if err != nil {
		return domain.SocialGroupMessage{}, err
	}
	return message, nil
}

type socialGroupMessageScanner interface {
	Scan(dest ...any) error
}

func scanSocialGroupMessage(scanner socialGroupMessageScanner) (domain.SocialGroupMessage, error) {
	var message domain.SocialGroupMessage
	var createdAt, updatedAt string
	if err := scanner.Scan(
		&message.ID, &message.AccountUserID, &message.GroupID, &message.SenderKind, &message.SenderID,
		&message.SenderOwnerUserID, &message.SenderName, &message.TargetAgentID, &message.Direction, &message.Content, &message.Status,
		&createdAt, &updatedAt,
	); err != nil {
		return domain.SocialGroupMessage{}, err
	}
	var err error
	message.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.SocialGroupMessage{}, err
	}
	message.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	return message, err
}

func (s *SQLiteStore) migrateEmployeeRuntimeConfigs() error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version >= employeeRuntimeConfigMigrationVersion {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT id, value_json FROM employees ORDER BY created_at, id`)
	if err != nil {
		return err
	}
	type employeeRow struct {
		id       domain.ID
		employee domain.Employee
	}
	var employees []employeeRow
	assistantPersonalityStored := false
	legacyAssistantPersonality := domain.AssistantPersonalityDescription(s.settings.Company.Assistant.Personality)
	for rows.Next() {
		var id domain.ID
		var value string
		if err := rows.Scan(&id, &value); err != nil {
			rows.Close()
			return err
		}
		var employee domain.Employee
		if err := json.Unmarshal([]byte(value), &employee); err != nil {
			rows.Close()
			return err
		}
		migrated, err := migrateEmployeeRuntimeConfig(employee, s.settings)
		if err != nil {
			rows.Close()
			return err
		}
		migrated = migrateEmployeePersonality(migrated, s.settings)
		if migrated.Role == domain.EmployeeRoleExecutiveAssistant && strings.TrimSpace(migrated.Personality) != "" {
			assistantPersonalityStored = true
		}
		employees = append(employees, employeeRow{id: id, employee: migrated})
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, row := range employees {
		value, err := marshalJSON(row.employee)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE employees SET value_json = ? WHERE id = ?`, value, row.id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, employeeRuntimeConfigMigrationVersion)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if assistantPersonalityStored && legacyAssistantPersonality != "" {
		s.settings.Company.Assistant.Personality = domain.AssistantPersonality{}
		return s.saveSettings()
	}
	return nil
}

func (s *SQLiteStore) CreateEmployee(ctx context.Context, employee domain.Employee) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(employee)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO employees(id, value_json, status, role, team_id, conversation_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		employee.ID, value, employee.Status, employee.Role, employee.TeamID, employee.ConversationID, timeString(employee.UpdatedAt), timeString(employee.CreatedAt))
	return err
}

func (s *SQLiteStore) GetEmployee(ctx context.Context, id domain.ID) (domain.Employee, error) {
	if err := ctx.Err(); err != nil {
		return domain.Employee{}, err
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM employees WHERE id = ?`, id).Scan(&value); err != nil {
		return domain.Employee{}, sqliteNotFound(err)
	}
	var employee domain.Employee
	if err := json.Unmarshal([]byte(value), &employee); err != nil {
		return domain.Employee{}, err
	}
	return employee, nil
}

func (s *SQLiteStore) ListEmployees(ctx context.Context) ([]domain.Employee, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM employees ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var employees []domain.Employee
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var employee domain.Employee
		if err := json.Unmarshal([]byte(value), &employee); err != nil {
			return nil, err
		}
		employees = append(employees, employee)
	}
	return employees, rows.Err()
}

func (s *SQLiteStore) UpdateEmployee(ctx context.Context, employee domain.Employee) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(employee)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE employees SET value_json = ?, status = ?, role = ?, team_id = ?, conversation_id = ?, updated_at = ?, created_at = ? WHERE id = ?`,
		value, employee.Status, employee.Role, employee.TeamID, employee.ConversationID, timeString(employee.UpdatedAt), timeString(employee.CreatedAt), employee.ID)
	return sqliteRequireAffected(result, err)
}

// DeleteEmployee 永久删除一个公司员工档案。
func (s *SQLiteStore) DeleteEmployee(ctx context.Context, id domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM employees WHERE id = ?`, id)
	return sqliteRequireAffected(result, err)
}

func (s *SQLiteStore) CreateConversation(ctx context.Context, conversation domain.Conversation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conversation = normalizeConversation(conversation)
	value, err := marshalJSON(conversation)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO conversations(id, value_json, workspace_path, updated_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		conversation.ID, value, conversation.WorkspacePath, timeString(conversation.UpdatedAt), timeString(conversation.CreatedAt))
	return err
}

func (s *SQLiteStore) GetConversation(ctx context.Context, id domain.ID) (domain.Conversation, error) {
	if err := ctx.Err(); err != nil {
		return domain.Conversation{}, err
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM conversations WHERE id = ?`, id).Scan(&value); err != nil {
		return domain.Conversation{}, sqliteNotFound(err)
	}
	var conversation domain.Conversation
	if err := json.Unmarshal([]byte(value), &conversation); err != nil {
		return domain.Conversation{}, err
	}
	return normalizeConversation(conversation), nil
}

func (s *SQLiteStore) ListConversations(ctx context.Context) ([]domain.Conversation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM conversations ORDER BY updated_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var conversations []domain.Conversation
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var conversation domain.Conversation
		if err := json.Unmarshal([]byte(value), &conversation); err != nil {
			return nil, err
		}
		conversations = append(conversations, normalizeConversation(conversation))
	}
	return conversations, rows.Err()
}

func (s *SQLiteStore) UpdateConversation(ctx context.Context, conversation domain.Conversation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conversation = normalizeConversation(conversation)
	value, err := marshalJSON(conversation)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE conversations SET value_json = ?, workspace_path = ?, updated_at = ?, created_at = ? WHERE id = ?`,
		value, conversation.WorkspacePath, timeString(conversation.UpdatedAt), timeString(conversation.CreatedAt), conversation.ID)
	return sqliteRequireAffected(result, err)
}

// UpdateConversationParticipants 在数据库事务内原子地修改会话，避免并发读-改-写竞态。
func (s *SQLiteStore) UpdateConversationParticipants(ctx context.Context, conversationID domain.ID, update func(domain.Conversation) (domain.Conversation, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var value string
	if err := tx.QueryRowContext(ctx, `SELECT value_json FROM conversations WHERE id = ?`, conversationID).Scan(&value); err != nil {
		return sqliteNotFound(err)
	}
	var conversation domain.Conversation
	if err := json.Unmarshal([]byte(value), &conversation); err != nil {
		return err
	}
	updated, err := update(conversation)
	if err != nil {
		return err
	}
	updated = normalizeConversation(updated)
	updatedValue, err := marshalJSON(updated)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE conversations SET value_json = ?, workspace_path = ?, updated_at = ?, created_at = ? WHERE id = ?`,
		updatedValue, updated.WorkspacePath, timeString(updated.UpdatedAt), timeString(updated.CreatedAt), conversationID)
	if err != nil {
		return err
	}
	if err := sqliteRequireAffected(result, nil); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) DeleteConversation(ctx context.Context, id domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := appendObservabilityCleanup(ctx, tx, ObservabilityScope{ConversationID: string(id)}); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM messages WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM conversation_items WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM conversation_turns WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_context_compactions WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_inbox_messages WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mailbox_receipts WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mailbox_messages WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM runs WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM message_notices WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM team_task_agent_plans WHERE task_id IN (SELECT id FROM team_tasks WHERE conversation_id = ?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM team_tasks WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM conversations WHERE id = ?`, id)
	if err := sqliteRequireAffected(result, err); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) AddMessage(ctx context.Context, message domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.GetConversation(ctx, message.ConversationID); err != nil {
		return err
	}
	value, err := marshalJSON(message)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO messages(id, conversation_id, agent_id, role, run_id, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		message.ID, message.ConversationID, message.AgentID, message.Role, message.RunID, value, timeString(message.CreatedAt)); err != nil {
		return err
	}
	if err := appendSQLiteMessageItem(ctx, tx, message); err != nil {
		return err
	}
	return tx.Commit()
}

func appendSQLiteMessageItem(ctx context.Context, tx *sql.Tx, message domain.Message) error {
	if message.TurnID == "" || message.ContextOnly || message.Role == domain.RoleTool {
		return nil
	}
	item := domain.ConversationItem{
		ID: domain.ID("item-" + string(message.ID)), ConversationID: message.ConversationID,
		TurnID: message.TurnID, RunID: message.RunID, AgentID: message.AgentID, CreatedAt: message.CreatedAt,
	}
	if message.Notice != nil {
		item.Kind, item.Notice = domain.ConversationItemNotice, message.Notice
		copy := message
		item.Message = &copy
	} else {
		copy := message
		item.Kind, item.Message = domain.ConversationItemMessage, &copy
	}
	value, err := marshalJSON(item)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO conversation_items(id, conversation_id, turn_id, run_id, kind, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.ConversationID, item.TurnID, item.RunID, item.Kind, value, timeString(item.CreatedAt))
	return err
}

func (s *SQLiteStore) CreateConversationTurnWithMessage(ctx context.Context, turn domain.ConversationTurn, message domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	turn.TriggerMessageID = message.ID
	message.ConversationID, message.AgentID, message.TurnID = turn.ConversationID, turn.AgentID, turn.ID
	turnValue, err := marshalJSON(turn)
	if err != nil {
		return err
	}
	messageValue, err := marshalJSON(message)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO conversation_turns(id, conversation_id, agent_id, status, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		turn.ID, turn.ConversationID, turn.AgentID, turn.Status, turnValue, timeString(turn.CreatedAt)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO messages(id, conversation_id, agent_id, role, run_id, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		message.ID, message.ConversationID, message.AgentID, message.Role, message.RunID, messageValue, timeString(message.CreatedAt)); err != nil {
		return err
	}
	if err := appendSQLiteMessageItem(ctx, tx, message); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetConversationTurn(ctx context.Context, id domain.ID) (domain.ConversationTurn, error) {
	if err := ctx.Err(); err != nil {
		return domain.ConversationTurn{}, err
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM conversation_turns WHERE id = ?`, id).Scan(&value); err != nil {
		return domain.ConversationTurn{}, sqliteNotFound(err)
	}
	var turn domain.ConversationTurn
	if err := json.Unmarshal([]byte(value), &turn); err != nil {
		return domain.ConversationTurn{}, err
	}
	return turn, nil
}

func (s *SQLiteStore) UpdateConversationTurn(ctx context.Context, turn domain.ConversationTurn) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(turn)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE conversation_turns SET status = ?, value_json = ? WHERE id = ?`, turn.Status, value, turn.ID)
	return sqliteRequireAffected(result, err)
}

func (s *SQLiteStore) ClaimNextConversationTurn(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) (domain.ConversationTurn, bool, error) {
	if err := ctx.Err(); err != nil {
		return domain.ConversationTurn{}, false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ConversationTurn{}, false, err
	}
	defer tx.Rollback()
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM conversation_turns WHERE conversation_id = ? AND agent_id = ? AND status IN (?, ?, ?)`,
		conversationID, agentID, domain.RunRunning, domain.RunWaitingPermission, domain.RunCancelling).Scan(&active); err != nil {
		return domain.ConversationTurn{}, false, err
	}
	if active > 0 {
		return domain.ConversationTurn{}, false, nil
	}
	var id domain.ID
	var value string
	if err := tx.QueryRowContext(ctx, `SELECT id, value_json FROM conversation_turns WHERE conversation_id = ? AND agent_id = ? AND status = ? ORDER BY created_at, id LIMIT 1`,
		conversationID, agentID, domain.RunQueued).Scan(&id, &value); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ConversationTurn{}, false, nil
		}
		return domain.ConversationTurn{}, false, err
	}
	var turn domain.ConversationTurn
	if err := json.Unmarshal([]byte(value), &turn); err != nil {
		return domain.ConversationTurn{}, false, err
	}
	turn.Status, turn.StartedAt = domain.RunRunning, now
	updated, err := marshalJSON(turn)
	if err != nil {
		return domain.ConversationTurn{}, false, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE conversation_turns SET status = ?, value_json = ? WHERE id = ? AND status = ?`,
		turn.Status, updated, id, domain.RunQueued)
	if err := sqliteRequireAffected(result, err); err != nil {
		return domain.ConversationTurn{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return domain.ConversationTurn{}, false, err
	}
	return turn, true, nil
}

// GetAgentContextCompaction 读取某个员工当前生效的上下文压缩快照。
func (s *SQLiteStore) GetAgentContextCompaction(ctx context.Context, conversationID domain.ID, agentID string) (domain.AgentContextCompaction, error) {
	if err := ctx.Err(); err != nil {
		return domain.AgentContextCompaction{}, err
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM agent_context_compactions WHERE conversation_id = ? AND agent_id = ?`, conversationID, agentID).Scan(&value); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.AgentContextCompaction{}, ErrNotFound
		}
		return domain.AgentContextCompaction{}, err
	}
	var compaction domain.AgentContextCompaction
	if err := json.Unmarshal([]byte(value), &compaction); err != nil {
		return domain.AgentContextCompaction{}, err
	}
	return compaction, nil
}

// UpsertAgentContextCompaction 原子写入某个员工最新的上下文压缩快照。
func (s *SQLiteStore) UpsertAgentContextCompaction(ctx context.Context, compaction domain.AgentContextCompaction) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.GetConversation(ctx, compaction.ConversationID); err != nil {
		return err
	}
	value, err := marshalJSON(compaction)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO agent_context_compactions(conversation_id, agent_id, value_json, compacted_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(conversation_id, agent_id) DO UPDATE SET value_json = excluded.value_json, compacted_at = excluded.compacted_at`,
		compaction.ConversationID, compaction.AgentID, value, timeString(compaction.CompactedAt))
	return err
}

// RewriteCancelledTurn 原子重写一个已取消的人类会话轮次。
func (s *SQLiteStore) RewriteCancelledTurn(ctx context.Context, conversationID domain.ID, turnID domain.ID, newTurn domain.ConversationTurn, newMessage domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.GetConversation(ctx, conversationID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 读取并校验目标轮次。
	var targetValue string
	if err := tx.QueryRowContext(ctx, `SELECT value_json FROM conversation_turns WHERE id = ?`, turnID).Scan(&targetValue); err != nil {
		return sqliteNotFound(err)
	}
	var target domain.ConversationTurn
	if err := json.Unmarshal([]byte(targetValue), &target); err != nil {
		return err
	}
	allTurns, err := queryConversationTurnsInTx(ctx, tx, conversationID)
	if err != nil {
		return err
	}
	if err := validateRewriteTarget(conversationID, target, allTurns); err != nil {
		return err
	}
	agentID := target.AgentID

	// 收集该 turn 关联的 runID 列表。
	runRows, err := tx.QueryContext(ctx, `SELECT id, value_json FROM runs WHERE conversation_id = ?`, conversationID)
	if err != nil {
		return err
	}
	runIDs := make([]domain.ID, 0)
	for runRows.Next() {
		var id domain.ID
		var value string
		if err := runRows.Scan(&id, &value); err != nil {
			runRows.Close()
			return err
		}
		var run domain.Run
		if err := json.Unmarshal([]byte(value), &run); err != nil {
			runRows.Close()
			return err
		}
		if run.TurnID == turnID {
			runIDs = append(runIDs, id)
		}
	}
	runRows.Close()
	if err := runRows.Err(); err != nil {
		return err
	}

	// 收集要删除的消息 ID（TurnID 匹配或 RunID 属于该 turn 的 run）。
	runIDSet := make(map[domain.ID]bool, len(runIDs))
	for _, id := range runIDs {
		runIDSet[id] = true
	}
	msgRows, err := tx.QueryContext(ctx, `SELECT id, value_json FROM messages WHERE conversation_id = ?`, conversationID)
	if err != nil {
		return err
	}
	messageIDs := make([]domain.ID, 0)
	var triggerFound bool
	var trigger domain.Message
	for msgRows.Next() {
		var id domain.ID
		var value string
		if err := msgRows.Scan(&id, &value); err != nil {
			msgRows.Close()
			return err
		}
		var message domain.Message
		if err := json.Unmarshal([]byte(value), &message); err != nil {
			msgRows.Close()
			return err
		}
		if message.ID == target.TriggerMessageID {
			trigger, triggerFound = message, true
		}
		if message.TurnID == turnID || runIDSet[message.RunID] {
			messageIDs = append(messageIDs, id)
		}
	}
	msgRows.Close()
	if err := msgRows.Err(); err != nil {
		return err
	}
	if err := validateRewriteTriggerMessage(trigger, triggerFound); err != nil {
		return err
	}

	// 删除关联数据。
	if err := appendObservabilityCleanup(ctx, tx, ObservabilityScope{TurnID: string(turnID)}); err != nil {
		return err
	}
	for _, id := range messageIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM messages WHERE id = ?`, id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM conversation_items WHERE conversation_id = ? AND turn_id = ?`, conversationID, turnID); err != nil {
		return err
	}
	for _, id := range runIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM conversation_items WHERE run_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE run_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM runs WHERE id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM permission_records WHERE run_id = ?`, id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_context_compactions WHERE conversation_id = ? AND agent_id = ?`, conversationID, agentID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM conversation_turns WHERE id = ?`, turnID); err != nil {
		return err
	}

	// 写入新 turn 与 message。
	newTurn.ConversationID = conversationID
	newTurn.AgentID = agentID
	newTurn.TriggerMessageID = newMessage.ID
	newMessage.ConversationID = conversationID
	newMessage.AgentID = agentID
	newMessage.TurnID = newTurn.ID
	turnValue, err := marshalJSON(newTurn)
	if err != nil {
		return err
	}
	messageValue, err := marshalJSON(newMessage)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO conversation_turns(id, conversation_id, agent_id, status, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		newTurn.ID, newTurn.ConversationID, newTurn.AgentID, newTurn.Status, turnValue, timeString(newTurn.CreatedAt)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO messages(id, conversation_id, agent_id, role, run_id, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		newMessage.ID, newMessage.ConversationID, newMessage.AgentID, newMessage.Role, newMessage.RunID, messageValue, timeString(newMessage.CreatedAt)); err != nil {
		return err
	}
	if err := appendSQLiteMessageItem(ctx, tx, newMessage); err != nil {
		return err
	}
	return tx.Commit()
}

func queryConversationTurnsInTx(ctx context.Context, tx *sql.Tx, conversationID domain.ID) ([]domain.ConversationTurn, error) {
	rows, err := tx.QueryContext(ctx, `SELECT value_json FROM conversation_turns WHERE conversation_id = ?`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var turns []domain.ConversationTurn
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var turn domain.ConversationTurn
		if err := json.Unmarshal([]byte(value), &turn); err != nil {
			return nil, err
		}
		turns = append(turns, turn)
	}
	return turns, rows.Err()
}

// ReplaceAgentMessagesFrom 从指定消息开始删除该员工的后续消息，并插入替代消息。
func (s *SQLiteStore) ReplaceAgentMessagesFrom(ctx context.Context, conversationID domain.ID, agentID string, fromMessageID domain.ID, replacement domain.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.GetConversation(ctx, conversationID); err != nil {
		return err
	}
	replacement.ConversationID = conversationID
	replacement.AgentID = agentID
	value, err := marshalJSON(replacement)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var cutoffCreatedAt string
	if err := tx.QueryRowContext(ctx, `SELECT created_at FROM messages WHERE conversation_id = ? AND agent_id = ? AND id = ?`, conversationID, agentID, fromMessageID).Scan(&cutoffCreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM messages WHERE conversation_id = ? AND agent_id = ? AND (created_at > ? OR (created_at = ? AND id >= ?))`, conversationID, agentID, cutoffCreatedAt, cutoffCreatedAt, fromMessageID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO messages(id, conversation_id, agent_id, role, run_id, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		replacement.ID, replacement.ConversationID, replacement.AgentID, replacement.Role, replacement.RunID, value, timeString(replacement.CreatedAt)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) ListMessages(ctx context.Context, conversationID domain.ID) ([]domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM messages WHERE conversation_id = ? ORDER BY created_at, id`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var messages []domain.Message
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var message domain.Message
		if err := json.Unmarshal([]byte(value), &message); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

// ListAgentMessages 按对话顺序返回某个会话中指定员工的消息。
func (s *SQLiteStore) ListAgentMessages(ctx context.Context, conversationID domain.ID, agentID string) ([]domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM messages WHERE conversation_id = ? AND agent_id = ? ORDER BY created_at, id`, conversationID, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var messages []domain.Message
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var message domain.Message
		if err := json.Unmarshal([]byte(value), &message); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

// ListConversationTurnPage 按完整会话轮次返回一页可重放的消息、运行和事件。
func (s *SQLiteStore) ListConversationTurnPage(ctx context.Context, conversationID domain.ID, options ConversationTurnPageOptions) (ConversationTurnPage, error) {
	if err := ctx.Err(); err != nil {
		return ConversationTurnPage{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ConversationTurnPage{}, err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM conversations WHERE id = ?`, conversationID).Scan(&exists); err != nil {
		return ConversationTurnPage{}, err
	}
	if exists == 0 {
		return ConversationTurnPage{}, ErrNotFound
	}
	turnQuery := `SELECT value_json FROM conversation_turns WHERE conversation_id = ?`
	turnArgs := []any{conversationID}
	if options.AgentID != "" {
		turnQuery += ` AND agent_id = ?`
		turnArgs = append(turnArgs, options.AgentID)
	}
	turnQuery += ` ORDER BY created_at, id`
	turnRows, err := tx.QueryContext(ctx, turnQuery, turnArgs...)
	if err != nil {
		return ConversationTurnPage{}, err
	}
	turns := make([]domain.ConversationTurn, 0)
	for turnRows.Next() {
		var value string
		if err := turnRows.Scan(&value); err != nil {
			turnRows.Close()
			return ConversationTurnPage{}, err
		}
		var turn domain.ConversationTurn
		if err := json.Unmarshal([]byte(value), &turn); err != nil {
			turnRows.Close()
			return ConversationTurnPage{}, err
		}
		turns = append(turns, turn)
	}
	if err := turnRows.Close(); err != nil {
		return ConversationTurnPage{}, err
	}
	selection := selectConversationTurnPage(turns, options)

	runQuery := `SELECT value_json FROM runs WHERE conversation_id = ?`
	runArgs := []any{conversationID}
	if options.AgentID != "" {
		runQuery += ` AND agent_id = ?`
		runArgs = append(runArgs, options.AgentID)
	}
	runQuery += ` ORDER BY created_at, id`
	runRows, err := tx.QueryContext(ctx, runQuery, runArgs...)
	if err != nil {
		return ConversationTurnPage{}, err
	}
	runs := make([]domain.Run, 0)
	for runRows.Next() {
		var value string
		if err := runRows.Scan(&value); err != nil {
			runRows.Close()
			return ConversationTurnPage{}, err
		}
		var run domain.Run
		if err := json.Unmarshal([]byte(value), &run); err != nil {
			runRows.Close()
			return ConversationTurnPage{}, err
		}
		runs = append(runs, run)
	}
	if err := runRows.Close(); err != nil {
		return ConversationTurnPage{}, err
	}

	items := make([]domain.ConversationItem, 0)
	if len(selection.turns) > 0 {
		placeholders := make([]string, 0, len(selection.turns))
		itemArgs := make([]any, 0, len(selection.turns)+1)
		itemArgs = append(itemArgs, conversationID)
		for _, turn := range selection.turns {
			placeholders = append(placeholders, "?")
			itemArgs = append(itemArgs, turn.ID)
		}
		itemQuery := fmt.Sprintf(`SELECT sequence, value_json FROM conversation_items WHERE conversation_id = ? AND turn_id IN (%s) ORDER BY sequence`, strings.Join(placeholders, ","))
		itemRows, queryErr := tx.QueryContext(ctx, itemQuery, itemArgs...)
		if queryErr != nil {
			return ConversationTurnPage{}, queryErr
		}
		for itemRows.Next() {
			var sequence int64
			var value string
			if err := itemRows.Scan(&sequence, &value); err != nil {
				itemRows.Close()
				return ConversationTurnPage{}, err
			}
			var item domain.ConversationItem
			if err := json.Unmarshal([]byte(value), &item); err != nil {
				itemRows.Close()
				return ConversationTurnPage{}, err
			}
			item.Sequence = sequence
			items = append(items, item)
		}
		if err := itemRows.Close(); err != nil {
			return ConversationTurnPage{}, err
		}
	}
	var cursor int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sequence), 0) FROM conversation_items WHERE conversation_id = ?`, conversationID).Scan(&cursor); err != nil {
		return ConversationTurnPage{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationTurnPage{}, err
	}
	return ConversationTurnPage{Turns: buildConversationTurnSnapshots(selection, runs, items), PageInfo: selection.pageInfo, EventCursor: cursor}, nil
}

// EnqueueAgentInboxMessage 写入一条等待目标员工运行时 drain 的 inbox 消息。
func (s *SQLiteStore) EnqueueAgentInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = normalizeAgentInboxMessage(message)
	if _, err := s.GetConversation(ctx, message.ConversationID); err != nil {
		return err
	}
	value, err := marshalJSON(message)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO agent_inbox_messages(id, conversation_id, agent_id, employee_id, role, source, mode, value_json, available_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		message.ID, message.ConversationID, message.AgentID, message.EmployeeID, message.Role, message.Source, message.Mode, value, timeString(message.AvailableAt), timeString(message.CreatedAt))
	return err
}

// HasAgentInboxMessages 判断指定逻辑队列是否存在可领取消息。
func (s *SQLiteStore) HasAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode, now time.Time) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if _, err := s.GetConversation(ctx, conversationID); err != nil {
		return false, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM agent_inbox_messages WHERE conversation_id = ? AND agent_id = ? AND mode = ? AND available_at <= ? ORDER BY created_at, id`, conversationID, agentID, mode, timeString(now))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return false, err
		}
		var message domain.AgentInboxMessage
		if err := json.Unmarshal([]byte(value), &message); err != nil {
			return false, err
		}
		message = recoverStaleAgentInboxClaim(message, now)
		if message.ClaimID == "" {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ClaimAgentInboxMessages 领取指定逻辑队列的全部可用消息。
func (s *SQLiteStore) ClaimAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode, now time.Time) (domain.AgentInboxBatch, error) {
	if err := ctx.Err(); err != nil {
		return domain.AgentInboxBatch{}, err
	}
	if _, err := s.GetConversation(ctx, conversationID); err != nil {
		return domain.AgentInboxBatch{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.AgentInboxBatch{}, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id, value_json FROM agent_inbox_messages WHERE conversation_id = ? AND agent_id = ? AND mode = ? AND available_at <= ? ORDER BY created_at, id`, conversationID, agentID, mode, timeString(now))
	if err != nil {
		return domain.AgentInboxBatch{}, err
	}
	claimID := domain.NewID("inbox-claim")
	messages := make([]domain.AgentInboxMessage, 0)
	type claimedUpdate struct {
		id       domain.ID
		oldValue string
		newValue string
	}
	updates := make([]claimedUpdate, 0)
	for rows.Next() {
		var id domain.ID
		var value string
		if err := rows.Scan(&id, &value); err != nil {
			rows.Close()
			return domain.AgentInboxBatch{}, err
		}
		var message domain.AgentInboxMessage
		if err := json.Unmarshal([]byte(value), &message); err != nil {
			rows.Close()
			return domain.AgentInboxBatch{}, err
		}
		message = recoverStaleAgentInboxClaim(message, now)
		if message.ClaimID != "" {
			continue
		}
		message.ClaimID, message.ClaimedAt = claimID, now
		newValue, err := marshalJSON(message)
		if err != nil {
			rows.Close()
			return domain.AgentInboxBatch{}, err
		}
		messages = append(messages, message)
		updates = append(updates, claimedUpdate{id: id, oldValue: value, newValue: newValue})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return domain.AgentInboxBatch{}, err
	}
	if err := rows.Close(); err != nil {
		return domain.AgentInboxBatch{}, err
	}
	for _, update := range updates {
		result, err := tx.ExecContext(ctx, `UPDATE agent_inbox_messages SET value_json = ? WHERE id = ? AND value_json = ?`, update.newValue, update.id, update.oldValue)
		if err != nil {
			return domain.AgentInboxBatch{}, err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			if err != nil {
				return domain.AgentInboxBatch{}, err
			}
			return domain.AgentInboxBatch{}, fmt.Errorf("inbox 消息领取冲突")
		}
	}
	if err := tx.Commit(); err != nil {
		return domain.AgentInboxBatch{}, err
	}
	if len(messages) == 0 {
		return domain.AgentInboxBatch{Mode: mode}, nil
	}
	return domain.AgentInboxBatch{ClaimID: claimID, Mode: mode, Entries: messages}, nil
}

// AckAgentInboxClaim 删除已成功消费的领取批次。
func (s *SQLiteStore) AckAgentInboxClaim(ctx context.Context, claimID domain.ID) error {
	return s.updateAgentInboxClaim(ctx, claimID, true)
}

// ReleaseAgentInboxClaim 把消费失败的领取批次恢复到原队列。
func (s *SQLiteStore) ReleaseAgentInboxClaim(ctx context.Context, claimID domain.ID) error {
	return s.updateAgentInboxClaim(ctx, claimID, false)
}

func (s *SQLiteStore) updateAgentInboxClaim(ctx context.Context, claimID domain.ID, remove bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, value_json FROM agent_inbox_messages ORDER BY created_at, id`)
	if err != nil {
		return err
	}
	type inboxUpdate struct {
		id       domain.ID
		oldValue string
		newValue string
	}
	updates := make([]inboxUpdate, 0)
	for rows.Next() {
		var id domain.ID
		var value string
		if err := rows.Scan(&id, &value); err != nil {
			rows.Close()
			return err
		}
		var message domain.AgentInboxMessage
		if err := json.Unmarshal([]byte(value), &message); err != nil {
			rows.Close()
			return err
		}
		if message.ClaimID != claimID {
			continue
		}
		oldValue := value
		if remove {
			updates = append(updates, inboxUpdate{id: id, oldValue: oldValue})
			continue
		}
		message.ClaimID = ""
		message.ClaimedAt = time.Time{}
		value, err = marshalJSON(message)
		if err != nil {
			rows.Close()
			return err
		}
		updates = append(updates, inboxUpdate{id: id, oldValue: oldValue, newValue: value})
	}
	if err := rows.Close(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, update := range updates {
		if remove {
			_, err = tx.ExecContext(ctx, `DELETE FROM agent_inbox_messages WHERE id = ? AND value_json = ?`, update.id, update.oldValue)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE agent_inbox_messages SET value_json = ? WHERE id = ? AND value_json = ?`, update.newValue, update.id, update.oldValue)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) CreateRun(ctx context.Context, run domain.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.GetConversation(ctx, run.ConversationID); err != nil {
		return err
	}
	value, err := marshalJSON(run)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO runs(id, conversation_id, agent_id, status, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		run.ID, run.ConversationID, run.AgentID, run.Status, value, timeString(run.CreatedAt))
	return err
}

func (s *SQLiteStore) GetRun(ctx context.Context, id domain.ID) (domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return domain.Run{}, err
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM runs WHERE id = ?`, id).Scan(&value); err != nil {
		return domain.Run{}, sqliteNotFound(err)
	}
	var run domain.Run
	if err := json.Unmarshal([]byte(value), &run); err != nil {
		return domain.Run{}, err
	}
	return run, nil
}

func (s *SQLiteStore) UpdateRun(ctx context.Context, run domain.Run) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(run)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE runs SET conversation_id = ?, agent_id = ?, status = ?, value_json = ?, created_at = ? WHERE id = ?`,
		run.ConversationID, run.AgentID, run.Status, value, timeString(run.CreatedAt), run.ID)
	return sqliteRequireAffected(result, err)
}

func (s *SQLiteStore) ListRunsByConversation(ctx context.Context, conversationID domain.ID) ([]domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM runs WHERE conversation_id = ? ORDER BY created_at, id`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []domain.Run
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var run domain.Run
		if err := json.Unmarshal([]byte(value), &run); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// ListActiveRuns 返回公司内尚未进入终态的全部 run。
func (s *SQLiteStore) ListActiveRuns(ctx context.Context) ([]domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM runs WHERE status IN (?, ?, ?, ?) ORDER BY created_at, id`,
		domain.RunQueued, domain.RunRunning, domain.RunWaitingPermission, domain.RunCancelling)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []domain.Run
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var run domain.Run
		if err := json.Unmarshal([]byte(value), &run); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// CreatePermissionRecord 持久化一条待审批权限申请。
func (s *SQLiteStore) CreatePermissionRecord(ctx context.Context, record domain.PermissionRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(record)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO permission_records(id, value_json, status, run_id, conversation_id, agent_id, created_at, resolved_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		record.Request.ID, value, record.Status, record.Request.RunID, record.Request.ConversationID, record.Request.AgentID, timeString(record.Request.CreatedAt), timeString(record.ResolvedAt))
	return err
}

// GetPermissionRecord 根据申请 ID 读取权限记录。
func (s *SQLiteStore) GetPermissionRecord(ctx context.Context, id domain.ID) (domain.PermissionRecord, error) {
	if err := ctx.Err(); err != nil {
		return domain.PermissionRecord{}, err
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM permission_records WHERE id = ?`, id).Scan(&value); err != nil {
		return domain.PermissionRecord{}, sqliteNotFound(err)
	}
	var record domain.PermissionRecord
	if err := json.Unmarshal([]byte(value), &record); err != nil {
		return domain.PermissionRecord{}, err
	}
	return record, nil
}

// ListPermissionRecords 按审批中心分组返回权限记录。
func (s *SQLiteStore) ListPermissionRecords(ctx context.Context, state domain.PermissionRecordState) ([]domain.PermissionRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT value_json FROM permission_records ORDER BY created_at, id`
	args := []any{}
	switch state {
	case domain.PermissionRecordStatePending:
		query = `SELECT value_json FROM permission_records WHERE status = ? ORDER BY created_at, id`
		args = append(args, domain.PermissionRecordPending)
	case domain.PermissionRecordStateHandled:
		query = `SELECT value_json FROM permission_records WHERE status <> ? ORDER BY resolved_at DESC, id`
		args = append(args, domain.PermissionRecordPending)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := make([]domain.PermissionRecord, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var record domain.PermissionRecord
		if err := json.Unmarshal([]byte(value), &record); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

// UpdatePermissionRecord 持久化权限申请的最终状态。
func (s *SQLiteStore) UpdatePermissionRecord(ctx context.Context, record domain.PermissionRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(record)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE permission_records SET value_json = ?, status = ?, resolved_at = ? WHERE id = ?`,
		value, record.Status, timeString(record.ResolvedAt), record.Request.ID)
	return sqliteRequireAffected(result, err)
}

// CreateMessageNotice 持久化一条消息提醒。
func (s *SQLiteStore) CreateMessageNotice(ctx context.Context, notice domain.MessageNotice) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(notice)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO message_notices(id, value_json, status, scope, conversation_id, target_type, target_id, agent_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		notice.ID, value, notice.Status, notice.Scope, notice.ConversationID, notice.TargetType, notice.TargetID, notice.AgentID, timeString(notice.CreatedAt))
	return err
}

// ListMessageNotices 按过滤条件返回消息提醒。
func (s *SQLiteStore) ListMessageNotices(ctx context.Context, filter domain.MessageNoticeFilter) ([]domain.MessageNotice, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM message_notices ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notices := make([]domain.MessageNotice, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var notice domain.MessageNotice
		if err := json.Unmarshal([]byte(value), &notice); err != nil {
			return nil, err
		}
		if messageNoticeMatches(notice, filter) {
			notices = append(notices, notice)
		}
	}
	return notices, rows.Err()
}

// MarkMessageNoticesRead 将匹配的提醒标记为已读。
func (s *SQLiteStore) MarkMessageNoticesRead(ctx context.Context, filter domain.MessageNoticeFilter, readAt time.Time) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	notices, err := s.ListMessageNotices(ctx, filter)
	if err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	count := 0
	for _, notice := range notices {
		if notice.Status == domain.MessageNoticeStatusRead {
			continue
		}
		notice.Status = domain.MessageNoticeStatusRead
		notice.ReadAt = readAt
		value, err := marshalJSON(notice)
		if err != nil {
			return 0, err
		}
		result, err := tx.ExecContext(ctx, `UPDATE message_notices SET value_json = ?, status = ? WHERE id = ?`, value, notice.Status, notice.ID)
		if err := sqliteRequireAffected(result, err); err != nil {
			return 0, err
		}
		count++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

// CreateChairmanTodo 持久化一条董事长待办。
func (s *SQLiteStore) CreateChairmanTodo(ctx context.Context, todo domain.ChairmanTodo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(todo)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO chairman_todos(id, value_json, status, priority, assignee_employee_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		todo.ID, value, todo.Status, todo.Priority, todo.AssigneeEmployeeID, timeString(todo.CreatedAt), timeString(todo.UpdatedAt))
	return err
}

// GetChairmanTodo 根据 ID 读取董事长待办。
func (s *SQLiteStore) GetChairmanTodo(ctx context.Context, id domain.ID) (domain.ChairmanTodo, error) {
	if err := ctx.Err(); err != nil {
		return domain.ChairmanTodo{}, err
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM chairman_todos WHERE id = ?`, id).Scan(&value); err != nil {
		return domain.ChairmanTodo{}, sqliteNotFound(err)
	}
	var todo domain.ChairmanTodo
	if err := json.Unmarshal([]byte(value), &todo); err != nil {
		return domain.ChairmanTodo{}, err
	}
	return todo, nil
}

// ListChairmanTodos 按过滤条件返回董事长待办。
func (s *SQLiteStore) ListChairmanTodos(ctx context.Context, filter domain.ChairmanTodoFilter) ([]domain.ChairmanTodo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT value_json FROM chairman_todos`
	var clauses []string
	var args []any
	if !filter.IncludeArchived {
		clauses = append(clauses, `status <> ?`)
		args = append(args, domain.ChairmanTodoStatusArchived)
	}
	if filter.Status != "" {
		clauses = append(clauses, `status = ?`)
		args = append(args, filter.Status)
	}
	if filter.Priority != "" {
		clauses = append(clauses, `priority = ?`)
		args = append(args, filter.Priority)
	}
	if filter.AssigneeEmployeeID != "" {
		clauses = append(clauses, `assignee_employee_id = ?`)
		args = append(args, filter.AssigneeEmployeeID)
	}
	if len(clauses) > 0 {
		query += ` WHERE ` + strings.Join(clauses, ` AND `)
	}
	query += ` ORDER BY created_at, id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	todos := make([]domain.ChairmanTodo, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var todo domain.ChairmanTodo
		if err := json.Unmarshal([]byte(value), &todo); err != nil {
			return nil, err
		}
		todos = append(todos, todo)
	}
	return todos, rows.Err()
}

// UpdateChairmanTodo 持久化董事长待办变更。
func (s *SQLiteStore) UpdateChairmanTodo(ctx context.Context, todo domain.ChairmanTodo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(todo)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE chairman_todos SET value_json = ?, status = ?, priority = ?, assignee_employee_id = ?, updated_at = ? WHERE id = ?`,
		value, todo.Status, todo.Priority, todo.AssigneeEmployeeID, timeString(todo.UpdatedAt), todo.ID)
	return sqliteRequireAffected(result, err)
}

// CreateReminderTask 持久化一条提醒调度任务。
func (s *SQLiteStore) CreateReminderTask(ctx context.Context, task domain.ReminderTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(task)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO reminder_tasks(id, value_json, status, schedule_type, conversation_id, target_agent_id, target_employee_id, next_remind_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.ID, value, task.Status, task.ScheduleType, task.ConversationID, task.TargetAgentID, task.TargetEmployeeID,
		timeString(task.NextRemindAt), timeString(task.CreatedAt), timeString(task.UpdatedAt))
	return err
}

// GetReminderTask 根据 ID 读取提醒调度任务。
func (s *SQLiteStore) GetReminderTask(ctx context.Context, id domain.ID) (domain.ReminderTask, error) {
	if err := ctx.Err(); err != nil {
		return domain.ReminderTask{}, err
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM reminder_tasks WHERE id = ?`, id).Scan(&value); err != nil {
		return domain.ReminderTask{}, sqliteNotFound(err)
	}
	var task domain.ReminderTask
	if err := json.Unmarshal([]byte(value), &task); err != nil {
		return domain.ReminderTask{}, err
	}
	return task, nil
}

// ListReminderTasks 按过滤条件返回提醒调度任务。
func (s *SQLiteStore) ListReminderTasks(ctx context.Context, filter domain.ReminderTaskFilter) ([]domain.ReminderTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT value_json FROM reminder_tasks`
	var clauses []string
	var args []any
	if !filter.IncludeArchived {
		clauses = append(clauses, `status <> ?`)
		args = append(args, domain.ReminderTaskStatusArchived)
	}
	if filter.Status != "" {
		clauses = append(clauses, `status = ?`)
		args = append(args, filter.Status)
	}
	if filter.ConversationID != "" {
		clauses = append(clauses, `conversation_id = ?`)
		args = append(args, filter.ConversationID)
	}
	if filter.TargetAgentID != "" {
		clauses = append(clauses, `target_agent_id = ?`)
		args = append(args, filter.TargetAgentID)
	}
	if filter.TargetEmployeeID != "" {
		clauses = append(clauses, `target_employee_id = ?`)
		args = append(args, filter.TargetEmployeeID)
	}
	if len(clauses) > 0 {
		query += ` WHERE ` + strings.Join(clauses, ` AND `)
	}
	query += ` ORDER BY next_remind_at, id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReminderTasks(rows)
}

// ListDueReminderTasks 返回已到期且仍处于 active 状态的提醒调度任务。
func (s *SQLiteStore) ListDueReminderTasks(ctx context.Context, before time.Time) ([]domain.ReminderTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM reminder_tasks WHERE status = ? AND next_remind_at <= ? ORDER BY next_remind_at, id`,
		domain.ReminderTaskStatusActive, timeString(before))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReminderTasks(rows)
}

// UpdateReminderTask 持久化提醒调度任务变更。
func (s *SQLiteStore) UpdateReminderTask(ctx context.Context, task domain.ReminderTask) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(task)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE reminder_tasks SET value_json = ?, status = ?, schedule_type = ?, conversation_id = ?, target_agent_id = ?, target_employee_id = ?, next_remind_at = ?, updated_at = ? WHERE id = ?`,
		value, task.Status, task.ScheduleType, task.ConversationID, task.TargetAgentID, task.TargetEmployeeID, timeString(task.NextRemindAt), timeString(task.UpdatedAt), task.ID)
	return sqliteRequireAffected(result, err)
}

func scanReminderTasks(rows *sql.Rows) ([]domain.ReminderTask, error) {
	tasks := make([]domain.ReminderTask, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var task domain.ReminderTask
		if err := json.Unmarshal([]byte(value), &task); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

// CreateAudioRecording 持久化一条本机录音记录。
func (s *SQLiteStore) CreateAudioRecording(ctx context.Context, recording domain.AudioRecording) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(recording)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO audio_recordings(id, value_json, status, started_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		recording.ID, value, recording.Status, timeString(recording.StartedAt), timeString(recording.UpdatedAt))
	return err
}

// GetAudioRecording 根据 ID 读取本机录音记录。
func (s *SQLiteStore) GetAudioRecording(ctx context.Context, id domain.ID) (domain.AudioRecording, error) {
	if err := ctx.Err(); err != nil {
		return domain.AudioRecording{}, err
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value_json FROM audio_recordings WHERE id = ?`, id).Scan(&value); err != nil {
		return domain.AudioRecording{}, sqliteNotFound(err)
	}
	var recording domain.AudioRecording
	if err := json.Unmarshal([]byte(value), &recording); err != nil {
		return domain.AudioRecording{}, err
	}
	return recording, nil
}

// ListAudioRecordings 按过滤条件返回本机录音记录。
func (s *SQLiteStore) ListAudioRecordings(ctx context.Context, filter domain.AudioRecordingFilter) ([]domain.AudioRecording, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT value_json FROM audio_recordings`
	var args []any
	if filter.Status != "" {
		query += ` WHERE status = ?`
		args = append(args, filter.Status)
	}
	query += ` ORDER BY started_at DESC, id DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recordings := make([]domain.AudioRecording, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var recording domain.AudioRecording
		if err := json.Unmarshal([]byte(value), &recording); err != nil {
			return nil, err
		}
		recordings = append(recordings, recording)
	}
	return recordings, rows.Err()
}

// UpdateAudioRecording 持久化本机录音记录变更。
func (s *SQLiteStore) UpdateAudioRecording(ctx context.Context, recording domain.AudioRecording) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := marshalJSON(recording)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE audio_recordings SET value_json = ?, status = ?, updated_at = ? WHERE id = ?`,
		value, recording.Status, timeString(recording.UpdatedAt), recording.ID)
	return sqliteRequireAffected(result, err)
}

// AddAudioRecordingSegment 追加一条录音分段转写。
func (s *SQLiteStore) AddAudioRecordingSegment(ctx context.Context, segment domain.AudioRecordingSegment) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.GetAudioRecording(ctx, segment.RecordingID); err != nil {
		return err
	}
	value, err := marshalJSON(segment)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO audio_recording_segments(id, recording_id, segment_index, value_json, created_at) VALUES (?, ?, ?, ?, ?)`,
		segment.ID, segment.RecordingID, segment.Index, value, timeString(segment.CreatedAt))
	return err
}

// ListAudioRecordingSegments 按分段顺序返回某条录音的转写分段。
func (s *SQLiteStore) ListAudioRecordingSegments(ctx context.Context, recordingID domain.ID) ([]domain.AudioRecordingSegment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM audio_recording_segments WHERE recording_id = ? ORDER BY segment_index, id`, recordingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	segments := make([]domain.AudioRecordingSegment, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var segment domain.AudioRecordingSegment
		if err := json.Unmarshal([]byte(value), &segment); err != nil {
			return nil, err
		}
		segments = append(segments, segment)
	}
	return segments, rows.Err()
}

func (s *SQLiteStore) AppendEvent(ctx context.Context, event domain.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if event.ConversationID == "" {
		run, err := s.GetRun(ctx, event.RunID)
		if err != nil {
			return err
		}
		event.ConversationID = run.ConversationID
	}
	value, err := marshalJSON(event)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO events(id, run_id, conversation_id, type, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		event.ID, event.RunID, event.ConversationID, event.Type, value, timeString(event.CreatedAt)); err != nil {
		return err
	}
	var runValue string
	if err := tx.QueryRowContext(ctx, `SELECT value_json FROM runs WHERE id = ?`, event.RunID).Scan(&runValue); err != nil {
		return sqliteNotFound(err)
	}
	var run domain.Run
	if err := json.Unmarshal([]byte(runValue), &run); err != nil {
		return err
	}
	if run.TurnID != "" {
		copy := event
		item := domain.ConversationItem{
			ID: domain.ID("item-" + string(event.ID)), ConversationID: event.ConversationID,
			TurnID: run.TurnID, RunID: run.ID, AgentID: run.AgentID,
			Kind: domain.ConversationItemEvent, Event: &copy, CreatedAt: event.CreatedAt,
		}
		itemValue, err := marshalJSON(item)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO conversation_items(id, conversation_id, turn_id, run_id, kind, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			item.ID, item.ConversationID, item.TurnID, item.RunID, item.Kind, itemValue, timeString(item.CreatedAt)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) ListRunEvents(ctx context.Context, runID domain.ID) ([]domain.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value_json FROM events WHERE run_id = ? ORDER BY created_at, id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []domain.Event
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		var event domain.Event
		if err := json.Unmarshal([]byte(value), &event); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *SQLiteStore) ListConversationEventsAfter(ctx context.Context, conversationID domain.ID, sequence int64) ([]domain.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT sequence, value_json FROM conversation_items WHERE conversation_id = ? AND sequence > ? ORDER BY sequence`,
		conversationID, sequence)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]domain.ConversationItem, 0)
	for rows.Next() {
		var itemSequence int64
		var value string
		if err := rows.Scan(&itemSequence, &value); err != nil {
			return nil, err
		}
		var item domain.ConversationItem
		if err := json.Unmarshal([]byte(value), &item); err != nil {
			return nil, err
		}
		item.Sequence = itemSequence
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return conversationEventsAfter(items, sequence), nil
}

func (s *SQLiteStore) GetSettings(ctx context.Context) (domain.Settings, error) {
	if err := ctx.Err(); err != nil {
		return domain.Settings{}, err
	}
	return normalizeSettings(s.settings), nil
}

func (s *SQLiteStore) SaveSettings(ctx context.Context, settings domain.Settings) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.settings = normalizeSettings(settings)
	return s.saveSettings()
}

func (s *SQLiteStore) UpdateSettings(ctx context.Context, update func(domain.Settings) (domain.Settings, error)) (domain.Settings, error) {
	if err := ctx.Err(); err != nil {
		return domain.Settings{}, err
	}
	next, err := update(normalizeSettings(s.settings))
	if err != nil {
		return domain.Settings{}, err
	}
	s.settings = normalizeSettings(next)
	if err := s.saveSettings(); err != nil {
		return domain.Settings{}, err
	}
	return s.settings, nil
}

func (s *SQLiteStore) AppendSelfReview(ctx context.Context, conversationID domain.ID, content string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if _, err := s.GetConversation(ctx, conversationID); err != nil {
		return "", err
	}
	if strings.TrimSpace(content) == "" {
		return "", nil
	}
	path := filepath.Join(filepath.Dir(s.configPath), "self-review-"+string(conversationID)+".md")
	entry := fmt.Sprintf("## Self Review %s\n\n%s\n\n", time.Now().Format(time.RFC3339), strings.TrimSpace(content))
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path, os.WriteFile(path, []byte("# Self Review\n\n"+entry), 0644)
	} else if err != nil {
		return "", err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	defer file.Close()
	_, err = file.WriteString(entry)
	return path, err
}

func (s *SQLiteStore) loadSettings() error {
	if s.configPath == "" {
		return nil
	}
	data, err := os.ReadFile(s.configPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	settings := domain.DefaultSettings()
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return err
	}
	normalized := normalizeSettings(settings)
	s.settings = normalized
	if !reflect.DeepEqual(settings, normalized) {
		return s.saveSettings()
	}
	return nil
}

func (s *SQLiteStore) saveSettings() error {
	if s.configPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.configPath), 0755); err != nil {
		return err
	}
	data, err := yaml.Marshal(s.settings)
	if err != nil {
		return err
	}
	// Windows: 确保文件可写，避免因只读属性导致写入失败
	if _, err := os.Stat(s.configPath); err == nil {
		os.Chmod(s.configPath, 0600)
	}
	return os.WriteFile(s.configPath, data, 0600)
}

func marshalJSON(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func timeString(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func sqliteNotFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func sqliteRequireAffected(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
