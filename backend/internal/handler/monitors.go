package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"pulseops/internal/monitor"
)

type monitorInput struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Method    string `json:"method"`
	Expected  int    `json:"expected"`
	Interval  int    `json:"interval_seconds"`
	Timeout   int    `json:"timeout_seconds"`
	Threshold int    `json:"threshold"`
	Paused    bool   `json:"paused"`
}

const monitorFields = `m.id,m.name,m.url,m.method,m.expected,m.interval_seconds,m.timeout_seconds,m.threshold,
 m.paused,m.state,m.last_check,m.next_check,m.tls_expires,m.failures, h.uptime,h.latency_ms`
const monitorStats = `LEFT JOIN LATERAL (
 SELECT round(100.0*avg(success::int),2) uptime,round(avg(latency_ms) FILTER(WHERE success)) latency_ms
 FROM results WHERE monitor_id=m.id AND checked_at>=now()-interval '24 hours'
 ) h ON true`

func (s *Server) query(w http.ResponseWriter, r *http.Request, sql string, args ...any) {
	var raw json.RawMessage
	err := s.DB.QueryRow(r.Context(), sql, args...).Scan(&raw)
	if err != nil {
		dbError(w, err)
		return
	}
	reply(w, 200, raw)
}

func (s *Server) monitors(w http.ResponseWriter, r *http.Request, user int64) {
	s.query(w, r, `SELECT COALESCE(jsonb_agg(to_jsonb(q) ORDER BY q.id),'[]') FROM
 (SELECT `+monitorFields+` FROM monitors m `+monitorStats+` WHERE m.user_id=$1) q`, user)
}

