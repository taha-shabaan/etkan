package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/etkan/server/internal/modules/academy/domain"
	"github.com/google/uuid"
)

// CallerScope carries the authenticated caller's effective RBAC snapshot for isolation checks.
type CallerScope struct {
	UserID      uuid.UUID
	Roles       []string
	Permissions []string
}

func (c CallerScope) Has(perm string) bool {
	return slices.Contains(c.Permissions, perm)
}

func (c CallerScope) IsOwner() bool {
	return slices.Contains(c.Roles, domain.RoleCodeOwner)
}

type ClassGroupView struct {
	ID          string    `json:"id"`
	AcademyID   string    `json:"academy_id"`
	Name        string    `json:"name"`
	SubjectCode string    `json:"subject_code"`
	TeacherID   string    `json:"teacher_id"`
	MaxStudents int       `json:"max_students"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ClassGroupReassignmentView struct {
	ID                string    `json:"id"`
	ClassGroupID      string    `json:"class_group_id"`
	PreviousTeacherID string    `json:"previous_teacher_id"`
	NewTeacherID      string    `json:"new_teacher_id"`
	ReassignedBy      string    `json:"reassigned_by"`
	Reason            string    `json:"reason"`
	ReassignedAt      time.Time `json:"reassigned_at"`
}

type TeacherView struct {
	UserID                string    `json:"user_id"`
	FirstName             string    `json:"first_name"`
	LastName              string    `json:"last_name"`
	Email                 string    `json:"email"`
	Status                string    `json:"status"`
	ActiveClassGroupCount int       `json:"active_class_group_count"`
	JoinedAt              time.Time `json:"joined_at"`
}

type StudentView struct {
	UserID    string    `json:"user_id"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Email     string    `json:"email,omitempty"`
	Username  string    `json:"username,omitempty"`
	IsChild   bool      `json:"is_child"`
	Status    string    `json:"status"`
	JoinedAt  time.Time `json:"joined_at"`
}

type DeactivateTeacherResult struct {
	TeacherID         string           `json:"teacher_id"`
	Status            string           `json:"status"`
	ActiveClassGroups []ClassGroupView `json:"active_class_groups"`
}

type ReassignClassGroupResult struct {
	ClassGroup   ClassGroupView             `json:"class_group"`
	Reassignment ClassGroupReassignmentView `json:"reassignment"`
}

type CreateClassGroupInput struct {
	Name        string
	SubjectCode string
	TeacherID   uuid.UUID
	MaxStudents int
}

func (s *Service) SetRosterRepository(repo domain.RosterRepository) {
	s.rosterRepo = repo
}

func (s *Service) CreateClassGroup(ctx context.Context, academyID uuid.UUID, caller CallerScope, input CreateClassGroupInput) (ClassGroupView, error) {
	if !caller.Has("groups.manage") {
		return ClassGroupView{}, domain.ErrForbiddenScope
	}
	cg, err := domain.NewClassGroup(academyID, input.Name, input.SubjectCode, input.TeacherID, input.MaxStudents, s.clock.Now())
	if err != nil {
		return ClassGroupView{}, err
	}
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		validTeacher, err := s.rosterRepo.IsActiveMemberWithAnyRole(txCtx, academyID, input.TeacherID, []string{domain.RoleCodeTeacher, domain.RoleCodeOwner})
		if err != nil {
			return err
		}
		if !validTeacher {
			return domain.ErrTargetTeacherInvalid
		}
		return s.rosterRepo.CreateClassGroup(txCtx, cg)
	}); err != nil {
		return ClassGroupView{}, err
	}
	return toClassGroupView(cg), nil
}

