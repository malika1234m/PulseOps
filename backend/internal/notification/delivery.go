package notification

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/smtp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Delivery struct {
	DB                                        *pgxpool.Pool
	Changed                                   func(int64)
	Webhooks                                  *http.Client
	SMTPAddress, SMTPUser, SMTPPassword, From string
}

func (d Delivery) Run(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := d.batch(ctx); err != nil && ctx.Err() == nil {
				slog.Error("notification outbox", "error", err)
			}
		}
	}
}

type queued struct {
	ID, UserID                 int64
	Kind, Destination, Message string
	Attempts                   int
}

func (d Delivery) batch(ctx context.Context) error {
	rows, err := d.DB.Query(ctx, `SELECT h.id,c.user_id,c.kind,c.destination,h.message,h.attempts
 FROM notification_history h JOIN notification_channels c ON c.id=h.channel_id
 WHERE h.sent_at IS NULL AND h.attempts<5 AND h.next_attempt<=now()
 ORDER BY h.next_attempt,h.id LIMIT 10`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var events []queued
	for rows.Next() {
		var event queued
		if err = rows.Scan(&event.ID, &event.UserID, &event.Kind, &event.Destination, &event.Message, &event.Attempts); err != nil {
			return err
		}
		events = append(events, event)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, event := range events {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		attempt, cancel := context.WithTimeout(ctx, 8*time.Second)
		sendErr := d.send(attempt, event)
		cancel()
		// A canceled shutdown leaves the record available for the next process.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if sendErr == nil {
			_, err = d.DB.Exec(ctx, `UPDATE notification_history SET sent_at=now(),attempts=attempts+1,last_error='' WHERE id=$1`, event.ID)
		} else {
			delay := time.Duration(1<<event.Attempts) * 30 * time.Second
			_, err = d.DB.Exec(ctx, `UPDATE notification_history SET attempts=attempts+1,next_attempt=$2,last_error=$3 WHERE id=$1`, event.ID, time.Now().Add(delay), sendErr.Error())
			slog.Warn("notification delivery failed", "id", event.ID, "kind", event.Kind, "error", sendErr)
		}
		if err != nil {
			return err
		}
		if d.Changed != nil {
			d.Changed(event.UserID)
		}
	}
	return nil
}

func (d Delivery) send(ctx context.Context, event queued) error {
	if event.Kind == "discord" {
		payload, _ := json.Marshal(map[string]any{"content": event.Message, "allowed_mentions": map[string]any{"parse": []string{}}})
		req, err := http.NewRequestWithContext(ctx, "POST", event.Destination, bytes.NewReader(payload))
		if err != nil {
			return fmt.Errorf("invalid webhook")
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := d.Webhooks.Do(req)
		if err != nil {
			return fmt.Errorf("webhook connection failed")
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return fmt.Errorf("webhook returned HTTP %d", res.StatusCode)
		}
		return nil
	}
	if d.SMTPAddress == "" || d.From == "" {
		return fmt.Errorf("SMTP is not configured")
	}
	if err := d.email(ctx, event); err != nil {
		return fmt.Errorf("SMTP delivery failed")
	}
	return nil
}

func (d Delivery) email(ctx context.Context, event queued) error {
	host, _, err := net.SplitHostPort(d.SMTPAddress)
	if err != nil {
		return err
	}
	dialer := net.Dialer{}
	connection, err := dialer.DialContext(ctx, "tcp", d.SMTPAddress)
	if err != nil {
		return err
	}
	defer connection.Close()
	deadline, _ := ctx.Deadline()
	if err = connection.SetDeadline(deadline); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = connection.Close() })
	defer stop()
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err = client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if d.SMTPUser != "" {
		if err = client.Auth(smtp.PlainAuth("", d.SMTPUser, d.SMTPPassword, host)); err != nil {
			return err
		}
	}
	if err = client.Mail(d.From); err != nil {
		return err
	}
	if err = client.Rcpt(event.Destination); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(writer, "From: %s\r\nTo: %s\r\nSubject: PulseOps monitoring alert\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", d.From, event.Destination, event.Message)
	if err != nil {
		return err
	}
	return writer.Close()
}
