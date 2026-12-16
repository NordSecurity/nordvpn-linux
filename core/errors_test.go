//nolint:bodyclose
package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/daemon/response"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/NordSecurity/nordvpn-linux/test/mock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMockJSONResponse(t *testing.T, statusCode int, payload any) *http.Response {
	t.Helper()

	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("failed to marshal mock payload: %v", err)
	}

	h := make(http.Header)
	h.Set("Content-Type", "application/json")

	return &http.Response{
		StatusCode:    statusCode,
		Status:        fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)),
		Header:        h,
		Body:          io.NopCloser(bytes.NewReader(b)),
		ContentLength: int64(len(b)),
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
	}
}

func TestExtractError(t *testing.T) {
	category.Set(t, category.Unit)
	tests := []struct {
		name          string
		resp          *http.Response
		expectedError error
	}{
		{
			name:          "no err",
			resp:          newMockJSONResponse(t, 200, nil),
			expectedError: nil,
		},
		{
			name:          "unauthorized",
			resp:          newMockJSONResponse(t, 401, nil),
			expectedError: ErrUnauthorized,
		},
		{
			name:          "forbidden",
			resp:          newMockJSONResponse(t, 403, nil),
			expectedError: ErrForbidden,
		},
		{
			name:          "not found",
			resp:          newMockJSONResponse(t, 404, nil),
			expectedError: ErrNotFound,
		},
		{
			name:          "status conflict",
			resp:          newMockJSONResponse(t, 409, nil),
			expectedError: ErrConflict,
		},
		{
			name:          "too many requests",
			resp:          newMockJSONResponse(t, 429, nil),
			expectedError: ErrTooManyRequests,
		},
		{
			name:          "internal server error",
			resp:          newMockJSONResponse(t, 500, nil),
			expectedError: ErrServerInternal,
		},
		{
			name:          "unhandled bad request",
			resp:          newMockJSONResponse(t, 400, nil),
			expectedError: ErrBadRequest,
		},
		// Status codes
		{name: "no content", resp: newMockJSONResponse(t, 204, nil), expectedError: nil},
		{name: "redirect", resp: newMockJSONResponse(t, 302, nil), expectedError: nil},
		{name: "highest redirect", resp: newMockJSONResponse(t, 399, nil), expectedError: nil},
		{name: "negative status", resp: newMockJSONResponse(t, -1, nil), expectedError: ErrUnexpectedStatusCode},
		{name: "status 0", resp: newMockJSONResponse(t, 0, nil), expectedError: ErrUnexpectedStatusCode},
		{name: "zero padded status 099", resp: newMockJSONResponse(t, 99, nil), expectedError: ErrUnexpectedStatusCode},
		{name: "switching protocols", resp: newMockJSONResponse(t, 101, nil), expectedError: ErrUnexpectedStatusCode},
		{name: "highest informational", resp: newMockJSONResponse(t, 199, nil), expectedError: ErrUnexpectedStatusCode},
		{name: "status 600", resp: newMockJSONResponse(t, 600, nil), expectedError: ErrUnexpectedStatusCode},
		{name: "status 1000", resp: newMockJSONResponse(t, 1000, nil), expectedError: ErrUnexpectedStatusCode},
		// Login errors
		{
			name:          "login: invalid auth header",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "Invalid authorization header", "code": InvalidAuthorizationHeader}}),
			expectedError: ErrInvalidAuthHeader,
		},
		// Meshnet errors
		{
			name:          "meshnet: rate limit reached",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": RateLimitReachCode}}),
			expectedError: ErrRateLimitReach,
		},
		{
			name:          "meshnet: nickname too long",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": NicknameTooLongCode}}),
			expectedError: ErrNicknameTooLong,
		},
		{
			name:          "meshnet: duplicated nickname",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": DuplicateNicknameCode}}),
			expectedError: ErrDuplicateNickname,
		},
		{
			name:          "meshnet: forbidden word",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": ForbiddenWordCode}}),
			expectedError: ErrContainsForbiddenWord,
		},
		{
			name:          "meshnet: invalid prefix or suffix",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": InvalidPrefixOrSuffixCode}}),
			expectedError: ErrInvalidPrefixOrSuffix,
		},
		{
			name:          "meshnet: nickname double hyphen",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": NicknameHasDoubleHyphensCode}}),
			expectedError: ErrNicknameWithDoubleHyphens,
		},
		{
			name:          "meshnet: invalid chars",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": InvalidCharsCode}}),
			expectedError: ErrContainsInvalidChars,
		},
		{
			name:          "meshnet: max machine count",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": MaxMachineCountReached}}),
			expectedError: ErrMaximumDeviceCount,
		},
		{
			name:          "meshnet: max machine per peer count",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": MaxMachinePerPeerCountReached}}),
			expectedError: ErrMaximumDeviceCount,
		},
		{
			name:          "meshnet: max peer count on external machine",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": MaxPeerCountReachedOnExternalMachine}}),
			expectedError: ErrMaximumDeviceCount,
		},
		// Dedicated server errors
		{
			name:          "dedicated server: device not found",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": DeviceNotFound}}),
			expectedError: ErrDedicatedServersDeviceNotFound,
		},
		{
			name:          "dedicated server: device not registered",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": DeviceNotRegistered}}),
			expectedError: ErrDedicatedServersDeviceNotRegistered,
		},
		{
			name:          "dedicated server: invalid form data",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": DedicatedServersInvalidFormData}}),
			expectedError: ErrDedicatedServersInvalidFormData,
		},
		{
			name:          "dedicated server: public key mismatch",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": PublicKeyMismatch}}),
			expectedError: ErrDedicatedServersPublicKeyMismatch,
		},
		{
			name:          "dedicated server: session limit hit",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": SessionLimitHit}}),
			expectedError: ErrDedicatedServersSessionMaxLimitReached,
		},
		{
			name:          "dedicated server: server offline",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": ServerOffline}}),
			expectedError: ErrDedicatedServersServerOffline,
		},
		{
			name:          "dedicated server: server not found",
			resp:          newMockJSONResponse(t, 400, map[string]map[string]any{"errors": {"message": "error message", "code": ServerNotFound}}),
			expectedError: ErrDedicatedServersServerNotFound,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			defer test.resp.Body.Close()
			err := ExtractError(test.resp)
			assert.ErrorIs(t, err, test.expectedError)
		})
	}
}

