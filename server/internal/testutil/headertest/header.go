// Package headertest adapts ordinary HTTP headers to generated transport mocks.
package headertest

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/testutil/mock_transport"
)

// New keeps header contents readable in test scenarios while mocking the transport contract.
// Parameters: t owns the mock lifecycle; headers contains the request headers.
// Returns: a generated header mock backed by the supplied values.
// Throws: fails the test on unexpected mock calls.
func New(t testing.TB, headers http.Header) *mock_transport.MockHeader {
	t.Helper()
	result := mock_transport.NewMockHeader(gomock.NewController(t))
	result.EXPECT().Get(gomock.Any()).DoAndReturn(headers.Get).AnyTimes()
	result.EXPECT().Set(gomock.Any(), gomock.Any()).DoAndReturn(headers.Set).AnyTimes()
	result.EXPECT().Add(gomock.Any(), gomock.Any()).DoAndReturn(headers.Add).AnyTimes()
	result.EXPECT().Values(gomock.Any()).DoAndReturn(headers.Values).AnyTimes()
	result.EXPECT().Keys().DoAndReturn(func() []string {
		keys := make([]string, 0, len(headers))
		for key := range headers {
			keys = append(keys, key)
		}
		return keys
	}).AnyTimes()
	return result
}
