package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/etkan/server/internal/modules/gamification/domain"
	identitycontracts "github.com/etkan/server/internal/modules/identity/contracts"
	"github.com/etkan/server/internal/shared/contracts/clock"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	"github.com/google/uuid"
)

const (
	permGamesAssign     = "games.assign"
	permGroupsManage    = "groups.manage"
	permGroupsViewAll   = "groups.view_all"
	permSessionsConduct = "sessions.conduct"
	permSessionsAttend  = "sessions.attendance"
)

type CallerScope struct {
	UserID      uuid.UUID
	Roles       []string
	Permissions []string
}

func (c CallerScope) Has(perm string) bool {
	return slices.Contains(c.Permissions, perm)
}

func (c CallerScope) CanAssignGames() bool {
	return c.Has(permGamesAssign) || c.Has(permGroupsManage)
}

func (c CallerScope) CanAwardAttendance() bool {
	return c.Has(permSessionsAttend) || c.Has(permSessionsConduct) || c.Has(permGroupsManage)
}

type CreateChallengeInput struct {
	SubjectCode       string
	Template          string
	Title             string
	ContentPayload    json.RawMessage
	XPReward          int
	IsPractice        bool
	AssignedStudentID *uuid.UUID
	ClassGroupID      *uuid.UUID
}

type CompletionResult struct {
	AlreadyAwarded bool           `json:"already_awarded"`
	XPAwarded      int            `json:"xp_awarded"`
	Profile        domain.Profile `json:"profile"`
}

type Service struct {
	repo           domain.Repository
	txManager      unitofwork.TxManager
	identityFacade identitycontracts.Facade
	clock          clock.Clock
}

func NewService(
	repo domain.Repository,
	txManager unitofwork.TxManager,
	identityFacade identitycontracts.Facade,
	clk clock.Clock,
) *Service {
	return &Service{
		repo:           repo,
		txManager:      txManager,
		identityFacade: identityFacade,
		clock:          clk,
	}
}

func (s *Service) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *Service) CreateChallenge(ctx context.Context, academyID uuid.UUID, in CreateChallengeInput, caller CallerScope) (domain.Challenge, error) {
	if !caller.CanAssignGames() {
		return domain.Challenge{}, domain.ErrForbiddenGamification
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return domain.Challenge{}, domain.ErrInvalidChallengeTitle
	}
	subject := strings.ToLower(strings.TrimSpace(in.SubjectCode))
	if subject == "" {
		return domain.Challenge{}, domain.ErrInvalidContentPayload
	}
	tpl, normalizedContent, err := domain.ValidateTemplateContent(in.Template, in.ContentPayload)
	if err != nil {
		return domain.Challenge{}, err
	}
	xp := in.XPReward
	if xp == 0 {
		xp = domain.DefaultChallengeXP
	}
	if xp < 1 || xp > domain.MaxChallengeXP {
		return domain.Challenge{}, domain.ErrInvalidXPReward
	}
	isPractice := in.IsPractice
	if in.AssignedStudentID == nil && in.ClassGroupID == nil {
		isPractice = true
	}

	c := domain.Challenge{
		ID:                uuid.Must(uuid.NewV7()),
		AcademyID:         academyID,
		SubjectCode:       subject,
		Template:          tpl,
		Title:             title,
		ContentPayload:    normalizedContent,
		XPReward:          xp,
		IsPractice:        isPractice,
		AssignedStudentID: in.AssignedStudentID,
		ClassGroupID:      in.ClassGroupID,
		CreatedBy:         caller.UserID,
		Status:            "active",
		CreatedAt:         s.clock.Now().UTC(),
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		return s.repo.CreateChallenge(txCtx, &c)
	}); err != nil {
		return domain.Challenge{}, err
	}
	return c, nil
}

