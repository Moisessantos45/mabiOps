package projects

import (
	"context"
	"fmt"
	"mabiOps/internal/models"
	"strings"
	"time"
)

const (
	DeployStatusPending = "pending"
	DeployStatusRunning = "running"
	DeployStatusSuccess = "success"
	DeployStatusFailed  = "failed"

	LogStreamStdout = "stdout"
	LogStreamStderr = "stderr"
	LogStreamSystem = "system"
)

type Item struct {
	ID            uint64 `json:"id"`
	RepoGithubID  int64  `json:"repo_github_id"`
	RepoFullName  string `json:"repo_full_name"`
	Branch        string `json:"branch"`
	DeployCommand string `json:"deploy_command"`
	Active        bool   `json:"active"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PaginatedItem struct {
	Data     []Item            `json:"data"`
	Paginate models.Pagination `json:"paginate"`
}

type DeploymentSummary struct {
	ID            uint64     `json:"id"`
	ProjectID     uint64     `json:"project_id"`
	CommitHash    string     `json:"commit_hash"`
	CommitMessage string     `json:"commit_message"`
	Pusher        string     `json:"pusher"`
	Status        string     `json:"status"`
	ExitCode      int        `json:"exit_code"`
	DurationMs    int64      `json:"duration_ms"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
}

type PaginatedDeployments struct {
	Data     []DeploymentSummary `json:"data"`
	Paginate models.Pagination   `json:"paginate"`
}

type Repository interface {
	GetAll(ctx context.Context, authID uint64, offset, limit int) ([]Item, int64, error)
	GetByID(ctx context.Context, authID, id uint64) (*Item, error)
	GetActiveByRepoAndBranch(ctx context.Context, repoGithubID int64, branch string) (*models.Project, error)
	Create(ctx context.Context, project *models.Project) error
	Update(ctx context.Context, authID uint64, id uint64, data map[string]any) error
	UpdateStatus(ctx context.Context, authID, id uint64, active bool) error
	Delete(ctx context.Context, authID, id uint64) error

	CreateDeployment(ctx context.Context, deployment *models.Deployment) error
	UpdateDeployment(ctx context.Context, id uint64, data map[string]any) error
	AddDeploymentLog(ctx context.Context, entry *models.DeploymentLog) error
	GetDeploymentsByProject(ctx context.Context, authID, projectID uint64, offset, limit int) ([]DeploymentSummary, int64, error)
	GetDeploymentByID(ctx context.Context, authID, projectID, deploymentID uint64) (*models.Deployment, error)
	GetDeploymentLogs(ctx context.Context, authID, projectID, deploymentID uint64) ([]models.DeploymentLog, error)
}

type Service interface {
	GetAll(ctx context.Context, authID uint64, page int, pageSize int) (*PaginatedItem, error)
	GetByID(ctx context.Context, authID uint64, id uint64) (*Item, error)
	GetActiveByRepoAndBranch(ctx context.Context, repoGithubID int64, branch string) (*models.Project, error)
	Create(ctx context.Context, authID uint64, repoGithubID int64, repoFullName string, branch string, deployCommand string, active *bool) (*models.Project, string, error)
	Update(ctx context.Context, authID uint64, id uint64, repoFullName *string, branch *string, deployCommand *string, totpCode string) error
	UpdateStatus(ctx context.Context, authID uint64, id uint64, totpCode string) error
	Delete(ctx context.Context, authID uint64, id uint64, totpCode string) error

	CreateDeployment(ctx context.Context, projectID uint64, commitHash, commitMessage, pusher string) (*models.Deployment, error)
	UpdateDeployment(ctx context.Context, id uint64, data map[string]any) error
	AddDeploymentLog(ctx context.Context, deploymentID uint64, lineNumber int, stream, message string) error
	GetDeploymentsByProject(ctx context.Context, authID, projectID uint64, page, pageSize int) (*PaginatedDeployments, error)
	GetDeploymentByID(ctx context.Context, authID, projectID, deploymentID uint64) (*models.Deployment, error)
	GetDeploymentLogs(ctx context.Context, authID, projectID, deploymentID uint64) ([]models.DeploymentLog, error)
}

func New(authID uint64, repoGithubID int64, repoFullName string, branch string, deployCommand string, webhookSecret string, active *bool) (*models.Project, error) {

	if authID == 0 {
		return nil, fmt.Errorf("authID cannot be zero")
	}

	if repoGithubID == 0 {
		return nil, fmt.Errorf("repoGithubID cannot be zero")
	}

	if strings.TrimSpace(repoFullName) == "" {
		return nil, fmt.Errorf("repoFullName cannot be empty")
	}

	if strings.TrimSpace(branch) == "" {
		return nil, fmt.Errorf("branch cannot be empty")
	}

	if strings.TrimSpace(deployCommand) == "" {
		return nil, fmt.Errorf("deployCommand cannot be empty")
	}

	if strings.TrimSpace(webhookSecret) == "" {
		return nil, fmt.Errorf("webhookSecret cannot be empty")
	}

	if active == nil {
		defaultActive := true
		active = &defaultActive
	}

	return &models.Project{
		AuthID:        authID,
		RepoGithubID:  repoGithubID,
		RepoFullName:  repoFullName,
		Branch:        branch,
		DeployCommand: deployCommand,
		WebhookSecret: webhookSecret,
		Active:        *active,
	}, nil
}

func BuildUpdateData(repoFullName *string, branch *string, deployCommand *string) map[string]any {
	data := make(map[string]any)

	if repoFullName != nil {
		data["repo_full_name"] = *repoFullName
	}

	if branch != nil {
		data["branch"] = *branch
	}

	if deployCommand != nil {
		data["deploy_command"] = *deployCommand
	}

	return data
}
