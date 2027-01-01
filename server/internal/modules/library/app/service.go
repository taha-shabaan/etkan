package app

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/etkan/server/internal/modules/library/domain"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/storage"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/google/uuid"
)

const (
	permLibraryRead    = "library.read"
	permLibraryPublish = "library.publish"
)

type CallerScope struct {
	UserID      uuid.UUID
	Roles       []string
	Permissions []string
	AcademyPlan string
}

func (c CallerScope) Has(perm string) bool {
	return slices.Contains(c.Permissions, perm)
}

func (c CallerScope) CanRead() bool {
	return c.Has(permLibraryRead) || c.Has(permLibraryPublish)
}

func (c CallerScope) CanPublish() bool {
	return c.Has(permLibraryPublish)
}

type PublishArticleInput struct {
	SubjectCode string
	Audience    string
	Title       string
	Description string
	ArticleBody string
}

type UploadBookPDFInput struct {
	SubjectCode string
	Audience    string
	Title       string
	Description string
	Filename    string
	ContentType string
	SizeBytes   int64
	Reader      io.Reader
}

type UpdateItemInput struct {
	SubjectCode string
	Audience    string
	Title       string
	Description string
	ArticleBody string
}

type ListQueryInput struct {
	Scope       string
	SubjectCode string
	ContentType string
	Limit       int32
}

type Service struct {
	repo                 domain.Repository
	txManager            unitofwork.TxManager
	storage              storage.Client
	clock                clock.Clock
	storageQuotaOverride int64
}

func NewService(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	storageClient storage.Client,
	clk clock.Clock,
	storageQuotaOverride int64,
) *Service {
	return &Service{
		repo:                 repo,
		txManager:            txManager,
		storage:              storageClient,
		clock:                clk,
		storageQuotaOverride: storageQuotaOverride,
	}
}

func (s *Service) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *Service) quotaForPlan(plan string) int64 {
	if s.storageQuotaOverride > 0 {
		return s.storageQuotaOverride
	}
	return domain.StorageQuotaBytesForPlan(plan)
}

func (s *Service) presignItemURL(ctx context.Context, item *domain.Item) error {
	if item == nil || item.ContentType != domain.ContentBookPDF || item.FileKey == "" || s.storage == nil {
		return nil
	}
	signed, err := s.storage.PresignDownload(ctx, storage.PresignDownloadInput{
		Purpose: storage.PurposeDocuments,
		Key:     item.FileKey,
	})
	if err != nil {
		return err
	}
	item.FileURL = signed
	return nil
}

func normalizeItemMeta(titleRaw, subjectRaw, audienceRaw string) (string, string, string, error) {
	title := strings.TrimSpace(titleRaw)
	if title == "" {
		return "", "", "", domain.ErrInvalidTitle
	}
	subject := strings.ToLower(strings.TrimSpace(subjectRaw))
	if subject == "" {
		return "", "", "", domain.ErrInvalidSubject
	}
	audience, err := domain.NormalizeAudience(audienceRaw)
	if err != nil {
		return "", "", "", err
	}
	return title, subject, audience, nil
}

func (s *Service) ListItems(ctx context.Context, academyID uuid.UUID, q ListQueryInput, caller CallerScope) ([]domain.Item, error) {
	if !caller.CanRead() {
		return nil, domain.ErrForbiddenLibrary
	}
	scope := strings.ToLower(strings.TrimSpace(q.Scope))
	if scope != "" && scope != domain.ScopePlatform && scope != domain.ScopeAcademy {
		return nil, domain.ErrInvalidScope
	}
	ctype := strings.ToLower(strings.TrimSpace(q.ContentType))
	if ctype != "" && ctype != domain.ContentBookPDF && ctype != domain.ContentArticle {
		return nil, domain.ErrInvalidContentType
	}
	includeTeachers := domain.CanViewTeachersOnly(caller.Roles, caller.Permissions)
	var out []domain.Item
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		out, err = s.repo.ListItems(txCtx, domain.ListFilter{
			AcademyID:           academyID,
			Scope:               scope,
			SubjectCode:         strings.ToLower(strings.TrimSpace(q.SubjectCode)),
			ContentType:         ctype,
			IncludeTeachersOnly: includeTeachers,
			Limit:               q.Limit,
		})
		return err
	}); err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.presignItemURL(ctx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) GetItem(ctx context.Context, academyID, itemID uuid.UUID, caller CallerScope) (domain.Item, error) {
	if !caller.CanRead() {
		return domain.Item{}, domain.ErrForbiddenLibrary
	}
	var item *domain.Item
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		item, err = s.repo.GetItemByID(txCtx, academyID, itemID)
		return err
	}); err != nil {
		return domain.Item{}, err
	}
	if item.Audience == domain.AudienceTeachersOnly && !domain.CanViewTeachersOnly(caller.Roles, caller.Permissions) {
		return domain.Item{}, domain.ErrForbiddenLibrary
	}
	if err := s.presignItemURL(ctx, item); err != nil {
		return domain.Item{}, err
	}
	return *item, nil
}