func (s *Service) ListClassGroups(ctx context.Context, academyID uuid.UUID, caller CallerScope, filterTeacherID *uuid.UUID) ([]ClassGroupView, error) {
	canAll := caller.Has("groups.view_all")
	canOwn := canAll || caller.Has("groups.view_own")
	if !canOwn {
		return nil, domain.ErrForbiddenScope
	}
	if !canAll && filterTeacherID != nil && *filterTeacherID != caller.UserID {
		return nil, domain.ErrForbiddenScope
	}

	var groups []*domain.ClassGroup
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		if canAll {
			if filterTeacherID != nil {
				groups, err = s.rosterRepo.ListClassGroupsByTeacher(txCtx, academyID, *filterTeacherID)
			} else {
				groups, err = s.rosterRepo.ListClassGroupsByAcademy(txCtx, academyID)
			}
			return err
		}
		groups, err = s.rosterRepo.ListClassGroupsByTeacher(txCtx, academyID, caller.UserID)
		return err
	}); err != nil {
		return nil, err
	}

	out := make([]ClassGroupView, 0, len(groups))
	for _, cg := range groups {
		out = append(out, toClassGroupView(cg))
	}
	return out, nil
}

func (s *Service) GetClassGroup(ctx context.Context, academyID, groupID uuid.UUID, caller CallerScope) (ClassGroupView, error) {
	canAll := caller.Has("groups.view_all")
	canOwn := canAll || caller.Has("groups.view_own")
	if !canOwn {
		return ClassGroupView{}, domain.ErrForbiddenScope
	}

	var cg *domain.ClassGroup
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		cg, err = s.rosterRepo.GetClassGroupByID(txCtx, academyID, groupID)
		return err
	}); err != nil {
		return ClassGroupView{}, err
	}
	if !canAll && cg.TeacherID != caller.UserID {
		return ClassGroupView{}, domain.ErrForbiddenScope
	}
	return toClassGroupView(cg), nil
}

func (s *Service) EnrollStudentInClassGroup(ctx context.Context, academyID, groupID, studentID uuid.UUID, caller CallerScope) error {
	if !caller.Has("groups.manage") {
		return domain.ErrForbiddenScope
	}
	if studentID == uuid.Nil {
		return domain.ErrInvalidStudentID
	}
	return s.withinTx(ctx, func(txCtx context.Context) error {
		cg, err := s.rosterRepo.GetClassGroupForUpdate(txCtx, academyID, groupID)
		if err != nil {
			return err
		}
		if err := cg.CanEnroll(0); err != nil && errors.Is(err, domain.ErrClassGroupArchived) {
			return err
		}
		student, err := s.rosterRepo.GetStudentByID(txCtx, academyID, studentID)
		if err != nil {
			return err
		}
		if student.Status != "active" {
			return domain.ErrStudentNotFound
		}
		alreadyEnrolled, err := s.rosterRepo.IsStudentEnrolledInGroup(txCtx, academyID, groupID, studentID)
		if err != nil {
			return err
		}
		if alreadyEnrolled {
			return nil
		}
		activeCount, err := s.rosterRepo.CountActiveStudentsInGroup(txCtx, academyID, groupID)
		if err != nil {
			return err
		}
		if err := cg.CanEnroll(activeCount); err != nil {
			return err
		}
		return s.rosterRepo.EnrollStudent(txCtx, academyID, groupID, studentID, s.clock.Now().UTC())
	})
}

func (s *Service) ListClassGroupStudentIDs(ctx context.Context, academyID, groupID uuid.UUID, caller CallerScope) ([]string, error) {
	canAllGroups := caller.Has("groups.view_all")
	canOwnGroups := canAllGroups || caller.Has("groups.view_own")
	canAllStudents := caller.Has("students.view_all")
	canOwnStudents := canAllStudents || caller.Has("students.view_own")
	if !canOwnGroups || !canOwnStudents {
		return nil, domain.ErrForbiddenScope
	}
	var ids []uuid.UUID
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		cg, err := s.rosterRepo.GetClassGroupByID(txCtx, academyID, groupID)
		if err != nil {
			return err
		}
		if (!canAllGroups && cg.TeacherID != caller.UserID) || (!canAllStudents && cg.TeacherID != caller.UserID) {
			return domain.ErrForbiddenScope
		}
		ids, err = s.rosterRepo.ListGroupStudentIDs(txCtx, academyID, groupID)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out, nil
}

