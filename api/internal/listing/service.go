// Package listing handles the services that sellers offer.
package listing

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"escrow-marketplace/api/internal/db"
)

// ErrNotFound covers both "does not exist" and "not yours", so callers
// cannot probe for other sellers' listing IDs.
var ErrNotFound = errors.New("listing not found")

type Service struct {
	q *db.Queries
}

func NewService(q *db.Queries) *Service {
	return &Service{q: q}
}

type SearchParams struct {
	Query    string
	Category string
	Page     int32
	PageSize int32
}

type SearchResult struct {
	Items []db.SearchActiveListingsRow
	Total int64
}

func (s *Service) Search(ctx context.Context, p SearchParams) (SearchResult, error) {
	category := nonEmpty(p.Category)
	var query *string
	if q := strings.TrimSpace(p.Query); q != "" {
		escaped := escapeLike(q)
		query = &escaped
	}

	items, err := s.q.SearchActiveListings(ctx, db.SearchActiveListingsParams{
		Category: category,
		Query:    query,
		Limit:    p.PageSize,
		Offset:   (p.Page - 1) * p.PageSize,
	})
	if err != nil {
		return SearchResult{}, err
	}
	total, err := s.q.CountActiveListings(ctx, db.CountActiveListingsParams{Category: category, Query: query})
	if err != nil {
		return SearchResult{}, err
	}
	return SearchResult{Items: items, Total: total}, nil
}

func (s *Service) GetActive(ctx context.Context, id uuid.UUID) (db.GetActiveListingRow, error) {
	l, err := s.q.GetActiveListing(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

func (s *Service) ListBySeller(ctx context.Context, sellerID uuid.UUID) ([]db.Listing, error) {
	return s.q.ListListingsBySeller(ctx, sellerID)
}

func (s *Service) Create(ctx context.Context, p db.CreateListingParams) (db.Listing, error) {
	p.Title = strings.TrimSpace(p.Title)
	p.Description = strings.TrimSpace(p.Description)
	return s.q.CreateListing(ctx, p)
}

func (s *Service) Update(ctx context.Context, p db.UpdateListingParams) (db.Listing, error) {
	p.Title = trimPtr(p.Title)
	p.Description = trimPtr(p.Description)
	l, err := s.q.UpdateListing(ctx, p)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

func (s *Service) Archive(ctx context.Context, id, sellerID uuid.UUID) error {
	n, err := s.q.ArchiveListing(ctx, db.ArchiveListingParams{ID: id, SellerID: sellerID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// escapeLike makes %, _ and \ match literally inside an ILIKE pattern.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}