func (s *Service) PublishArticle(ctx context.Context, academyID uuid.UUID, in PublishArticleInput, caller CallerScope) (domain.Item, error) {
	if !caller.CanPublish() {
		return domain.Item{}, domain.ErrForbiddenLibrary
	}
	title, subject, audience, err := normalizeItemMeta(in.Title, in.SubjectCode, in.Audience)
	if err != nil {
		return domain.Item{}, err
	}
	body := strings.TrimSpace(in.ArticleBody)
	if body == "" {
		return domain.Item{}, domain.ErrEmptyArticleBody
	}

	now := s.clock.Now().UTC()
	ownerAcademyID := academyID
	creator := caller.UserID
	item := domain.Item{
		ID:          uuid.Must(uuid.NewV7()),
		AcademyID:   &ownerAcademyID,
		Scope:       domain.ScopeAcademy,
		SubjectCode: subject,
		ContentType: domain.ContentArticle,
		Audience:    audience,
		Title:       title,
		Description: strings.TrimSpace(in.Description),
		ArticleBody: body,
		CreatedBy:   &creator,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		return s.repo.CreateItem(txCtx, &item)
	}); err != nil {
		return domain.Item{}, err
	}
	return item, nil
}

func (s *Service) UploadBookPDF(ctx context.Context, academyID uuid.UUID, in UploadBookPDFInput, caller CallerScope) (domain.Item, error) {
	if !caller.CanPublish() {
		return domain.Item{}, domain.ErrForbiddenLibrary
	}
	title, subject, audience, err := normalizeItemMeta(in.Title, in.SubjectCode, in.Audience)
	if err != nil {
		return domain.Item{}, err
	}
	if err := domain.ValidatePDFUpload(in.ContentType, in.SizeBytes); err != nil {
		return domain.Item{}, err
	}

	quota := s.quotaForPlan(caller.AcademyPlan)
	// Pre-check storage quota before uploading bytes to object storage.
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		used, sumErr := s.repo.SumAcademyStorageBytes(txCtx, academyID)
		if sumErr != nil {
			return sumErr
		}
		if used+in.SizeBytes > quota {
			return domain.ErrStorageQuotaExceeded
		}
		return nil
	}); err != nil {
		return domain.Item{}, err
	}

	itemID := uuid.Must(uuid.NewV7())
	safeFilename := filepath.Base(strings.TrimSpace(in.Filename))
	if safeFilename == "" || safeFilename == "." || safeFilename == "/" {
		safeFilename = "book.pdf"
	}

	var uploaded storage.UploadResult
	if s.storage != nil {
		var uErr error
		uploaded, uErr = s.storage.Upload(ctx, storage.UploadInput{
			Purpose: storage.PurposeDocuments,
			Key: storage.KeyParams{
				TenantID:   academyID,
				EntityType: "library_books",
				EntityID:   itemID,
				Filename:   safeFilename,
			},
			Body:        in.Reader,
			ContentType: "application/pdf",
			Size:        in.SizeBytes,
		})
		if uErr != nil {
			return domain.Item{}, uErr
		}
	}

	now := s.clock.Now().UTC()
	ownerAcademyID := academyID
	creator := caller.UserID
	item := domain.Item{
		ID:              itemID,
		AcademyID:       &ownerAcademyID,
		Scope:           domain.ScopeAcademy,
		SubjectCode:     subject,
		ContentType:     domain.ContentBookPDF,
		Audience:        audience,
		Title:           title,
		Description:     strings.TrimSpace(in.Description),
		FileKey:         uploaded.Key,
		FileURL:         "", // Private document: resolved on demand via PresignDownload after auth/audience checks.
		FileContentType: "application/pdf",
		FileSizeBytes:   in.SizeBytes,
		CreatedBy:       &creator,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.LockAcademyStorage(txCtx, academyID); err != nil {
			return err
		}
		used, sumErr := s.repo.SumAcademyStorageBytes(txCtx, academyID)
		if sumErr != nil {
			return sumErr
		}
		if used+in.SizeBytes > quota {
			return domain.ErrStorageQuotaExceeded
		}
		return s.repo.CreateItem(txCtx, &item)
	}); err != nil {
		if s.storage != nil && uploaded.Key != "" {
			_ = s.storage.Delete(ctx, storage.PurposeDocuments, uploaded.Key)
		}
		return domain.Item{}, err
	}
	if err := s.presignItemURL(ctx, &item); err != nil {
		return domain.Item{}, err
	}
	return item, nil
}

