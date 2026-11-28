package errors

import (
	"fmt"
	"io"
	"strings"
	"sync"
)

func Join(errs ...error) error {
	if len(errs) == 0 {
		return nil
	}
	e := &withJoin{errs: make([]error, 0, len(errs))}
	for _, err := range errs {
		if err != nil {
			e.errs = append(e.errs, err)
		}
	}
	if len(e.errs) == 0 {
		return nil
	}
	return e
}

func NewWithJoin(errs ...error) ErrorJoin {
	e := &withJoin{errs: make([]error, 0, len(errs))}
	for _, err := range errs {
		if err != nil {
			e.errs = append(e.errs, err)
		}
	}
	return e
}

// ErrorJoin collects errors in append order. Reads can run concurrently with Append.
type ErrorJoin interface {
	error
	Append(error)
	// Unwrap returns a snapshot of the child slice.
	Unwrap() []error
	Len() int
	ToError() error
}

type withJoin struct {
	errs []error
	mu   sync.RWMutex
}

func (w *withJoin) Error() string {
	var builder strings.Builder
	for i, err := range w.Unwrap() {
		if i > 0 {
			builder.WriteByte('\n')
		}
		builder.WriteString(err.Error())
	}
	return builder.String()
}

func (w *withJoin) Append(err error) {
	if err == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.errs = append(w.errs, err)
}

func (w *withJoin) Unwrap() []error {
	w.mu.RLock()
	defer w.mu.RUnlock()
	errs := make([]error, len(w.errs))
	copy(errs, w.errs)
	return errs
}

func (w *withJoin) Format(s fmt.State, verb rune) {
	if verb == 'v' && s.Flag('+') {
		for i, err := range w.Unwrap() {
			if i > 0 {
				io.WriteString(s, "\n")
			}
			fmt.Fprintf(s, "%+v", err)
		}
		return
	}
	formatErrorText(s, verb, w)
}

func (w *withJoin) Len() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return len(w.errs)
}

func (w *withJoin) ToError() error {
	if w.Len() == 0 {
		return nil
	}
	return w
}
