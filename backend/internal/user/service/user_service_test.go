package service

import (
	"context"
	"errors"
	"testing"

	rbacmodel "github.com/Yogdunana/StarByte/backend/internal/rbac/model"
	"github.com/Yogdunana/StarByte/backend/internal/user/dto"
	"github.com/Yogdunana/StarByte/backend/internal/user/model"
	"github.com/Yogdunana/StarByte/backend/pkg/config"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/Yogdunana/StarByte/backend/pkg/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type mockUserRepo struct {
	mock.Mock
}

func (m *mockUserRepo) Create(ctx context.Context, tx *gorm.DB, user *model.User) error {
	args := m.Called(ctx, tx, user)
	return args.Error(0)
}

func (m *mockUserRepo) GetByID(ctx context.Context, id uuid.UUID) (*model.User, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *mockUserRepo) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	args := m.Called(ctx, username)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *mockUserRepo) Update(ctx context.Context, tx *gorm.DB, user *model.User) error {
	args := m.Called(ctx, tx, user)
	return args.Error(0)
}

func (m *mockUserRepo) Delete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockUserRepo) HardDelete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockUserRepo) List(ctx context.Context, page, pageSize int, keyword string, status *int, deptID uuid.UUID, viewer uuid.UUID, scope *rbacmodel.DataScopeCondition) ([]model.User, int64, error) {
	args := m.Called(ctx, page, pageSize, keyword, status, deptID, viewer, scope)
	return args.Get(0).([]model.User), args.Get(1).(int64), args.Error(2)
}

func (m *mockUserRepo) UpdateLastLogin(ctx context.Context, id uuid.UUID, ip string) error {
	args := m.Called(ctx, id, ip)
	return args.Error(0)
}

func (m *mockUserRepo) GetByIdentity(ctx context.Context, identityType, identityValue string) (*model.User, error) {
	args := m.Called(ctx, identityType, identityValue)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *mockUserRepo) CreateIdentity(ctx context.Context, ident *model.UserIdentity) error {
	args := m.Called(ctx, ident)
	return args.Error(0)
}

func newTestUserService(repo *mockUserRepo) UserService {
	return NewUserService(nil, repo, &config.JWTConfig{Secret: "test"}, nil, nil)
}

func requireAppError(t *testing.T, err error, code int) {
	t.Helper()
	assert.Error(t, err)
	var appErr *response.AppError
	assert.True(t, errors.As(err, &appErr))
	assert.Equal(t, code, appErr.Code)
}

func TestParseRequiredUUID_Invalid(t *testing.T) {
	id, err := parseRequiredUUID("not-a-uuid", "用户ID")
	assert.Equal(t, uuid.Nil, id)
	requireAppError(t, err, response.CodeBadRequest)
}

