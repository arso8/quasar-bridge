package llm

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// UnavailableError marks a request that the model never answered: a transport
// failure, exhausted quota or rejected access. It keeps the message of Err.
type UnavailableError struct {
	Err         error
	RateLimited bool
}

func (e *UnavailableError) Error() string { return e.Err.Error() }
func (e *UnavailableError) Unwrap() error { return e.Err }

// Unavailable reports whether err means that no model answer was produced, and
// whether an exhausted quota caused it.
func Unavailable(err error) (unavailable, rateLimited bool) {
	failure, ok := errors.AsType[*UnavailableError](err)
	return ok, ok && failure.RateLimited
}

// A malformed request says nothing about the availability of the model.
func unavailableStatus(status int, err error) error {
	if status == http.StatusBadRequest && creditsExhausted(err) {
		return &UnavailableError{Err: err, RateLimited: true}
	}
	switch status {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return err
	}
	return &UnavailableError{Err: err, RateLimited: status == http.StatusTooManyRequests}
}

// Anthropic reports an empty prepaid balance as a plain 400.
func creditsExhausted(err error) bool {
	failure, ok := errors.AsType[*HTTPError](err)
	return ok && strings.Contains(strings.ToLower(failure.Body), "credit balance is too low")
}

func unavailableUnlessCanceled(err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	return &UnavailableError{Err: err}
}
