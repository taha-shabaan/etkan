package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/etkan/server/internal/modules/academy/adapters/postgres/sqlcgen"
	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/etkan/server/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// RosterRepository persists Academy ClassGroups, enrollments, reassignment audit logs,
// and teacher/student roster isolation queries via sqlcgen.
type RosterRepository struct {
	q *sqlcgen.Queries
}

var _ domain.RosterRepository = (*RosterRepository)(nil)

func NewRosterRepository(pool *database.Pool) *RosterRepository {
	return &RosterRepository{q: sqlcgen.New(pool)}
}

func (r *RosterRepository) CreateClassGroup(ctx context.Context, cg *domain.ClassGroup) error {
	err := r.q.InsertClassGroup(ctx, sqlcgen.InsertClassGroupParams{
		ID:          cg.ID,
		OrgID:       cg.AcademyID,
		Name:        cg.Name,
		SubjectCode: cg.SubjectCode,
		TeacherID:   cg.TeacherID,
		MaxStudents: int32(cg.MaxStudents),
		Status:      string(cg.Status),
		CreatedAt:   cg.CreatedAt,
		UpdatedAt:   cg.UpdatedAt,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return domain.ErrTargetTeacherInvalid
		}
		return err
	}
	return nil
}

func (r *RosterRepository) GetClassGroupByID(ctx context.Context, academyID, groupID uuid.UUID) (*domain.ClassGroup, error) {
	row, err := r.q.GetClassGroupByID(ctx, sqlcgen.GetClassGroupByIDParams{
		OrgID: academyID,
		ID:    groupID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrClassGroupNotFound
		}
		return nil, err
	}
	return toDomainClassGroup(row), nil
}

func (r *RosterRepository) GetClassGroupForUpdate(ctx context.Context, academyID, groupID uuid.UUID) (*domain.ClassGroup, error) {
	row, err := r.q.GetClassGroupByIDForUpdate(ctx, sqlcgen.GetClassGroupByIDForUpdateParams{
		OrgID: academyID,
		ID:    groupID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrClassGroupNotFound
		}
		return nil, err
	}
	return toDomainClassGroup(row), nil
}

func (r *RosterRepository) ListClassGroupsByAcademy(ctx context.Context, academyID uuid.UUID) ([]*domain.ClassGroup, error) {
	rows, err := r.q.ListClassGroupsByAcademy(ctx, academyID)
	if err != nil {
		return nil, err
	}
	return mapClassGroups(rows), nil
}

func (r *RosterRepository) ListClassGroupsByTeacher(ctx context.Context, academyID, teacherID uuid.UUID) ([]*domain.ClassGroup, error) {
	rows, err := r.q.ListClassGroupsByTeacher(ctx, sqlcgen.ListClassGroupsByTeacherParams{
		OrgID:     academyID,
		TeacherID: teacherID,
	})
	if err != nil {
		return nil, err
	}
	return mapClassGroups(rows), nil
}

func (r *RosterRepository) ListActiveClassGroupsByTeacher(ctx context.Context, academyID, teacherID uuid.UUID) ([]*domain.ClassGroup, error) {
	rows, err := r.q.ListActiveClassGroupsByTeacher(ctx, sqlcgen.ListActiveClassGroupsByTeacherParams{
		OrgID:     academyID,
		TeacherID: teacherID,
	})
	if err != nil {
		return nil, err
	}
	return mapClassGroups(rows), nil
}

func (r *RosterRepository) UpdateClassGroupTeacher(ctx context.Context, academyID, groupID, newTeacherID uuid.UUID, updatedAt time.Time) error {
	rows, err := r.q.UpdateClassGroupTeacher(ctx, sqlcgen.UpdateClassGroupTeacherParams{
		OrgID:     academyID,
		ID:        groupID,
		TeacherID: newTeacherID,
		UpdatedAt: updatedAt,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return domain.ErrTargetTeacherInvalid
		}
		return err
	}
	if rows == 0 {
		return domain.ErrClassGroupNotFound
	}
	return nil
}