func (s *Service) ReassignClassGroup(ctx context.Context, academyID, groupID, newTeacherID uuid.UUID, reason string, caller CallerScope) (ReassignClassGroupResult, error) {
	if !caller.Has("teachers.manage") && !caller.Has("groups.manage") {
		return ReassignClassGroupResult{}, domain.ErrForbiddenScope
	}
	var (
		updatedCG *domain.ClassGroup
		rec       domain.ClassGroupReassignment
	)
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		cg, err := s.rosterRepo.GetClassGroupByID(txCtx, academyID, groupID)
		if err != nil {
			return err
		}
		validTeacher, err := s.rosterRepo.IsActiveMemberWithAnyRole(txCtx, academyID, newTeacherID, []string{domain.RoleCodeTeacher, domain.RoleCodeOwner})
		if err != nil {
			return err
		}
		if !validTeacher {
			return domain.ErrTargetTeacherInvalid
		}
		rec, err = cg.ReassignTeacher(newTeacherID, caller.UserID, reason, s.clock.Now())
		if err != nil {
			return err
		}
		if err := s.rosterRepo.UpdateClassGroupTeacher(txCtx, academyID, groupID, newTeacherID, cg.UpdatedAt); err != nil {
			return err
		}
		if err := s.rosterRepo.RecordReassignment(txCtx, rec); err != nil {
			return err
		}
		if s.outbox != nil {
			if err := s.outbox.Append(txCtx, "academy", cg.PullEvents()...); err != nil {
				return err
			}
		}
		updatedCG = cg
		return nil
	}); err != nil {
		return ReassignClassGroupResult{}, err
	}
	return ReassignClassGroupResult{
		ClassGroup:   toClassGroupView(updatedCG),
		Reassignment: toReassignmentView(rec),
	}, nil
}

func (s *Service) ListClassGroupReassignments(ctx context.Context, academyID, groupID uuid.UUID, caller CallerScope) ([]ClassGroupReassignmentView, error) {
	canAll := caller.Has("groups.view_all")
	canOwn := canAll || caller.Has("groups.view_own")
	if !canOwn {
		return nil, domain.ErrForbiddenScope
	}
	var records []domain.ClassGroupReassignment
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		cg, err := s.rosterRepo.GetClassGroupByID(txCtx, academyID, groupID)
		if err != nil {
			return err
		}
		if !canAll && cg.TeacherID != caller.UserID {
			return domain.ErrForbiddenScope
		}
		records, err = s.rosterRepo.ListReassignments(txCtx, academyID, groupID)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]ClassGroupReassignmentView, 0, len(records))
	for _, rec := range records {
		out = append(out, toReassignmentView(rec))
	}
	return out, nil
}

func (s *Service) ListTeachers(ctx context.Context, academyID uuid.UUID, caller CallerScope) ([]TeacherView, error) {
	if !caller.Has("teachers.manage") {
		return nil, domain.ErrForbiddenScope
	}
	var teachers []domain.TeacherSummary
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		teachers, err = s.rosterRepo.ListTeachers(txCtx, academyID)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]TeacherView, 0, len(teachers))
	for _, t := range teachers {
		out = append(out, TeacherView{
			UserID:                t.UserID.String(),
			FirstName:             t.FirstName,
			LastName:              t.LastName,
			Email:                 t.Email,
			Status:                t.Status,
			ActiveClassGroupCount: t.ActiveClassGroupCount,
			JoinedAt:              t.JoinedAt,
		})
	}
	return out, nil
}

