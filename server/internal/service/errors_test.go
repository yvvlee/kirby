package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/proto/errs"
)

func TestAPIErrorMapping(t *testing.T) {
	require.NoError(t, apiError(nil))

	tests := []struct {
		name         string
		err          error
		wantCode     int32
		wantMetadata map[string]string
		match        func(error) bool
	}{
		{
			name:     "entity invalid",
			err:      entity.Invalid("bad field"),
			wantCode: http.StatusBadRequest,
			match:    errs.IsInvalidConfigData,
		},
		{
			name:     "entity conflict",
			err:      entity.Conflict("duplicate"),
			wantCode: http.StatusConflict,
			match:    errs.IsConfigStateConflict,
		},
		{
			name:     "repository key conflict",
			err:      repository.ErrKeyConflict,
			wantCode: http.StatusConflict,
			match:    errs.IsResourceKeyConflict,
		},
		{
			name:     "permission forbidden",
			err:      permission.ErrForbidden,
			wantCode: http.StatusForbidden,
			match:    errs.IsForbidden,
		},
		{
			name:         "repository not found with metadata",
			err:          repository.Missing("project"),
			wantCode:     http.StatusNotFound,
			wantMetadata: map[string]string{"resource": "project"},
			match:        errs.IsResourceNotFound,
		},
		{
			name:     "repository invalid argument",
			err:      repository.ErrInvalidArgument,
			wantCode: http.StatusBadRequest,
			match:    errs.IsInvalidParam,
		},
		{
			name:     "repository last system admin",
			err:      repository.ErrLastSystemAdmin,
			wantCode: http.StatusConflict,
			match:    errs.IsLastSystemAdmin,
		},
		{
			name:     "database error sanitized",
			err:      fmt.Errorf("%w: secret SQL details", repository.ErrDatabase),
			wantCode: http.StatusInternalServerError,
			match:    errs.IsDatabaseError,
		},
		{
			name:     "unknown internal error",
			err:      errors.New("unexpected failure"),
			wantCode: http.StatusInternalServerError,
			match:    errs.IsInternal,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := apiError(test.err)
			mapped := kratoserrors.FromError(err)
			require.NotNil(t, mapped)
			assert.Equal(t, test.wantCode, mapped.Code)
			assert.True(t, test.match(err))
			assert.NotContains(t, mapped.Message, "secret SQL details")
			for key, value := range test.wantMetadata {
				assert.Equal(t, value, mapped.Metadata[key])
			}
		})
	}
}

func TestEnvironmentPermissionServiceRejectsNilRole(t *testing.T) {
	svc := &EnvironmentPermissionService{}
	_, err := svc.UpdateEnvironmentPermissionMatrix(context.Background(), &admin.UpdateEnvironmentPermissionMatrixRequest{
		EnvironmentID: 1,
		Roles:         []*admin.EnvironmentPermissionRole{nil},
	})
	require.Error(t, err)
	assert.True(t, errs.IsInvalidParam(err))
}
