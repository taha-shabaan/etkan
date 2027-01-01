package domain_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/etkan/server/internal/modules/curriculum/domain"
)

type stubMathExtension struct{}

func (stubMathExtension) Code() string { return "math" }
func (stubMathExtension) ValidateAndNormalize(raw json.RawMessage) (json.RawMessage, error) {
	return raw, nil
}

func TestQuranExtension_RecitationLogAndReadingTracks(t *testing.T) {
	reg := domain.NewDefaultExtensionRegistry()

	// Valid 3-part Recitation Log (Sabaq + Sabaqi + Manzil).
	valid := json.RawMessage(`{
		"track_mode": "memorization",
		"new_memorization": {"surah": 67, "from_ayah": 1, "to_ayah": 10},
		"recent_review": {"surah": 66, "from_ayah": 1, "to_ayah": 12},
		"old_review": {"surah": 1, "from_ayah": 1, "to_ayah": 7},
		"tajweed_notes": "إظهار حلقي ممتاز"
	}`)
	if _, err := reg.Validate("quran", valid); err != nil {
		t.Fatalf("expected valid 3-part Recitation Log, got %v", err)
	}

	// Valid Noorani Qaida reading track without Surah/Ayah range.
	reading := json.RawMessage(`{"track_mode": "noorani_qaida", "reading_lesson": "الدرس الرابع: الحروف المتحركة"}`)
	if _, err := reg.Validate("quran", reading); err != nil {
		t.Fatalf("expected valid Noorani Qaida track, got %v", err)
	}

	// Invalid Surah (>114).
	badSurah := json.RawMessage(`{"track_mode": "memorization", "new_memorization": {"surah": 115, "from_ayah": 1, "to_ayah": 5}}`)
	if _, err := reg.Validate("quran", badSurah); !errors.Is(err, domain.ErrInvalidQuranRange) {
		t.Fatalf("expected ErrInvalidQuranRange for surah 115, got %v", err)
	}

	// Invalid Ayah range (to < from).
	badAyah := json.RawMessage(`{"track_mode": "memorization", "new_memorization": {"surah": 2, "from_ayah": 10, "to_ayah": 5}}`)
	if _, err := reg.Validate("quran", badAyah); !errors.Is(err, domain.ErrInvalidQuranRange) {
		t.Fatalf("expected ErrInvalidQuranRange for reversed ayah range, got %v", err)
	}

	// Empty memorization log (no segment).
	emptyMem := json.RawMessage(`{"track_mode": "memorization"}`)
	if _, err := reg.Validate("quran", emptyMem); !errors.Is(err, domain.ErrInvalidQuranRange) {
		t.Fatalf("expected ErrInvalidQuranRange for empty memorization log, got %v", err)
	}

	// Invalid track mode.
	badMode := json.RawMessage(`{"track_mode": "unknown", "reading_lesson": "x"}`)
	if _, err := reg.Validate("quran", badMode); !errors.Is(err, domain.ErrInvalidQuranTrackMode) {
		t.Fatalf("expected ErrInvalidQuranTrackMode, got %v", err)
	}
}

func TestArabicExtension_LevelsSkillsAndVocab(t *testing.T) {
	reg := domain.NewDefaultExtensionRegistry()

	valid := json.RawMessage(`{
		"level_name": "المستوى الأول",
		"unit_name": "الوحدة الثانية",
		"lesson_name": "الدرس الأول: الأسرة",
		"reading_score": 90,
		"listening_score": 85,
		"speaking_score": 80,
		"writing_score": 95,
		"vocab_items": [{"word": "أب", "meaning": "father", "mastered": true}],
		"grammar_rule": "المبتدأ والخبر"
	}`)
	if _, err := reg.Validate("arabic", valid); err != nil {
		t.Fatalf("expected valid Arabic progress log, got %v", err)
	}

	// Missing lesson_name.
	missing := json.RawMessage(`{"level_name": "L1", "unit_name": "U1"}`)
	if _, err := reg.Validate("arabic", missing); !errors.Is(err, domain.ErrInvalidArabicLog) {
		t.Fatalf("expected ErrInvalidArabicLog, got %v", err)
	}

	// Skill score > 100.
	badScore := json.RawMessage(`{"level_name": "L1", "unit_name": "U1", "lesson_name": "D1", "reading_score": 101}`)
	if _, err := reg.Validate("arabic", badScore); !errors.Is(err, domain.ErrInvalidSkillScore) {
		t.Fatalf("expected ErrInvalidSkillScore for 101, got %v", err)
	}

	// Vocab item missing meaning.
	badVocab := json.RawMessage(`{"level_name": "L1", "unit_name": "U1", "lesson_name": "D1", "vocab_items": [{"word": "كتاب", "meaning": ""}]}`)
	if _, err := reg.Validate("arabic", badVocab); !errors.Is(err, domain.ErrInvalidVocabItem) {
		t.Fatalf("expected ErrInvalidVocabItem, got %v", err)
	}
}

func TestExtensionRegistry_PluggableFutureSubject(t *testing.T) {
	reg := domain.NewDefaultExtensionRegistry()
	if _, err := reg.Validate("math", json.RawMessage(`{}`)); !errors.Is(err, domain.ErrUnknownSubject) {
		t.Fatalf("expected ErrUnknownSubject before registration, got %v", err)
	}

	// Registering a new Subject extension works without modifying Core LMS code.
	reg.Register(stubMathExtension{})
	if _, err := reg.Validate("math", json.RawMessage(`{"topic":"fractions"}`)); err != nil {
		t.Fatalf("expected plugged-in math extension to validate, got %v", err)
	}
}

func TestCoreValidation_RatingAndVoiceNoteRef(t *testing.T) {
	r0, r5, r6 := 0, 5, 6
	if err := domain.ValidateEvaluationRating(&r0); !errors.Is(err, domain.ErrInvalidEvaluation) {
		t.Fatalf("expected rating 0 rejected, got %v", err)
	}
	if err := domain.ValidateEvaluationRating(&r5); err != nil {
		t.Fatalf("expected rating 5 allowed, got %v", err)
	}
	if err := domain.ValidateEvaluationRating(&r6); !errors.Is(err, domain.ErrInvalidEvaluation) {
		t.Fatalf("expected rating 6 rejected, got %v", err)
	}
	if _, err := domain.ValidateVoiceNoteRef("javascript:alert(1)"); !errors.Is(err, domain.ErrInvalidVoiceNoteRef) {
		t.Fatalf("expected javascript: voice_note_ref rejected, got %v", err)
	}
	if _, err := domain.ValidateVoiceNoteRef("//evil.example/a.webm"); !errors.Is(err, domain.ErrInvalidVoiceNoteRef) {
		t.Fatalf("expected protocol-relative // voice_note_ref rejected, got %v", err)
	}
	if got, err := domain.ValidateVoiceNoteRef("/media/voice/1.webm"); err != nil || got != "/media/voice/1.webm" {
		t.Fatalf("expected single-slash relative voice_note_ref allowed, got %q %v", got, err)
	}
	if got, err := domain.ValidateVoiceNoteRef("https://cdn.etkan.com/voice/1.webm"); err != nil || got != "https://cdn.etkan.com/voice/1.webm" {
		t.Fatalf("expected https voice_note_ref allowed, got %q %v", got, err)
	}
}
