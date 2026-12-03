package handler

import (
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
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

func (s *Server) session(w http.ResponseWriter, user int64) {
	expires := time.Now().Add(12 * time.Hour)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: strconv.FormatInt(user, 10), Issuer: "pulseops", ExpiresAt: jwt.NewNumericDate(expires),
	}).SignedString(s.Secret)
	if err != nil {
		fail(w, 500, "Session could not be created")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "pulse_session", Value: token, Path: "/", HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteStrictMode, Expires: expires})
	reply(w, 200, map[string]int64{"id": user})
}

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
	s.session(w, user)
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
	s.session(w, user)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "pulse_session", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteStrictMode})
	reply(w, 204, nil)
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
	tag, err := s.DB.Exec(r.Context(), `UPDATE users SET password_hash=$1 WHERE id=$2 AND password_hash=$3`, string(hash), user, previous)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 409, "Password changed during this request")
		return
	}
	reply(w, 204, nil)
}
