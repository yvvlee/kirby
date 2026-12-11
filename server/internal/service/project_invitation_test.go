package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/model"
)

func TestInvitationReplyMapsProjectMetadata(t *testing.T) {
	expiresAt := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	withProject := invitationReply(&logic.ProjectInvitationResult{
		Invitation: &model.ProjectInvitation{
			ProjectID: 42,
			Role:      "MEMBER",
			ExpiresAt: expiresAt,
		},
		Project: &model.Project{
			Name:        "Billing Service",
			Description: "Shared billing configurations",
		},
		Token: "secret-token",
	})
	require.NotNil(t, withProject)
	assert.Equal(t, int64(42), withProject.ProjectID)
	assert.Equal(t, "MEMBER", withProject.Role)
	assert.Equal(t, "2026-12-12T10:00:00Z", withProject.ExpiresAt)
	assert.Equal(t, "secret-token", withProject.Token)
	assert.Equal(t, "Billing Service", withProject.ProjectName)
	assert.Equal(t, "Shared billing configurations", withProject.ProjectDescription)

	withoutProject := invitationReply(&logic.ProjectInvitationResult{
		Invitation: &model.ProjectInvitation{
			ProjectID: 42,
			Role:      "GUEST",
			ExpiresAt: expiresAt,
		},
	})
	require.NotNil(t, withoutProject)
	assert.Empty(t, withoutProject.ProjectName)
	assert.Empty(t, withoutProject.ProjectDescription)
	assert.Empty(t, withoutProject.Token)
}
