package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/etkan/server/internal/modules/teaching/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/teaching/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var _ domain.MeetingRepository = (*Repository)(nil)

func (r *Repository) UpsertMeetingConnection(ctx context.Context, conn domain.MeetingConnection) error {
	return r.q.UpsertMeetingConnection(ctx, sqlcgen.UpsertMeetingConnectionParams{
		OrgID:           conn.AcademyID,
		TeacherID:       conn.TeacherID,
		Provider:        conn.Provider,
		AccountEmail:    conn.AccountEmail,
		AccessTokenEnc:  conn.AccessTokenEnc,
		RefreshTokenEnc: conn.RefreshTokenEnc,
		ExpiresAt:       conn.ExpiresAt,
		ConnectedAt:     conn.ConnectedAt.UTC(),
		UpdatedAt:       conn.UpdatedAt.UTC(),
	})
}

func (r *Repository) GetMeetingConnection(ctx context.Context, academyID, teacherID uuid.UUID, provider string) (*domain.MeetingConnection, error) {
	row, err := r.q.GetMeetingConnection(ctx, sqlcgen.GetMeetingConnectionParams{
		OrgID:     academyID,
		TeacherID: teacherID,
		Provider:  provider,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrProviderNotConnected
		}
		return nil, err
	}
	return toDomainMeetingConnection(row), nil
}

func (r *Repository) ListMeetingConnectionsByTeacher(ctx context.Context, academyID, teacherID uuid.UUID) ([]domain.MeetingConnection, error) {
	rows, err := r.q.ListMeetingConnectionsByTeacher(ctx, sqlcgen.ListMeetingConnectionsByTeacherParams{
		OrgID:     academyID,
		TeacherID: teacherID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.MeetingConnection, 0, len(rows))
	for _, row := range rows {
		out = append(out, *toDomainMeetingConnection(row))
	}
	return out, nil
}

func (r *Repository) DeleteMeetingConnection(ctx context.Context, academyID, teacherID uuid.UUID, provider string) error {
	return r.q.DeleteMeetingConnection(ctx, sqlcgen.DeleteMeetingConnectionParams{
		OrgID:     academyID,
		TeacherID: teacherID,
		Provider:  provider,
	})
}

func (r *Repository) CreateOAuthNonce(ctx context.Context, nonce domain.OAuthNonce) error {
	return r.q.CreateOAuthNonce(ctx, sqlcgen.CreateOAuthNonceParams{
		Nonce:     nonce.Nonce,
		OrgID:     nonce.AcademyID,
		TeacherID: nonce.TeacherID,
		Provider:  nonce.Provider,
		ExpiresAt: nonce.ExpiresAt.UTC(),
	})
}

func (r *Repository) ConsumeOAuthNonce(ctx context.Context, nonce string, academyID, teacherID uuid.UUID, provider string, now time.Time) (bool, error) {
	ts := now.UTC()
	rows, err := r.q.ConsumeOAuthNonce(ctx, sqlcgen.ConsumeOAuthNonceParams{
		Nonce:      nonce,
		OrgID:      academyID,
		TeacherID:  teacherID,
		Provider:   provider,
		ConsumedAt: &ts,
	})
	if err != nil {
		return false, err
	}
	return rows == 1, nil
}

func toDomainMeetingConnection(row sqlcgen.TeachingMeetingConnection) *domain.MeetingConnection {
	return &domain.MeetingConnection{
		AcademyID:       row.OrgID,
		TeacherID:       row.TeacherID,
		Provider:        row.Provider,
		AccountEmail:    row.AccountEmail,
		AccessTokenEnc:  row.AccessTokenEnc,
		RefreshTokenEnc: row.RefreshTokenEnc,
		ExpiresAt:       row.ExpiresAt,
		ConnectedAt:     row.ConnectedAt.UTC(),
		UpdatedAt:       row.UpdatedAt.UTC(),
	}
}
