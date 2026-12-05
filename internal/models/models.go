package models

import (
	"time"
)

type Auth struct {
	ID               uint64 `json:"id" gorm:"primaryKey"`
	Email            string `json:"email" gorm:"unique;not null"`
	PasswordHash     string `json:"-" gorm:"not null"`
	TwoFactorSecret  string `json:"-" gorm:"size:128"`
	TwoFactorEnabled bool   `json:"two_factor_enabled" gorm:"default:false"`
	FirstSession     bool   `json:"first_session" gorm:"default:true"`
	FullProfile      bool   `json:"full_profile" gorm:"default:false"`
	EmailConfirmed   bool   `json:"email_confirmed" gorm:"default:false"`
	Active           bool   `json:"active" gorm:"default:true"`

	Token string `json:"token" gorm:"-"`

	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

type User struct {
	ID        uint64 `json:"id" gorm:"primaryKey"`
	AuthID    uint64 `json:"auth_id" gorm:"not null;uniqueIndex"`
	FirstName string `json:"first_name" gorm:"not null;size:100"`
	LastName  string `json:"last_name" gorm:"not null;size:100"`

	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime"`

	Auth Auth `json:"-" gorm:"foreignKey:AuthID"`
}

type Project struct {
	ID            uint64 `json:"id" gorm:"primaryKey"`
	AuthID        uint64 `json:"auth_id" gorm:"not null;index:idx_projects_auth_created,priority:1"`
	RepoGithubID  int64  `json:"repo_github_id" gorm:"not null;uniqueIndex:idx_repo_branch"`
	RepoFullName  string `json:"repo_full_name" gorm:"not null"`
	Branch        string `json:"branch" gorm:"not null;default:'main';uniqueIndex:idx_repo_branch"`
	DeployCommand string `json:"deploy_command" gorm:"not null"`
	WebhookSecret string `json:"-" gorm:"not null"`
	Active        bool   `json:"active" gorm:"not null;default:true"`

	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime;index:idx_projects_auth_created,priority:2,sort:desc"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime"`

	Auth        Auth         `json:"-" gorm:"foreignKey:AuthID;constraint:OnDelete:CASCADE;"`
	Deployments []Deployment `json:"deployments,omitempty" gorm:"foreignKey:ProjectID"`
}

type Deployment struct {
	ID            uint64     `json:"id" gorm:"primaryKey;index:idx_deployments_project_started,priority:3,sort:desc"`
	ProjectID     uint64     `json:"project_id" gorm:"not null;index:idx_deployments_project_started,priority:1"`
	CommitHash    string     `json:"commit_hash" gorm:"not null"`
	CommitMessage string     `json:"commit_message"`
	Pusher        string     `json:"pusher"`
	Status        string     `json:"status" gorm:"not null;default:'pending';index"`
	ExitCode      int        `json:"exit_code"`
	DurationMs    int64      `json:"duration_ms"`
	StartedAt     time.Time  `json:"started_at" gorm:"autoCreateTime;index:idx_deployments_project_started,priority:2,sort:desc"`
	FinishedAt    *time.Time `json:"finished_at"`

	Project Project         `json:"-" gorm:"foreignKey:ProjectID;constraint:OnDelete:CASCADE;"`
	Logs    []DeploymentLog `json:"logs,omitempty" gorm:"foreignKey:DeploymentID"`
}

type DeploymentLog struct {
	ID           uint64    `json:"id" gorm:"primaryKey;index:idx_deployment_logs_dep_line,priority:3"`
	DeploymentID uint64    `json:"deployment_id" gorm:"not null;index:idx_deployment_logs_dep_line,priority:1"`
	LineNumber   int       `json:"line_number" gorm:"not null;index:idx_deployment_logs_dep_line,priority:2"`
	Stream       string    `json:"stream" gorm:"not null;size:16;default:'stdout'"`
	Message      string    `json:"message" gorm:"type:text;not null"`
	CreatedAt    time.Time `json:"created_at" gorm:"autoCreateTime"`

	Deployment Deployment `json:"-" gorm:"foreignKey:DeploymentID;constraint:OnDelete:CASCADE;"`
}

var Models = []any{
	&Auth{},
	&User{},
	&Project{},
	&Deployment{},
	&DeploymentLog{},
}
