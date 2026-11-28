package errors

import (
	"errors"
	"fmt"
	"io"
)

type ErrorMessage interface {
	Message() string
	WrapStack(err error) error
	Wrapf(err error, format string, args ...any) error
	error
}

type withMessage struct {
	message string
	cause   error
}

func (w *withMessage) Message() string {
	return w.message
}

func (w *withMessage) Error() string {
	if w.cause == nil {
		return w.message
	}
	return fmt.Sprintf("%s -> {%s}", w.Message(), w.Cause().Error())
}

func (w *withMessage) Is(err error) bool {
	if e, ok := err.(*withMessage); ok {
		return w.Message() == e.Message()
	}
	return false
}

func (w *withMessage) Cause() error {
	return w.cause
}

func (w *withMessage) Unwrap() error {
	return w.cause
}

// WrapStack If err is nil, WithStack returns nil.
func (w *withMessage) WrapStack(err error) error {
	if err == nil {
		return nil
	}
	ws := &withStack{
		error: &withMessage{
			message: w.Message(),
			cause:   err,
		},
	}
	if !stackExists(ws) {
		ws.stack = callers()
	}
	return ws
}

// Wrapf If err is nil, WithStack returns nil.
func (w *withMessage) Wrapf(err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	wm := withMessage{
		message: fmt.Sprintf(format, args...),
		cause:   err,
	}
	ws := &withStack{
		error: &withMessage{
			message: w.message,
			cause:   &wm,
		},
	}
	if !stackExists(ws) {
		ws.stack = callers()
	}
	return ws
}

func (w *withMessage) Format(s fmt.State, verb rune) {
	if verb == 'v' && s.Flag('+') {
		if w.cause != nil {
			fmt.Fprintf(s, "%+v\n", w.cause)
		}
		io.WriteString(s, w.message)
		return
	}
	formatErrorText(s, verb, w)
}

func formatErrorText(s fmt.State, verb rune, err error) {
	switch verb {
	case 's', 'v':
		io.WriteString(s, err.Error())
	case 'q':
		fmt.Fprintf(s, "%q", err.Error())
	}
}

type ErrorCode interface {
	Code() int
	ErrorMessage
}

type withCode struct {
	code    int
	message string
	cause   error
}

func (w *withCode) Code() int {
	return w.code
}

func (w *withCode) Message() string {
	return w.message
}

func (w *withCode) Cause() error {
	return w.cause
}

func (w *withCode) Unwrap() error {
	return w.cause
}

// WrapStack If err is nil, WithStack returns nil.
func (w *withCode) WrapStack(err error) error {
	if err == nil {
		return nil
	}
	ws := &withStack{
		error: &withCode{
			code:    w.code,
			message: w.message,
			cause:   err,
		},
	}
	if !stackExists(ws) {
		ws.stack = callers()
	}
	return ws
}

// Wrapf If err is nil, WithStack returns nil.
func (w *withCode) Wrapf(err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	wm := withMessage{
		message: fmt.Sprintf(format, args...),
		cause:   err,
	}
	wc := withCode{
		code:    w.code,
		message: w.message,
		cause:   &wm,
	}
	ws := &withStack{
		error: &wc,
	}
	if !stackExists(ws) {
		ws.stack = callers()
	}
	return ws
}

func (w *withCode) Error() string {
	s := fmt.Sprintf("[%d: %s]", w.code, w.message)
	if w.cause == nil {
		return s
	}
	return fmt.Sprintf("%s -> {%s}", s, w.cause)
}

func (w *withCode) Is(err error) bool {
	if e, ok := err.(*withCode); ok {
		return w.Code() == e.Code()
	}
	return false
}

func (w *withCode) Format(s fmt.State, verb rune) {
	if verb == 'v' && s.Flag('+') {
		if w.cause != nil {
			fmt.Fprintf(s, "%+v\n", w.cause)
		}
		fmt.Fprintf(s, "%d: %s", w.code, w.message)
		return
	}
	formatErrorText(s, verb, w)
}

type withStack struct {
	error
	*stack
}

func (w *withStack) Cause() error {
	return w.error
}

func (w *withStack) Unwrap() error {
	return w.error
}

func (w *withStack) Wrap(err error) error {
	if err == nil {
		return nil
	}

	e := &withStack{
		error: err,
	}
	if !stackExists(err) {
		e.stack = callers()
	}

	return e
}

func (w *withStack) Format(s fmt.State, verb rune) {
	if verb == 'v' && s.Flag('+') {
		fmt.Fprintf(s, "%+v", w.error)
		if w.stack != nil {
			w.stack.Format(s, verb)
		}
		return
	}
	formatErrorText(s, verb, w)
}

type causer interface {
	Cause() error
}