func (r *RosterRepository) RecordReassignment(ctx context.Context, rec domain.ClassGroupReassignment) error {
	return r.q.InsertClassGroupReassignment(ctx, sqlcgen.InsertClassGroupReassignmentParams{
		ID:                rec.ID,
		OrgID:             rec.AcademyID,
		ClassGroupID:      rec.ClassGroupID,
		PreviousTeacherID: rec.PreviousTeacherID,
		NewTeacherID:      rec.NewTeacherID,
		ReassignedBy:      rec.ReassignedBy,
		Reason:            rec.Reason,
		ReassignedAt:      rec.ReassignedAt,
	})
}

func (r *RosterRepository) ListReassignments(ctx context.Context, academyID, groupID uuid.UUID) ([]domain.ClassGroupReassignment, error) {
	rows, err := r.q.ListClassGroupReassignments(ctx, sqlcgen.ListClassGroupReassignmentsParams{
		OrgID:        academyID,
		ClassGroupID: groupID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.ClassGroupReassignment, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.ClassGroupReassignment{
			ID:                row.ID,
			AcademyID:         row.OrgID,
			ClassGroupID:      row.ClassGroupID,
			PreviousTeacherID: row.PreviousTeacherID,
			NewTeacherID:      row.NewTeacherID,
			ReassignedBy:      row.ReassignedBy,
			Reason:            row.Reason,
			ReassignedAt:      row.ReassignedAt.UTC(),
		})
	}
	return out, nil
}

func (r *RosterRepository) EnrollStudent(ctx context.Context, academyID, groupID, studentID uuid.UUID, enrolledAt time.Time) error {
	err := r.q.InsertClassGroupStudent(ctx, sqlcgen.InsertClassGroupStudentParams{
		OrgID:        academyID,
		ClassGroupID: groupID,
		StudentID:    studentID,
		EnrolledAt:   enrolledAt,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return domain.ErrStudentNotFound
		}
		return err
	}
	return nil
}

func (r *RosterRepository) CountActiveStudentsInGroup(ctx context.Context, academyID, groupID uuid.UUID) (int, error) {
	count, err := r.q.CountActiveStudentsInClassGroup(ctx, sqlcgen.CountActiveStudentsInClassGroupParams{
		OrgID:        academyID,
		ClassGroupID: groupID,
	})
	return int(count), err
}

func (r *RosterRepository) IsStudentEnrolledInGroup(ctx context.Context, academyID, groupID, studentID uuid.UUID) (bool, error) {
	return r.q.IsStudentEnrolledInClassGroup(ctx, sqlcgen.IsStudentEnrolledInClassGroupParams{
		OrgID:        academyID,
		ClassGroupID: groupID,
		StudentID:    studentID,
	})
}

func (r *RosterRepository) ListGroupStudentIDs(ctx context.Context, academyID, groupID uuid.UUID) ([]uuid.UUID, error) {
	return r.q.ListClassGroupStudentIDs(ctx, sqlcgen.ListClassGroupStudentIDsParams{
		OrgID:        academyID,
		ClassGroupID: groupID,
	})
}

func (r *RosterRepository) IsStudentAssignedToTeacher(ctx context.Context, academyID, teacherID, studentID uuid.UUID) (bool, error) {
	return r.q.IsStudentAssignedToTeacher(ctx, sqlcgen.IsStudentAssignedToTeacherParams{
		OrgID:     academyID,
		TeacherID: teacherID,
		StudentID: studentID,
	})
}

func (r *RosterRepository) ListTeachers(ctx context.Context, academyID uuid.UUID) ([]domain.TeacherSummary, error) {
	rows, err := r.q.ListAcademyTeachers(ctx, academyID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.TeacherSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.TeacherSummary{
			UserID:                row.UserID,
			FirstName:             row.FirstName,
			LastName:              row.LastName,
			Email:                 derefString(row.Email),
			Status:                row.MembershipStatus,
			ActiveClassGroupCount: int(row.ActiveClassGroupCount),
			JoinedAt:              row.JoinedAt.UTC(),
		})
	}
	return out, nil
}

func (r *RosterRepository) GetTeacherByID(ctx context.Context, academyID, teacherID uuid.UUID) (domain.TeacherSummary, error) {
	row, err := r.q.GetAcademyTeacherByID(ctx, sqlcgen.GetAcademyTeacherByIDParams{
		OrgID:  academyID,
		UserID: teacherID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.TeacherSummary{}, domain.ErrTeacherNotFound
		}
		return domain.TeacherSummary{}, err
	}
	return domain.TeacherSummary{
		UserID:    row.UserID,
		FirstName: row.FirstName,
		LastName:  row.LastName,
		Email:     derefString(row.Email),
		Status:    row.MembershipStatus,
		JoinedAt:  row.JoinedAt.UTC(),
	}, nil
}

