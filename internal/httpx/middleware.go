package httpx

import (
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"
)

// Logger escribe una línea por petición en la terminal:
// INFO request method=GET path=/health status=200 duration=1.2ms
func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start).Round(time.Microsecond),
		)
	})
}

// ResponseWriter no dice qué status se mandó, así que lo anotamos al pasar
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// CORS deja que el front (que vive en otro origen, como localhost:4200) llame a la api
func CORS(next http.Handler, allowedOrigins []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Add("Vary", "Origin")

		origin := r.Header.Get("Origin")
		if !slices.Contains(allowedOrigins, origin) {
			next.ServeHTTP(w, r)
			return
		}

		h.Set("Access-Control-Allow-Origin", origin)
		h.Set("Access-Control-Allow-Credentials", "true")

		// antes de un POST o DELETE el navegador pregunta con OPTIONS si puede; respondemos acá
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
			h.Set("Access-Control-Max-Age", "3600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// CSRF bloquea los POST, PATCH y DELETE que vienen de otros sitios (viene incluido en go).
// los orígenes de la lista sí pasan
func CSRF(next http.Handler, trustedOrigins []string) (http.Handler, error) {
	csrf := http.NewCrossOriginProtection()
	for _, origin := range trustedOrigins {
		if err := csrf.AddTrustedOrigin(origin); err != nil {
			return nil, fmt.Errorf("csrf: origen inválido %q: %w", origin, err)
		}
	}
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, Forbidden("cross-origin request rejected"))
	}))
	return csrf.Handler(next), nil
}
