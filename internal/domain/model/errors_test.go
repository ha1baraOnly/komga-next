package model

import (
	"errors"
	"strings"
	"testing"
)

func TestCodedException_Error(t *testing.T) {
	t.Run("with cause", func(t *testing.T) {
		cause := errors.New("boom")
		e := &CodedException{
			Message: "something failed",
			Code:    "ERR_X",
			Cause:   cause,
		}

		got := e.Error()
		if !strings.Contains(got, "ERR_X") || !strings.Contains(got, "something failed") || !strings.Contains(got, "boom") {
			t.Fatalf("Error() = %q, want it to contain code/message/cause", got)
		}
	})

	t.Run("with message only", func(t *testing.T) {
		e := &CodedException{
			Message: "something failed",
			Code:    "ERR_Y",
		}

		got := e.Error()
		if !strings.Contains(got, "ERR_Y") || !strings.Contains(got, "something failed") {
			t.Fatalf("Error() = %q, want it to contain code/message", got)
		}
	})

	t.Run("code only", func(t *testing.T) {
		e := &CodedException{
			Code: "ERR_Z",
		}

		got := e.Error()
		if got != "[ERR_Z]" {
			t.Fatalf("Error() = %q, want %q", got, "[ERR_Z]")
		}
	})
}

func TestCodedException_ConstructorsAndUnwrap(t *testing.T) {
	cause := errors.New("root cause")

	t.Run("NewCodedException", func(t *testing.T) {
		e := NewCodedException("msg", "CODE")
		if e.Message != "msg" || e.Code != "CODE" || e.Cause != nil {
			t.Fatalf("NewCodedException() = %#v", e)
		}
	})

	t.Run("NewCodedExceptionWithCause", func(t *testing.T) {
		e := NewCodedExceptionWithCause(cause, "CODE")
		if e.Code != "CODE" || e.Cause != cause {
			t.Fatalf("NewCodedExceptionWithCause() = %#v", e)
		}
		if e.Unwrap() != cause {
			t.Fatalf("Unwrap() = %v, want %v", e.Unwrap(), cause)
		}
		if !errors.Is(e, cause) {
			t.Fatalf("errors.Is() should match cause")
		}
	})

	t.Run("WithCode", func(t *testing.T) {
		e := WithCode(cause, "CODE")
		if e.Code != "CODE" || e.Cause != cause {
			t.Fatalf("WithCode() = %#v", e)
		}
	})
}

func TestNewMediaUnsupportedException(t *testing.T) {
	e := NewMediaUnsupportedException("unsupported", "ERR_MEDIA")

	if e.Code != "ERR_MEDIA" || e.Message != "unsupported" {
		t.Fatalf("NewMediaUnsupportedException() = %#v", e)
	}
	if !strings.Contains(e.Error(), "ERR_MEDIA") {
		t.Fatalf("Error() = %q, want it to contain code", e.Error())
	}
}

func TestNewBookConversionException(t *testing.T) {
	e := NewBookConversionException("convert failed")
	if e.Error() != "convert failed" {
		t.Fatalf("Error() = %q, want %q", e.Error(), "convert failed")
	}
}
