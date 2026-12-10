package httpx

import (
	"errors"
	"log/slog"
	"net/http"
)

// Error es un error que se le puede mostrar al cliente.
// Code es lo que mira el front para decidir qué hacer; Message es para humanos
type Error struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (e *Error) Error() string { return e.Message }

func BadRequest(msg string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: "bad_request", Message: msg}
}

func Unauthorized(msg string) *Error {
	return &Error{Status: http.StatusUnauthorized, Code: "unauthorized", Message: msg}
}

func Forbidden(msg string) *Error {
	return &Error{Status: http.StatusForbidden, Code: "forbidden", Message: msg}
}

func NotFound(msg string) *Error {
	return &Error{Status: http.StatusNotFound, Code: "not_found", Message: msg}
}

func TooManyRequests(msg string) *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: "too_many_requests", Message: msg}
}

func Unavailable(msg string) *Error {
	return &Error{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: msg}
}

// Invalid: el json venía bien, pero algunos campos no cumplen las reglas
func Invalid(fields map[string]string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Message: "request has invalid fields", Fields: fields}
}

// Conflict: algo que ya existe, como un email repetido
func Conflict(fields map[string]string) *Error {
	return &Error{Status: http.StatusConflict, Code: "conflict", Message: "resource already exists", Fields: fields}
}

// WriteError responde el error como json.
// si no es un *Error, es algo nuestro que se rompió (la bd, un bug): se anota
// en la terminal para poder arreglarlo, y al cliente solo se le dice "internal error"
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	if !errors.As(err, &e) {
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		e = &Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	_ = WriteJSON(w, e.Status, map[string]*Error{"error": e})
}
