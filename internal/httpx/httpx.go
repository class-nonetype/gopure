// Package httpx tiene lo que comparten todos los handlers: leer y escribir json,
// responder errores y los middlewares.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// HandlerFunc es igual que un handler normal, pero devuelve error.
// así cada handler termina con un return y el error se responde solo
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func (h HandlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h(w, r); err != nil {
		WriteError(w, r, err)
	}
}

func WriteJSON(w http.ResponseWriter, status int, v any) error {
	// convertimos antes de escribir nada, así si falla todavía podemos responder un 500
	body, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode json: %w", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(append(body, '\n'))
	return err
}

const maxBodyBytes = 1 << 20 // 1 MB

// DecodeJSON lee el body en dst. si algo viene mal, devuelve un 400 con un mensaje claro
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	// un campo desconocido casi siempre es un error del front: mejor avisar que ignorarlo
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var typeErr *json.UnmarshalTypeError
		var maxErr *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return BadRequest("request body must not be empty")
		case errors.As(err, &typeErr):
			return BadRequest(fmt.Sprintf("field %q has an invalid type", typeErr.Field))
		case errors.As(err, &maxErr):
			return BadRequest("request body must not exceed 1 MB")
		default:
			return BadRequest("request body must be valid JSON with known fields")
		}
	}

	// si después del json queda algo más, mandaron basura
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return BadRequest("request body must contain a single JSON object")
	}
	return nil
}
