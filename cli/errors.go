package cli

import (
	"errors"
	"fmt"
)

var (
	ErrInternetConnection = errors.New(CheckYourInternetConnMessage)
	ErrNoDedicatedIP      = errors.New(NoDedicatedIPMessage)
	ErrUpdateAvailable    = errors.New(UpdateAvailableMessage)
)

type updateAvailableError struct {
	version string
}

func (e *updateAvailableError) Error() string {
	return fmt.Sprintf(UpdateAvailableVersionMessage, e.version)
}

func (e *updateAvailableError) Unwrap() error { return ErrUpdateAvailable }
