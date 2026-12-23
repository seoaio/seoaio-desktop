package fault

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWireIsTextTheInterfaceCanRead(t *testing.T) {
	require.JSONEq(t, `{"code":"register.no_email","args":[]}`, Wire(New("register.no_email")))
	require.JSONEq(t, `{"code":"seoaio.refused","args":["402","Không đủ credit."]}`, Wire(New("seoaio.refused", "402", "Không đủ credit.")))
	// The code survives wrapping, and the cause stays out of the interface.
	wrapped := fmt.Errorf("open: %w", New("address.invalid").WithCause(errors.New("parse /secret/path")))
	require.JSONEq(t, `{"code":"address.invalid","args":[]}`, Wire(wrapped))
}

func TestWireKeepsUnknownErrorsOutOfTheInterface(t *testing.T) {
	require.JSONEq(t, unexpected, Wire(errors.New("dial tcp 10.0.0.1:443: refused")))
	// Values that JSON cannot hold must not leave the interface without an answer.
	require.JSONEq(t, unexpected, Wire(New("odd", make(chan int))))
}
