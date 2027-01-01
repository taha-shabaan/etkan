package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	TemplateSequence = "sequence"
	TemplateMatch    = "match"
	TemplateQuiz     = "quiz"

	DisplayRealName  = "real_name"
	DisplayPseudonym = "pseudonym"

	SourceChallenge         = "challenge"
	SourceSessionAttendance = "session_attendance"

	DefaultSessionAttendanceXP = 25
	DefaultChallengeXP         = 50
	MaxChallengeXP             = 500
	XPPerLevel                 = 100

	BadgeFirstChallenge = "first_challenge"
	BadgeXP100          = "xp_100"
	BadgeXP250          = "xp_250"
	BadgeStreak3        = "streak_3"
	BadgeStreak7        = "streak_7"
)

var (
	ErrForbiddenGamification = errors.New("forbidden: you do not have access to this gamification action")
	ErrChallengeNotFound     = errors.New("challenge not found")
	ErrInvalidTemplate       = errors.New("invalid mini-game template (expected sequence, match, or quiz)")
	ErrInvalidChallengeTitle = errors.New("challenge title is required")
	ErrInvalidXPReward       = errors.New("xp_reward must be between 1 and 500")
	ErrInvalidScore          = errors.New("score_percent must be between 0 and 100")
	ErrInvalidContentPayload = errors.New("invalid mini-game content payload")
	ErrInvalidDisplayMode    = errors.New("display_mode must be real_name or pseudonym")
	ErrInvalidReference      = errors.New("referenced student or class group does not exist in this academy")
)

type Challenge struct {
	ID                uuid.UUID       `json:"id"`
	AcademyID         uuid.UUID       `json:"academy_id"`
	SubjectCode       string          `json:"subject_code"`
	Template          string          `json:"template"`
	Title             string          `json:"title"`
	ContentPayload    json.RawMessage `json:"content_payload"`
	XPReward          int             `json:"xp_reward"`
	IsPractice        bool            `json:"is_practice"`
	AssignedStudentID *uuid.UUID      `json:"assigned_student_id,omitempty"`
	ClassGroupID      *uuid.UUID      `json:"class_group_id,omitempty"`
	CreatedBy         uuid.UUID       `json:"created_by"`
	Status            string          `json:"status"`
	CreatedAt         time.Time       `json:"created_at"`
}

