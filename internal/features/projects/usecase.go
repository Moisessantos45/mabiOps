package projects

import (
	"context"
	"mabiOps/internal/features/auth"
	"mabiOps/internal/models"
	"mabiOps/internal/shared/errorsx"
	"mabiOps/internal/shared/utils"
	"math"
	"strings"
)

type UseCase struct {
	repo   Repository
	ucAuth auth.Service
}

func NewUseCase(repo Repository, ucAuth auth.Service) Service {
	return &UseCase{repo: repo, ucAuth: ucAuth}
}

func (u *UseCase) verify2FA(authID uint64, totpCode string) error {
	code := strings.TrimSpace(totpCode)
	if code == "" {
		return errorsx.BadRequest("El código 2FA es obligatorio")
	}

	if u.ucAuth == nil {
		return errorsx.Internal("Servicio de autenticación no disponible", nil)
	}

	valid, err := u.ucAuth.VerifyTOTP(authID, code)
	if err != nil {
		return err
	}
	if !valid {
		return errorsx.Unauthorized("Código 2FA inválido")
	}

	return nil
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

func (u *UseCase) Update(ctx context.Context, authID uint64, id uint64, repoFullName *string, branch *string, deployCommand *string, totpCode string) error {
	if authID == 0 || id == 0 {
		return errorsx.BadRequest("Parámetros inválidos")
	}

	if err := u.verify2FA(authID, totpCode); err != nil {
		return err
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

func (u *UseCase) UpdateStatus(ctx context.Context, authID, id uint64, totpCode string) error {
	if authID == 0 || id == 0 {
		return errorsx.BadRequest("Parámetros inválidos")
	}

	if err := u.verify2FA(authID, totpCode); err != nil {
		return err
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

func (u *UseCase) Delete(ctx context.Context, authID, id uint64, totpCode string) error {
	if authID == 0 || id == 0 {
		return errorsx.BadRequest("Parámetros inválidos")
	}

	if err := u.verify2FA(authID, totpCode); err != nil {
		return err
	}

	return u.repo.Delete(ctx, authID, id)
}

func (u *UseCase) CreateDeployment(ctx context.Context, projectID uint64, commitHash, commitMessage, pusher string) (*models.Deployment, error) {
	if projectID == 0 {
		return nil, errorsx.BadRequest("Parámetros inválidos")
	}

	deployment := &models.Deployment{
		ProjectID:     projectID,
		CommitHash:    commitHash,
		CommitMessage: commitMessage,
		Pusher:        pusher,
		Status:        DeployStatusPending,
	}

	if err := u.repo.CreateDeployment(ctx, deployment); err != nil {
		return nil, err
	}

	return deployment, nil
}

func (u *UseCase) UpdateDeployment(ctx context.Context, id uint64, data map[string]any) error {
	if id == 0 || len(data) == 0 {
		return errorsx.BadRequest("Parámetros inválidos")
	}

	return u.repo.UpdateDeployment(ctx, id, data)
}

func (u *UseCase) AddDeploymentLog(ctx context.Context, deploymentID uint64, lineNumber int, stream, message string) error {
	if deploymentID == 0 {
		return errorsx.BadRequest("Parámetros inválidos")
	}

	if stream == "" {
		stream = LogStreamStdout
	}

	entry := &models.DeploymentLog{
		DeploymentID: deploymentID,
		LineNumber:   lineNumber,
		Stream:       stream,
		Message:      message,
	}

	return u.repo.AddDeploymentLog(ctx, entry)
}

func (u *UseCase) GetDeploymentsByProject(ctx context.Context, authID, projectID uint64, page, pageSize int) (*PaginatedDeployments, error) {
	if authID == 0 || projectID == 0 {
		return nil, errorsx.BadRequest("Parámetros inválidos")
	}

	project, err := u.repo.GetByID(ctx, authID, projectID)
	if err != nil {
		return nil, err
	}
	if project == nil {
		return nil, errorsx.NotFound("Proyecto no encontrado")
	}

	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}

	offset := (page - 1) * pageSize
	items, total, err := u.repo.GetDeploymentsByProject(ctx, authID, projectID, offset, pageSize)
	if err != nil {
		return nil, err
	}

	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if total > 0 && page > totalPages {
		return nil, errorsx.BadRequest("Página fuera de rango")
	}

	return &PaginatedDeployments{
		Data: items,
		Paginate: models.Pagination{
			Page:     page,
			PageSize: pageSize,
			Total:    total,
		},
	}, nil
}

func (u *UseCase) GetDeploymentByID(ctx context.Context, authID, projectID, deploymentID uint64) (*models.Deployment, error) {
	if authID == 0 || projectID == 0 || deploymentID == 0 {
		return nil, errorsx.BadRequest("Parámetros inválidos")
	}

	deployment, err := u.repo.GetDeploymentByID(ctx, authID, projectID, deploymentID)
	if err != nil {
		return nil, err
	}
	if deployment == nil {
		return nil, errorsx.NotFound("Despliegue no encontrado")
	}

	return deployment, nil
}

func (u *UseCase) GetDeploymentLogs(ctx context.Context, authID, projectID, deploymentID uint64) ([]models.DeploymentLog, error) {
	if authID == 0 || projectID == 0 || deploymentID == 0 {
		return nil, errorsx.BadRequest("Parámetros inválidos")
	}

	deployment, err := u.repo.GetDeploymentByID(ctx, authID, projectID, deploymentID)
	if err != nil {
		return nil, err
	}
	if deployment == nil {
		return nil, errorsx.NotFound("Despliegue no encontrado")
	}

	logs, err := u.repo.GetDeploymentLogs(ctx, authID, projectID, deploymentID)
	if err != nil {
		return nil, err
	}

	return logs, nil
}
