package handler

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

type channelInput struct {
	Kind        string `json:"kind"`
	Destination string `json:"destination"`
	Downtime    bool   `json:"downtime"`
	Recovery    bool   `json:"recovery"`
	SSL         bool   `json:"ssl"`
}

var webhookPath = regexp.MustCompile(`^/api/webhooks/[0-9]+/[A-Za-z0-9_-]+$`)

func (s *Server) channels(w http.ResponseWriter, r *http.Request, user int64) {
	s.query(w, r, `SELECT COALESCE(jsonb_agg(jsonb_build_object('id',id,'kind',kind,'destination',
 CASE WHEN kind='discord' THEN 'Discord webhook configured' ELSE destination END,
 'downtime',downtime,'recovery',recovery,'ssl',ssl) ORDER BY id),'[]') FROM notification_channels WHERE user_id=$1`, user)
}
func (s *Server) saveChannel(w http.ResponseWriter, r *http.Request, user int64) {
	var in channelInput
	if !read(w, r, &in) {
		return
	}
	in.Destination = strings.TrimSpace(in.Destination)
	if r.Method == "PUT" {
		tag, err := s.DB.Exec(r.Context(), `UPDATE notification_channels SET downtime=$3,recovery=$4,ssl=$5 WHERE user_id=$1 AND id=$2`, user, id(r), in.Downtime, in.Recovery, in.SSL)
		if err != nil {
			dbError(w, err)
			return
		}
		if tag.RowsAffected() == 0 {
			fail(w, 404, "Channel not found")
			return
		}
		reply(w, 204, nil)
		return
	}
	valid := in.Kind == "email" && ValidEmail(in.Destination)
	if in.Kind == "discord" && len(in.Destination) <= 512 {
		u, err := url.Parse(in.Destination)
		valid = err == nil && u.Scheme == "https" && u.Host == "discord.com" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && webhookPath.MatchString(u.EscapedPath())
	}
	if !valid {
		fail(w, 400, "Enter an email address or a valid Discord webhook URL")
		return
	}
	var channel int64
	err := s.DB.QueryRow(r.Context(), `INSERT INTO notification_channels(user_id,kind,destination,downtime,recovery,ssl)
 VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, user, in.Kind, in.Destination, in.Downtime, in.Recovery, in.SSL).Scan(&channel)
	if conflict(err) {
		fail(w, 409, "Channel already exists")
		return
	}
	if err != nil {
		dbError(w, err)
		return
	}
	reply(w, 200, map[string]int64{"id": channel})
}
func (s *Server) deleteChannel(w http.ResponseWriter, r *http.Request, user int64) {
	s.remove(w, r, user, `DELETE FROM notification_channels WHERE user_id=$1 AND id=$2`)
}

func (s *Server) notificationHistory(w http.ResponseWriter, r *http.Request, user int64) {
	s.query(w, r, `SELECT COALESCE(jsonb_agg(to_jsonb(item) ORDER BY id DESC), '[]') FROM (
 SELECT h.id, m.name AS monitor, c.kind AS channel, split_part(h.event_key, ':', 1) AS event,
 h.created_at, h.sent_at, h.attempts, h.last_error,
 CASE WHEN h.sent_at IS NOT NULL THEN 'delivered' WHEN h.attempts >= 5 THEN 'failed'
      WHEN h.attempts > 0 THEN 'retrying' ELSE 'queued' END AS status
 FROM notification_history h
 JOIN notification_channels c ON h.channel_id=c.id
 JOIN monitors m ON h.monitor_id=m.id
 WHERE c.user_id=$1 AND m.user_id=$1 ORDER BY h.id DESC LIMIT 50) item`, user)
}
