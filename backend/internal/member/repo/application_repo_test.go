package repo

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Yogdunana/StarByte/backend/internal/member/model"
	usermodel "github.com/Yogdunana/StarByte/backend/internal/user/model"
	"github.com/Yogdunana/StarByte/backend/pkg/testutil"
)

func TestCreateWithHistoryRollsBackOnHistoryFailure(t *testing.T) {
	tx := testutil.OpenPostgres(t).Begin()
	defer tx.Rollback()
	userID := uuid.New()
	require.NoError(t, tx.Create(&usermodel.User{
		ID: userID, Username: "app-" + uuid.NewString()[:8], PasswordHash: "x", Status: 0,
	}).Error)

	app := &model.MemberApplication{
		ID: uuid.New(), UserID: userID, Type: model.ApplicantMember,
		RealName: "张三", StudentNo: "2024" + uuid.NewString()[:6],
		Status: model.AppPending, RequiredFields: model.JSONStrings{},
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	// 历史引用不存在的申请，外键失败；申请插入必须一起回滚。
	bad := &model.ApplicationHistory{
		ID: uuid.New(), ApplicationID: uuid.New(), FromStatus: 0,
		ToStatus: model.AppPending, Comment: "提交申请", Extra: []byte("{}"), CreatedAt: time.Now(),
	}
	err := NewApplicationRepo(tx).CreateWithHistory(context.Background(), app, bad)
	require.Error(t, err)

	var count int64
	require.NoError(t, tx.Model(&model.MemberApplication{}).Where("id = ?", app.ID).Count(&count).Error)
	require.Zero(t, count, "历史写入失败时申请不应残留")
}
