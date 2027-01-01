package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/etkan/server/internal/modules/teaching/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/teaching/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Repository persists Teaching Sessions, GiST-enforced attendance slots, and user timezones via sqlcgen.
type Repository struct {
	q *sqlcgen.Queries
}

var _ domain.Repository = (*Repository)(nil)

func NewRepository(pool *database.Pool) *Repository {
	return &Repository{q: sqlcgen.New(pool)}
}

func (r *Repository) CreateSessionWithAttendance(ctx context.Context, sess *domain.Session, studentIDs []uuid.UUID) error {
	var idem *string
	if sess.IdempotencyKey != "" {
		k := sess.IdempotencyKey
		idem = &k
	}
	if err := r.q.InsertSession(ctx, sqlcgen.InsertSessionParams{
		ID:                sess.ID,
		OrgID:             sess.AcademyID,
		ClassGroupID:      sess.ClassGroupID,
		TeacherID:         sess.TeacherID,
		StartsAt:          sess.StartsAt,
		EndsAt:            sess.EndsAt,
		Status:            string(sess.Status),
		MeetingUrl:        sess.MeetingURL,
		MeetingProvider:   sess.MeetingProvider,
		MeetingExternalID: sess.MeetingExternalID,
		IdempotencyKey:    idem,
		CreatedAt:         sess.CreatedAt,
		UpdatedAt:         sess.UpdatedAt,
	}); err != nil {
		return mapPgConstraintError(err)
	}

	for _, sid := range studentIDs {
		if err := r.q.InsertSessionAttendance(ctx, sqlcgen.InsertSessionAttendanceParams{
			OrgID:     sess.AcademyID,
			SessionID: sess.ID,
			StudentID: sid,
			StartsAt:  sess.StartsAt,
			EndsAt:    sess.EndsAt,
			Status:    string(domain.AttendanceScheduled),
			Notes:     "",
			MarkedBy:  nil,
			MarkedAt:  nil,
		}); err != nil {
			return mapPgConstraintError(err)
		}
	}
	return nil
}

func mapPgConstraintError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23P01":
			if pgErr.ConstraintName == "teaching_no_student_overlap" {
				return domain.ErrStudentOverlap
			}
			return domain.ErrTeacherOverlap
		case "23505":
			if pgErr.ConstraintName == "teaching_sessions_idem_idx" {
				return domain.ErrDuplicateIdempotency
			}
		}
	}
	return err
}

func (r *Repository) GetSessionByID(ctx context.Context, academyID, sessionID uuid.UUID) (*domain.Session, error) {
	row, err := r.q.GetSessionByID(ctx, sqlcgen.GetSessionByIDParams{
		OrgID: academyID,
		ID:    sessionID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSessionNotFound
		}
		return nil, err
	}
	return buildSession(row.ID, row.OrgID, row.ClassGroupID, row.TeacherID, row.StartsAt, row.EndsAt, row.Status, row.MeetingUrl, row.MeetingProvider, row.MeetingExternalID, row.IdempotencyKey, row.CreatedAt, row.UpdatedAt), nil
}

func (r *Repository) GetSessionByIDForUpdate(ctx context.Context, academyID, sessionID uuid.UUID) (*domain.Session, error) {
	row, err := r.q.GetSessionByIDForUpdate(ctx, sqlcgen.GetSessionByIDForUpdateParams{
		OrgID: academyID,
		ID:    sessionID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSessionNotFound
		}
		return nil, err
	}
	return buildSession(row.ID, row.OrgID, row.ClassGroupID, row.TeacherID, row.StartsAt, row.EndsAt, row.Status, row.MeetingUrl, row.MeetingProvider, row.MeetingExternalID, row.IdempotencyKey, row.CreatedAt, row.UpdatedAt), nil
}

func (r *Repository) GetSessionByIdempotencyKey(ctx context.Context, academyID uuid.UUID, key string) (*domain.Session, error) {
	row, err := r.q.GetSessionByIdempotencyKey(ctx, sqlcgen.GetSessionByIdempotencyKeyParams{
		OrgID:          academyID,
		IdempotencyKey: &key,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSessionNotFound
		}
		return nil, err
	}
	return buildSession(row.ID, row.OrgID, row.ClassGroupID, row.TeacherID, row.StartsAt, row.EndsAt, row.Status, row.MeetingUrl, row.MeetingProvider, row.MeetingExternalID, row.IdempotencyKey, row.CreatedAt, row.UpdatedAt), nil
}

func (r *Repository) ListSessionsByAcademy(ctx context.Context, academyID uuid.UUID) ([]*domain.Session, error) {
	rows, err := r.q.ListSessionsByAcademy(ctx, academyID)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Session, 0, len(rows))
	for _, row := range rows {
		out = append(out, buildSession(row.ID, row.OrgID, row.ClassGroupID, row.TeacherID, row.StartsAt, row.EndsAt, row.Status, row.MeetingUrl, row.MeetingProvider, row.MeetingExternalID, row.IdempotencyKey, row.CreatedAt, row.UpdatedAt))
	}
	return out, nil
}