func stackExists(err error) bool {
	// Only follow wrappers known to forward %+v. Cause and Unwrap don't guarantee that.
	for err != nil {
		switch e := err.(type) {
		case *withStack:
			if e.stack != nil {
				return true
			}
			err = e.error
		case *withMessage:
			err = e.cause
		case *withCode:
			err = e.cause
		case *withJoin:
			for _, child := range e.Unwrap() {
				if stackExists(child) {
					return true
				}
			}
			return false
		default:
			return false
		}
	}
	return false
}

// New returns an error with no code but a message
// New no stack
func New(message string) error {
	return &withMessage{
		message: message,
	}
}

func NewWithMessage(format string, args ...any) ErrorMessage {
	return &withMessage{
		message: fmt.Sprintf(format, args...),
	}
}

// NewWithCode returns an error with code and message
// NewWithCode no stack
func NewWithCode(code int, format string, args ...any) ErrorCode {
	return &withCode{
		code:    code,
		message: fmt.Sprintf(format, args...),
	}
}

// NewWithStack returns an error without code but with message and stack
func NewWithStack(format string, args ...any) error {
	err := &withMessage{
		message: fmt.Sprintf(format, args...),
	}
	return &withStack{
		error: err,
		stack: callers(),
	}
}

// WithStack annotates err with a stack trace only once
// If err is nil, WithStack returns nil.
func WithStack(err error) error {
	if err == nil {
		return nil
	}
	if stackExists(err) {
		return err
	}
	if e, ok := err.(*withStack); ok {
		e.stack = callers()
		return e
	}
	return &withStack{
		error: err,
		stack: callers(),
	}
}

func WithStackForce(err error) error {
	if err == nil {
		return nil
	}

	return &withStack{
		error: err,
		stack: callers(),
	}
}

func Wrap(err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	err = &withMessage{
		message: fmt.Sprintf(format, args...),
		cause:   err,
	}
	if stackExists(err) {
		return err
	}
	if e, ok := err.(*withStack); ok {
		e.stack = callers()
		return e
	}
	return &withStack{
		error: err,
		stack: callers(),
	}
}

func WrapForce(err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	err = &withMessage{
		message: fmt.Sprintf(format, args...),
		cause:   err,
	}

	return &withStack{
		error: err,
		stack: callers(),
	}
}

type multiUnwrapper interface {
	Unwrap() []error
}

func singleCause(err error) error {
	switch e := err.(type) {
	case interface{ Unwrap() error }:
		return e.Unwrap()
	case multiUnwrapper:
		return nil
	case causer:
		return e.Cause()
	}
	return nil
}

// Cause follows single-error wrappers and returns a multi-error cause intact.
func Cause(err error) error {
	for err != nil {
		next := singleCause(err)
		if next == nil {
			break
		}
		err = next
	}
	return err
}

func Unwrap(err error) error {
	return errors.Unwrap(err)
}

func Is(err, target error) bool {
	return errors.Is(err, target)
}

func As(err error, target any) bool {
	return errors.As(err, target)
}

// LatestCode returns the first ErrorCode in depth-first, left-to-right order.
func LatestCode(err error) ErrorCode {
	code, _ := firstMatch[ErrorCode](err)
	return code
}

// LatestMessage returns the first ErrorMessage in depth-first, left-to-right order.
func LatestMessage(err error) ErrorMessage {
	message, _ := firstMatch[ErrorMessage](err)
	return message
}

func firstMatch[T error](err error) (T, bool) {
	for err != nil {
		if match, ok := err.(T); ok {
			return match, true
		}
		if e, ok := err.(multiUnwrapper); ok {
			for _, child := range e.Unwrap() {
				if match, ok := firstMatch[T](child); ok {
					return match, true
				}
			}
			break
		}
		err = singleCause(err)
	}
	var zero T
	return zero, false
}

// Recover Use with Check
func Recover(f ...func(e error)) {
	if e := recover(); e != nil {
		err, ok := e.(error)
		if !ok {
			err = &withStack{
				error: &withMessage{
					message: fmt.Sprintf("%v", e),
				},
				stack: callers(),
			}
		}
		for _, v := range f {
			v(err)
		}
	}
}

// Check Use with Recover
func Check(err error) {
	if err != nil {
		panic(err)
	}
}

func CheckWithStack(err error) {
	if err == nil {
		return
	}
	if stackExists(err) {
		panic(err)
	}
	if e, ok := err.(*withStack); ok {
		e.stack = callers()
		panic(e)
	}
	panic(&withStack{
		error: err,
		stack: callers(),
	})
}

func CheckWithWrap(err error, format string, args ...any) {
	if err == nil {
		return
	}
	err = &withMessage{
		message: fmt.Sprintf(format, args...),
		cause:   err,
	}
	if stackExists(err) {
		panic(err)
	}
	if e, ok := err.(*withStack); ok {
		e.stack = callers()
		panic(e)
	}
	panic(&withStack{
		error: err,
		stack: callers(),
	})
}
