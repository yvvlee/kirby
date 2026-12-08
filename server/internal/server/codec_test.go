package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-kratos/kratos/v3/encoding"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/yvvlee/kirby/server/api/common"
	errorsv1 "github.com/yvvlee/kirby/server/api/errors"
)

func TestApplicationJSONDecodesProtobufValues(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"id":"9007199254740993","createdAt":"2026-12-08T00:00:00Z","unknown":true}`))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	var user commonv1.User
	require.NoError(t, kratoshttp.DefaultRequestDecoder(request, &user))
	require.Equal(t, int64(9007199254740993), user.Id)
	require.Equal(t, int64(1796688000), user.CreatedAt.Seconds)
}

func TestApplicationJSONEncodesProtobufValues(t *testing.T) {
	for _, accept := range []string{"", "application/json"} {
		t.Run(accept, func(t *testing.T) { testApplicationJSONResponse(t, accept) })
	}
}

func testApplicationJSONResponse(t *testing.T, accept string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Accept", accept)
	response := httptest.NewRecorder()
	require.NoError(t, kratoshttp.DefaultResponseEncoder(response, request, &commonv1.User{
		Id:        9007199254740993,
		CreatedAt: &timestamppb.Timestamp{Seconds: 1796688000},
	}))
	require.Equal(t, "application/json", response.Header().Get("Content-Type"))
	require.Contains(t, response.Body.String(), `"id":"9007199254740993"`)
	require.Contains(t, response.Body.String(), `"createdAt":"2026-12-08T00:00:00Z"`)
	require.Contains(t, response.Body.String(), `"enabled":false`)
}

func TestApplicationJSONRejectsOrdinaryGoValues(t *testing.T) {
	codec := encoding.GetCodec("json")
	_, err := codec.Marshal(map[string]string{"message": "not a protobuf message"})
	require.ErrorContains(t, err, "want proto.Message")
	var value map[string]string
	require.ErrorContains(t, codec.Unmarshal([]byte(`{"message":"value"}`), &value), "want proto.Message")
}

func TestApplicationJSONEncodesErrors(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Accept", "application/json")
	response := httptest.NewRecorder()
	kratoshttp.DefaultErrorEncoder(response, request, errorsv1.ErrorUnauthorized("authentication failed"))
	require.Equal(t, http.StatusUnauthorized, response.Code)
	require.Equal(t, "application/json", response.Header().Get("Content-Type"))
	require.Contains(t, response.Body.String(), `"reason":"Unauthorized"`)
}
