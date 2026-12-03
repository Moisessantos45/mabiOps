package projects

import (
	"context"
	"mabiOps/internal/models"
	"mabiOps/internal/shared/errorsx"
	"mabiOps/internal/shared/utils"
	"math"
	"strings"
)

type UseCase struct {
	repo Repository
}

func NewUseCase(repo Repository) Service {
	return &UseCase{repo: repo}
}

func (u *UseCase) GetAll(ctx context.Context, authID uint64, page int, pageSize int) (*PaginatedItem, error) {
	if authID == 0 {
		return nil, errorsx.BadRequest("Parámetros inválidos")
	}

	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}

	offset := (page - 1) * pageSize
	result, total, err := u.repo.GetAll(ctx, authID, offset, pageSize)
	if err != nil {
		return nil, err
	}

	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if total > 0 && page > totalPages {
		return nil, errorsx.BadRequest("Página fuera de rango")
	}

	paginated := &PaginatedItem{
		Data: result,
		Paginate: models.Pagination{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
		},
	}

	return paginated, nil

}

func (u *UseCase) GetByID(ctx context.Context, authID, id uint64) (*Item, error) {
	if authID == 0 || id == 0 {
		return nil, errorsx.BadRequest("Parámetros inválidos")
	}

	project, err := u.repo.GetByID(ctx, authID, id)
	if err != nil {
		return nil, err
	}

	if project == nil {
		return nil, errorsx.NotFound("Proyecto no encontrado")
	}

	return project, nil
}

func (u *UseCase) GetActiveByRepoAndBranch(ctx context.Context, repoGithubID int64, branch string) (*models.Project, error) {
	if repoGithubID == 0 || strings.TrimSpace(branch) == "" {
		return nil, errorsx.BadRequest("Parámetros inválidos")
	}

	project, err := u.repo.GetActiveByRepoAndBranch(ctx, repoGithubID, branch)
	if err != nil {
		return nil, err
	}

	return project, nil
}

func (u *UseCase) Create(ctx context.Context, authID uint64, repoGithubID int64, repoFullName string, branch string, deployCommand string, active *bool) (*models.Project, string, error) {
	if authID == 0 {
		return nil, "", errorsx.BadRequest("Parámetros inválidos")
	}

	webhookSecret, err := utils.GenerateWebhookSecret()
	if err != nil {
		return nil, "", errorsx.Internal("Error generating webhook secret", err)
	}

	newProject, err := New(authID, repoGithubID, repoFullName, branch, deployCommand, webhookSecret, active)
	if err != nil {
		return nil, "", errorsx.BadRequest(err.Error())
	}

	if err := u.repo.Create(ctx, newProject); err != nil {
		return nil, "", err
	}

	return newProject, webhookSecret, nil

}

func (u *UseCase) Update(ctx context.Context, authID uint64, id uint64, repoFullName *string, branch *string, deployCommand *string) error {
	if authID == 0 || id == 0 {
		return errorsx.BadRequest("Parámetros inválidos")
	}

	data := BuildUpdateData(repoFullName, branch, deployCommand)
	if len(data) == 0 {
		return errorsx.BadRequest("No hay datos para actualizar")
	}

	if err := u.repo.Update(ctx, authID, id, data); err != nil {
		return err
	}

	return nil
}

func (u *UseCase) UpdateStatus(ctx context.Context, authID, id uint64) error {
	if authID == 0 || id == 0 {
		return errorsx.BadRequest("Parámetros inválidos")
	}

	project, err := u.repo.GetByID(ctx, authID, id)
	if err != nil {
		return err
	}

	if project == nil {
		return errorsx.NotFound("Proyecto no encontrado")
	}

	newStatus := !project.Active

	if err := u.repo.UpdateStatus(ctx, authID, id, newStatus); err != nil {
		return err
	}

	return nil
}

func (u *UseCase) Delete(ctx context.Context, authID, id uint64) error {
	if authID == 0 || id == 0 {
		return errorsx.BadRequest("Parámetros inválidos")
	}

	return u.repo.Delete(ctx, authID, id)
}
