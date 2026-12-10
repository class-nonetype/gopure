package authentication

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"log/slog"
	"time"

	"github.com/class-nonetype/gopure/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrEmailTaken         = errors.New("email already taken")
	ErrUsernameTaken      = errors.New("username already taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidSession     = errors.New("invalid or expired session")
)

type User struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
}

type Service struct {
	query      *store.Queries
	sessionTTL time.Duration
}

func NewService(query *store.Queries, sessionTTL time.Duration) *Service {
	return &Service{query: query, sessionTTL: sessionTTL}
}

func (s *Service) SignUp(ctx context.Context, username, email, password string) (User, error) {
	row, err := s.query.CreateUser(ctx, store.CreateUserParams{
		Username: username,
		Email:    email,
		Password: hashPassword(password),
	})

	// 23505 es el código de postgres para "este valor ya existe"
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "users_email_key":
			return User{}, ErrEmailTaken
		case "users_username_key":
			return User{}, ErrUsernameTaken
		}
	}
	if err != nil {
		return User{}, err
	}

	// la fila tiene los mismos campos que User, así que go deja convertirla directo
	return User(row), nil
}

// timingHash se usa cuando el email no existe: se verifica la clave contra este hash
// para que la respuesta tarde lo mismo que con una clave incorrecta. así nadie puede
// medir los tiempos de respuesta para averiguar qué emails están registrados.
// se genera con una clave aleatoria al arrancar, así que no coincide con ninguna real
var timingHash = hashPassword(rand.Text())

func (s *Service) SignIn(ctx context.Context, email, password string) (User, error) {
	row, err := s.query.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = verifyPassword(password, timingHash)
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, err
	}

	ok, err := verifyPassword(password, row.Password)
	if err != nil {
		return User{}, err
	}
	if !ok {
		return User{}, ErrInvalidCredentials
	}
	return User{ID: row.ID, Username: row.Username, Email: row.Email}, nil
}

func (s *Service) CreateSession(ctx context.Context, userID uuid.UUID) (token string, expiresAt time.Time, err error) {
	token = rand.Text()
	expiresAt = time.Now().Add(s.sessionTTL)

	// en la bd solo guardamos el hash: si alguien se roba la bd, los tokens no le sirven
	err = s.query.CreateSession(ctx, store.CreateSessionParams{
		TokenHash: hashToken(token),
		UserID:    userID,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	row, err := s.query.GetSessionUser(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrInvalidSession
	}
	if err != nil {
		return User{}, err
	}
	return User(row), nil
}

// al borrar la sesión de la bd, el token deja de servir aunque alguien lo tenga guardado
func (s *Service) SignOut(ctx context.Context, token string) error {
	return s.query.DeleteSession(ctx, hashToken(token))
}

// CleanupSessions borra las sesiones vencidas cada cierto tiempo, hasta que se apague el server
func (s *Service) CleanupSessions(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.query.DeleteExpiredSessions(ctx); err != nil {
				slog.Error("delete expired sessions failed", "error", err)
			}
		}
	}
}

// acá basta sha256: el token ya es aleatorio, no es una clave que alguien pueda adivinar
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
