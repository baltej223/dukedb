package dukerror

import (
	"context"
	"errors"
	"os"
	"testing"
)

func TestNormalize(t *testing.T) {
	for _, tc := range []struct{ cause, category error }{
		{context.DeadlineExceeded, ErrTimeout},
		{os.ErrDeadlineExceeded, ErrTimeout},
		{errors.New("dial: connection refused"), ErrNetwork},
		{errors.New("network is unreachable"), ErrNetwork},
		{errors.New("bind: address already in use"), ErrAddressNotFree},
		{errors.New("connection reset by peer"), ErrConnectionReset},
		{errors.New("permission denied"), ErrPermission},
	} {
		got := Normalize(tc.cause)
		if !errors.Is(got, tc.category) || !errors.Is(got, tc.cause) {
			t.Errorf("Normalize(%v) = %v, want category %v and original cause", tc.cause, got, tc.category)
		}
	}
	unknown := errors.New("other")
	if Normalize(unknown) != unknown {
		t.Fatal("unknown error changed")
	}
}