func (r *RosterRepository) IsActiveMemberWithAnyRole(ctx context.Context, academyID, userID uuid.UUID, roleCodes []string) (bool, error) {
	return r.q.MemberHasActiveRoleCode(ctx, sqlcgen.MemberHasActiveRoleCodeParams{
		OrgID:     academyID,
		UserID:    userID,
		RoleCodes: roleCodes,
	})
}

func (r *RosterRepository) IsActiveOwner(ctx context.Context, academyID, userID uuid.UUID) (bool, error) {
	return r.q.MemberIsActiveOwner(ctx, sqlcgen.MemberIsActiveOwnerParams{
		OrgID:  academyID,
		UserID: userID,
	})
}

func (r *RosterRepository) CountActiveOwners(ctx context.Context, academyID uuid.UUID) (int, error) {
	count, err := r.q.CountActiveAcademyOwners(ctx, academyID)
	return int(count), err
}

func (r *RosterRepository) DisableMembership(ctx context.Context, academyID, userID uuid.UUID) error {
	rows, err := r.q.DisableAcademyMembership(ctx, sqlcgen.DisableAcademyMembershipParams{
		OrgID:  academyID,
		UserID: userID,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrMemberNotFound
	}
	return nil
}

func (r *RosterRepository) ListAllStudents(ctx context.Context, academyID uuid.UUID) ([]domain.StudentSummary, error) {
	rows, err := r.q.ListAllAcademyStudents(ctx, academyID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.StudentSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainStudent(row.UserID, row.FirstName, row.LastName, row.Email, row.Username, row.IsChild, row.MembershipStatus, row.JoinedAt))
	}
	return out, nil
}

func (r *RosterRepository) ListTeacherStudents(ctx context.Context, academyID, teacherID uuid.UUID) ([]domain.StudentSummary, error) {
	rows, err := r.q.ListTeacherStudents(ctx, sqlcgen.ListTeacherStudentsParams{
		OrgID:     academyID,
		TeacherID: teacherID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.StudentSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainStudent(row.UserID, row.FirstName, row.LastName, row.Email, row.Username, row.IsChild, row.MembershipStatus, row.JoinedAt))
	}
	return out, nil
}

func (r *RosterRepository) GetStudentByID(ctx context.Context, academyID, studentID uuid.UUID) (domain.StudentSummary, error) {
	row, err := r.q.GetAcademyStudentByID(ctx, sqlcgen.GetAcademyStudentByIDParams{
		OrgID:  academyID,
		UserID: studentID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.StudentSummary{}, domain.ErrStudentNotFound
		}
		return domain.StudentSummary{}, err
	}
	return toDomainStudent(row.UserID, row.FirstName, row.LastName, row.Email, row.Username, row.IsChild, row.MembershipStatus, row.JoinedAt), nil
}

func mapClassGroups(rows []sqlcgen.AcademyClassGroup) []*domain.ClassGroup {
	out := make([]*domain.ClassGroup, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainClassGroup(row))
	}
	return out
}

func derefString(ptr *string) string {
	if ptr == nil {
		return ""
	}
	return *ptr
}

func toDomainClassGroup(row sqlcgen.AcademyClassGroup) *domain.ClassGroup {
	return &domain.ClassGroup{
		ID:          row.ID,
		AcademyID:   row.OrgID,
		Name:        row.Name,
		SubjectCode: row.SubjectCode,
		TeacherID:   row.TeacherID,
		MaxStudents: int(row.MaxStudents),
		Status:      domain.ClassGroupStatus(row.Status),
		CreatedAt:   row.CreatedAt.UTC(),
		UpdatedAt:   row.UpdatedAt.UTC(),
	}
}

func toDomainStudent(id uuid.UUID, first, last string, email, username *string, isChild bool, status string, joinedAt time.Time) domain.StudentSummary {
	return domain.StudentSummary{
		UserID:    id,
		FirstName: first,
		LastName:  last,
		Email:     derefString(email),
		Username:  derefString(username),
		IsChild:   isChild,
		Status:    status,
		JoinedAt:  joinedAt.UTC(),
	}
}
