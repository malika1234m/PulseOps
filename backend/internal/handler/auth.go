package handler

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-credential-unused"), bcrypt.DefaultCost)

func ValidEmail(address string) bool {
	parsed, err := mail.ParseAddress(address)
	return err == nil && parsed.Address == address && len(address) <= 254
}

func validPassword(password string) bool { return len(password) >= 12 && len(password) <= 72 }

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !read(w, r, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if !ValidEmail(in.Email) || !validPassword(in.Password) {
		fail(w, 400, "Use a valid email and a password of 12 to 72 bytes")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, 500, "Account could not be created")
		return
	}
	var user int64
	err = s.DB.QueryRow(r.Context(), `INSERT INTO users(email,password_hash) VALUES($1,$2) RETURNING id`, in.Email, string(hash)).Scan(&user)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		fail(w, 409, "Email is already registered")
		return
	}
	if err != nil {
		dbError(w, err)
		return
	}
	s.startSession(w, r, user, string(hash))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !read(w, r, &in) {
		return
	}
	if len(in.Password) > 72 {
		fail(w, 401, "Invalid email or password")
		return
	}
	var user int64
	var hash string
	err := s.DB.QueryRow(r.Context(), `SELECT id,password_hash FROM users WHERE email=$1`, strings.ToLower(strings.TrimSpace(in.Email))).Scan(&user, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
		fail(w, 401, "Invalid email or password")
		return
	}
	if err != nil {
		dbError(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		fail(w, 401, "Invalid email or password")
		return
	}
	s.startSession(w, r, user, hash)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, user int64) {
	var email string
	var created time.Time
	err := s.DB.QueryRow(r.Context(), `SELECT email,created_at FROM users WHERE id=$1`, user).Scan(&email, &created)
	if err != nil {
		dbError(w, err)
		return
	}
	reply(w, 200, map[string]any{"id": user, "email": email, "created_at": created})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, user int64) {
	var in struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !read(w, r, &in) {
		return
	}
	if !validPassword(in.Password) || len(in.Current) > 72 {
		fail(w, 400, "Use a new password of 12 to 72 bytes")
		return
	}
	var previous string
	err := s.DB.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE id=$1`, user).Scan(&previous)
	if err != nil {
		dbError(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(previous), []byte(in.Current)) != nil {
		fail(w, 400, "Current password is incorrect")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, 500, "Password could not be changed")
		return
	}
	ctx := r.Context()
	session, err := s.newSession(user)
	if err != nil {
		fail(w, 500, "Session could not be created")
		return
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE users SET password_hash=$1 WHERE id=$2 AND password_hash=$3`, string(hash), user, previous)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 409, "Password changed during this request")
		return
	}
	if _, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, user); err != nil {
		dbError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO sessions(id,user_id,expires_at) VALUES($1,$2,$3)`, session.id, user, session.expires); err != nil {
		dbError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		dbError(w, err)
		return
	}
	s.setSessionCookie(w, session)
	reply(w, 204, nil)
}
