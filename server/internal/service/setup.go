package service

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/auth/passwordpolicy"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/proto/errs"
)

type setupLogic interface {
	GetSetupStatus(ctx context.Context) (bool, error)
	CreateInitialAdmin(ctx context.Context, username string, nickname string, plainPassword string, email string) error
}

// SetupService exposes only the operations required before the first login.
type SetupService struct {
	logic setupLogic
}

var _ admin.SetupServiceHTTPServer = (*SetupService)(nil)

// NewSetupService constructs SetupService.
func NewSetupService(logicLayer *logic.SetupLogic) *SetupService {
	return &SetupService{
		logic: logicLayer,
	}
}

// GetSetupStatus exposes persistent setup state without requiring a login.
func (s *SetupService) GetSetupStatus(ctx context.Context, _ *emptypb.Empty) (*admin.SetupStatusReply, error) {
	initialized, err := s.logic.GetSetupStatus(ctx)
	if err != nil {
		return nil, errs.ErrorInternal("setup status is unavailable")
	}
	return &admin.SetupStatusReply{Initialized: initialized}, nil
}

// CreateInitialAdmin creates the initial system administrator account.
func (s *SetupService) CreateInitialAdmin(ctx context.Context, request *admin.CreateInitialAdminRequest) (*emptypb.Empty, error) {
	if err := validateInitialAdmin(request); err != nil {
		return nil, err
	}
	err := s.logic.CreateInitialAdmin(ctx, strings.ToLower(strings.TrimSpace(request.Username)), request.Nickname, request.Password, strings.ToLower(strings.TrimSpace(request.Email)))
	if err != nil {
		return nil, apiError(err)
	}
	return &emptypb.Empty{}, nil
}

func validateInitialAdmin(request *admin.CreateInitialAdminRequest) error {
	if request == nil {
		return errs.ErrorBadRequest("administrator credentials are required")
	}
	if err := request.Validate(); err != nil {
		return errs.ErrorBadRequest("administrator credentials are invalid")
	}
	if !validSetupName(request.Username) || !validSetupName(request.Nickname) {
		return errs.ErrorBadRequest("administrator name is invalid")
	}
	if err := passwordpolicy.Validate(request.Password); err != nil {
		return errs.ErrorPasswordPolicyViolation("%s", err.Error())
	}
	return nil
}

func validSetupName(value string) bool {
	if !utf8.ValidString(value) || value != strings.TrimSpace(value) || value == "" {
		return false
	}
	return strings.IndexFunc(value, unicode.IsControl) == -1
}