func TestParseRequiredUUID_Valid(t *testing.T) {
	want := uuid.New()
	got, err := parseRequiredUUID(want.String(), "用户ID")
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestParseOptionalUUID_Empty(t *testing.T) {
	got, err := parseOptionalUUID("", "部门ID")
	assert.NoError(t, err)
	assert.Nil(t, got)
}

func TestParseOptionalUUID_Invalid(t *testing.T) {
	got, err := parseOptionalUUID("bad-id", "部门ID")
	assert.Nil(t, got)
	requireAppError(t, err, response.CodeBadRequest)
}

func TestGetCurrentUser_InvalidUUID(t *testing.T) {
	svc := newTestUserService(&mockUserRepo{})
	result, err := svc.GetCurrentUser(context.Background(), "not-a-uuid")
	assert.Nil(t, result)
	requireAppError(t, err, response.CodeBadRequest)
}

func TestChangePassword_InvalidUUID(t *testing.T) {
	svc := newTestUserService(&mockUserRepo{})
	err := svc.ChangePassword(context.Background(), "%%%", &dto.ChangePasswordRequest{
		OldPassword: "oldpass123",
		NewPassword: "NewPass456!",
	})
	requireAppError(t, err, response.CodeBadRequest)
}

func TestUpdateProfile_InvalidUUID(t *testing.T) {
	svc := newTestUserService(&mockUserRepo{})
	err := svc.UpdateProfile(context.Background(), "invalid", &dto.UpdateProfileRequest{RealName: "张三"})
	requireAppError(t, err, response.CodeBadRequest)
}

func TestList_InvalidDepartmentID(t *testing.T) {
	svc := newTestUserService(&mockUserRepo{})
	list, total, err := svc.List(context.Background(), uuid.New(), &dto.ListUserRequest{
		Page:         1,
		PageSize:     10,
		DepartmentID: "not-a-uuid",
	}, nil)
	assert.Nil(t, list)
	assert.Equal(t, int64(0), total)
	requireAppError(t, err, response.CodeBadRequest)
}

func TestCreate_InvalidDepartmentID(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestUserService(repo)
	repo.On("GetByUsername", mock.Anything, "alice").Return((*model.User)(nil), nil)

	result, err := svc.Create(context.Background(), &dto.CreateUserRequest{
		Username:     "alice",
		Password:     "pass1234",
		DepartmentID: "bad-dept",
	}, nil)
	assert.Nil(t, result)
	requireAppError(t, err, response.CodeBadRequest)
}

func TestCreate_InvalidPositionID(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestUserService(repo)
	repo.On("GetByUsername", mock.Anything, "alice").Return((*model.User)(nil), nil)

	result, err := svc.Create(context.Background(), &dto.CreateUserRequest{
		Username:   "alice",
		Password:   "pass1234",
		PositionID: "bad-pos",
	}, nil)
	assert.Nil(t, result)
	requireAppError(t, err, response.CodeBadRequest)
}

func TestUpdate_InvalidDepartmentID(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestUserService(repo)
	userID := uuid.New()
	repo.On("GetByID", mock.Anything, userID).Return(&model.User{ID: userID, Username: "alice"}, nil)

	result, err := svc.Update(context.Background(), userID, &dto.UpdateUserRequest{
		DepartmentID: "not-uuid",
	})
	assert.Nil(t, result)
	requireAppError(t, err, response.CodeBadRequest)
}

func TestUpdate_InvalidPositionID(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestUserService(repo)
	userID := uuid.New()
	repo.On("GetByID", mock.Anything, userID).Return(&model.User{ID: userID, Username: "alice"}, nil)

	result, err := svc.Update(context.Background(), userID, &dto.UpdateUserRequest{
		PositionID: "not-uuid",
	})
	assert.Nil(t, result)
	requireAppError(t, err, response.CodeBadRequest)
}

func TestGetCurrentUser_Success(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestUserService(repo)
	userID := uuid.New()
	repo.On("GetByID", mock.Anything, userID).Return(&model.User{
		ID:       userID,
		Username: "alice",
		RealName: "Alice",
	}, nil)

	result, err := svc.GetCurrentUser(context.Background(), userID.String())
	assert.NoError(t, err)
	assert.Equal(t, "alice", result.Username)
}

func (m *mockUserRepo) UpdateProfile(ctx context.Context, id uuid.UUID, changes map[string]interface{}) error {
	return m.Called(ctx, id, changes).Error(0)
}

func TestUpdateProfileOnlyWritesEditableFields(t *testing.T) {
	r := &mockUserRepo{}
	svc := newTestUserService(r)
	id := uuid.New()
	blank := ""
	original := &model.User{ID: id, Username: "stable-login", RealName: "Old", Status: 2}
	r.On("GetByID", mock.Anything, id).Return(original, nil)
	r.On("UpdateProfile", mock.Anything, id, map[string]interface{}{"real_name": "New", "phone": ""}).Return(nil)
	requireErr := svc.UpdateProfile(context.Background(), id.String(), &dto.UpdateProfileRequest{RealName: "New", Phone: &blank})
	assert.NoError(t, requireErr)
	assert.Equal(t, 2, original.Status)
	assert.Equal(t, "Old", original.RealName)
	r.AssertExpectations(t)
}

// fakeSessionRevoker 记录 RevokeAllUserSessions 调用，用于验证改密后是否触发吊销。
type fakeSessionRevoker struct {
	mock.Mock
}

func (f *fakeSessionRevoker) RevokeAllUserSessions(ctx context.Context, userID string) error {
	return f.Called(ctx, userID).Error(0)
}

// TestChangePassword_RevokesSessionsOnSuccess 证明改密成功后会调用 SessionRevoker.RevokeAllUserSessions。
func TestChangePassword_RevokesSessionsOnSuccess(t *testing.T) {
	repo := &mockUserRepo{}
	revoker := &fakeSessionRevoker{}
	svc := NewUserService(nil, repo, &config.JWTConfig{Secret: "test"}, nil, revoker)
	userID := uuid.New()
	hashedOld, err := utils.HashPassword("oldpass123")
	require.NoError(t, err)
	repo.On("GetByID", mock.Anything, userID).Return(&model.User{ID: userID, Username: "alice", PasswordHash: hashedOld}, nil)
	repo.On("Update", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	revoker.On("RevokeAllUserSessions", mock.Anything, userID.String()).Return(nil)

	err = svc.ChangePassword(context.Background(), userID.String(), &dto.ChangePasswordRequest{
		OldPassword: "oldpass123",
		NewPassword: "NewPass456!",
	})
	assert.NoError(t, err)
	revoker.AssertCalled(t, "RevokeAllUserSessions", mock.Anything, userID.String())
	repo.AssertExpectations(t)
	revoker.AssertExpectations(t)
}

// TestChangePassword_DoesNotRevokeOnWrongOldPassword 证明旧密码错误（改密未发生）时不调用吊销。
func TestChangePassword_DoesNotRevokeOnWrongOldPassword(t *testing.T) {
	repo := &mockUserRepo{}
	revoker := &fakeSessionRevoker{}
	svc := NewUserService(nil, repo, &config.JWTConfig{Secret: "test"}, nil, revoker)
	userID := uuid.New()
	hashedOld, err := utils.HashPassword("oldpass123")
	require.NoError(t, err)
	repo.On("GetByID", mock.Anything, userID).Return(&model.User{ID: userID, Username: "alice", PasswordHash: hashedOld}, nil)

	err = svc.ChangePassword(context.Background(), userID.String(), &dto.ChangePasswordRequest{
		OldPassword: "wrongpass",
		NewPassword: "NewPass456!",
	})
	assert.Error(t, err)
	revoker.AssertNotCalled(t, "RevokeAllUserSessions", mock.Anything, mock.Anything)
}

func TestUserInScope(t *testing.T) {
	viewer := uuid.New()
	deptA, deptB := uuid.New(), uuid.New()
	crossDeptUser := &model.User{ID: uuid.New(), DepartmentID: &deptA}
	noDeptUser := &model.User{ID: uuid.New()}

	cases := []struct {
		name   string
		scope  *rbacmodel.DataScopeCondition
		user   *model.User
		expect bool
	}{
		{"nil 范围视为不限", nil, crossDeptUser, true},
		{"空条件视为不限", &rbacmodel.DataScopeCondition{}, crossDeptUser, true},
		{"仅本人-命中", &rbacmodel.DataScopeCondition{Query: "1 = 0", IsSelf: true}, &model.User{ID: viewer}, true},
		{"仅本人-未命中", &rbacmodel.DataScopeCondition{Query: "1 = 0", IsSelf: true}, crossDeptUser, false},
		{"部门命中", &rbacmodel.DataScopeCondition{Query: "department_id IN ?", Args: []interface{}{[]uuid.UUID{deptA}}}, crossDeptUser, true},
		{"部门未命中", &rbacmodel.DataScopeCondition{Query: "department_id IN ?", Args: []interface{}{[]uuid.UUID{deptB}}}, crossDeptUser, false},
		{"无部门用户被部门范围拒绝", &rbacmodel.DataScopeCondition{Query: "department_id IN ?", Args: []interface{}{[]uuid.UUID{deptA}}}, noDeptUser, false},
		{"拒绝全部", &rbacmodel.DataScopeCondition{Query: "1 = 0"}, crossDeptUser, false},
		{"未知形态 fail-closed", &rbacmodel.DataScopeCondition{Query: "owner_id = ?"}, crossDeptUser, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expect, userInScope(tc.scope, viewer, tc.user))
		})
	}
}

