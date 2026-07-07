package model

type Org struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	CreatedAt   int64  `json:"created_at"`
}

type User struct {
	ID           string `json:"id"`
	OrgID        string `json:"org_id"`
	Username     string `json:"username"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	CreatedAt    int64  `json:"created_at"`
	Disabled     bool   `json:"disabled"`
}

type Machine struct {
	ID            string  `json:"id"`
	OrgID         string  `json:"org_id"`
	MachineID     string  `json:"machine_id"`
	Hostname      string  `json:"hostname"`
	OS            string  `json:"os"`
	EnrolledAt    int64   `json:"enrolled_at"`
	LastHeartbeat *int64  `json:"last_heartbeat,omitempty"`
	Active        bool    `json:"active"`
}

type EnrollmentToken struct {
	ID        string  `json:"id"`
	OrgID     string  `json:"org_id"`
	Label     string  `json:"label"`
	SingleUse bool    `json:"single_use"`
	Used      bool    `json:"used"`
	ExpiresAt *int64  `json:"expires_at,omitempty"`
	CreatedAt int64   `json:"created_at"`
}

type Policy struct {
	ID         string `json:"id"`
	OrgID      string `json:"org_id"`
	MachineID  string `json:"machine_id,omitempty"`
	PolicyJSON string `json:"policy_json"`
	Revision   string `json:"revision"`
	UpdatedAt  int64  `json:"updated_at"`
}

type RefreshToken struct {
	ID         string `json:"id"`
	UserID     string `json:"user_id"`
	MachineID  string `json:"machine_id"`
	TokenHash  string `json:"-"`
	ExpiresAt  int64  `json:"expires_at"`
	Used       bool   `json:"used"`
}
