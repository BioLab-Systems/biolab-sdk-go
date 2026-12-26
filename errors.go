package biolabrun

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// APIError is a non-2xx answer from the API. Use errors.As to reach it:
//
//	var apiErr *biolabrun.APIError
//	if errors.As(err, &apiErr) && apiErr.Code == "not_found" { … }
type APIError struct {
	// Status is the HTTP status code.
	Status int
	// Code is the API's machine-readable code, such as not_found or
	// scope_missing.
	Code string
	// Message is the API's explanation, for people.
	Message string
	// Field names the request field at fault, when the API names one.
	Field string
	// RequestID identifies the request to BioLab.run support.
	RequestID string
}

func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "biolabrun: %d", e.Status)
	if e.Code != "" {
		b.WriteString(" " + e.Code)
	}
	if e.Message != "" {
		b.WriteString(": " + e.Message)
	}
	if e.Field != "" {
		b.WriteString(" (field " + e.Field + ")")
	}
	if e.RequestID != "" {
		b.WriteString(" [request " + e.RequestID + "]")
	}
	return b.String()
}

func newAPIError(r *response) *APIError {
	e := &APIError{Status: r.status}
	var env struct {
		Error *struct {
			Code      string  `json:"code"`
			Message   string  `json:"message"`
			Field     *string `json:"field"`
			RequestID string  `json:"requestId"`
		} `json:"error"`
	}
	if json.Unmarshal(r.body, &env) == nil && env.Error != nil {
		e.Code = env.Error.Code
		e.Message = env.Error.Message
		if env.Error.Field != nil {
			e.Field = *env.Error.Field
		}
		e.RequestID = env.Error.RequestID
	}
	if e.RequestID == "" {
		e.RequestID = r.header.Get("X-Request-Id")
	}
	if e.Message == "" {
		e.Message = http.StatusText(r.status)
	}
	return e
}

// ConnectionError means no answer arrived: the network failed or an attempt
// ran past its timeout.
type ConnectionError struct {
	Method  string
	Timeout bool
	Err     error
}

func (e *ConnectionError) Error() string {
	if e.Timeout {
		return fmt.Sprintf("biolabrun: %s timed out: %v", e.Method, e.Err)
	}
	return fmt.Sprintf("biolabrun: %s failed to reach the API: %v", e.Method, e.Err)
}

func (e *ConnectionError) Unwrap() error { return e.Err }

// DecodeError means a 2xx answer's body was not the JSON the SDK expected.
type DecodeError struct {
	Status    int
	RequestID string
	Err       error
}

func (e *DecodeError) Error() string {
	return fmt.Sprintf("biolabrun: could not read the %d answer [request %s]: %v", e.Status, e.RequestID, e.Err)
}

func (e *DecodeError) Unwrap() error { return e.Err }

// IntegrityError means a downloaded file did not match the size or CRC32C
// that statFile gave.
type IntegrityError struct {
	Path     string
	Expected string
	Got      string
}

func (e *IntegrityError) Error() string {
	return fmt.Sprintf("biolabrun: %s failed its integrity check: expected %s, got %s", e.Path, e.Expected, e.Got)
}

// WebhookError means a webhook request failed verification.
type WebhookError struct {
	Reason string
}

func (e *WebhookError) Error() string { return "biolabrun: webhook rejected: " + e.Reason }