func TestUpdateScopedRejectsCrossDepartment(t *testing.T) {
	repo := new(mockUserRepo)
	svc := NewUserService(nil, repo, &config.JWTConfig{}, nil, nil)

	targetID := uuid.New()
	otherDept := uuid.New()
	repo.On("GetByID", mock.Anything, targetID).
		Return(&model.User{ID: targetID, DepartmentID: &otherDept}, nil).Once()

	_, err := svc.UpdateScoped(context.Background(), uuid.New(), targetID, &dto.UpdateUserRequest{},
		&rbacmodel.DataScopeCondition{Query: "department_id IN ?", Args: []interface{}{[]uuid.UUID{uuid.New()}}})

	require.Error(t, err)
	var appErr *response.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, response.CodeForbidden, appErr.Code)
	repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
}

func TestGetByIDScopedAllowsSelfScope(t *testing.T) {
	repo := new(mockUserRepo)
	svc := NewUserService(nil, repo, &config.JWTConfig{}, nil, nil)

	selfID := uuid.New()
	self := &model.User{ID: selfID, Username: "self", RealName: "本人"}

	repo.On("GetByID", mock.Anything, selfID).Return(self, nil)

	result, err := svc.GetByIDScoped(context.Background(), selfID, selfID, &rbacmodel.DataScopeCondition{Query: "1 = 0", IsSelf: true})
	require.NoError(t, err)
	assert.Equal(t, selfID.String(), result.ID)
}

