package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"pulseops/internal/monitor"
)

type Store struct{ DB *pgxpool.Pool }

func (s Store) Due(ctx context.Context, limit int) ([]monitor.Target, error) {
	rows, err := s.DB.Query(ctx, `SELECT id,user_id,revision,name,url,method,expected,interval_seconds,timeout_seconds,threshold
 FROM monitors WHERE NOT paused AND next_check<=now() ORDER BY next_check,id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[monitor.Target])
}

func (s Store) Prune(ctx context.Context, before time.Time) error {
	if _, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`); err != nil {
		return err
	}
	for {
		tag, err := s.DB.Exec(ctx, `DELETE FROM results WHERE id IN (
			SELECT id FROM results WHERE checked_at < $1 ORDER BY checked_at LIMIT 5000
		)`, before)
		if err != nil || tag.RowsAffected() < 5000 {
			return err
		}
	}
}

func (s Store) Record(ctx context.Context, target monitor.Target, result monitor.Result) (bool, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var state string
	var failures int
	var since *time.Time
	err = tx.QueryRow(ctx, `SELECT state,failures,failure_since FROM monitors
 WHERE id=$1 AND revision=$2 AND NOT paused FOR UPDATE`, target.ID, target.Revision).Scan(&state, &failures, &since)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO results(monitor_id,checked_at,success,status_code,latency_ms,error)
 VALUES($1,$2,$3,$4,$5,$6)`, target.ID, result.At, result.Success, result.Status, result.Latency, result.Error)
	if err != nil {
		return false, err
	}

	var incident int64
	if result.Success {
		if state == "down" {
			err = tx.QueryRow(ctx, `UPDATE incidents SET resolved_at=GREATEST(started_at,$2)
   WHERE monitor_id=$1 AND resolved_at IS NULL RETURNING id`, target.ID, result.At).Scan(&incident)
			if err != nil {
				return false, err
			}
			err = enqueue(ctx, tx, target, "recovery", incident, target.Name+" recovered")
			if err != nil {
				return false, err
			}
		}
		state, failures, since = "up", 0, nil
	} else {
		failures = min(failures+1, target.Threshold)
		if since == nil {
			since = &result.At
		}
		if failures >= target.Threshold && state != "down" {
			state = "down"
			err = tx.QueryRow(ctx, `INSERT INTO incidents(monitor_id,started_at,reason) VALUES($1,$2,$3) RETURNING id`, target.ID, since, result.Error).Scan(&incident)
			if err != nil {
				return false, err
			}
			err = enqueue(ctx, tx, target, "downtime", incident, target.Name+" is down: "+result.Error)
			if err != nil {
				return false, err
			}
		}
	}
	if result.TLSExpires != nil && result.TLSExpires.Sub(result.At) < 14*24*time.Hour {
		err = enqueue(ctx, tx, target, "ssl", result.TLSExpires.Unix(), target.Name+" certificate expires "+result.TLSExpires.Format(time.RFC3339))
		if err != nil {
			return false, err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE monitors SET state=$2,failures=$3,failure_since=$4,
 last_check=$5,next_check=now()+make_interval(secs=>interval_seconds),tls_expires=$6 WHERE id=$1`,
		target.ID, state, failures, since, result.At, result.TLSExpires)
	if err != nil {
		return false, err
	}
	err = tx.Commit(ctx)
	return err == nil, err
}

func enqueue(ctx context.Context, tx pgx.Tx, target monitor.Target, kind string, key int64, message string) error {
	_, err := tx.Exec(ctx, `INSERT INTO notification_history(channel_id,monitor_id,event_key,message)
 SELECT id,$1,$2::text||':'||$3::bigint::text,$4 FROM notification_channels
 WHERE user_id=$5 AND CASE $2 WHEN 'ssl' THEN ssl WHEN 'recovery' THEN recovery ELSE downtime END
 ON CONFLICT DO NOTHING`, target.ID, kind, key, message, target.UserID)
	return err
}
