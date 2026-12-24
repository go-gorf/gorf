package gorf

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

// ErrNotFound is what a Repository returns when there is no such object.
var ErrNotFound = errors.New("not found")

// Error is an error with the HTTP reply it should become.
type Error struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	// Fields says what was wrong with each field of the input, by its
	// JSON name.
	Fields map[string]string `json:"fields,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// NewError returns an Error with the given status and message.
func NewError(status int, message string) *Error {
	return &Error{Status: status, Message: message}
}

// BadRequest is a 400 reply.
func BadRequest(message string) *Error { return NewError(http.StatusBadRequest, message) }

// Unauthorized is a 401 reply: the request did not say who sent it, or
// said so in a way that could not be trusted.
func Unauthorized(message string) *Error { return NewError(http.StatusUnauthorized, message) }

// Forbidden is a 403 reply: who sent the request is known and may not do this.
func Forbidden(message string) *Error { return NewError(http.StatusForbidden, message) }

// NotFound is a 404 reply.
func NotFound(message string) *Error { return NewError(http.StatusNotFound, message) }

// Invalid is a 400 reply that says what was wrong with each field.
func Invalid(fields map[string]string) *Error {
	return &Error{Status: http.StatusBadRequest, Message: "validation failed", Fields: fields}
}

// Fail ends the request with err as a JSON reply. An *Error is sent as it
// is and ErrNotFound is a 404. Anything else is a 500 that is logged and
// not shown: an unexpected error can hold what a client should not read.
func Fail(c *gin.Context, err error) {
	var e *Error
	switch {
	case errors.As(err, &e):
	case errors.Is(err, ErrNotFound):
		e = NotFound("not found")
	default:
		log.Printf("gorf: %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		e = NewError(http.StatusInternalServerError, "internal server error")
	}
	c.AbortWithStatusJSON(e.Status, e)
}

// recovered answers a request whose handler panicked.
func recovered(c *gin.Context, _ any) {
	c.AbortWithStatusJSON(http.StatusInternalServerError,
		NewError(http.StatusInternalServerError, "internal server error"))
}

// inputError turns what went wrong while reading or validating a JSON body
// into a 400 that a client can act on.
func inputError(err error, fields []fieldInfo) *Error {
	var invalid validator.ValidationErrors
	var wrongType *json.UnmarshalTypeError
	var wrongTime *time.ParseError
	switch {
	case errors.As(err, &invalid):
		out := map[string]string{}
		for _, fe := range invalid {
			out[jsonName(fields, fe.StructField())] = validationMessage(fe)
		}
		return Invalid(out)
	case errors.As(err, &wrongType) && wrongType.Field != "":
		return Invalid(map[string]string{wrongType.Field: "must be " + kindName(wrongType.Type)})
	case errors.As(err, &wrongTime), strings.HasPrefix(err.Error(), "Time.UnmarshalJSON"):
		// The decoder does not say which field it was.
		return BadRequest("a time in the body is not written as 2006-01-02T15:04:05Z")
	case errors.Is(err, io.EOF):
		return BadRequest("the request has no body")
	default:
		return BadRequest("the body is not valid JSON")
	}
}

// jsonName finds the JSON name of the struct field called name.
func jsonName(fields []fieldInfo, name string) string {
	for _, f := range fields {
		if f.name == name {
			return f.json
		}
	}
	return name
}

// validationMessage says in words which rule a field broke.
func validationMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "email":
		return "must be an email address"
	case "min", "gte":
		return "must be at least " + fe.Param()
	case "max", "lte":
		return "must be at most " + fe.Param()
	case "oneof":
		return "must be one of: " + fe.Param()
	}
	if fe.Param() != "" {
		return fmt.Sprintf("must satisfy %s=%s", fe.Tag(), fe.Param())
	}
	return "must satisfy " + fe.Tag()
}

// kindName names a Go type the way a JSON client knows it.
func kindName(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == timeType {
		return "a time such as 2006-01-02T15:04:05Z"
	}
	switch t.Kind() {
	case reflect.Bool:
		return "a boolean"
	case reflect.String:
		return "a string"
	case reflect.Slice, reflect.Array:
		return "a list"
	case reflect.Struct, reflect.Map:
		return "an object"
	default:
		return "a number"
	}
}
