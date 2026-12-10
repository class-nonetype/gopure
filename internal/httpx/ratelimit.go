package httpx

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// RateLimiter deja pasar como máximo `limit` peticiones por IP en cada ventana de tiempo.
// cuando alguien se pasa, recibe un 429 hasta que termine su ventana
type RateLimiter struct {
	limit  int
	window time.Duration

	mu          sync.Mutex
	visitors    map[string]*visitor
	nextCleanup time.Time
}

type visitor struct {
	count   int
	resetAt time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		limit:    limit,
		window:   window,
		visitors: map[string]*visitor{},
	}
}

func (l *RateLimiter) Limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, retryAfter := l.allow(clientIP(r))
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
			WriteError(w, r, TooManyRequests("too many attempts, try again later"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// allow suma una petición a la IP y dice si todavía está dentro del límite
func (l *RateLimiter) allow(ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	l.cleanup(now)

	v, ok := l.visitors[ip]
	if !ok || now.After(v.resetAt) {
		v = &visitor{resetAt: now.Add(l.window)}
		l.visitors[ip] = v
	}
	v.count++

	if v.count > l.limit {
		return false, v.resetAt.Sub(now)
	}
	return true, 0
}

// cleanup borra las IPs cuya ventana ya terminó, para que el mapa no crezca para siempre
func (l *RateLimiter) cleanup(now time.Time) {
	if now.Before(l.nextCleanup) {
		return
	}
	for ip, v := range l.visitors {
		if now.After(v.resetAt) {
			delete(l.visitors, ip)
		}
	}
	l.nextCleanup = now.Add(l.window)
}

// RemoteAddr viene como "ip:puerto"; nos quedamos solo con la ip
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
