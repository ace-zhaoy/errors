package errors

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestJoin_nil(t *testing.T) {
	type args struct {
		errs []error
	}
	tests := []struct {
		name string
		args args
	}{
		{
			"err empty",
			args{[]error{}},
		},
		{
			"err nil",
			args{[]error{nil}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Join(tt.args.errs...)
			if got != nil {
				t.Errorf("Join() error = %v, wantErr nil", got)
			}
		})
	}
}

func TestJoin(t *testing.T) {
	type args struct {
		errs []error
	}
	tests := []struct {
		name    string
		args    args
		wantErr []error
	}{
		{
			"err1, err2",
			args{[]error{errors.New("err1"), errors.New("err2")}},
			[]error{errors.New("err1"), errors.New("err2")},
		},
		{
			"err1, err2, nil",
			args{[]error{errors.New("err1"), nil, errors.New("err2")}},
			[]error{errors.New("err1"), errors.New("err2")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Join(tt.args.errs...).(*withJoin).Unwrap()
			if !reflect.DeepEqual(err, tt.wantErr) {
				t.Errorf("Join() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_withJoin_Error(t *testing.T) {
	type fields struct {
		errs []error
	}
	tests := []struct {
		name   string
		fields fields
		want   string
	}{
		{
			"errors.New: err1",
			fields{[]error{errors.New("err1")}},
			"err1",
		},
		{
			"errors.New: err1, err2",
			fields{[]error{errors.New("err1"), errors.New("err2")}},
			"err1\nerr2",
		},
		{
			"New: err1",
			fields{[]error{New("err1")}},
			"err1",
		},
		{
			"New: err1, err2",
			fields{[]error{New("err1"), New("err2")}},
			"err1\nerr2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &withJoin{
				errs: tt.fields.errs,
			}
			if got := w.Error(); got != tt.want {
				t.Errorf("Error() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_withJoin_Append(t *testing.T) {
	const workers, perWorker = 4, 16
	first := NewWithMessage("first")
	joined := NewWithJoin(first)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for n := 0; n < perWorker; n++ {
				joined.Append(New("next"))
				if joined.ToError() == nil || joined.Len() < 2 || joined.Unwrap()[0] != first {
					t.Error("Join lost an error during append")
					return
				}
				var msg ErrorMessage
				if !Is(joined, first) || !As(joined, &msg) || msg != first {
					t.Error("first error no longer matches during append")
					return
				}
				if !strings.HasPrefix(joined.Error(), "first\n") || !strings.HasPrefix(fmt.Sprintf("%+v", joined), "first\n") {
					t.Error("Join output lost its first error during append")
					return
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	if got, want := joined.Len(), 1+workers*perWorker; got != want {
		t.Errorf("Len() = %d, want %d", got, want)
	}
}

func TestJoinUnwrapSnapshot(t *testing.T) {
	joined := NewWithJoin(nil)
	joined.Append(nil)
	if joined.ToError() != nil {
		t.Fatal("ToError() should be nil before the first non-nil append")
	}
	first, second := New("first"), New("second")
	joined.Append(first)
	joined.Append(second)
	snapshot := joined.Unwrap()
	snapshot[0] = second
	if got := joined.Unwrap(); !reflect.DeepEqual(got, []error{first, second}) {
		t.Errorf("changing an Unwrap snapshot changed the Join: %v", got)
	}
}

type matchCounter struct{ is, as int }

func (c *matchCounter) Error() string { return "unmatched" }
func (c *matchCounter) Is(error) bool { c.is++; return false }
func (c *matchCounter) As(any) bool   { c.as++; return false }

func TestJoinMatching(t *testing.T) {
	counter := new(matchCounter)
	first := NewWithCode(1, "first")
	err := fmt.Errorf("operation: %w", Join(Join(first, counter), NewWithCode(2, "second")))
	var code ErrorCode
	if !errors.As(err, &code) || code != first {
		t.Errorf("errors.As did not assign the first joined code: %v", code)
	}
	var missing *withStack
	if errors.Is(err, errors.New("missing")) || errors.As(err, &missing) {
		t.Fatal("unexpected match in joined errors")
	}
	if counter.is != 1 || counter.as != 1 {
		t.Errorf("visited one leaf Is=%d, As=%d times, want once each", counter.is, counter.as)
	}
}

func Test_withJoin_Is(t *testing.T) {
	type fields struct {
		errs []error
	}
	type args struct {
		err error
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   bool
	}{
		{
			"err1",
			fields{[]error{New("err1")}},
			args{New("err1")},
			true,
		},
		{
			"err2",
			fields{[]error{New("err1"), New("err2")}},
			args{New("err2")},
			true,
		},
		{
			"err1-2",
			fields{[]error{New("err1"), New("err2")}},
			args{New("err1")},
			true,
		},
		{
			"err3",
			fields{[]error{New("err1"), New("err2")}},
			args{New("err3")},
			false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &withJoin{
				errs: tt.fields.errs,
			}
			if got := errors.Is(w, tt.args.err); got != tt.want {
				t.Errorf("Is() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_withJoin_Format(t *testing.T) {
	err1 := errors.New("error 1")
	err2 := New("error 2")
	err3 := NewWithStack("error 3")
	e := Join(err1, err2, err3)

	tests := []struct {
		format   string
		expected string
	}{
		{"%s", "error 1\nerror 2\nerror 3"},
		{"%q", `"error 1\nerror 2\nerror 3"`},
		{"%v", "error 1\nerror 2\nerror 3"},
		{"%+v", "error 1\nerror 2\n" + fmt.Sprintf("%+v", err3)},
	}
	for _, tt := range tests {
		if got := fmt.Sprintf(tt.format, e); got != tt.expected {
			t.Errorf("Join with %s = %q, want %q", tt.format, got, tt.expected)
		}
	}
}

func TestJoinStackVisibility(t *testing.T) {
	leaf := NewWithStack("traced")
	joined := Join(New("plain"), Join(leaf))
	opaque := fmt.Errorf("outer: %w", leaf)
	for _, tt := range []struct {
		name   string
		err    error
		stacks int
	}{
		{"already visible", WithStack(joined), 1},
		{"add a message", Wrap(joined, "context"), 1},
		{"force another stack", WithStackForce(joined), 2},
		{"stack hidden by %w", WithStack(Join(opaque)), 1},
		{"stack hidden by legacy wrapper", WithStack(Join(legacyWrapper{leaf})), 1},
	} {
		verbose := fmt.Sprintf("%+v", tt.err)
		if got := strings.Count(verbose, ".TestJoinStackVisibility\n"); got != tt.stacks {
			t.Errorf("%s: got %d visible stacks, want %d:\n%s", tt.name, got, tt.stacks, verbose)
		}
	}
}
