package domain_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/etkan/server/internal/modules/gamification/domain"
	"github.com/google/uuid"
)

func TestValidateTemplateContent_AllThreeTemplates(t *testing.T) {
	// Sequence (Quran Ayah order)
	if _, _, err := domain.ValidateTemplateContent("sequence", json.RawMessage(`{"items":["أول","ثان","ثالث"]}`)); err != nil {
		t.Fatalf("expected valid sequence template, got %v", err)
	}
	if _, _, err := domain.ValidateTemplateContent("sequence", json.RawMessage(`{"items":["أول"]}`)); !errors.Is(err, domain.ErrInvalidContentPayload) {
		t.Fatalf("expected single-item sequence rejected, got %v", err)
	}
	if _, _, err := domain.ValidateTemplateContent("sequence", json.RawMessage(`{"items":["dup","dup"]}`)); !errors.Is(err, domain.ErrInvalidContentPayload) {
		t.Fatalf("expected duplicate sequence items rejected, got %v", err)
	}

	// Match & Pair (Arabic vocab)
	if _, _, err := domain.ValidateTemplateContent("match", json.RawMessage(`{"pairs":[{"id":"p1","left":"كتاب","right":"book"},{"id":"p2","left":"قلم","right":"pen"}]}`)); err != nil {
		t.Fatalf("expected valid match template, got %v", err)
	}
	if _, _, err := domain.ValidateTemplateContent("match", json.RawMessage(`{"pairs":[{"id":"p1","left":"a","right":"b"}]}`)); !errors.Is(err, domain.ErrInvalidContentPayload) {
		t.Fatalf("expected 1-pair match rejected, got %v", err)
	}

	// Quiz / Fill-in-the-Blank
	if _, _, err := domain.ValidateTemplateContent("quiz", json.RawMessage(`{"questions":[{"prompt":"ما جمع كتاب؟","options":["كتب","كاتب"],"answer_index":0}]}`)); err != nil {
		t.Fatalf("expected valid quiz template, got %v", err)
	}
	if _, _, err := domain.ValidateTemplateContent("quiz", json.RawMessage(`{"questions":[{"prompt":"Q","options":["a","b"],"answer_index":2}]}`)); !errors.Is(err, domain.ErrInvalidContentPayload) {
		t.Fatalf("expected out-of-bounds answer_index rejected, got %v", err)
	}

	// Unknown template
	if _, _, err := domain.ValidateTemplateContent("crossword", json.RawMessage(`{}`)); !errors.Is(err, domain.ErrInvalidTemplate) {
		t.Fatalf("expected ErrInvalidTemplate, got %v", err)
	}
}

func TestGamification_StreakLevelBadgesAndPrivacy(t *testing.T) {
	day1 := time.Date(2027, 4, 1, 10, 0, 0, 0, time.UTC)
	s, l, d := domain.ComputeNextStreak(nil, 0, 0, day1)
	if s != 1 || l != 1 {
		t.Fatalf("day1 expected streak=1 longest=1, got %d/%d", s, l)
	}

	// Same day replay -> idempotent streak
	s, l, d = domain.ComputeNextStreak(&d, s, l, day1.Add(4*time.Hour))
	if s != 1 || l != 1 {
		t.Fatalf("same-day replay expected streak=1 longest=1, got %d/%d", s, l)
	}

	// Consecutive day -> increments to 2
	day2 := day1.Add(24 * time.Hour)
	s, l, d = domain.ComputeNextStreak(&d, s, l, day2)
	if s != 2 || l != 2 {
		t.Fatalf("day2 expected streak=2 longest=2, got %d/%d", s, l)
	}

	// Gap of 2 days -> resets current to 1, preserves longest=2
	day4 := day1.Add(72 * time.Hour)
	s, l, _ = domain.ComputeNextStreak(&d, s, l, day4)
	if s != 1 || l != 2 {
		t.Fatalf("day4 gap expected streak=1 longest=2, got %d/%d", s, l)
	}

	if lvl := domain.LevelFromXP(250); lvl != 3 {
		t.Fatalf("expected level 3 for 250 XP, got %d", lvl)
	}

	badges := domain.EvaluateBadges(260, 7, 1)
	if len(badges) != 5 {
		t.Fatalf("expected all 5 badges unlocked, got %v", badges)
	}

	uid := uuid.MustParse("01950000-0000-7000-8000-00000000abcd")
	if got := domain.FormatLeaderboardName(domain.DisplayPseudonym, "الفارس القارئ", "أحمد محمد", uid); got != "الفارس القارئ" {
		t.Fatalf("expected pseudonym masking real name, got %q", got)
	}
	if got := domain.FormatLeaderboardName(domain.DisplayRealName, "الفارس القارئ", "أحمد محمد", uid); got != "أحمد محمد" {
		t.Fatalf("expected real name when opted in, got %q", got)
	}
}