func (r *Repository) ListSessionsByTeacher(ctx context.Context, academyID, teacherID uuid.UUID) ([]*domain.Session, error) {
	rows, err := r.q.ListSessionsByTeacher(ctx, sqlcgen.ListSessionsByTeacherParams{
		OrgID:     academyID,
		TeacherID: teacherID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Session, 0, len(rows))
	for _, row := range rows {
		out = append(out, buildSession(row.ID, row.OrgID, row.ClassGroupID, row.TeacherID, row.StartsAt, row.EndsAt, row.Status, row.MeetingUrl, row.MeetingProvider, row.MeetingExternalID, row.IdempotencyKey, row.CreatedAt, row.UpdatedAt))
	}
	return out, nil
}

func (r *Repository) ListSessionsByStudent(ctx context.Context, academyID, studentID uuid.UUID) ([]*domain.Session, error) {
	rows, err := r.q.ListSessionsByStudent(ctx, sqlcgen.ListSessionsByStudentParams{
		OrgID:     academyID,
		StudentID: studentID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Session, 0, len(rows))
	for _, row := range rows {
		out = append(out, buildSession(row.ID, row.OrgID, row.ClassGroupID, row.TeacherID, row.StartsAt, row.EndsAt, row.Status, row.MeetingUrl, row.MeetingProvider, row.MeetingExternalID, row.IdempotencyKey, row.CreatedAt, row.UpdatedAt))
	}
	return out, nil
}

func (r *Repository) ListSessionsByParticipant(ctx context.Context, academyID, userID uuid.UUID) ([]*domain.Session, error) {
	rows, err := r.q.ListSessionsByParticipant(ctx, sqlcgen.ListSessionsByParticipantParams{
		OrgID:     academyID,
		TeacherID: userID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Session, 0, len(rows))
	for _, row := range rows {
		out = append(out, buildSession(row.ID, row.OrgID, row.ClassGroupID, row.TeacherID, row.StartsAt, row.EndsAt, row.Status, row.MeetingUrl, row.MeetingProvider, row.MeetingExternalID, row.IdempotencyKey, row.CreatedAt, row.UpdatedAt))
	}
	return out, nil
}

func (r *Repository) ListSessionAttendance(ctx context.Context, academyID, sessionID uuid.UUID) ([]domain.AttendanceRecord, error) {
	rows, err := r.q.ListSessionAttendance(ctx, sqlcgen.ListSessionAttendanceParams{
		OrgID:     academyID,
		SessionID: sessionID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.AttendanceRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.AttendanceRecord{
			AcademyID: row.OrgID,
			SessionID: row.SessionID,
			StudentID: row.StudentID,
			Status:    domain.AttendanceStatus(row.Status),
			Notes:     row.Notes,
			MarkedBy:  row.MarkedBy,
			MarkedAt:  row.MarkedAt,
		})
	}
	return out, nil
}

func (r *Repository) UpdateStudentAttendance(ctx context.Context, academyID, sessionID, studentID, markedBy uuid.UUID, status domain.AttendanceStatus, notes string, markedAt time.Time) error {
	rows, err := r.q.UpdateStudentAttendance(ctx, sqlcgen.UpdateStudentAttendanceParams{
		OrgID:     academyID,
		SessionID: sessionID,
		StudentID: studentID,
		Status:    string(status),
		Notes:     notes,
		MarkedBy:  &markedBy,
		MarkedAt:  &markedAt,
	})
	if err != nil {
		return mapPgConstraintError(err)
	}
	if rows == 0 {
		return domain.ErrAttendanceNotFound
	}
	return nil
}

func (r *Repository) UpdateSessionStatus(ctx context.Context, academyID, sessionID uuid.UUID, status domain.SessionStatus, updatedAt time.Time) error {
	rows, err := r.q.UpdateSessionStatus(ctx, sqlcgen.UpdateSessionStatusParams{
		OrgID:     academyID,
		ID:        sessionID,
		Status:    string(status),
		UpdatedAt: updatedAt.UTC(),
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrSessionNotFound
	}
	return nil
}

func (r *Repository) CancelSession(ctx context.Context, academyID, sessionID uuid.UUID, updatedAt time.Time) error {
	rows, err := r.q.UpdateSessionStatus(ctx, sqlcgen.UpdateSessionStatusParams{
		OrgID:     academyID,
		ID:        sessionID,
		Status:    string(domain.SessionStatusCancelled),
		UpdatedAt: updatedAt.UTC(),
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrSessionNotFound
	}
	return r.q.CancelAllSessionAttendance(ctx, sqlcgen.CancelAllSessionAttendanceParams{
		OrgID:     academyID,
		SessionID: sessionID,
	})
}

func (r *Repository) GetUserTimezone(ctx context.Context, academyID, userID uuid.UUID) (string, error) {
	tz, err := r.q.GetUserTimezone(ctx, sqlcgen.GetUserTimezoneParams{
		OrgID:  academyID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.DefaultTimezone, nil
		}
		return "", err
	}
	return tz, nil
}

func (r *Repository) UpdateUserTimezone(ctx context.Context, academyID, userID uuid.UUID, tz string, updatedAt time.Time) error {
	return r.q.UpdateUserTimezone(ctx, sqlcgen.UpdateUserTimezoneParams{
		OrgID:     academyID,
		UserID:    userID,
		Timezone:  tz,
		UpdatedAt: updatedAt.UTC(),
	})
}

func buildSession(
	id, orgID, groupID, teacherID uuid.UUID,
	startsAt, endsAt time.Time,
	status, meetingURL, meetingProvider, meetingExternalID string,
	idemPtr *string,
	createdAt, updatedAt time.Time,
) *domain.Session {
	idem := ""
	if idemPtr != nil {
		idem = *idemPtr
	}
	return &domain.Session{
		ID:                id,
		AcademyID:         orgID,
		ClassGroupID:      groupID,
		TeacherID:         teacherID,
		StartsAt:          startsAt.UTC(),
		EndsAt:            endsAt.UTC(),
		Status:            domain.SessionStatus(status),
		MeetingURL:        meetingURL,
		MeetingProvider:   meetingProvider,
		MeetingExternalID: meetingExternalID,
		IdempotencyKey:    idem,
		CreatedAt:         createdAt.UTC(),
		UpdatedAt:         updatedAt.UTC(),
	}
}
