package main

import (
	"net/http"
	"time"

	"github.com/class-nonetype/gopure/internal/config"
	"github.com/class-nonetype/gopure/internal/feature/authentication"
	"github.com/class-nonetype/gopure/internal/httpx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// routes arma todas las rutas de la api. httpx.HandlerFunc(...) adapta
// nuestros handlers (que devuelven error) al formato que entiende go
func routes(cfg *config.Config, pool *pgxpool.Pool, authenticationService *authentication.Service) (http.Handler, error) {
	authenticationHandler := authentication.NewHandler(authenticationService, cfg.IsProduction())
	mux := http.NewServeMux()

	mux.Handle("GET /health", httpx.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		if err := pool.Ping(r.Context()); err != nil {
			return httpx.Unavailable("database is not reachable")
		}
		return httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}))

	// máximo 10 intentos por minuto por IP, para que nadie pruebe miles de claves
	rateLimiter := httpx.NewRateLimiter(10, time.Minute)
	mux.Handle("POST /api/v1/authentication/sign-up", rateLimiter.Limit(httpx.HandlerFunc(authenticationHandler.SignUp)))
	mux.Handle("POST /api/v1/authentication/sign-in", rateLimiter.Limit(httpx.HandlerFunc(authenticationHandler.SignIn)))
	mux.Handle("POST /api/v1/authentication/sign-out", httpx.HandlerFunc(authenticationHandler.SignOut))

	// auth.RequireUser delante = la ruta exige haber iniciado sesión
	mux.Handle("GET /api/v1/authentication/me", authenticationHandler.RequireUser(httpx.HandlerFunc(authenticationHandler.Me)))

	// "/" atrapa todo lo que no calzó con las rutas de arriba
	mux.Handle("/", httpx.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		return httpx.NotFound("route not found")
	}))

	// capas que envuelven a todas las rutas. una petición entra de afuera hacia adentro:
	// Logger → CORS → CSRF → mux
	origins := cfg.Server.AllowedOrigins
	handler, err := httpx.CSRF(mux, origins)
	if err != nil {
		return nil, err
	}
	handler = httpx.CORS(handler, origins)
	handler = httpx.Logger(handler)
	return handler, nil
}
