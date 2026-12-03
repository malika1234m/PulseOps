package handler

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type pageInput struct {
	Slug        string  `json:"slug"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Published   bool    `json:"published"`
	MonitorIDs  []int64 `json:"monitor_ids"`
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

const announcements = `SELECT COALESCE(jsonb_agg(to_jsonb(a) - 'page_id' ORDER BY a.starts_at DESC),'[]') FROM maintenance a WHERE a.page_id=p.id`

func (s *Server) pages(w http.ResponseWriter, r *http.Request, user int64) {
	s.query(w, r, `SELECT COALESCE(jsonb_agg(to_jsonb(q) ORDER BY q.id),'[]') FROM (
 SELECT p.id,p.slug,p.title,p.description,p.published,
 (SELECT COALESCE(jsonb_agg(monitor_id),'[]') FROM status_page_monitors WHERE page_id=p.id) monitor_ids,
 (`+announcements+`) maintenance FROM status_pages p WHERE p.user_id=$1) q`, user)
}
func (s *Server) savePage(w http.ResponseWriter, r *http.Request, user int64) {
	var in pageInput
	if !read(w, r, &in) {
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if len(in.Title) == 0 || len(in.Title) > 100 || len(in.Description) > 500 || len(in.Slug) > 64 || !slugPattern.MatchString(in.Slug) || len(in.MonitorIDs) > 50 {
		fail(w, 400, "Provide a title and a lowercase URL slug with letters, numbers or hyphens")
		return
	}
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var page int64
	args := []any{user, in.Slug, in.Title, in.Description, in.Published}
	if r.Method == "POST" {
		err = tx.QueryRow(ctx, `INSERT INTO status_pages(user_id,slug,title,description,published) VALUES($1,$2,$3,$4,$5) RETURNING id`, args...).Scan(&page)
	} else {
		err = tx.QueryRow(ctx, `UPDATE status_pages SET slug=$2,title=$3,description=$4,published=$5 WHERE user_id=$1 AND id=$6 RETURNING id`, append(args, id(r))...).Scan(&page)
	}
	if conflict(err) {
		fail(w, 409, "This status page URL is in use")
		return
	}
	if err != nil {
		dbError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `DELETE FROM status_page_monitors WHERE page_id=$1`, page); err != nil {
		dbError(w, err)
		return
	}
	for _, monitor := range in.MonitorIDs {
		tag, err := tx.Exec(ctx, `INSERT INTO status_page_monitors(user_id,page_id,monitor_id)
  SELECT $1,$2,id FROM monitors WHERE user_id=$1 AND id=$3 ON CONFLICT DO NOTHING`, user, page, monitor)
		if err != nil {
			dbError(w, err)
			return
		}
		if tag.RowsAffected() == 0 {
			fail(w, 400, "Monitor selection is invalid")
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		dbError(w, err)
		return
	}
	s.Changed(user)
	reply(w, 200, map[string]int64{"id": page})
}
func (s *Server) deletePage(w http.ResponseWriter, r *http.Request, user int64) {
	s.remove(w, r, user, `DELETE FROM status_pages WHERE user_id=$1 AND id=$2`)
}
func (s *Server) addMaintenance(w http.ResponseWriter, r *http.Request, user int64) {
	var in struct {
		Title string    `json:"title"`
		Body  string    `json:"body"`
		Start time.Time `json:"starts_at"`
		End   time.Time `json:"ends_at"`
	}
	if !read(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Title) == "" || len(in.Title) > 100 || len(in.Body) > 1000 || in.Start.IsZero() || !in.End.After(in.Start) {
		fail(w, 400, "Provide a title and a valid maintenance window")
		return
	}
	var announcement int64
	err := s.DB.QueryRow(r.Context(), `INSERT INTO maintenance(page_id,title,body,starts_at,ends_at)
 SELECT p.id,$3,$4,$5,$6 FROM status_pages p WHERE p.user_id=$1 AND p.id=$2 RETURNING id`, user, id(r), in.Title, in.Body, in.Start, in.End).Scan(&announcement)
	if err != nil {
		dbError(w, err)
		return
	}
	s.Changed(user)
	reply(w, 200, map[string]int64{"id": announcement})
}
func (s *Server) deleteMaintenance(w http.ResponseWriter, r *http.Request, user int64) {
	announcement, err := strconv.ParseInt(r.PathValue("announcement"), 10, 64)
	if err != nil {
		dbError(w, pgx.ErrNoRows)
		return
	}
	s.remove(w, r, user, `DELETE FROM maintenance a USING status_pages p WHERE a.page_id=p.id AND p.user_id=$1 AND p.id=$2 AND a.id=$3`, announcement)
}
func (s *Server) publicPage(w http.ResponseWriter, r *http.Request) {
	s.query(w, r, `SELECT jsonb_build_object('title',p.title,'description',p.description,'maintenance',(`+announcements+` AND a.ends_at>now()),
 'monitors',(SELECT COALESCE(jsonb_agg(to_jsonb(monitor) ORDER BY monitor.name),'[]') FROM (
 SELECT m.id,m.name,CASE WHEN m.paused THEN 'paused' ELSE m.state END state,
 (SELECT COALESCE(jsonb_agg(to_jsonb(day) ORDER BY day.at),'[]') FROM (
 SELECT date_trunc('day',checked_at,'UTC') at,round(100.0*avg(success::int),2) uptime
 FROM results WHERE monitor_id=m.id AND checked_at>=now()-interval '30 days' GROUP BY 1) day) history
 FROM status_page_monitors sm JOIN monitors m ON m.id=sm.monitor_id WHERE sm.page_id=p.id) monitor),
 'incidents',(SELECT COALESCE(jsonb_agg(jsonb_build_object('id',i.id,'name',m.name,'started_at',i.started_at) ORDER BY i.started_at DESC),'[]')
 FROM status_page_monitors sm JOIN monitors m ON m.id=sm.monitor_id JOIN incidents i ON i.monitor_id=m.id WHERE sm.page_id=p.id AND i.resolved_at IS NULL))
 FROM status_pages p WHERE slug=$1 AND published`, r.PathValue("slug"))
}
