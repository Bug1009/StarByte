package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Yogdunana/StarByte/backend/internal/notification/model"
)

func TestTemplateToResponseRejectsCorruptJSON(t *testing.T) {
	base := &model.NotificationTemplate{
		ID: uuid.New(), Code: "member_approved", Name: "入会通过",
		TitleTemplate: "t", BodyTemplate: "b",
	}

	badChannels := *base
	badChannels.Channels = `{"not":"array"}`
	_, err := TemplateToResponse(&badChannels)
	require.Error(t, err, "渠道 JSON 损坏应报错而不是静默返回空渠道")

	badSchema := *base
	badSchema.VariablesSchema = `[1,2]`
	_, err = TemplateToResponse(&badSchema)
	require.Error(t, err, "变量 schema JSON 损坏应报错")

	empty := *base
	resp, err := TemplateToResponse(&empty)
	require.NoError(t, err)
	require.Empty(t, resp.Channels)
	require.Empty(t, resp.VariablesSchema)
}