func (s *Service) ListChallenges(ctx context.Context, academyID uuid.UUID, subject string, limit int32, caller CallerScope) ([]domain.Challenge, error) {
	var out []domain.Challenge
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var studentIDs []uuid.UUID
		if !caller.CanAssignGames() && !caller.Has(permGroupsViewAll) {
			studentIDs = []uuid.UUID{caller.UserID}
			if s.identityFacade != nil {
				childIDs, err := s.identityFacade.ListChildIDsByGuardian(txCtx, academyID, caller.UserID)
				if err != nil {
					return err
				}
				for _, cid := range childIDs {
					if !slices.Contains(studentIDs, cid) {
						studentIDs = append(studentIDs, cid)
					}
				}
			}
		}
		var err error
		out, err = s.repo.ListChallenges(txCtx, domain.ChallengeFilter{
			AcademyID:  academyID,
			StudentIDs: studentIDs,
			Subject:    strings.ToLower(strings.TrimSpace(subject)),
			Limit:      limit,
		})
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) CompleteChallenge(ctx context.Context, academyID, challengeID uuid.UUID, scorePercent int, caller CallerScope) (CompletionResult, error) {
	if scorePercent < 0 || scorePercent > 100 {
		return CompletionResult{}, domain.ErrInvalidScore
	}
	now := s.clock.Now().UTC()
	var result CompletionResult
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		ch, err := s.repo.GetChallengeByID(txCtx, academyID, challengeID)
		if err != nil {
			return err
		}
		if !ch.IsPractice {
			if ch.AssignedStudentID == nil || *ch.AssignedStudentID != caller.UserID {
				return domain.ErrForbiddenGamification
			}
		}

		profile, err := s.repo.EnsureAndLockProfile(txCtx, academyID, caller.UserID, domain.DefaultPseudonym(caller.UserID), now)
		if err != nil {
			return err
		}

		sourceKey := "challenge:" + ch.ID.String()
		if ch.IsPractice {
			// Practice challenges award XP at most once per calendar day per student.
			sourceKey = "practice:" + ch.ID.String() + ":" + now.Format("2006-01-02")
		}

		inserted, err := s.repo.InsertCompletionIfNew(txCtx, &domain.Completion{
			ID:           uuid.Must(uuid.NewV7()),
			AcademyID:    academyID,
			ChallengeID:  &ch.ID,
			StudentID:    caller.UserID,
			SourceType:   domain.SourceChallenge,
			SourceKey:    sourceKey,
			ScorePercent: scorePercent,
			XPAwarded:    ch.XPReward,
			CompletedAt:  now,
		})
		if err != nil {
			return err
		}

		if inserted {
			profile.TotalXP += ch.XPReward
			profile.Level = domain.LevelFromXP(profile.TotalXP)
			cur, longest, lastDate := domain.ComputeNextStreak(profile.LastActivityDate, profile.CurrentStreak, profile.LongestStreak, now)
			profile.CurrentStreak = cur
			profile.LongestStreak = longest
			profile.LastActivityDate = &lastDate
			profile.UpdatedAt = now
			if err := s.repo.UpdateProfileStats(txCtx, profile); err != nil {
				return err
			}
			completedCount, err := s.repo.CountChallengeCompletions(txCtx, academyID, caller.UserID)
			if err != nil {
				return err
			}
			for _, code := range domain.EvaluateBadges(profile.TotalXP, profile.LongestStreak, completedCount) {
				if err := s.repo.AwardBadge(txCtx, academyID, caller.UserID, code, now); err != nil {
					return err
				}
			}
			result = CompletionResult{AlreadyAwarded: false, XPAwarded: ch.XPReward}
		} else {
			result = CompletionResult{AlreadyAwarded: true, XPAwarded: 0}
		}

		badges, err := s.repo.ListBadges(txCtx, academyID, caller.UserID)
		if err != nil {
			return err
		}
		profile.Badges = badges
		result.Profile = *profile
		return nil
	}); err != nil {
		return CompletionResult{}, err
	}
	return result, nil
}

func (s *Service) AwardSessionAttendanceXP(ctx context.Context, academyID, sessionID, studentID uuid.UUID, caller CallerScope) (CompletionResult, error) {
	if !caller.CanAwardAttendance() {
		return CompletionResult{}, domain.ErrForbiddenGamification
	}
	now := s.clock.Now().UTC()
	var result CompletionResult
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		profile, err := s.repo.EnsureAndLockProfile(txCtx, academyID, studentID, domain.DefaultPseudonym(studentID), now)
		if err != nil {
			return err
		}
		inserted, err := s.repo.InsertCompletionIfNew(txCtx, &domain.Completion{
			ID:           uuid.Must(uuid.NewV7()),
			AcademyID:    academyID,
			StudentID:    studentID,
			SourceType:   domain.SourceSessionAttendance,
			SourceKey:    "session:" + sessionID.String(),
			ScorePercent: 100,
			XPAwarded:    domain.DefaultSessionAttendanceXP,
			CompletedAt:  now,
		})
		if err != nil {
			return err
		}
		if inserted {
			profile.TotalXP += domain.DefaultSessionAttendanceXP
			profile.Level = domain.LevelFromXP(profile.TotalXP)
			cur, longest, lastDate := domain.ComputeNextStreak(profile.LastActivityDate, profile.CurrentStreak, profile.LongestStreak, now)
			profile.CurrentStreak = cur
			profile.LongestStreak = longest
			profile.LastActivityDate = &lastDate
			profile.UpdatedAt = now
			if err := s.repo.UpdateProfileStats(txCtx, profile); err != nil {
				return err
			}
			completedCount, err := s.repo.CountChallengeCompletions(txCtx, academyID, studentID)
			if err != nil {
				return err
			}
			for _, code := range domain.EvaluateBadges(profile.TotalXP, profile.LongestStreak, completedCount) {
				if err := s.repo.AwardBadge(txCtx, academyID, studentID, code, now); err != nil {
					return err
				}
			}
			result = CompletionResult{AlreadyAwarded: false, XPAwarded: domain.DefaultSessionAttendanceXP}
		} else {
			result = CompletionResult{AlreadyAwarded: true, XPAwarded: 0}
		}
		badges, err := s.repo.ListBadges(txCtx, academyID, studentID)
		if err != nil {
			return err
		}
		profile.Badges = badges
		result.Profile = *profile
		return nil
	}); err != nil {
		return CompletionResult{}, err
	}
	return result, nil
}

