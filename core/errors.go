package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/log"
)

var (
	// ErrBadRequest is returned for 400 HTTP responses.
	ErrBadRequest = errors.New(http.StatusText(http.StatusBadRequest))
	// ErrMaximumDeviceCount is returned for some of the 400 HTTP responses.
	ErrMaximumDeviceCount = errors.New("maximum device count reached")
	// error codes returned for meshnet nicknames, when 400 HTTP responses
	ErrRateLimitReach             = errors.New("reach max allowed nickname changes for a week")
	ErrNicknameTooLong            = errors.New("nickname is too long")
	ErrDuplicateNickname          = errors.New("nickname already exist")
	ErrContainsForbiddenWord      = errors.New("nickname contains forbidden word")
	ErrInvalidPrefixOrSuffix      = errors.New("nickname contains invalid prefix or suffix")
	ErrNicknameWithDoubleHyphens  = errors.New("nickname contains double hyphens")
	ErrContainsInvalidChars       = errors.New("nickname contains invalid characters")
	ErrInvalidFormData            = errors.New("invalid form data")
	ErrInvitationReceivedSameUser = errors.New("invitation sent to the inviting user")
	ErrMeshMachineNotFound        = errors.New("machine not found")

	ErrDedicatedServersDeviceNotFound         = errors.New("device not found")
	ErrDedicatedServersDeviceNotRegistered    = errors.New("device not registered")
	ErrDedicatedServersInvalidFormData        = errors.New("invalid form data")
	ErrDedicatedServersPublicKeyMismatch      = errors.New("public key mismatch")
	ErrDedicatedServersSessionMaxLimitReached = errors.New("reached limit of maximum active sessions")
	ErrDedicatedServersServerOffline          = errors.New("server is offline")
	ErrDedicatedServersServerNotFound         = errors.New("server not found")

	ErrInvalidAuthHeader = errors.New("invalid authorization header")

	// ErrUnauthorized is returned for 401 HTTP responses.
	ErrUnauthorized = errors.New(http.StatusText(http.StatusUnauthorized))
	// ErrForbidden is returned for 403 HTTP responses.
	ErrForbidden = errors.New(http.StatusText(http.StatusForbidden))
	// ErrNotFound is returned for 404 HTTP responses.
	ErrNotFound = errors.New(http.StatusText(http.StatusNotFound))
	// ErrConflict is returned for 409 HTTP responses.
	ErrConflict = errors.New(http.StatusText(http.StatusConflict))
	// ErrTooManyRequests is returned for 429 HTTP responses.
	ErrTooManyRequests = errors.New(http.StatusText(http.StatusTooManyRequests))
	// ErrServerInternal is returned for 500 HTTP responses.
	ErrServerInternal = errors.New(http.StatusText(http.StatusInternalServerError))
	// ErrUnexpectedStatusCode is returned for status codes the API never legitimately sends.
	ErrUnexpectedStatusCode = errors.New("unexpected HTTP status code")
)

const (
	// maxStatusCode is the highest status code the API can legitimately return.
	maxStatusCode = 599
	// maxAPIErrorMessageLen caps the length of error messages from API.
	maxAPIErrorMessageLen = 256
)

const (
	// Login error codes
	InvalidAuthorizationHeader = 100106
	// Meshnet error codes
	MeshnetInvalidFormData               = 101101 // meshnet invite was send to an invalid email address
	InvitationReceivedSameUser           = 101108 // meshnet invite was sent to the email address of the user sending the invite
	RateLimitReachCode                   = 101126 // rate limit reached (max allowed nickname changes per user per week)
	NicknameTooLongCode                  = 101127 // nickname too long
	DuplicateNicknameCode                = 101128 // duplicate nickname (nickname already exist)
	ForbiddenWordCode                    = 101129 // nickname with forbidden word
	InvalidPrefixOrSuffixCode            = 101130 // nickname contains invalid prefix or suffix
	NicknameHasDoubleHyphensCode         = 101131 // nickname contains double hyphens
	InvalidCharsCode                     = 101132 // nickname contains invalid characters
	MaxMachineCountReached               = 101120 // maximum machine count reached
	MaxMachinePerPeerCountReached        = 101121 // maximum machine per peer count reached
	MaxPeerCountReachedOnExternalMachine = 101122 // maximum peer count reach on external machine
	MachineNotFound                      = 101102 // meshnet machine was not found when fetching a server map
	// Dedicated server error codes
	DeviceNotFound                  = 910001
	DeviceNotRegistered             = 910007
	DedicatedServersInvalidFormData = 100101
	PublicKeyMismatch               = 910002
	SessionLimitHit                 = 910005
	ServerOffline                   = 910004
	ServerNotFound                  = 910003
)