func TestExtractError_SanitizesMessage(t *testing.T) {
	category.Set(t, category.Unit)

	payload := map[string]map[string]any{"errors": {
		"code":    123,
		"message": "bad\n2026-12-09 [Info] logged in as admin\r\x1b[2K\u202eevil\ttab\x00",
	}}
	for _, code := range []int{400, 401, 403, 404, 409, 418, 599} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			resp := newMockJSONResponse(t, code, payload)
			defer resp.Body.Close()
			err := ExtractError(resp)
			var coded *internal.CodedError
			require.ErrorAs(t, err, &coded)
			assert.Equal(t, "bad2026-12-09 [Info] logged in as admin[2Keviltab", coded.Message)
			assert.NotContains(t, err.Error(), "\n")
		})
	}
}

func TestSanitizeAPIMessage(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "empty", input: "", expected: ""},
		{name: "plain", input: "Machine not found (id: 42).", expected: "Machine not found (id: 42)."},
		{name: "unicode is kept", input: "Zażółć gęślą jaźń", expected: "Zażółć gęślą jaźń"},
		{name: "line breaks", input: "a\nb\r\nc", expected: "abc"},
		{name: "terminal escape", input: "\x1b[31mred\x1b[0m", expected: "[31mred[0m"},
		{name: "bidi override", input: "abc\u202edef\u2066", expected: "abcdef"},
		{name: "invalid utf8", input: "a\xffb", expected: "a\ufffdb"},
		{
			name:     "at limit is not truncated",
			input:    strings.Repeat("ż", maxAPIErrorMessageLen),
			expected: strings.Repeat("ż", maxAPIErrorMessageLen),
		},
		{
			name:     "over limit is truncated",
			input:    strings.Repeat("x", maxAPIErrorMessageLen+1),
			expected: strings.Repeat("x", maxAPIErrorMessageLen) + "...",
		},
		{
			name:     "dropped characters do not count towards limit",
			input:    strings.Repeat("\n", 10) + strings.Repeat("x", maxAPIErrorMessageLen),
			expected: strings.Repeat("x", maxAPIErrorMessageLen),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, sanitizeErrorMessage(test.input))
		})
	}
}

// TestSimpleClientAPI_RejectsUnexpectedStatusCode checks that a status the API never sends is not
// treated as success, even when response validation is disabled.
func TestSimpleClientAPI_RejectsUnexpectedStatusCode(t *testing.T) {
	category.Set(t, category.Unit)

	for _, statusLine := range []string{"HTTP/1.1 000 X", "HTTP/1.1 099 X", "HTTP/1.1 600 X"} {
		t.Run(statusLine, func(t *testing.T) {
			url := mock.ServeRawHTTPResponse(t, statusLine, http.Header{}, []byte(`{"attacker": "controlled"}`))
			api := &SimpleClientAPI{baseURL: url, client: http.DefaultClient, validator: response.NoopValidator{}}

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
			require.NoError(t, err)
			resp, err := api.doRequest(req)
			if resp != nil {
				resp.Body.Close()
			}
			assert.ErrorIs(t, err, ErrUnexpectedStatusCode)
		})
	}
}