type Profile struct {
	AcademyID        uuid.UUID  `json:"academy_id"`
	StudentID        uuid.UUID  `json:"student_id"`
	TotalXP          int        `json:"total_xp"`
	Level            int        `json:"level"`
	CurrentStreak    int        `json:"current_streak"`
	LongestStreak    int        `json:"longest_streak"`
	LastActivityDate *time.Time `json:"last_activity_date,omitempty"`
	LeaderboardOptIn bool       `json:"leaderboard_opt_in"`
	DisplayMode      string     `json:"display_mode"`
	Pseudonym        string     `json:"pseudonym"`
	Badges           []Badge    `json:"badges"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type Badge struct {
	Code     string    `json:"code"`
	EarnedAt time.Time `json:"earned_at"`
}

type Completion struct {
	ID           uuid.UUID  `json:"id"`
	AcademyID    uuid.UUID  `json:"academy_id"`
	ChallengeID  *uuid.UUID `json:"challenge_id,omitempty"`
	StudentID    uuid.UUID  `json:"student_id"`
	SourceType   string     `json:"source_type"`
	SourceKey    string     `json:"source_key"`
	ScorePercent int        `json:"score_percent"`
	XPAwarded    int        `json:"xp_awarded"`
	CompletedAt  time.Time  `json:"completed_at"`
}

type LeaderboardEntry struct {
	StudentID   uuid.UUID `json:"student_id"`
	DisplayName string    `json:"display_name"`
	DisplayMode string    `json:"display_mode"`
	TotalXP     int       `json:"total_xp"`
	Level       int       `json:"level"`
	Streak      int       `json:"current_streak"`
	Rank        int       `json:"rank"`
}

func LevelFromXP(totalXP int) int {
	if totalXP <= 0 {
		return 1
	}
	return 1 + (totalXP / XPPerLevel)
}

func ComputeNextStreak(lastDate *time.Time, currentStreak, longestStreak int, now time.Time) (int, int, time.Time) {
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	if lastDate == nil {
		longest := longestStreak
		if 1 > longest {
			longest = 1
		}
		return 1, longest, today
	}
	last := time.Date(lastDate.UTC().Year(), lastDate.UTC().Month(), lastDate.UTC().Day(), 0, 0, 0, 0, time.UTC)
	days := int(today.Sub(last).Hours() / 24)
	switch {
	case days <= 0:
		// Same calendar day: streak stays unchanged (idempotent).
		if currentStreak <= 0 {
			currentStreak = 1
		}
		if currentStreak > longestStreak {
			longestStreak = currentStreak
		}
		return currentStreak, longestStreak, last
	case days == 1:
		next := currentStreak + 1
		if next > longestStreak {
			longestStreak = next
		}
		return next, longestStreak, today
	default:
		if 1 > longestStreak {
			longestStreak = 1
		}
		return 1, longestStreak, today
	}
}

func EvaluateBadges(totalXP, longestStreak, completedChallenges int) []string {
	out := make([]string, 0, 5)
	if completedChallenges >= 1 {
		out = append(out, BadgeFirstChallenge)
	}
	if totalXP >= 100 {
		out = append(out, BadgeXP100)
	}
	if totalXP >= 250 {
		out = append(out, BadgeXP250)
	}
	if longestStreak >= 3 {
		out = append(out, BadgeStreak3)
	}
	if longestStreak >= 7 {
		out = append(out, BadgeStreak7)
	}
	return out
}

func DefaultPseudonym(studentID uuid.UUID) string {
	short := studentID.String()
	if len(short) >= 4 {
		short = short[len(short)-4:]
	}
	return fmt.Sprintf("نجم إتقان #%s", strings.ToUpper(short))
}

func FormatLeaderboardName(mode, pseudonym, realName string, studentID uuid.UUID) string {
	if mode == DisplayRealName && strings.TrimSpace(realName) != "" {
		return strings.TrimSpace(realName)
	}
	if strings.TrimSpace(pseudonym) != "" {
		return strings.TrimSpace(pseudonym)
	}
	return DefaultPseudonym(studentID)
}

func NormalizePrivacyUpdate(optIn bool, mode, pseudonym string, studentID uuid.UUID) (bool, string, string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m != DisplayRealName && m != DisplayPseudonym {
		return false, "", "", ErrInvalidDisplayMode
	}
	p := strings.TrimSpace(pseudonym)
	if m == DisplayPseudonym && p == "" {
		p = DefaultPseudonym(studentID)
	}
	return optIn, m, p, nil
}

type ChallengeFilter struct {
	AcademyID  uuid.UUID
	StudentIDs []uuid.UUID
	Subject    string
	Limit      int32
}

type Repository interface {
	CreateChallenge(ctx context.Context, c *Challenge) error
	GetChallengeByID(ctx context.Context, academyID, challengeID uuid.UUID) (*Challenge, error)
	ListChallenges(ctx context.Context, filter ChallengeFilter) ([]Challenge, error)
	EnsureAndLockProfile(ctx context.Context, academyID, studentID uuid.UUID, defaultPseudonym string, now time.Time) (*Profile, error)
	UpdateProfileStats(ctx context.Context, p *Profile) error
	UpdateProfilePrivacy(ctx context.Context, academyID, studentID uuid.UUID, optIn bool, displayMode, pseudonym string, now time.Time) (*Profile, error)
	InsertCompletionIfNew(ctx context.Context, c *Completion) (bool, error)
	CountChallengeCompletions(ctx context.Context, academyID, studentID uuid.UUID) (int, error)
	AwardBadge(ctx context.Context, academyID, studentID uuid.UUID, badgeCode string, earnedAt time.Time) error
	ListBadges(ctx context.Context, academyID, studentID uuid.UUID) ([]Badge, error)
	ListLeaderboardProfiles(ctx context.Context, academyID uuid.UUID, limit int32) ([]Profile, error)
}
