package handler

import (
	"context"
	"crypto/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const sessionCookie = "pulse_session"

type sessionIdentity struct {
	id   string
	user int64
}

type browserSession struct {
	sessionIdentity
	token   string
	expires time.Time
}

func (s *Server) newSession(user int64) (browserSession, error) {
	session := browserSession{
		sessionIdentity: sessionIdentity{id: rand.Text(), user: user},
		expires:         time.Now().Add(12 * time.Hour).Truncate(time.Second),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		ID: session.id, Subject: strconv.FormatInt(user, 10), Issuer: "pulseops",
		ExpiresAt: jwt.NewNumericDate(session.expires),
	}).SignedString(s.Secret)
	session.token = token
	return session, err
}

func (s *Server) setSessionCookie(w http.ResponseWriter, session browserSession) {
	cookie := &http.Cookie{Name: sessionCookie, Value: session.token, Path: "/", Expires: session.expires,
		HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteStrictMode}
	if session.token == "" {
		cookie.MaxAge = -1
	}
	http.SetCookie(w, cookie)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user int64, passwordHash string) {
	session, err := s.newSession(user)
	if err != nil {
		fail(w, 500, "Session could not be created")
		return
	}
	// Lock the user row while establishing a session for these credentials.
	// A concurrent password change either invalidates this session or prevents its creation.
	tag, err := s.DB.Exec(r.Context(), `INSERT INTO sessions(id,user_id,expires_at)
 SELECT $1,id,$2 FROM users WHERE id=$3 AND password_hash=$4 FOR SHARE`,
		session.id, session.expires, user, passwordHash)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 401, "Credentials changed. Sign in again.")
		return
	}
	s.setSessionCookie(w, session)
	reply(w, 200, map[string]int64{"id": user})
}

func (s *Server) identity(r *http.Request) (sessionIdentity, bool) {
	var token string
	if header := r.Header.Get("Authorization"); header != "" {
		var ok bool
		token, ok = strings.CutPrefix(header, "Bearer ")
		if !ok {
			return sessionIdentity{}, false
		}
	} else if cookie, err := r.Cookie(sessionCookie); err == nil {
		token = cookie.Value
	}
	claims := &jwt.RegisteredClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return s.Secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("pulseops"), jwt.WithExpirationRequired())
	if err != nil || !parsed.Valid || claims.ID == "" {
		return sessionIdentity{}, false
	}
	user, err := strconv.ParseInt(claims.Subject, 10, 64)
	return sessionIdentity{id: claims.ID, user: user}, err == nil && user > 0
}

func (s *Server) sessionActive(ctx context.Context, session sessionIdentity) (bool, error) {
	var active bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=$1 AND user_id=$2 AND expires_at>now())`,
		session.id, session.user).Scan(&active)
	return active, err
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) (sessionIdentity, bool) {
	if session, ok := s.identity(r); ok {
		active, err := s.sessionActive(r.Context(), session)
		if err != nil {
			dbError(w, err)
			return sessionIdentity{}, false
		}
		if active {
			return session, true
		}
	}
	fail(w, 401, "Sign in to continue")
	return sessionIdentity{}, false
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if session, ok := s.identity(r); ok {
		if _, err := s.DB.Exec(r.Context(), `DELETE FROM sessions WHERE id=$1 AND user_id=$2`, session.id, session.user); err != nil {
			dbError(w, err)
			return
		}
		s.Changed(session.user)
	}
	s.setSessionCookie(w, browserSession{})
	reply(w, 204, nil)
}
