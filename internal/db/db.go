package db

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/AnimatedGTVR/xta-server/internal/model"
	_ "modernc.org/sqlite"
)

type DB struct {
	sql *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS orgs (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    org_id TEXT NOT NULL REFERENCES orgs(id),
    username TEXT NOT NULL,
    email TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'user',
    created_at INTEGER NOT NULL,
    disabled INTEGER NOT NULL DEFAULT 0,
    UNIQUE(org_id, username),
    UNIQUE(org_id, email)
);

CREATE TABLE IF NOT EXISTS machines (
    id TEXT PRIMARY KEY,
    org_id TEXT NOT NULL REFERENCES orgs(id),
    machine_id TEXT NOT NULL UNIQUE,
    hostname TEXT NOT NULL,
    os TEXT NOT NULL DEFAULT '',
    enrolled_at INTEGER NOT NULL,
    last_heartbeat INTEGER,
    active INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS enrollment_tokens (
    id TEXT PRIMARY KEY,
    org_id TEXT NOT NULL REFERENCES orgs(id),
    token_hash TEXT NOT NULL UNIQUE,
    label TEXT NOT NULL DEFAULT '',
    used INTEGER NOT NULL DEFAULT 0,
    single_use INTEGER NOT NULL DEFAULT 1,
    expires_at INTEGER,
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS refresh_tokens (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    machine_id TEXT NOT NULL DEFAULT '',
    token_hash TEXT NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL,
    used INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS policies (
    id TEXT PRIMARY KEY,
    org_id TEXT NOT NULL REFERENCES orgs(id),
    machine_id TEXT NOT NULL DEFAULT '',
    policy_json TEXT NOT NULL DEFAULT '{}',
    revision TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE(org_id, machine_id)
);

PRAGMA journal_mode=WAL;
PRAGMA foreign_keys=ON;
`

func Open(path string) (*DB, error) {
	sqlDB, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	sqlDB.SetMaxOpenConns(1) // SQLite is single-writer
	if _, err := sqlDB.Exec(schema); err != nil {
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &DB{sql: sqlDB}, nil
}

func (d *DB) Close() error { return d.sql.Close() }

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func newID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		// Fallback: time-based (should never happen)
		now := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(now >> (i * 8))
		}
	}
	return hex.EncodeToString(b)
}

// ── Orgs ──────────────────────────────────────────────────────────────────────

func (d *DB) CreateOrg(name, displayName string) (*model.Org, error) {
	o := &model.Org{
		ID:          newID(),
		Name:        name,
		DisplayName: displayName,
		CreatedAt:   time.Now().Unix(),
	}
	_, err := d.sql.Exec(
		`INSERT INTO orgs (id, name, display_name, created_at) VALUES (?,?,?,?)`,
		o.ID, o.Name, o.DisplayName, o.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return o, nil
}

func (d *DB) GetOrg(id string) (*model.Org, error) {
	return scanOrg(d.sql.QueryRow(`SELECT id,name,display_name,created_at FROM orgs WHERE id=?`, id))
}

func (d *DB) GetOrgByName(name string) (*model.Org, error) {
	return scanOrg(d.sql.QueryRow(`SELECT id,name,display_name,created_at FROM orgs WHERE name=?`, name))
}

func (d *DB) ListOrgs() ([]*model.Org, error) {
	rows, err := d.sql.Query(`SELECT id,name,display_name,created_at FROM orgs ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.Org, 0)
	for rows.Next() {
		o, err := scanOrg(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

type orgScanner interface {
	Scan(dest ...any) error
}

func scanOrg(row orgScanner) (*model.Org, error) {
	var o model.Org
	if err := row.Scan(&o.ID, &o.Name, &o.DisplayName, &o.CreatedAt); err != nil {
		return nil, err
	}
	return &o, nil
}

// ── Users ─────────────────────────────────────────────────────────────────────

func (d *DB) CreateUser(orgID, username, email, passwordHash, role string) (*model.User, error) {
	u := &model.User{
		ID:           newID(),
		OrgID:        orgID,
		Username:     username,
		Email:        email,
		PasswordHash: passwordHash,
		Role:         role,
		CreatedAt:    time.Now().Unix(),
	}
	_, err := d.sql.Exec(
		`INSERT INTO users (id,org_id,username,email,password_hash,role,created_at,disabled) VALUES (?,?,?,?,?,?,?,0)`,
		u.ID, u.OrgID, u.Username, u.Email, u.PasswordHash, u.Role, u.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (d *DB) GetUserByUsername(orgID, username string) (*model.User, error) {
	return scanUser(d.sql.QueryRow(
		`SELECT id,org_id,username,email,password_hash,role,created_at,disabled FROM users WHERE org_id=? AND username=?`,
		orgID, username,
	))
}

func (d *DB) GetUserByEmail(orgID, email string) (*model.User, error) {
	return scanUser(d.sql.QueryRow(
		`SELECT id,org_id,username,email,password_hash,role,created_at,disabled FROM users WHERE org_id=? AND email=?`,
		orgID, email,
	))
}

func (d *DB) GetUser(id string) (*model.User, error) {
	return scanUser(d.sql.QueryRow(
		`SELECT id,org_id,username,email,password_hash,role,created_at,disabled FROM users WHERE id=?`, id,
	))
}

func (d *DB) ListUsers(orgID string) ([]*model.User, error) {
	rows, err := d.sql.Query(
		`SELECT id,org_id,username,email,password_hash,role,created_at,disabled FROM users WHERE org_id=? ORDER BY username`,
		orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (d *DB) DisableUser(id string) error {
	_, err := d.sql.Exec(`UPDATE users SET disabled=1 WHERE id=?`, id)
	return err
}

func (d *DB) EnableUser(id string) error {
	_, err := d.sql.Exec(`UPDATE users SET disabled=0 WHERE id=?`, id)
	return err
}

func (d *DB) UpdateUserRole(id, role string) error {
	_, err := d.sql.Exec(`UPDATE users SET role=? WHERE id=?`, role, id)
	return err
}

type userScanner interface {
	Scan(dest ...any) error
}

func scanUser(row userScanner) (*model.User, error) {
	var u model.User
	var disabled int
	if err := row.Scan(&u.ID, &u.OrgID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt, &disabled); err != nil {
		return nil, err
	}
	u.Disabled = disabled != 0
	return &u, nil
}

// ── Machines ──────────────────────────────────────────────────────────────────

func (d *DB) CreateMachine(orgID, machineID, hostname, osStr string) (*model.Machine, error) {
	m := &model.Machine{
		ID:         newID(),
		OrgID:      orgID,
		MachineID:  machineID,
		Hostname:   hostname,
		OS:         osStr,
		EnrolledAt: time.Now().Unix(),
		Active:     true,
	}
	_, err := d.sql.Exec(
		`INSERT INTO machines (id,org_id,machine_id,hostname,os,enrolled_at,active) VALUES (?,?,?,?,?,?,1)`,
		m.ID, m.OrgID, m.MachineID, m.Hostname, m.OS, m.EnrolledAt,
	)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (d *DB) GetMachineByMachineID(machineID string) (*model.Machine, error) {
	return scanMachine(d.sql.QueryRow(
		`SELECT id,org_id,machine_id,hostname,os,enrolled_at,last_heartbeat,active FROM machines WHERE machine_id=?`,
		machineID,
	))
}

func (d *DB) UpdateHeartbeat(machineID string) error {
	_, err := d.sql.Exec(`UPDATE machines SET last_heartbeat=? WHERE machine_id=?`, time.Now().Unix(), machineID)
	return err
}

func (d *DB) ListMachines(orgID string) ([]*model.Machine, error) {
	rows, err := d.sql.Query(
		`SELECT id,org_id,machine_id,hostname,os,enrolled_at,last_heartbeat,active FROM machines WHERE org_id=? ORDER BY enrolled_at DESC`,
		orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.Machine, 0)
	for rows.Next() {
		m, err := scanMachine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type machineScanner interface {
	Scan(dest ...any) error
}

func scanMachine(row machineScanner) (*model.Machine, error) {
	var m model.Machine
	var active int
	if err := row.Scan(&m.ID, &m.OrgID, &m.MachineID, &m.Hostname, &m.OS, &m.EnrolledAt, &m.LastHeartbeat, &active); err != nil {
		return nil, err
	}
	m.Active = active != 0
	return &m, nil
}

// ── Enrollment tokens ─────────────────────────────────────────────────────────

func (d *DB) CreateEnrollmentToken(orgID, rawToken, label string, singleUse bool, expiresAt *int64) (*model.EnrollmentToken, error) {
	t := &model.EnrollmentToken{
		ID:        newID(),
		OrgID:     orgID,
		Label:     label,
		SingleUse: singleUse,
		CreatedAt: time.Now().Unix(),
		ExpiresAt: expiresAt,
	}
	_, err := d.sql.Exec(
		`INSERT INTO enrollment_tokens (id,org_id,token_hash,label,used,single_use,expires_at,created_at) VALUES (?,?,?,?,0,?,?,?)`,
		t.ID, t.OrgID, hashToken(rawToken), t.Label, boolInt(singleUse), expiresAt, t.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return t, nil
}

func (d *DB) GetEnrollmentTokenByRaw(rawToken string) (*model.EnrollmentToken, error) {
	var t model.EnrollmentToken
	var singleUse, used int
	err := d.sql.QueryRow(
		`SELECT id,org_id,label,used,single_use,expires_at,created_at FROM enrollment_tokens WHERE token_hash=?`,
		hashToken(rawToken),
	).Scan(&t.ID, &t.OrgID, &t.Label, &used, &singleUse, &t.ExpiresAt, &t.CreatedAt)
	if err != nil {
		return nil, err
	}
	t.Used = used != 0
	t.SingleUse = singleUse != 0
	return &t, nil
}

func (d *DB) MarkEnrollmentTokenUsed(id string) error {
	_, err := d.sql.Exec(`UPDATE enrollment_tokens SET used=1 WHERE id=?`, id)
	return err
}

func (d *DB) ListEnrollmentTokens(orgID string) ([]*model.EnrollmentToken, error) {
	rows, err := d.sql.Query(
		`SELECT id,org_id,label,used,single_use,expires_at,created_at FROM enrollment_tokens WHERE org_id=? ORDER BY created_at DESC`,
		orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.EnrollmentToken, 0)
	for rows.Next() {
		var t model.EnrollmentToken
		var singleUse, used int
		if err := rows.Scan(&t.ID, &t.OrgID, &t.Label, &used, &singleUse, &t.ExpiresAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.Used = used != 0
		t.SingleUse = singleUse != 0
		out = append(out, &t)
	}
	return out, rows.Err()
}

// ── Refresh tokens ────────────────────────────────────────────────────────────

func (d *DB) CreateRefreshToken(userID, machineID, rawToken string, expiresAt int64) error {
	_, err := d.sql.Exec(
		`INSERT INTO refresh_tokens (id,user_id,machine_id,token_hash,expires_at,used) VALUES (?,?,?,?,?,0)`,
		newID(), userID, machineID, hashToken(rawToken), expiresAt,
	)
	return err
}

func (d *DB) ConsumeRefreshToken(rawToken string) (*model.RefreshToken, error) {
	var rt model.RefreshToken
	var used int
	err := d.sql.QueryRow(
		`SELECT id,user_id,machine_id,expires_at,used FROM refresh_tokens WHERE token_hash=?`,
		hashToken(rawToken),
	).Scan(&rt.ID, &rt.UserID, &rt.MachineID, &rt.ExpiresAt, &used)
	if err != nil {
		return nil, err
	}
	if used != 0 {
		return nil, fmt.Errorf("refresh token already used")
	}
	_, err = d.sql.Exec(`UPDATE refresh_tokens SET used=1 WHERE id=?`, rt.ID)
	if err != nil {
		return nil, err
	}
	return &rt, nil
}

// ── Policies ──────────────────────────────────────────────────────────────────

func (d *DB) UpsertPolicy(orgID, machineID, policyJSON, revision string) error {
	now := time.Now().Unix()
	_, err := d.sql.Exec(`
		INSERT INTO policies (id,org_id,machine_id,policy_json,revision,updated_at)
		VALUES (?,?,?,?,?,?)
		ON CONFLICT(org_id,machine_id) DO UPDATE SET policy_json=excluded.policy_json, revision=excluded.revision, updated_at=excluded.updated_at
	`, newID(), orgID, machineID, policyJSON, revision, now)
	return err
}

func (d *DB) GetPolicy(orgID, machineID string) (*model.Policy, error) {
	var p model.Policy
	err := d.sql.QueryRow(
		`SELECT id,org_id,machine_id,policy_json,revision,updated_at FROM policies WHERE org_id=? AND machine_id=?`,
		orgID, machineID,
	).Scan(&p.ID, &p.OrgID, &p.MachineID, &p.PolicyJSON, &p.Revision, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
