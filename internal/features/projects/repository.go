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

	baseQuery := r.db.WithContext(ctx).Model(&Item{}).Where("id = ?", authID)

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