func (s *Server) saveMonitor(w http.ResponseWriter, r *http.Request, user int64) {
	var in monitorInput
	if !read(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.URL = strings.TrimSpace(in.URL)
	if len(in.Name) == 0 || len(in.Name) > 100 || len(in.URL) > 2048 {
		fail(w, 400, "Provide a name and a URL within the allowed lengths")
		return
	}
	if err := monitor.ValidateURL(in.URL); err != nil {
		fail(w, 400, err.Error())
		return
	}
	switch in.Method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
	default:
		fail(w, 400, "Unsupported HTTP method")
		return
	}
	if in.Expected < 100 || in.Expected > 599 || in.Interval < 15 || in.Interval > 86400 || in.Timeout < 1 || in.Timeout > 30 || in.Timeout > in.Interval || in.Threshold < 1 || in.Threshold > 10 {
		fail(w, 400, "Check the expected status, interval, timeout and failure threshold")
		return
	}
	args := []any{user, in.Name, in.URL, in.Method, in.Expected, in.Interval, in.Timeout, in.Threshold, in.Paused}
	var monitorID int64
	var err error
	if r.Method == "POST" {
		tx, txErr := s.DB.Begin(r.Context())
		if txErr != nil {
			dbError(w, txErr)
			return
		}
		defer tx.Rollback(r.Context())
		var count int
		err = tx.QueryRow(r.Context(), `SELECT id FROM users WHERE id=$1 FOR UPDATE`, user).Scan(&monitorID)
		if err == nil {
			err = tx.QueryRow(r.Context(), `SELECT count(*) FROM monitors WHERE user_id=$1`, user).Scan(&count)
		}
		if err != nil {
			dbError(w, err)
			return
		}
		if count >= 50 {
			fail(w, 409, "Monitor limit reached")
			return
		}
		err = tx.QueryRow(r.Context(), `INSERT INTO monitors(user_id,name,url,method,expected,interval_seconds,timeout_seconds,threshold,paused)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, args...).Scan(&monitorID)
		if err == nil {
			err = tx.Commit(r.Context())
		}
	} else {
		err = s.DB.QueryRow(r.Context(), `UPDATE monitors SET name=$2,url=$3,method=$4,expected=$5,interval_seconds=$6,
   timeout_seconds=$7,threshold=$8,paused=$9,next_check=now(),revision=revision+1,
   failures=0,failure_since=NULL WHERE user_id=$1 AND id=$10 RETURNING id`, append(args, id(r))...).Scan(&monitorID)
	}
	if err != nil {
		dbError(w, err)
		return
	}
	s.Changed(user)
	reply(w, 200, map[string]int64{"id": monitorID})
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request, user int64, sql string, args ...any) {
	tag, err := s.DB.Exec(r.Context(), sql, append([]any{user, id(r)}, args...)...)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		dbError(w, pgx.ErrNoRows)
		return
	}
	s.Changed(user)
	reply(w, 204, nil)
}

func (s *Server) deleteMonitor(w http.ResponseWriter, r *http.Request, user int64) {
	s.remove(w, r, user, `DELETE FROM monitors WHERE user_id=$1 AND id=$2`)
}

func (s *Server) monitorDetail(w http.ResponseWriter, r *http.Request, user int64) {
	s.query(w, r, `SELECT to_jsonb(q)||jsonb_build_object(
 'results',(SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY t.checked_at DESC,t.id DESC),'[]') FROM
 (SELECT id,checked_at,success,status_code,latency_ms,error FROM results WHERE monitor_id=q.id ORDER BY checked_at DESC,id DESC LIMIT 100) t),
 'incidents',(SELECT COALESCE(jsonb_agg(to_jsonb(i) ORDER BY i.started_at DESC),'[]') FROM
 (SELECT id,started_at,resolved_at,reason FROM incidents WHERE monitor_id=q.id ORDER BY started_at DESC LIMIT 50) i))
 FROM (SELECT `+monitorFields+` FROM monitors m `+monitorStats+` WHERE m.user_id=$1 AND m.id=$2) q`, user, id(r))
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request, user int64) {
	s.query(w, r, `WITH owned AS (SELECT id FROM monitors WHERE user_id=$1),
 series AS (
 SELECT date_bin(interval '1 hour',r.checked_at,timestamptz '2000-01-01') at,
 round(avg(r.latency_ms) FILTER(WHERE r.success)) latency_ms,round(100.0*avg(r.success::int),2) uptime
 FROM owned JOIN results r ON r.monitor_id=owned.id WHERE r.checked_at>=now()-interval '24 hours' GROUP BY 1
 ), recent AS (
 SELECT r.id,r.checked_at,r.success,r.status_code,r.latency_ms,m.name FROM results r JOIN monitors m ON m.id=r.monitor_id
 WHERE m.user_id=$1 ORDER BY r.checked_at DESC,r.id DESC LIMIT 7
 )
 SELECT jsonb_build_object(
 'total',count(*),'up',count(*) FILTER(WHERE state='up' AND NOT paused),
 'down',count(*) FILTER(WHERE state='down' AND NOT paused),
 'services',(SELECT COALESCE(jsonb_agg(to_jsonb(service) ORDER BY service.paused,service.last_check DESC NULLS LAST,service.id),'[]')
 FROM (SELECT id,name,state,paused,last_check FROM monitors WHERE user_id=$1
 ORDER BY paused,last_check DESC NULLS LAST,id LIMIT 5) service),
 'active_incidents',(SELECT count(*) FROM incidents i JOIN owned ON i.monitor_id=owned.id WHERE i.resolved_at IS NULL),
 'latency_ms',(SELECT round(avg(r.latency_ms)) FROM owned JOIN results r ON r.monitor_id=owned.id WHERE r.success AND r.checked_at>=now()-interval '24 hours'),
 'uptime',(SELECT round(100.0*avg(r.success::int),2) FROM owned JOIN results r ON r.monitor_id=owned.id WHERE r.checked_at>=now()-interval '24 hours'),
 'series',(SELECT COALESCE(jsonb_agg(to_jsonb(series) ORDER BY at),'[]') FROM series),
 'recent',(SELECT COALESCE(jsonb_agg(to_jsonb(recent) ORDER BY checked_at DESC,id DESC),'[]') FROM recent))
 FROM monitors WHERE user_id=$1`, user)
}

func (s *Server) incidents(w http.ResponseWriter, r *http.Request, user int64) {
	s.query(w, r, `SELECT COALESCE(jsonb_agg(to_jsonb(q) ORDER BY started_at DESC),'[]') FROM
 (SELECT i.id,i.monitor_id,m.name,i.started_at,i.resolved_at,i.reason,
 extract(epoch FROM COALESCE(i.resolved_at,now())-i.started_at)::bigint duration_seconds
 FROM incidents i JOIN monitors m ON m.id=i.monitor_id WHERE m.user_id=$1 ORDER BY i.started_at DESC LIMIT 100) q`, user)
}

func conflict(err error) bool {
	var pg interface{ SQLState() string }
	return errors.As(err, &pg) && pg.SQLState() == "23505"
}
