package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	QuranTrackMemorization = "memorization"
	QuranTrackNooraniQaida = "noorani_qaida"
	QuranTrackNoorAlBayan  = "noor_al_bayan"
)

// SubjectExtension defines the contract for pluggable Subject extensions (ADR-0002).
// Adding a future Subject (e.g., Math, English) requires registering a new implementation
// without modifying Core LMS tables or workflows.
type SubjectExtension interface {
	Code() string
	ValidateAndNormalize(raw json.RawMessage) (json.RawMessage, error)
}

// ExtensionRegistry holds registered pluggable Subject extensions keyed by subject code.
type ExtensionRegistry struct {
	extensions map[string]SubjectExtension
}

func NewExtensionRegistry(exts ...SubjectExtension) *ExtensionRegistry {
	r := &ExtensionRegistry{
		extensions: make(map[string]SubjectExtension, len(exts)),
	}
	for _, e := range exts {
		if e != nil {
			r.extensions[NormalizeSubjectCode(e.Code())] = e
		}
	}
	return r
}

func NewDefaultExtensionRegistry() *ExtensionRegistry {
	return NewExtensionRegistry(
		QuranExtension{},
		ArabicExtension{},
	)
}

func (r *ExtensionRegistry) Register(ext SubjectExtension) {
	if ext == nil {
		return
	}
	r.extensions[NormalizeSubjectCode(ext.Code())] = ext
}

func (r *ExtensionRegistry) Get(subjectCode string) (SubjectExtension, bool) {
	ext, ok := r.extensions[NormalizeSubjectCode(subjectCode)]
	return ext, ok
}

func (r *ExtensionRegistry) Validate(subjectCode string, raw json.RawMessage) (json.RawMessage, error) {
	ext, ok := r.Get(subjectCode)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownSubject, subjectCode)
	}
	return ext.ValidateAndNormalize(raw)
}

// SurahRange represents a Quran recitation segment (Sabaq, Sabaqi, or Manzil).
type SurahRange struct {
	Surah    int `json:"surah"`
	FromAyah int `json:"from_ayah"`
	ToAyah   int `json:"to_ayah"`
}

func validateSurahRange(r *SurahRange) error {
	if r == nil {
		return nil
	}
	if r.Surah < 1 || r.Surah > 114 {
		return fmt.Errorf("%w: surah %d out of range 1..114", ErrInvalidQuranRange, r.Surah)
	}
	if r.FromAyah < 1 || r.ToAyah < r.FromAyah {
		return fmt.Errorf("%w: ayah range %d..%d invalid", ErrInvalidQuranRange, r.FromAyah, r.ToAyah)
	}
	return nil
}

// QuranRecitationPayload represents the 3-part Quran Recitation Log
// (New Memorization / Sabaq, Recent Review / Sabaqi, Old Review / Manzil)
// or a reading track (Noorani Qaida / Noor Al-Bayan).
type QuranRecitationPayload struct {
	TrackMode       string      `json:"track_mode"`
	NewMemorization *SurahRange `json:"new_memorization,omitempty"`
	RecentReview    *SurahRange `json:"recent_review,omitempty"`
	OldReview       *SurahRange `json:"old_review,omitempty"`
	ReadingLesson   string      `json:"reading_lesson,omitempty"`
	TajweedNotes    string      `json:"tajweed_notes,omitempty"`
}

type QuranExtension struct{}

func (QuranExtension) Code() string { return SubjectQuran }

func (QuranExtension) ValidateAndNormalize(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, fmt.Errorf("%w: quran extension payload is required", ErrInvalidExtensionData)
	}
	var p QuranRecitationPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidExtensionData, err)
	}
	p.TrackMode = strings.ToLower(strings.TrimSpace(p.TrackMode))
	if p.TrackMode == "" {
		p.TrackMode = QuranTrackMemorization
	}
	switch p.TrackMode {
	case QuranTrackMemorization, QuranTrackNooraniQaida, QuranTrackNoorAlBayan:
	default:
		return nil, ErrInvalidQuranTrackMode
	}

	p.ReadingLesson = strings.TrimSpace(p.ReadingLesson)
	p.TajweedNotes = strings.TrimSpace(p.TajweedNotes)

	if err := validateSurahRange(p.NewMemorization); err != nil {
		return nil, err
	}
	if err := validateSurahRange(p.RecentReview); err != nil {
		return nil, err
	}
	if err := validateSurahRange(p.OldReview); err != nil {
		return nil, err
	}

	hasAnyRange := p.NewMemorization != nil || p.RecentReview != nil || p.OldReview != nil
	if p.TrackMode == QuranTrackMemorization && !hasAnyRange {
		return nil, fmt.Errorf("%w: at least one recitation segment (new_memorization, recent_review, or old_review) is required", ErrInvalidQuranRange)
	}
	if (p.TrackMode == QuranTrackNooraniQaida || p.TrackMode == QuranTrackNoorAlBayan) && p.ReadingLesson == "" && !hasAnyRange {
		return nil, fmt.Errorf("%w: reading_lesson is required for reading tracks", ErrInvalidExtensionData)
	}

	return json.Marshal(p)
}

type ArabicVocabItem struct {
	Word     string `json:"word"`
	Meaning  string `json:"meaning"`
	Mastered bool   `json:"mastered"`
}

// ArabicProgressPayload tracks Levels -> Units -> Lessons, 4-skill scores, and vocab/grammar decks.
type ArabicProgressPayload struct {
	LevelName      string            `json:"level_name"`
	UnitName       string            `json:"unit_name"`
	LessonName     string            `json:"lesson_name"`
	ReadingScore   *int              `json:"reading_score,omitempty"`
	ListeningScore *int              `json:"listening_score,omitempty"`
	SpeakingScore  *int              `json:"speaking_score,omitempty"`
	WritingScore   *int              `json:"writing_score,omitempty"`
	VocabItems     []ArabicVocabItem `json:"vocab_items,omitempty"`
	GrammarRule    string            `json:"grammar_rule,omitempty"`
}

func validateSkillScore(score *int) error {
	if score == nil {
		return nil
	}
	if *score < 0 || *score > 100 {
		return ErrInvalidSkillScore
	}
	return nil
}

type ArabicExtension struct{}

func (ArabicExtension) Code() string { return SubjectArabic }

func (ArabicExtension) ValidateAndNormalize(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, fmt.Errorf("%w: arabic extension payload is required", ErrInvalidExtensionData)
	}
	var p ArabicProgressPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidExtensionData, err)
	}
	p.LevelName = strings.TrimSpace(p.LevelName)
	p.UnitName = strings.TrimSpace(p.UnitName)
	p.LessonName = strings.TrimSpace(p.LessonName)
	p.GrammarRule = strings.TrimSpace(p.GrammarRule)
	if p.LevelName == "" || p.UnitName == "" || p.LessonName == "" {
		return nil, ErrInvalidArabicLog
	}
	for _, s := range []*int{p.ReadingScore, p.ListeningScore, p.SpeakingScore, p.WritingScore} {
		if err := validateSkillScore(s); err != nil {
			return nil, err
		}
	}
	if p.VocabItems == nil {
		p.VocabItems = []ArabicVocabItem{}
	}
	for i := range p.VocabItems {
		p.VocabItems[i].Word = strings.TrimSpace(p.VocabItems[i].Word)
		p.VocabItems[i].Meaning = strings.TrimSpace(p.VocabItems[i].Meaning)
		if p.VocabItems[i].Word == "" || p.VocabItems[i].Meaning == "" {
			return nil, ErrInvalidVocabItem
		}
	}
	return json.Marshal(p)
}