// TestCreate_RejectsDepartmentOutsideScope 证明受限范围不能往范围外部门建号。
func TestCreate_RejectsDepartmentOutsideScope(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestUserService(repo)
	deptA, deptB := uuid.New(), uuid.New()
	repo.On("GetByUsername", mock.Anything, "alice").Return((*model.User)(nil), nil)

	result, err := svc.Create(context.Background(), &dto.CreateUserRequest{
		Username:     "alice",
		Password:     "pass1234",
		DepartmentID: deptB.String(),
	}, &rbacmodel.DataScopeCondition{
		Query: "department_id IN ?",
		Args:  []interface{}{[]uuid.UUID{deptA}},
	})

	assert.Nil(t, result)
	requireAppError(t, err, response.CodeForbidden)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

// TestCreate_AllowsDepartmentInScope 证明范围内部门可正常建号。
func TestCreate_AllowsDepartmentInScope(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestUserService(repo)
	deptA := uuid.New()
	repo.On("GetByUsername", mock.Anything, "alice").Return((*model.User)(nil), nil)
	repo.On("Create", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	repo.On("GetByID", mock.Anything, mock.Anything).Return(&model.User{Username: "alice"}, nil)

	result, err := svc.Create(context.Background(), &dto.CreateUserRequest{
		Username:     "alice",
		Password:     "StrongPass1!",
		DepartmentID: deptA.String(),
	}, &rbacmodel.DataScopeCondition{
		Query: "department_id IN ?",
		Args:  []interface{}{[]uuid.UUID{deptA}},
	})

	require.NoError(t, err)
	assert.Equal(t, "alice", result.Username)
}

// TestDelete_RejectsOutOfScopeUser 证明删除入口不会越过数据范围。
func TestDelete_RejectsOutOfScopeUser(t *testing.T) {
	repo := new(mockUserRepo)
	svc := NewUserService(nil, repo, &config.JWTConfig{}, nil, nil)
	targetID := uuid.New()
	deptA, deptB := uuid.New(), uuid.New()
	repo.On("GetByID", mock.Anything, targetID).
		Return(&model.User{ID: targetID, DepartmentID: &deptB}, nil)

	err := svc.Delete(context.Background(), uuid.New(), targetID, &rbacmodel.DataScopeCondition{
		Query: "department_id IN ?",
		Args:  []interface{}{[]uuid.UUID{deptA}},
	})

	requireAppError(t, err, response.CodeForbidden)
	repo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
}

// TestDelete_AllowsInScopeUser 证明范围内用户可正常删除。
func TestDelete_AllowsInScopeUser(t *testing.T) {
	repo := new(mockUserRepo)
	svc := NewUserService(nil, repo, &config.JWTConfig{}, nil, nil)
	targetID := uuid.New()
	deptA := uuid.New()
	repo.On("GetByID", mock.Anything, targetID).
		Return(&model.User{ID: targetID, DepartmentID: &deptA}, nil)
	repo.On("Delete", mock.Anything, targetID).Return(nil)

	err := svc.Delete(context.Background(), uuid.New(), targetID, &rbacmodel.DataScopeCondition{
		Query: "department_id IN ?",
		Args:  []interface{}{[]uuid.UUID{deptA}},
	})

	require.NoError(t, err)
	repo.AssertExpectations(t)
}

// TestUpdateScopedRejectsSelf 证明管理员接口不允许操作自己的账号。
func TestUpdateScopedRejectsSelf(t *testing.T) {
	repo := new(mockUserRepo)
	svc := NewUserService(nil, repo, &config.JWTConfig{}, nil, nil)
	selfID := uuid.New()
	repo.On("GetByID", mock.Anything, selfID).Return(&model.User{ID: selfID}, nil)

	_, err := svc.UpdateScoped(context.Background(), selfID, selfID, &dto.UpdateUserRequest{}, nil)

	requireAppError(t, err, response.CodeForbidden)
	repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

// TestUpdateScopedRejectsDepartmentOutsideScope 证明改部门不能逃出数据范围。
func TestUpdateScopedRejectsDepartmentOutsideScope(t *testing.T) {
	repo := new(mockUserRepo)
	svc := NewUserService(nil, repo, &config.JWTConfig{}, nil, nil)
	targetID := uuid.New()
	deptA, deptB := uuid.New(), uuid.New()
	repo.On("GetByID", mock.Anything, targetID).
		Return(&model.User{ID: targetID, DepartmentID: &deptA}, nil)

	_, err := svc.UpdateScoped(context.Background(), uuid.New(), targetID,
		&dto.UpdateUserRequest{DepartmentID: deptB.String()},
		&rbacmodel.DataScopeCondition{Query: "department_id IN ?", Args: []interface{}{[]uuid.UUID{deptA}}})

	requireAppError(t, err, response.CodeForbidden)
	repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

// TestCreate_RejectsWeakPassword 证明管理员建号同样执行密码强度策略。
func TestCreate_RejectsWeakPassword(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestUserService(repo)
	repo.On("GetByUsername", mock.Anything, "alice").Return((*model.User)(nil), nil)

	result, err := svc.Create(context.Background(), &dto.CreateUserRequest{
		Username: "alice",
		Password: "Abc12345",
	}, nil)

	assert.Nil(t, result)
	requireAppError(t, err, response.CodePasswordTooWeak)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
}

// TestCreate_AcceptsStrongPassword 证明强密码可正常创建。
func TestCreate_AcceptsStrongPassword(t *testing.T) {
	repo := &mockUserRepo{}
	svc := newTestUserService(repo)
	repo.On("GetByUsername", mock.Anything, "alice").Return((*model.User)(nil), nil)
	repo.On("Create", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	repo.On("GetByID", mock.Anything, mock.Anything).Return(&model.User{Username: "alice"}, nil)

	result, err := svc.Create(context.Background(), &dto.CreateUserRequest{
		Username: "alice",
		Password: "StrongPass1!",
	}, nil)

	require.NoError(t, err)
	assert.Equal(t, "alice", result.Username)
	repo.AssertExpectations(t)
}

// TestEnsureDepartmentInScope 覆盖部门范围的已知形态。
func TestEnsureDepartmentInScope(t *testing.T) {
	deptA, deptB := uuid.New(), uuid.New()
	cases := []struct {
		name   string
		scope  *rbacmodel.DataScopeCondition
		deptID *uuid.UUID
		allow  bool
	}{
		{"nil 范围不限", nil, &deptA, true},
		{"空条件不限", &rbacmodel.DataScopeCondition{}, &deptA, true},
		{"部门命中", &rbacmodel.DataScopeCondition{Query: "department_id IN ?", Args: []interface{}{[]uuid.UUID{deptA}}}, &deptA, true},
		{"部门未命中", &rbacmodel.DataScopeCondition{Query: "department_id IN ?", Args: []interface{}{[]uuid.UUID{deptB}}}, &deptA, false},
		{"受限范围禁止无部门", &rbacmodel.DataScopeCondition{Query: "department_id IN ?", Args: []interface{}{[]uuid.UUID{deptA}}}, nil, false},
		{"仅本人禁止建号", &rbacmodel.DataScopeCondition{Query: "1 = 0", IsSelf: true}, &deptA, false},
		{"拒绝全部", &rbacmodel.DataScopeCondition{Query: "1 = 0"}, &deptA, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ensureDepartmentInScope(tc.scope, tc.deptID)
			if tc.allow {
				assert.NoError(t, err)
			} else {
				requireAppError(t, err, response.CodeForbidden)
			}
		})
	}
}