func (s *Service) UpdateAcademyItem(ctx context.Context, academyID, itemID uuid.UUID, in UpdateItemInput, caller CallerScope) (domain.Item, error) {
	if !caller.CanPublish() {
		return domain.Item{}, domain.ErrForbiddenLibrary
	}
	title, subject, audience, err := normalizeItemMeta(in.Title, in.SubjectCode, in.Audience)
	if err != nil {
		return domain.Item{}, err
	}
	var updated *domain.Item
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		existing, gErr := s.repo.GetItemByID(txCtx, academyID, itemID)
		if gErr != nil {
			return gErr
		}
		if existing.Scope != domain.ScopeAcademy {
			return domain.ErrItemNotFound
		}
		body := strings.TrimSpace(in.ArticleBody)
		if existing.ContentType == domain.ContentArticle && body == "" {
			return domain.ErrEmptyArticleBody
		}
		if existing.ContentType == domain.ContentBookPDF {
			body = ""
		}
		var uErr error
		updated, uErr = s.repo.UpdateAcademyItem(
			txCtx,
			academyID,
			itemID,
			domain.UpdateItemPatch{
				Title:       title,
				Description: strings.TrimSpace(in.Description),
				ArticleBody: body,
				SubjectCode: subject,
				Audience:    audience,
			},
			s.clock.Now().UTC(),
		)
		return uErr
	}); err != nil {
		return domain.Item{}, err
	}
	if err := s.presignItemURL(ctx, updated); err != nil {
		return domain.Item{}, err
	}
	return *updated, nil
}

func (s *Service) DeleteAcademyItem(ctx context.Context, academyID, itemID uuid.UUID, caller CallerScope) error {
	if !caller.CanPublish() {
		return domain.ErrForbiddenLibrary
	}
	var deleted *domain.Item
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var dErr error
		deleted, dErr = s.repo.DeleteAcademyItem(txCtx, academyID, itemID)
		return dErr
	}); err != nil {
		return err
	}
	if deleted != nil && deleted.FileKey != "" && s.storage != nil {
		_ = s.storage.Delete(ctx, storage.PurposeDocuments, deleted.FileKey)
	}
	return nil
}

func (s *Service) GetStorageUsage(ctx context.Context, academyID uuid.UUID, caller CallerScope) (domain.StorageUsage, error) {
	if !caller.CanPublish() {
		return domain.StorageUsage{}, domain.ErrForbiddenLibrary
	}
	var used int64
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		used, err = s.repo.SumAcademyStorageBytes(txCtx, academyID)
		return err
	}); err != nil {
		return domain.StorageUsage{}, err
	}
	return domain.StorageUsage{
		UsedBytes:  used,
		QuotaBytes: s.quotaForPlan(caller.AcademyPlan),
	}, nil
}
