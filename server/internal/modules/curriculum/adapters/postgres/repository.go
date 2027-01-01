package postgres

import (
	"context"
	"encoding/json"

	"github.com/etkan/server/internal/modules/curriculum/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/curriculum/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/google/uuid"
)

type Repository struct {
	q *sqlcgen.Queries
}

var _ domain.Repository = (*Repository)(nil)

func NewRepository(pool *database.Pool) *Repository {
	return &Repository{q: sqlcgen.New(pool)}
}

func (r *Repository) ListSubjects(ctx context.Context) ([]domain.Subject, error) {
	rows, err := r.q.ListSubjects(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Subject, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Subject{
			Code:      row.Code,
			NameAR:    row.NameAr,
			NameEN:    row.NameEn,
			IsActive:  row.IsActive,
			SortOrder: int(row.SortOrder),
			CreatedAt: row.CreatedAt.UTC(),
		})
	}
	return out, nil
}

func (r *Repository) CreateTrack(ctx context.Context, track *domain.Track) error {
	return r.q.CreateTrack(ctx, sqlcgen.CreateTrackParams{
		ID:          track.ID,
		OrgID:       track.AcademyID,
		SubjectCode: track.SubjectCode,
		Title:       track.Title,
		Description: track.Description,
		TrackKind:   track.TrackKind,
		Status:      track.Status,
		CreatedAt:   track.CreatedAt.UTC(),
		UpdatedAt:   track.UpdatedAt.UTC(),
	})
}

func (r *Repository) ListTracks(ctx context.Context, academyID uuid.UUID, subjectCode string) ([]domain.Track, error) {
	rows, err := r.q.ListTracks(ctx, sqlcgen.ListTracksParams{
		OrgID:       academyID,
		SubjectCode: subjectCode,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Track, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Track{
			ID:          row.ID,
			AcademyID:   row.OrgID,
			SubjectCode: row.SubjectCode,
			Title:       row.Title,
			Description: row.Description,
			TrackKind:   row.TrackKind,
			Status:      row.Status,
			CreatedAt:   row.CreatedAt.UTC(),
			UpdatedAt:   row.UpdatedAt.UTC(),
		})
	}
	return out, nil
}

func (r *Repository) CreateAssignment(ctx context.Context, a *domain.Assignment) error {
	return r.q.CreateAssignment(ctx, sqlcgen.CreateAssignmentParams{
		ID:           a.ID,
		OrgID:        a.AcademyID,
		SubjectCode:  a.SubjectCode,
		TrackID:      a.TrackID,
		ClassGroupID: a.ClassGroupID,
		StudentID:    a.StudentID,
		TeacherID:    a.TeacherID,
		Title:        a.Title,
		Instructions: a.Instructions,
		DueAt:        a.DueAt,
		Status:       a.Status,
		CreatedAt:    a.CreatedAt.UTC(),
		UpdatedAt:    a.UpdatedAt.UTC(),
	})
}

func (r *Repository) ListAssignments(ctx context.Context, filter domain.AssignmentFilter) ([]domain.Assignment, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	studentIDs := filter.StudentIDs
	if studentIDs == nil {
		studentIDs = []uuid.UUID{}
	}
	rows, err := r.q.ListAssignments(ctx, sqlcgen.ListAssignmentsParams{
		OrgID:       filter.AcademyID,
		Limit:       limit,
		SubjectCode: filter.SubjectCode,
		TeacherID:   filter.TeacherID,
		StudentIds:  studentIDs,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Assignment, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Assignment{
			ID:           row.ID,
			AcademyID:    row.OrgID,
			SubjectCode:  row.SubjectCode,
			TrackID:      row.TrackID,
			ClassGroupID: row.ClassGroupID,
			StudentID:    row.StudentID,
			TeacherID:    row.TeacherID,
			Title:        row.Title,
			Instructions: row.Instructions,
			DueAt:        row.DueAt,
			Status:       row.Status,
			CreatedAt:    row.CreatedAt.UTC(),
			UpdatedAt:    row.UpdatedAt.UTC(),
		})
	}
	return out, nil
}

func (r *Repository) CreateProgressLog(ctx context.Context, log *domain.ProgressLog) error {
	extData := log.Extension
	if len(extData) == 0 {
		extData = json.RawMessage(`{}`)
	}
	return r.q.CreateProgressLog(ctx, sqlcgen.CreateProgressLogParams{
		ID:               log.ID,
		OrgID:            log.AcademyID,
		SubjectCode:      log.SubjectCode,
		TrackID:          log.TrackID,
		ClassGroupID:     log.ClassGroupID,
		SessionID:        log.SessionID,
		AssignmentID:     log.AssignmentID,
		StudentID:        log.StudentID,
		TeacherID:        log.TeacherID,
		EvaluationRating: intPtrToInt32Ptr(log.EvaluationRating),
		Notes:            log.Notes,
		VoiceNoteRef:     log.VoiceNoteRef,
		ExtensionData:    extData,
		LoggedAt:         log.LoggedAt.UTC(),
		CreatedAt:        log.CreatedAt.UTC(),
	})
}

