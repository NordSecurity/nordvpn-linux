//go:build moose

package moose

import (
	"errors"
	"fmt"

	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/log"

	moose "moose/events"
)

func (s *Subscriber) PostInit(initResult moose.InitResult, errCode int32, errMsg string) error {
	switch initResult {
	case moose.InitResultOkEmptyContext,
		moose.InitResultOkExistingContext,
		moose.InitResultOkAlreadyStarted:
		log.Moose.Info("Initialization OK:", initResult)
	default:
		log.Moose.Errorf("Initialization error: %d: %d: %s",
			initResult,
			errCode,
			errMsg,
		)
	}
	return nil
}

func (s *Subscriber) OnError(err moose.TrackerError, level uint32, code int32, msg string) error {
	if internal.IsProdEnv(s.buildTarget.Environment) && level < 2 {
		return nil
	}
	log.Errorf("MOOSE: %d: %d: %s", err, code, msg)
	return nil
}

func (s *Subscriber) response(respCode uint32) error {
	switch respCode {
	case 0:
		return nil
	case 2:
		if !s.isInitialized.Load() {
			return nil
		}
		return errors.New("moose: not initiated")
	case 3:
		return errors.New("moose: already initiated")
	case 4:
		return errors.New("moose: context retrieval error")
	case 5:
		return errors.New("moose: sqlite connect error")
	case 6:
		return errors.New("moose: context not found")
	case 7:
		return errors.New("moose: context set error")
	case 8:
		return errors.New("moose: sqlite write error")
	case 9:
		return errors.New("moose: worker is already started")
	case 10:
		return errors.New("moose: worker not started yet")
	case 12:
		return errors.New("moose: incompatible version")
	}
	return fmt.Errorf("moose: response code: %d", respCode)
}

type AccError struct {
	errs []error
}

func (e *AccError) Add(step string, err error) {
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("%s, %w", step, err))
	}
}

func (e *AccError) AddWithoutMessage(err error) {
	if err != nil {
		e.errs = append(e.errs, err)
	}
}

func (e *AccError) Err() error {
	return errors.Join(e.errs...)
}
