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
	// Normalized uppercase/whitespace template name allowed.
	if tpl, _, err := domain.ValidateTemplateContent("  SEQUENCE  ", json.RawMessage(`{"items":["أول","ثان"]}`)); err != nil || tpl != "sequence" {
		t.Fatalf("expected normalized sequence template, got tpl=%q err=%v", tpl, err)
	}
	// Null/empty payload rejected.
	if _, _, err := domain.ValidateTemplateContent("quiz", json.RawMessage(`null`)); !errors.Is(err, domain.ErrInvalidContentPayload) {
		t.Fatalf("expected null payload rejected, got %v", err)
	}
	// Match duplicate pair id & blank side rejected.
	if _, _, err := domain.ValidateTemplateContent("match", json.RawMessage(`{"pairs":[{"id":"p1","left":"a","right":"b"},{"id":"p1","left":"c","right":"d"}]}`)); !errors.Is(err, domain.ErrInvalidContentPayload) {
		t.Fatalf("expected duplicate match pair id rejected, got %v", err)
	}
	if _, _, err := domain.ValidateTemplateContent("match", json.RawMessage(`{"pairs":[{"id":"p1","left":" ","right":"b"},{"id":"p2","left":"c","right":"d"}]}`)); !errors.Is(err, domain.ErrInvalidContentPayload) {
		t.Fatalf("expected blank match left rejected, got %v", err)
	}
	// Quiz blank option & negative answer_index rejected.
	if _, _, err := domain.ValidateTemplateContent("quiz", json.RawMessage(`{"questions":[{"prompt":"Q","options":["a","  "],"answer_index":0}]}`)); !errors.Is(err, domain.ErrInvalidContentPayload) {
		t.Fatalf("expected blank quiz option rejected, got %v", err)
	}
	if _, _, err := domain.ValidateTemplateContent("quiz", json.RawMessage(`{"questions":[{"prompt":"Q","options":["a","b"],"answer_index":-1}]}`)); !errors.Is(err, domain.ErrInvalidContentPayload) {
		t.Fatalf("expected negative answer_index rejected, got %v", err)
	}
}

func TestGamification_StreakLevelBadgesAndPrivacy(t *testing.T) {
	day1 := time.Date(2027, 4, 1, 23, 50, 0, 0, time.UTC)
	s, l, d := domain.ComputeNextStreak(nil, 0, 0, day1)
	if s != 1 || l != 1 {
		t.Fatalf("day1 expected streak=1 longest=1, got %d/%d", s, l)
	}

	// Same day replay -> idempotent streak
	s, l, d = domain.ComputeNextStreak(&d, s, l, day1.Add(5*time.Minute))
	if s != 1 || l != 1 {
		t.Fatalf("same-day replay expected streak=1 longest=1, got %d/%d", s, l)
	}

	// Next UTC calendar day (even 20 minutes later across midnight) -> increments to 2
	day2 := time.Date(2027, 4, 2, 0, 10, 0, 0, time.UTC)
	s, l, d = domain.ComputeNextStreak(&d, s, l, day2)
	if s != 2 || l != 2 {
		t.Fatalf("day2 expected streak=2 longest=2, got %d/%d", s, l)
	}

	// Gap of 2 days -> resets current to 1, preserves longest=2
	day4 := time.Date(2027, 4, 4, 10, 0, 0, 0, time.UTC)
	s, l, _ = domain.ComputeNextStreak(&d, s, l, day4)
	if s != 1 || l != 2 {
		t.Fatalf("day4 gap expected streak=1 longest=2, got %d/%d", s, l)
	}

	if lvl := domain.LevelFromXP(0); lvl != 1 {
		t.Fatalf("expected level 1 for 0 XP, got %d", lvl)
	}
	if lvl := domain.LevelFromXP(99); lvl != 1 {
		t.Fatalf("expected level 1 for 99 XP, got %d", lvl)
	}
	if lvl := domain.LevelFromXP(100); lvl != 2 {
		t.Fatalf("expected level 2 for 100 XP, got %d", lvl)
	}
	if lvl := domain.LevelFromXP(250); lvl != 3 {
		t.Fatalf("expected level 3 for 250 XP, got %d", lvl)
	}

	// Exact badge thresholds (just below vs exact).
	if b := domain.EvaluateBadges(99, 2, 0); len(b) != 0 {
		t.Fatalf("expected 0 badges below all thresholds, got %v", b)
	}
	if b := domain.EvaluateBadges(100, 3, 1); len(b) != 3 {
		t.Fatalf("expected 3 badges at 100 XP / 3 streak / 1 challenge, got %v", b)
	}
	if b := domain.EvaluateBadges(250, 7, 1); len(b) != 5 {
		t.Fatalf("expected all 5 badges at exact thresholds, got %v", b)
	}

	uid := uuid.MustParse("01950000-0000-7000-8000-00000000abcd")
	if got := domain.FormatLeaderboardName(domain.DisplayPseudonym, "الفارس القارئ", "أحمد محمد", uid); got != "الفارس القارئ" {
		t.Fatalf("expected pseudonym masking real name, got %q", got)
	}
	if got := domain.FormatLeaderboardName(domain.DisplayRealName, "الفارس القارئ", "أحمد محمد", uid); got != "أحمد محمد" {
		t.Fatalf("expected real name when opted in, got %q", got)
	}
	if got := domain.FormatLeaderboardName(domain.DisplayRealName, "الفارس القارئ", "   ", uid); got != "الفارس القارئ" {
		t.Fatalf("expected fallback to pseudonym when real name is blank, got %q", got)
	}
	if _, _, _, err := domain.NormalizePrivacyUpdate(true, "anonymous", "", uid); !errors.Is(err, domain.ErrInvalidDisplayMode) {
		t.Fatalf("expected ErrInvalidDisplayMode, got %v", err)
	}
	optIn, mode, pseudo, err := domain.NormalizePrivacyUpdate(true, "PSEUDONYM", "   ", uid)
	if err != nil || !optIn || mode != domain.DisplayPseudonym || pseudo == "" {
		t.Fatalf("expected blank pseudonym auto-filled, got optIn=%v mode=%q pseudo=%q err=%v", optIn, mode, pseudo, err)
	}
}