func (s *Service) GetProfile(ctx context.Context, academyID, targetStudentID uuid.UUID, caller CallerScope) (domain.Profile, error) {
	now := s.clock.Now().UTC()
	var out domain.Profile
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		if err := s.authorizeProfileAccess(txCtx, academyID, targetStudentID, caller); err != nil {
			return err
		}
		profile, err := s.repo.EnsureAndLockProfile(txCtx, academyID, targetStudentID, domain.DefaultPseudonym(targetStudentID), now)
		if err != nil {
			return err
		}
		badges, err := s.repo.ListBadges(txCtx, academyID, targetStudentID)
		if err != nil {
			return err
		}
		profile.Badges = badges
		out = *profile
		return nil
	}); err != nil {
		return domain.Profile{}, err
	}
	return out, nil
}

func (s *Service) UpdatePrivacy(ctx context.Context, academyID, targetStudentID uuid.UUID, optIn bool, displayMode, pseudonym string, caller CallerScope) (domain.Profile, error) {
	normOptIn, normMode, normPseudo, err := domain.NormalizePrivacyUpdate(optIn, displayMode, pseudonym, targetStudentID)
	if err != nil {
		return domain.Profile{}, err
	}
	now := s.clock.Now().UTC()
	var out domain.Profile
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		if err := s.authorizeProfileAccess(txCtx, academyID, targetStudentID, caller); err != nil {
			return err
		}
		profile, err := s.repo.UpdateProfilePrivacy(txCtx, academyID, targetStudentID, normOptIn, normMode, normPseudo, now)
		if err != nil {
			return err
		}
		badges, err := s.repo.ListBadges(txCtx, academyID, targetStudentID)
		if err != nil {
			return err
		}
		profile.Badges = badges
		out = *profile
		return nil
	}); err != nil {
		return domain.Profile{}, err
	}
	return out, nil
}

func (s *Service) GetLeaderboard(ctx context.Context, academyID uuid.UUID, limit int32) ([]domain.LeaderboardEntry, error) {
	var out []domain.LeaderboardEntry
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		profiles, err := s.repo.ListLeaderboardProfiles(txCtx, academyID, limit)
		if err != nil {
			return err
		}
		out = make([]domain.LeaderboardEntry, 0, len(profiles))
		for i, p := range profiles {
			realName := ""
			if p.DisplayMode == domain.DisplayRealName && s.identityFacade != nil {
				u, uErr := s.identityFacade.GetUserByID(txCtx, p.StudentID)
				if uErr != nil {
					return uErr
				}
				realName = strings.TrimSpace(u.FirstName + " " + u.LastName)
			}
			out = append(out, domain.LeaderboardEntry{
				StudentID:   p.StudentID,
				DisplayName: domain.FormatLeaderboardName(p.DisplayMode, p.Pseudonym, realName, p.StudentID),
				DisplayMode: p.DisplayMode,
				TotalXP:     p.TotalXP,
				Level:       p.Level,
				Streak:      p.CurrentStreak,
				Rank:        i + 1,
			})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) authorizeProfileAccess(txCtx context.Context, academyID, targetStudentID uuid.UUID, caller CallerScope) error {
	if targetStudentID == caller.UserID || caller.Has(permGroupsViewAll) {
		return nil
	}
	if s.identityFacade != nil {
		linked, err := s.identityFacade.IsGuardianOf(txCtx, academyID, caller.UserID, targetStudentID)
		if err != nil {
			return err
		}
		if linked {
			return nil
		}
	}
	return domain.ErrForbiddenGamification
}
