package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"shortener/internal/model"
)

type LinkRepo struct {
	db *pgxpool.Pool
}

func NewLinkRepo(db *pgxpool.Pool) *LinkRepo {
	return &LinkRepo{db: db}
}

func (r *LinkRepo) Create(ctx context.Context, link *model.Link) error {
	return r.db.QueryRow(ctx, `
		INSERT INTO links (short_code, original_url, expires_at, created_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id`,
		link.ShortCode, link.OriginalURL, link.ExpiresAt, link.CreatedAt,
	).Scan(&link.ID)
}

func (r *LinkRepo) GetByCode(ctx context.Context, code string) (*model.Link, error) {
	var l model.Link
	err := r.db.QueryRow(ctx, `
		SELECT id, short_code, original_url, expires_at, created_at
		FROM links WHERE short_code = $1`, code).
		Scan(&l.ID, &l.ShortCode, &l.OriginalURL, &l.ExpiresAt, &l.CreatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *LinkRepo) Delete(ctx context.Context, code string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM links WHERE short_code = $1`, code)
	return err
}

func (r *LinkRepo) RecordClick(ctx context.Context, click *model.Click) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO clicks (short_code, clicked_at, ip, user_agent)
		VALUES ($1, $2, $3, $4)`,
		click.ShortCode, time.Now(), click.IP, click.UserAgent,
	)
	return err
}

func (r *LinkRepo) GetStats(ctx context.Context, code string) (*model.LinkStats, error) {
	link, err := r.GetByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, nil
	}

	var totalClicks int
	var lastClickAt *time.Time
	_ = r.db.QueryRow(ctx, `
		SELECT COUNT(*), MAX(clicked_at) FROM clicks WHERE short_code = $1`, code).
		Scan(&totalClicks, &lastClickAt)

	rows, err := r.db.Query(ctx, `
		SELECT DATE(clicked_at AT TIME ZONE 'UTC')::TEXT, COUNT(*)
		FROM clicks
		WHERE short_code = $1
		GROUP BY 1
		ORDER BY 1 DESC
		LIMIT 30`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var byDay []model.DayCount
	for rows.Next() {
		var d model.DayCount
		if err := rows.Scan(&d.Date, &d.Count); err != nil {
			continue
		}
		byDay = append(byDay, d)
	}

	return &model.LinkStats{
		ShortCode:   link.ShortCode,
		OriginalURL: link.OriginalURL,
		TotalClicks: totalClicks,
		LastClickAt: lastClickAt,
		ClicksByDay: byDay,
		CreatedAt:   link.CreatedAt,
		ExpiresAt:   link.ExpiresAt,
	}, nil
}

func (r *LinkRepo) DeleteExpired(ctx context.Context) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM links WHERE expires_at IS NOT NULL AND expires_at < NOW()`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
