//go:build !go1.20

package errors

// Before Go 1.20, the standard library does not follow Unwrap() []error.
func (w *withJoin) Is(target error) bool {
	for _, err := range w.Unwrap() {
		if Is(err, target) {
			return true
		}
	}
	return false
}

func (w *withJoin) As(target any) bool {
	for _, err := range w.Unwrap() {
		if As(err, target) {
			return true
		}
	}
	return false
}
