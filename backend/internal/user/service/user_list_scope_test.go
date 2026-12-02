package service

import (
	"context"
	"testing"

	rbacmodel "github.com/Yogdunana/StarByte/backend/internal/rbac/model"
	"github.com/Yogdunana/StarByte/backend/internal/user/dto"
	"github.com/Yogdunana/StarByte/backend/internal/user/model"
	userrepo "github.com/Yogdunana/StarByte/backend/internal/user/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/config"
	"github.com/Yogdunana/StarByte/backend/pkg/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestListAppliesDataScope 证明列表查询会按部门范围和“仅本人”范围过滤。
func TestListAppliesDataScope(t *testing.T) {
	tx := testutil.OpenPostgres(t).Begin()
	defer tx.Rollback()

	suffix := uuid.NewString()[:8]
	deptA, deptB := uuid.New(), uuid.New()
	require.NoError(t, tx.Exec(
		"INSERT INTO departments(id,name,code,status) VALUES (?,?,?,0),(?,?,?,0)",
		deptA, "范围A"+suffix, "A"+suffix, deptB, "范围B"+suffix, "B"+suffix,
	).Error)

	userRepo := userrepo.NewUserRepo(tx)
	svc := NewUserService(tx, userRepo, &config.JWTConfig{}, nil, nil)
	prefix := "scope-" + suffix

	userA := &model.User{ID: uuid.New(), Username: prefix + "-a", PasswordHash: "x", DepartmentID: &deptA}
	userB := &model.User{ID: uuid.New(), Username: prefix + "-b", PasswordHash: "x", DepartmentID: &deptB}
	require.NoError(t, userRepo.Create(context.Background(), nil, userA))
	require.NoError(t, userRepo.Create(context.Background(), nil, userB))

	// 部门范围只返回本部门用户
	list, total, err := svc.List(context.Background(), uuid.New(), &dto.ListUserRequest{
		Page: 1, PageSize: 100, Keyword: prefix,
	}, &rbacmodel.DataScopeCondition{
		Query: "department_id IN ?",
		Args:  []interface{}{[]uuid.UUID{deptA}},
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
	assert.Equal(t, deptA.String(), list[0].DepartmentID)

	// 仅本人范围只返回自己
	list, total, err = svc.List(context.Background(), userA.ID, &dto.ListUserRequest{
		Page: 1, PageSize: 100, Keyword: prefix,
	}, &rbacmodel.DataScopeCondition{Query: "1 = 0", IsSelf: true})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
	assert.Equal(t, userA.ID.String(), list[0].ID)
}
