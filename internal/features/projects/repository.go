package projects

import (
	"context"
	"errors"
	"mabiOps/internal/models"
	"mabiOps/internal/shared/errorsx"
	"mabiOps/internal/shared/helper"

	"gorm.io/gorm"
)

type PostgresRepository struct {
	db *gorm.DB
}

func NewPostgresRepository(db *gorm.DB) Repository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) WithTransaction(fn func(repo Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		txRepo := &PostgresRepository{db: tx}
		return fn(txRepo)
	})
}

func (r *PostgresRepository) GetAll(ctx context.Context, authID uint64, offset, limit int) ([]Item, int64, error) {
	var items []Item
	var total int64

	baseQuery := r.db.WithContext(ctx).Model(&models.Project{}).Where("auth_id = ?", authID)

	countQuery := baseQuery.Session(&gorm.Session{})
	dataQuery := baseQuery.Session(&gorm.Session{})

	if err := countQuery.Count(&total).Error; err != nil {
		return nil, 0, helper.TranslateDBError(err)
	}

	if total == 0 {
		return []Item{}, 0, nil
	}

	if err := dataQuery.
		Order("created_at DESC").
		Offset(offset).
		Limit(limit).
		Find(&items).Error; err != nil {
		return nil, 0, helper.TranslateDBError(err)
	}

	return items, total, nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, authID, id uint64) (*Item, error) {
	var item Item
	err := r.db.WithContext(ctx).
		Model(&models.Project{}).
		Where("id = ? AND auth_id = ?", id, authID).First(&item).Error

	if err != nil {
		if errors.Is(helper.TranslateDBError(err), errorsx.ErrNotFound) {
			return nil, nil
		}
		return nil, helper.TranslateDBError(err)
	}

	return &item, nil
}

func (r *PostgresRepository) GetActiveByRepoAndBranch(ctx context.Context, repoGithubID int64, branch string) (*models.Project, error) {
	var project models.Project
	err := r.db.WithContext(ctx).
		Where("repo_github_id = ? AND branch = ? AND active = ?", repoGithubID, branch, true).
		First(&project).Error

	if err != nil {
		if errors.Is(helper.TranslateDBError(err), errorsx.ErrNotFound) {
			return nil, nil
		}
		return nil, helper.TranslateDBError(err)
	}

	return &project, nil
}

func (r *PostgresRepository) Create(ctx context.Context, project *models.Project) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Create(project).Error)
}
func (r *PostgresRepository) Update(ctx context.Context, authID uint64, id uint64, data map[string]any) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Model(&models.Project{}).
		Where("id = ? AND auth_id = ?", id, authID).Updates(data).Error)
}
func (r *PostgresRepository) UpdateStatus(ctx context.Context, authID, id uint64, active bool) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Model(&models.Project{}).
		Where("id = ? AND auth_id = ?", id, authID).Update("active", active).Error)
}

func (r *PostgresRepository) Delete(ctx context.Context, authID, id uint64) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).
		Where("id = ? AND auth_id = ?", id, authID).
		Delete(&models.Project{}).Error)
}

func (r *PostgresRepository) CreateDeployment(ctx context.Context, deployment *models.Deployment) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Create(deployment).Error)
}

func (r *PostgresRepository) UpdateDeployment(ctx context.Context, id uint64, data map[string]any) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).
		Model(&models.Deployment{}).
		Where("id = ?", id).
		Updates(data).Error)
}

func (r *PostgresRepository) AddDeploymentLog(ctx context.Context, entry *models.DeploymentLog) error {
	return helper.TranslateDBError(r.db.WithContext(ctx).Create(entry).Error)
}

func (r *PostgresRepository) GetDeploymentsByProject(ctx context.Context, authID, projectID uint64, offset, limit int) ([]DeploymentSummary, int64, error) {
	var items []DeploymentSummary
	var total int64

	baseQuery := r.db.WithContext(ctx).
		Model(&models.Deployment{}).
		Joins("JOIN projects ON projects.id = deployments.project_id").
		Where("deployments.project_id = ? AND projects.auth_id = ?", projectID, authID)

	countQuery := baseQuery.Session(&gorm.Session{})
	dataQuery := baseQuery.Session(&gorm.Session{})

	if err := countQuery.Count(&total).Error; err != nil {
		return nil, 0, helper.TranslateDBError(err)
	}

	if total == 0 {
		return []DeploymentSummary{}, 0, nil
	}

	if err := dataQuery.
		Select(`
			deployments.id,
			deployments.project_id,
			deployments.commit_hash,
			deployments.commit_message,
			deployments.pusher,
			deployments.status,
			deployments.exit_code,
			deployments.duration_ms,
			deployments.started_at,
			deployments.finished_at
		`).
		Order("deployments.started_at DESC, deployments.id DESC").
		Offset(offset).
		Limit(limit).
		Find(&items).Error; err != nil {
		return nil, 0, helper.TranslateDBError(err)
	}

	return items, total, nil
}

func (r *PostgresRepository) GetDeploymentByID(ctx context.Context, authID, projectID, deploymentID uint64) (*models.Deployment, error) {
	var deployment models.Deployment
	err := r.db.WithContext(ctx).
		Model(&models.Deployment{}).
		Select("deployments.*").
		Joins("JOIN projects ON projects.id = deployments.project_id").
		Preload("Logs", func(db *gorm.DB) *gorm.DB {
			return db.Order("line_number ASC, id ASC")
		}).
		Where("deployments.id = ? AND deployments.project_id = ? AND projects.auth_id = ?", deploymentID, projectID, authID).
		First(&deployment).Error

	if err != nil {
		if errors.Is(helper.TranslateDBError(err), errorsx.ErrNotFound) {
			return nil, nil
		}
		return nil, helper.TranslateDBError(err)
	}

	return &deployment, nil
}

func (r *PostgresRepository) GetDeploymentLogs(ctx context.Context, authID, projectID, deploymentID uint64) ([]models.DeploymentLog, error) {
	var logs []models.DeploymentLog
	err := r.db.WithContext(ctx).
		Model(&models.DeploymentLog{}).
		Select("deployment_logs.*").
		Joins("JOIN deployments ON deployments.id = deployment_logs.deployment_id").
		Joins("JOIN projects ON projects.id = deployments.project_id").
		Where("deployment_logs.deployment_id = ? AND deployments.project_id = ? AND projects.auth_id = ?", deploymentID, projectID, authID).
		Order("deployment_logs.line_number ASC, deployment_logs.id ASC").
		Find(&logs).Error

	if err != nil {
		return nil, helper.TranslateDBError(err)
	}

	return logs, nil
}
