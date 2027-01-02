package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/etkan/server/internal/modules/gamification/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/gamification/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type Repository struct {
	q *sqlcgen.Queries
}

var _ domain.Repository = (*Repository)(nil)

func NewRepository(pool *database.Pool) *Repository {
	return &Repository{q: sqlcgen.New(pool)}
}

func mapPGError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return domain.ErrInvalidReference
	}
	return err
}

func (r *Repository) CreateChallenge(ctx context.Context, c *domain.Challenge) error {
	return mapPGError(r.q.CreateChallenge(ctx, sqlcgen.CreateChallengeParams{
		ID:                c.ID,
		OrgID:             c.AcademyID,
		SubjectCode:       c.SubjectCode,
		Template:          c.Template,
		Title:             c.Title,
		ContentPayload:    c.ContentPayload,
		XpReward:          int32(c.XPReward),
		IsPractice:        c.IsPractice,
		AssignedStudentID: c.AssignedStudentID,
		ClassGroupID:      c.ClassGroupID,
		CreatedBy:         c.CreatedBy,
		Status:            c.Status,
		CreatedAt:         c.CreatedAt.UTC(),
	}))
}

func (r *Repository) GetChallengeByID(ctx context.Context, academyID, challengeID uuid.UUID) (*domain.Challenge, error) {
	row, err := r.q.GetChallengeByID(ctx, sqlcgen.GetChallengeByIDParams{
		OrgID: academyID,
		ID:    challengeID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrChallengeNotFound
		}
		return nil, err
	}
	c := toDomainChallenge(row)
	return &c, nil
}

func (r *Repository) ListChallenges(ctx context.Context, filter domain.ChallengeFilter) ([]domain.Challenge, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	studentIDs := filter.StudentIDs
	if studentIDs == nil {
		studentIDs = []uuid.UUID{}
	}
	rows, err := r.q.ListChallenges(ctx, sqlcgen.ListChallengesParams{
		OrgID:       filter.AcademyID,
		Limit:       limit,
		SubjectCode: filter.Subject,
		StudentIds:  studentIDs,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Challenge, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainChallenge(row))
	}
	return out, nil
}

func (r *Repository) EnsureAndLockProfile(ctx context.Context, academyID, studentID uuid.UUID, defaultPseudonym string, now time.Time) (*domain.Profile, error) {
	if err := r.q.UpsertProfile(ctx, sqlcgen.UpsertProfileParams{
		OrgID:     academyID,
		StudentID: studentID,
		Pseudonym: defaultPseudonym,
		UpdatedAt: now.UTC(),
	}); err != nil {
		return nil, mapPGError(err)
	}
	row, err := r.q.LockProfile(ctx, sqlcgen.LockProfileParams{
		OrgID:     academyID,
		StudentID: studentID,
	})
	if err != nil {
		return nil, err
	}
	p := toDomainProfile(row)
	return &p, nil
}

func (r *Repository) UpdateProfileStats(ctx context.Context, p *domain.Profile) error {
	var pgDate pgtype.Date
	if p.LastActivityDate != nil {
		pgDate = pgtype.Date{
			Time:  time.Date(p.LastActivityDate.UTC().Year(), p.LastActivityDate.UTC().Month(), p.LastActivityDate.UTC().Day(), 0, 0, 0, 0, time.UTC),
			Valid: true,
		}
	}
	return r.q.UpdateProfileStats(ctx, sqlcgen.UpdateProfileStatsParams{
		OrgID:            p.AcademyID,
		StudentID:        p.StudentID,
		TotalXp:          int32(p.TotalXP),
		Level:            int32(p.Level),
		CurrentStreak:    int32(p.CurrentStreak),
		LongestStreak:    int32(p.LongestStreak),
		LastActivityDate: pgDate,
		UpdatedAt:        p.UpdatedAt.UTC(),
	})
}

