package server

import (
	"context"
	"testing"

	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"go.uber.org/mock/gomock"
)

type serverTransactionsFixture struct {
	*mock_infra.MockTransactor
}

func newServerTransactionsFixture(t *testing.T, state *serverTransactionsFixture) *serverTransactionsFixture {
	t.Helper()
	m := mock_infra.NewMockTransactor(gomock.NewController(t))
	state.MockTransactor = m
	m.EXPECT().TX(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, operation func(context.Context) error) error {
		return operation(ctx)
	}).AnyTimes()
	return state
}
