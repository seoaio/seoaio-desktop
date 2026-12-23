// Package fault holds errors that the interface can explain to the person.
package fault

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Error carries a code that both message files of the interface translate.
type Error struct {
	Code  string
	Args  []any
	cause error
}

// New builds an error from a message code and the values its text needs.
func New(code string, args ...any) *Error { return &Error{Code: code, Args: args} }

// WithCause keeps the technical reason for errors.Is and errors.As.
func (e *Error) WithCause(err error) *Error {
	c := *e
	c.cause = err
	return &c
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %v", e.Code, e.cause)
	}
	return e.Code
}

// Unwrap returns the technical reason.
func (e *Error) Unwrap() error { return e.cause }

// CodeOf returns the message code of an error, or "" when it has none.
func CodeOf(err error) string {
	var f *Error
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

// View is the form in which errors reach the interface.
type View struct {
	Code string `json:"code"`
	Args []any  `json:"args"`
}

// Format turns any error into a View. Unknown errors keep their text out of the interface,
// because it is written for developers and may hold addresses or file names.
func Format(err error) View {
	var f *Error
	if errors.As(err, &f) {
		if f.Args == nil {
			return View{Code: f.Code, Args: []any{}}
		}
		return View{Code: f.Code, Args: f.Args}
	}
	return View{Code: "app.unexpected", Args: []any{}}
}

// unexpected is the View of an error that the interface cannot explain, as JSON.
const unexpected = `{"code":"app.unexpected","args":[]}`

// Wire is the form in which errors cross to the interface: the View, as JSON text. The
// runtime of Wails hands an error to the interface as new Error(value), which keeps text
// but turns an object into "[object Object]", so the View has to travel as text.
func Wire(err error) string {
	b, e := json.Marshal(Format(err))
	if e != nil {
		return unexpected
	}
	return string(b)
}
