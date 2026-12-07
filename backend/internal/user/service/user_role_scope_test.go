package service

import (
	"context"
	"testing"

	rbacmodel "github.com/Yogdunana/StarByte/backend/internal/rbac/model"
	"github.com/Yogdunana/StarByte/backend/internal/user/dto"
	userrepo "github.com/Yogdunana/StarByte/backend/internal/user/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/config"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/Yogdunana/StarByte/backend/pkg/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestUpdateScopedEnforcesRoleHierarchy 证明同级、上级与 super_admin 账号不可被管理。
func TestUpdateScopedEnforcesRoleHierarchy(t *testing.T) {
	tx := testutil.OpenPostgres(t).Begin()
	defer tx.Rollback()

	suffix := uuid.NewString()[:8]
	roles := []struct {
		code  string
		sort  int
		super bool
	}{
		{code: rbacmodel.RoleCodeSuperAdmin, sort: 0, super: true},
		{code: "president", sort: 1},
		{code: "minister", sort: 3},
	}
	roleIDs := map[string]uuid.UUID{}
	for _, role := range roles {
		require.NoError(t, tx.Exec(
			`INSERT INTO roles(id,name,code,status,is_system,sort_order) VALUES (?,?,?,0,?,?)
			 ON CONFLICT(code) DO UPDATE SET status=0,is_system=EXCLUDED.is_system,sort_order=EXCLUDED.sort_order`,
			uuid.New(), role.code, role.code, role.super, role.sort,
		).Error)
		var roleRow struct {
			ID uuid.UUID `gorm:"column:id"`
		}
		require.NoError(t, tx.Table("roles").Select("id").Where("code = ?", role.code).Take(&roleRow).Error)
		roleIDs[role.code] = roleRow.ID
	}

	createUser := func(name, roleCode string) uuid.UUID {
		id := uuid.New()
		require.NoError(t, tx.Exec(
			"INSERT INTO users(id,username,password_hash) VALUES (?,?,?)",
			id, name+"-"+suffix, "x",
		).Error)
		require.NoError(t, tx.Exec(
			"INSERT INTO user_roles(id,user_id,role_id) VALUES (?,?,?)",
			uuid.New(), id, roleIDs[roleCode],
		).Error)
		return id
	}

	president := createUser("president", "president")
	minister := createUser("minister", "minister")
	otherMinister := createUser("minister2", "minister")
	root := createUser("root", rbacmodel.RoleCodeSuperAdmin)
	otherRoot := createUser("root2", rbacmodel.RoleCodeSuperAdmin)

	svc := NewUserService(tx, userrepo.NewUserRepo(tx), &config.JWTConfig{}, nil, nil)
	ctx := context.Background()

	// 同级不可操作
	_, err := svc.UpdateScoped(ctx, minister, otherMinister, &dto.UpdateUserRequest{}, nil)
	requireAppError(t, err, response.CodeForbidden)

	// 下级不可操作上级
	_, err = svc.UpdateScoped(ctx, minister, president, &dto.UpdateUserRequest{}, nil)
	requireAppError(t, err, response.CodeForbidden)

	// super_admin 之间同样不可互相操作
	_, err = svc.UpdateScoped(ctx, root, otherRoot, &dto.UpdateUserRequest{}, nil)
	requireAppError(t, err, response.CodeForbidden)

	// 超级管理员可管理普通角色
	_, err = svc.UpdateScoped(ctx, root, minister, &dto.UpdateUserRequest{}, nil)
	require.NoError(t, err)
}