func (r *Repository) SaveQuranExtension(ctx context.Context, academyID, progressLogID uuid.UUID, p domain.QuranRecitationPayload) error {
	params := sqlcgen.SaveQuranExtensionParams{
		OrgID:         academyID,
		ProgressLogID: progressLogID,
		TrackMode:     p.TrackMode,
		ReadingLesson: p.ReadingLesson,
		TajweedNotes:  p.TajweedNotes,
	}
	if p.NewMemorization != nil {
		s, f, t := int32(p.NewMemorization.Surah), int32(p.NewMemorization.FromAyah), int32(p.NewMemorization.ToAyah)
		params.NewMemSurah, params.NewMemFromAyah, params.NewMemToAyah = &s, &f, &t
	}
	if p.RecentReview != nil {
		s, f, t := int32(p.RecentReview.Surah), int32(p.RecentReview.FromAyah), int32(p.RecentReview.ToAyah)
		params.RecentRevSurah, params.RecentRevFromAyah, params.RecentRevToAyah = &s, &f, &t
	}
	if p.OldReview != nil {
		s, f, t := int32(p.OldReview.Surah), int32(p.OldReview.FromAyah), int32(p.OldReview.ToAyah)
		params.OldRevSurah, params.OldRevFromAyah, params.OldRevToAyah = &s, &f, &t
	}
	return r.q.SaveQuranExtension(ctx, params)
}

func (r *Repository) SaveArabicExtension(ctx context.Context, academyID, progressLogID uuid.UUID, p domain.ArabicProgressPayload) error {
	vocabRaw, err := json.Marshal(p.VocabItems)
	if err != nil {
		return err
	}
	return r.q.SaveArabicExtension(ctx, sqlcgen.SaveArabicExtensionParams{
		OrgID:          academyID,
		ProgressLogID:  progressLogID,
		LevelName:      p.LevelName,
		UnitName:       p.UnitName,
		LessonName:     p.LessonName,
		ReadingScore:   intPtrToInt32Ptr(p.ReadingScore),
		ListeningScore: intPtrToInt32Ptr(p.ListeningScore),
		SpeakingScore:  intPtrToInt32Ptr(p.SpeakingScore),
		WritingScore:   intPtrToInt32Ptr(p.WritingScore),
		VocabItems:     vocabRaw,
		GrammarRule:    p.GrammarRule,
	})
}

func (r *Repository) ListProgressLogs(ctx context.Context, filter domain.ProgressLogFilter) ([]domain.ProgressLog, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	studentIDs := filter.StudentIDs
	if studentIDs == nil {
		studentIDs = []uuid.UUID{}
	}
	rows, err := r.q.ListProgressLogs(ctx, sqlcgen.ListProgressLogsParams{
		OrgID:       filter.AcademyID,
		Limit:       limit,
		SubjectCode: filter.SubjectCode,
		TeacherID:   filter.TeacherID,
		StudentIds:  studentIDs,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.ProgressLog, 0, len(rows))
	for _, row := range rows {
		entry := domain.ProgressLog{
			ID:               row.ID,
			AcademyID:        row.OrgID,
			SubjectCode:      row.SubjectCode,
			TrackID:          row.TrackID,
			ClassGroupID:     row.ClassGroupID,
			SessionID:        row.SessionID,
			AssignmentID:     row.AssignmentID,
			StudentID:        row.StudentID,
			TeacherID:        row.TeacherID,
			EvaluationRating: int32PtrToIntPtr(row.EvaluationRating),
			Notes:            row.Notes,
			VoiceNoteRef:     row.VoiceNoteRef,
			LoggedAt:         row.LoggedAt.UTC(),
			CreatedAt:        row.CreatedAt.UTC(),
		}
		if row.QTrackMode != nil {
			q := domain.QuranRecitationPayload{
				TrackMode:       *row.QTrackMode,
				NewMemorization: buildSurahRange(row.QNewMemSurah, row.QNewMemFromAyah, row.QNewMemToAyah),
				RecentReview:    buildSurahRange(row.QRecentRevSurah, row.QRecentRevFromAyah, row.QRecentRevToAyah),
				OldReview:       buildSurahRange(row.QOldRevSurah, row.QOldRevFromAyah, row.QOldRevToAyah),
			}
			if row.QReadingLesson != nil {
				q.ReadingLesson = *row.QReadingLesson
			}
			if row.QTajweedNotes != nil {
				q.TajweedNotes = *row.QTajweedNotes
			}
			raw, mErr := json.Marshal(q)
			if mErr != nil {
				return nil, mErr
			}
			entry.Extension = raw
		} else if row.ALevelName != nil {
			a := domain.ArabicProgressPayload{
				LevelName:      *row.ALevelName,
				ReadingScore:   int32PtrToIntPtr(row.AReadingScore),
				ListeningScore: int32PtrToIntPtr(row.AListeningScore),
				SpeakingScore:  int32PtrToIntPtr(row.ASpeakingScore),
				WritingScore:   int32PtrToIntPtr(row.AWritingScore),
				VocabItems:     []domain.ArabicVocabItem{},
			}
			if row.AUnitName != nil {
				a.UnitName = *row.AUnitName
			}
			if row.ALessonName != nil {
				a.LessonName = *row.ALessonName
			}
			if row.AGrammarRule != nil {
				a.GrammarRule = *row.AGrammarRule
			}
			if len(row.AVocabItems) > 0 {
				if uErr := json.Unmarshal(row.AVocabItems, &a.VocabItems); uErr != nil {
					return nil, uErr
				}
			}
			raw, mErr := json.Marshal(a)
			if mErr != nil {
				return nil, mErr
			}
			entry.Extension = raw
		} else if len(row.ExtensionData) > 0 {
			entry.Extension = row.ExtensionData
		}
		out = append(out, entry)
	}
	return out, nil
}

func buildSurahRange(s, f, t *int32) *domain.SurahRange {
	if s == nil || f == nil || t == nil {
		return nil
	}
	return &domain.SurahRange{Surah: int(*s), FromAyah: int(*f), ToAyah: int(*t)}
}

func intPtrToInt32Ptr(v *int) *int32 {
	if v == nil {
		return nil
	}
	x := int32(*v)
	return &x
}

func int32PtrToIntPtr(v *int32) *int {
	if v == nil {
		return nil
	}
	x := int(*v)
	return &x
}