func (r *Repository) UpdateProfilePrivacy(ctx context.Context, academyID, studentID uuid.UUID, optIn bool, displayMode, pseudonym string, now time.Time) (*domain.Profile, error) {
	if err := r.q.UpsertProfile(ctx, sqlcgen.UpsertProfileParams{
		OrgID:     academyID,
		StudentID: studentID,
		Pseudonym: pseudonym,
		UpdatedAt: now.UTC(),
	}); err != nil {
		return nil, mapPGError(err)
	}
	row, err := r.q.UpdateProfilePrivacy(ctx, sqlcgen.UpdateProfilePrivacyParams{
		OrgID:            academyID,
		StudentID:        studentID,
		LeaderboardOptIn: optIn,
		DisplayMode:      displayMode,
		Pseudonym:        pseudonym,
		UpdatedAt:        now.UTC(),
	})
	if err != nil {
		return nil, err
	}
	p := toDomainProfile(row)
	return &p, nil
}

func (r *Repository) InsertCompletionIfNew(ctx context.Context, c *domain.Completion) (bool, error) {
	affected, err := r.q.InsertCompletionIfNew(ctx, sqlcgen.InsertCompletionIfNewParams{
		ID:           c.ID,
		OrgID:        c.AcademyID,
		ChallengeID:  c.ChallengeID,
		StudentID:    c.StudentID,
		SourceType:   c.SourceType,
		SourceKey:    c.SourceKey,
		ScorePercent: int32(c.ScorePercent),
		XpAwarded:    int32(c.XPAwarded),
		CompletedAt:  c.CompletedAt.UTC(),
	})
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) CountChallengeCompletions(ctx context.Context, academyID, studentID uuid.UUID) (int, error) {
	n, err := r.q.CountChallengeCompletions(ctx, sqlcgen.CountChallengeCompletionsParams{
		OrgID:     academyID,
		StudentID: studentID,
	})
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func (r *Repository) AwardBadge(ctx context.Context, academyID, studentID uuid.UUID, badgeCode string, earnedAt time.Time) error {
	return r.q.AwardBadge(ctx, sqlcgen.AwardBadgeParams{
		OrgID:     academyID,
		StudentID: studentID,
		BadgeCode: badgeCode,
		EarnedAt:  earnedAt.UTC(),
	})
}

func (r *Repository) ListBadges(ctx context.Context, academyID, studentID uuid.UUID) ([]domain.Badge, error) {
	rows, err := r.q.ListBadges(ctx, sqlcgen.ListBadgesParams{
		OrgID:     academyID,
		StudentID: studentID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Badge, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Badge{
			Code:     row.BadgeCode,
			EarnedAt: row.EarnedAt.UTC(),
		})
	}
	return out, nil
}

func (r *Repository) ListLeaderboardProfiles(ctx context.Context, academyID uuid.UUID, limit int32) ([]domain.Profile, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.q.ListLeaderboardProfiles(ctx, sqlcgen.ListLeaderboardProfilesParams{
		OrgID: academyID,
		Limit: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Profile, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainProfile(row))
	}
	return out, nil
}

func toDomainChallenge(row sqlcgen.GamificationChallenge) domain.Challenge {
	return domain.Challenge{
		ID:                row.ID,
		AcademyID:         row.OrgID,
		SubjectCode:       row.SubjectCode,
		Template:          row.Template,
		Title:             row.Title,
		ContentPayload:    row.ContentPayload,
		XPReward:          int(row.XpReward),
		IsPractice:        row.IsPractice,
		AssignedStudentID: row.AssignedStudentID,
		ClassGroupID:      row.ClassGroupID,
		CreatedBy:         row.CreatedBy,
		Status:            row.Status,
		CreatedAt:         row.CreatedAt.UTC(),
	}
}

func toDomainProfile(row sqlcgen.GamificationProfile) domain.Profile {
	p := domain.Profile{
		AcademyID:        row.OrgID,
		StudentID:        row.StudentID,
		TotalXP:          int(row.TotalXp),
		Level:            int(row.Level),
		CurrentStreak:    int(row.CurrentStreak),
		LongestStreak:    int(row.LongestStreak),
		LeaderboardOptIn: row.LeaderboardOptIn,
		DisplayMode:      row.DisplayMode,
		Pseudonym:        row.Pseudonym,
		Badges:           []domain.Badge{},
		UpdatedAt:        row.UpdatedAt.UTC(),
	}
	if row.LastActivityDate.Valid {
		t := row.LastActivityDate.Time.UTC()
		p.LastActivityDate = &t
	}
	return p
}