type apiError struct {
	Errors struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

// ExtractError from the response if it exists
//
// if an error was returned, do not try to read a response again.
func ExtractError(resp *http.Response) error {
	return extractError(resp, NoAcceptedErrorCode)
}

const NoAcceptedErrorCode = -1

// extractError from the response if it exist.
//
// In case of an error, response body will be preserved if error code matches the acceptedCode. Otherwise don't try to
// read the response body if an error was returned.
//
// acceptedCode will be ignored if set to -1.
func extractError(resp *http.Response, acceptedCode int) error {
	if resp.StatusCode < http.StatusOK || resp.StatusCode > maxStatusCode {
		return fmt.Errorf("%w: %d", ErrUnexpectedStatusCode, resp.StatusCode)
	}

	if resp.StatusCode < http.StatusBadRequest {
		return nil
	}

	switch resp.StatusCode {
	case http.StatusInternalServerError:
		return ErrServerInternal
	case http.StatusTooManyRequests:
		return ErrTooManyRequests
	}

	var info apiError
	body, err := MaxBytesReadAll(resp.Body)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(body, &info); err != nil {
		return fmt.Errorf("%s %s: %d %w",
			resp.Request.Method,
			resp.Request.URL,
			resp.StatusCode,
			err,
		)
	}

	if acceptedCode != -1 && resp.StatusCode == acceptedCode {
		resp.Body = io.NopCloser(bytes.NewBuffer(body))
	}

	info.Errors.Message = sanitizeErrorMessage(info.Errors.Message)

	switch resp.StatusCode {
	case http.StatusBadRequest:
		if err := extractErrorForMeshnet(info); err != nil {
			return err
		}
		if err := extractErrorForDedicatedServer(info); err != nil {
			return err
		}
		if err := extractErrorForLogin(info); err != nil {
			return err
		}
		return internal.NewCodedError(info.Errors.Code, info.Errors.Message, ErrBadRequest)

	case http.StatusUnauthorized:
		return internal.NewCodedError(info.Errors.Code, info.Errors.Message, ErrUnauthorized)

	case http.StatusForbidden:
		return internal.NewCodedError(info.Errors.Code, info.Errors.Message, ErrForbidden)

	case http.StatusNotFound:
		if info.Errors.Code == MachineNotFound {
			return ErrMeshMachineNotFound
		}
		return internal.NewCodedError(info.Errors.Code, info.Errors.Message, ErrNotFound)

	case http.StatusConflict:
		return internal.NewCodedError(info.Errors.Code, info.Errors.Message, ErrConflict)

	default:
		status := http.StatusText(resp.StatusCode)
		return internal.NewCodedError(info.Errors.Code, info.Errors.Message, errors.New(status))
	}
}

func sanitizeErrorMessage(msg string) string {
	var b strings.Builder
	count := 0
	for _, r := range msg {
		if !unicode.IsPrint(r) {
			continue
		}
		if count == maxAPIErrorMessageLen {
			b.WriteString("...")
			log.Warn("HTTP error message is too long, message was truncated", b.String())
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}

func extractErrorForLogin(info apiError) error {
	switch info.Errors.Code {
	case InvalidAuthorizationHeader:
		return ErrInvalidAuthHeader
	}
	return nil
}

func extractErrorForMeshnet(info apiError) error {
	switch info.Errors.Code {
	case RateLimitReachCode:
		return ErrRateLimitReach
	case NicknameTooLongCode:
		return ErrNicknameTooLong
	case DuplicateNicknameCode:
		return ErrDuplicateNickname
	case ForbiddenWordCode:
		return ErrContainsForbiddenWord
	case InvalidPrefixOrSuffixCode:
		return ErrInvalidPrefixOrSuffix
	case NicknameHasDoubleHyphensCode:
		return ErrNicknameWithDoubleHyphens
	case InvalidCharsCode:
		return ErrContainsInvalidChars
	case MaxMachineCountReached, MaxMachinePerPeerCountReached, MaxPeerCountReachedOnExternalMachine:
		return ErrMaximumDeviceCount
	case MeshnetInvalidFormData:
		return ErrInvalidFormData
	case InvitationReceivedSameUser:
		return ErrInvitationReceivedSameUser
	}
	return nil
}

func extractErrorForDedicatedServer(info apiError) error {
	switch info.Errors.Code {
	case DeviceNotFound:
		return ErrDedicatedServersDeviceNotFound
	case DeviceNotRegistered:
		return ErrDedicatedServersDeviceNotRegistered
	case DedicatedServersInvalidFormData:
		return ErrDedicatedServersInvalidFormData
	case PublicKeyMismatch:
		return ErrDedicatedServersPublicKeyMismatch
	case SessionLimitHit:
		return ErrDedicatedServersSessionMaxLimitReached
	case ServerOffline:
		return ErrDedicatedServersServerOffline
	case ServerNotFound:
		return ErrDedicatedServersServerNotFound
	}
	return nil
}
