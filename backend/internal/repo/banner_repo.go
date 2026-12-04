package repo

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// BannerRepository stores company announcements.
type BannerRepository struct{ db *sql.DB }

// NewBannerRepository creates a BannerRepository.
func NewBannerRepository(db *sql.DB) *BannerRepository { return &BannerRepository{db: db} }

const bannerColumns = `id, title, body, active, created_at, updated_at`

func scanBanner(row interface{ Scan(...any) error }) (*domain.Banner, error) {
	var b domain.Banner
	var active int
	var created, updated string
	if err := row.Scan(&b.ID, &b.Title, &b.Body, &active, &created, &updated); err != nil {
		return nil, err
	}
	b.Active = active == 1
	b.CreatedAt, b.UpdatedAt = parseTime(created), parseTime(updated)
	return &b, nil
}

// List returns banners newest first; activeOnly hides inactive ones.
func (r *BannerRepository) List(ctx context.Context, activeOnly bool) ([]domain.Banner, error) {
	// ponytail: no pagination; add it when the list grows beyond a screenful.
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+bannerColumns+` FROM banners WHERE active = 1 OR ? = 0 ORDER BY created_at DESC, rowid DESC`,
		boolToInt(activeOnly))
	if err != nil {
		return nil, pkgerrors.Internal(err)
	}
	defer rows.Close()
	out := []domain.Banner{}
	for rows.Next() {
		b, err := scanBanner(rows)
		if err != nil {
			return nil, pkgerrors.Internal(err)
		}
		out = append(out, *b)
	}
	if err := rows.Err(); err != nil {
		return nil, pkgerrors.Internal(err)
	}
	return out, nil
}

// Get returns one banner.
func (r *BannerRepository) Get(ctx context.Context, id string) (*domain.Banner, error) {
	b, err := scanBanner(r.db.QueryRowContext(ctx, `SELECT `+bannerColumns+` FROM banners WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, pkgerrors.NotFound("banner", id)
	}
	if err != nil {
		return nil, pkgerrors.Internal(err)
	}
	return b, nil
}

// Create inserts b, filling its ID and timestamps.
func (r *BannerRepository) Create(ctx context.Context, b *domain.Banner) error {
	b.ID = uuid.NewString()
	b.CreatedAt = time.Now().UTC()
	b.UpdatedAt = b.CreatedAt
	_, err := r.db.ExecContext(ctx, `INSERT INTO banners (`+bannerColumns+`) VALUES (?, ?, ?, ?, ?, ?)`,
		b.ID, b.Title, b.Body, boolToInt(b.Active), formatTime(b.CreatedAt), formatTime(b.UpdatedAt))
	if err != nil {
		return pkgerrors.Internal(err)
	}
	return nil
}

// Update saves title, body and active of an existing banner.
func (r *BannerRepository) Update(ctx context.Context, b *domain.Banner) error {
	b.UpdatedAt = time.Now().UTC()
	res, err := r.db.ExecContext(ctx, `UPDATE banners SET title = ?, body = ?, active = ?, updated_at = ? WHERE id = ?`,
		b.Title, b.Body, boolToInt(b.Active), formatTime(b.UpdatedAt), b.ID)
	return bannerAffected(res, err, b.ID)
}

// Delete removes a banner.
func (r *BannerRepository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM banners WHERE id = ?`, id)
	return bannerAffected(res, err, id)
}

func bannerAffected(res sql.Result, err error, id string) error {
	if err != nil {
		return pkgerrors.Internal(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return pkgerrors.Internal(err)
	}
	if n == 0 {
		return pkgerrors.NotFound("banner", id)
	}
	return nil
}