func (s *Service) DeactivateTeacher(ctx context.Context, academyID, teacherID uuid.UUID, caller CallerScope) (DeactivateTeacherResult, error) {
	if !caller.Has("teachers.manage") {
		return DeactivateTeacherResult{}, domain.ErrForbiddenScope
	}
	var activeGroups []*domain.ClassGroup
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		teacher, err := s.rosterRepo.GetTeacherByID(txCtx, academyID, teacherID)
		if err != nil {
			return err
		}
		isTargetOwner, err := s.rosterRepo.IsActiveOwner(txCtx, academyID, teacherID)
		if err != nil {
			return err
		}
		if isTargetOwner {
			if !caller.IsOwner() {
				return domain.ErrOwnerGrantForbidden
			}
			activeOwners, err := s.rosterRepo.CountActiveOwners(txCtx, academyID)
			if err != nil {
				return err
			}
			if activeOwners <= 1 {
				return domain.ErrLastOwnerProtected
			}
		}

		shouldDisable := teacher.Status != "disabled"
		if shouldDisable {
			if err := s.rosterRepo.DisableMembership(txCtx, academyID, teacherID); err != nil {
				return err
			}
		}
		activeGroups, err = s.rosterRepo.ListActiveClassGroupsByTeacher(txCtx, academyID, teacherID)
		if err != nil {
			return err
		}
		if shouldDisable && s.outbox != nil {
			evt := domain.NewTeacherDeactivated(academyID, teacherID, caller.UserID, len(activeGroups), s.clock.Now())
			if err := s.outbox.Append(txCtx, "academy", evt); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return DeactivateTeacherResult{}, err
	}

	views := make([]ClassGroupView, 0, len(activeGroups))
	for _, cg := range activeGroups {
		views = append(views, toClassGroupView(cg))
	}
	return DeactivateTeacherResult{
		TeacherID:         teacherID.String(),
		Status:            "disabled",
		ActiveClassGroups: views,
	}, nil
}

func (s *Service) ListStudents(ctx context.Context, academyID uuid.UUID, caller CallerScope) ([]StudentView, error) {
	canAll := caller.Has("students.view_all")
	canOwn := canAll || caller.Has("students.view_own")
	if !canOwn {
		return nil, domain.ErrForbiddenScope
	}
	var students []domain.StudentSummary
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		if canAll {
			students, err = s.rosterRepo.ListAllStudents(txCtx, academyID)
		} else {
			students, err = s.rosterRepo.ListTeacherStudents(txCtx, academyID, caller.UserID)
		}
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]StudentView, 0, len(students))
	for _, st := range students {
		out = append(out, toStudentView(st))
	}
	return out, nil
}

func (s *Service) GetStudent(ctx context.Context, academyID, studentID uuid.UUID, caller CallerScope) (StudentView, error) {
	canAll := caller.Has("students.view_all")
	canOwn := canAll || caller.Has("students.view_own")
	if !canOwn {
		return StudentView{}, domain.ErrForbiddenScope
	}
	var st domain.StudentSummary
	var assigned bool
	if err := s.withinTx(ctx, func(txCtx context.Context) error {
		var err error
		st, err = s.rosterRepo.GetStudentByID(txCtx, academyID, studentID)
		if err != nil {
			return err
		}
		if !canAll {
			assigned, err = s.rosterRepo.IsStudentAssignedToTeacher(txCtx, academyID, caller.UserID, studentID)
			if err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return StudentView{}, err
	}
	if !canAll && !assigned {
		return StudentView{}, domain.ErrForbiddenScope
	}
	return toStudentView(st), nil
}

func toClassGroupView(cg *domain.ClassGroup) ClassGroupView {
	return ClassGroupView{
		ID:          cg.ID.String(),
		AcademyID:   cg.AcademyID.String(),
		Name:        cg.Name,
		SubjectCode: cg.SubjectCode,
		TeacherID:   cg.TeacherID.String(),
		MaxStudents: cg.MaxStudents,
		Status:      string(cg.Status),
		CreatedAt:   cg.CreatedAt,
		UpdatedAt:   cg.UpdatedAt,
	}
}

func toReassignmentView(rec domain.ClassGroupReassignment) ClassGroupReassignmentView {
	return ClassGroupReassignmentView{
		ID:                rec.ID.String(),
		ClassGroupID:      rec.ClassGroupID.String(),
		PreviousTeacherID: rec.PreviousTeacherID.String(),
		NewTeacherID:      rec.NewTeacherID.String(),
		ReassignedBy:      rec.ReassignedBy.String(),
		Reason:            rec.Reason,
		ReassignedAt:      rec.ReassignedAt,
	}
}

func toStudentView(st domain.StudentSummary) StudentView {
	return StudentView{
		UserID:    st.UserID.String(),
		FirstName: st.FirstName,
		LastName:  st.LastName,
		Email:     st.Email,
		Username:  st.Username,
		IsChild:   st.IsChild,
		Status:    st.Status,
		JoinedAt:  st.JoinedAt,
	}
}
