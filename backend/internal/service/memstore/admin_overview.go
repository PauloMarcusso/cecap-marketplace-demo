package memstore

import (
	"context"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
)

// AdminOverview espelha o repository.AdminOverviewRepo, contando os usuários e anúncios
// guardados na memória.
type AdminOverview struct {
	users    *Users
	listings *Listings
}

func NewAdminOverview(users *Users, listings *Listings) *AdminOverview {
	return &AdminOverview{users: users, listings: listings}
}

func (s *AdminOverview) Overview(_ context.Context, since, now time.Time) (domain.AdminOverview, error) {
	days, _ := domain.OverviewDays(now)
	series := make(map[string]*domain.OverviewDay, len(days))
	o := domain.AdminOverview{Activity30Days: make([]domain.OverviewDay, len(days)), Listings: domain.OverviewListings{ByStatus: domain.NewOverviewByStatus()}}
	for i, d := range days {
		o.Activity30Days[i].Date = d
		series[d] = &o.Activity30Days[i]
	}
	day := func(t time.Time) string { return t.In(domain.Brasilia).Format("2006-01-02") }
	s.users.mu.Lock()
	for _, u := range s.users.byID {
		o.Users.Total++
		if u.EmailConfirmedAt != nil {
			o.Users.Confirmed++
		}
		if u.SuspendedAt != nil {
			o.Users.Suspended++
		} else if u.EmailConfirmedAt == nil {
			o.Pending.UnconfirmedAccounts++
		}
		if d, ok := series[day(u.CreatedAt)]; ok {
			d.NewUsers++
		}
		if !u.CreatedAt.Before(since) {
			o.Last7Days.NewUsers++
		}
	}
	s.users.mu.Unlock()

	s.listings.mu.Lock()
	hoods := map[uuid.UUID]bool{}
	perHood := map[uuid.UUID]int{}
	for _, l := range s.listings.byID {
		o.Listings.ByStatus[l.Status]++
		o.Listings.Total++
		if d, ok := series[day(l.CreatedAt)]; ok {
			d.NewListings++
		}
		if !l.CreatedAt.Before(since) {
			o.Last7Days.NewListings++
		}
		if l.Status == domain.ListingActive && l.NeighborhoodID != nil {
			hoods[*l.NeighborhoodID] = true
			perHood[*l.NeighborhoodID]++
		}
	}
	o.Reports.Open = s.listings.countOpenReports()
	o.Pending.OpenReports = o.Reports.Open
	withReport := map[uuid.UUID]bool{}
	for _, r := range s.listings.reports {
		if r.Status == domain.ReportOpen && r.ListingID != nil {
			withReport[*r.ListingID] = true
		}
	}
	o.Pending.ListingsWithOpenReports = len(withReport)
	s.listings.mu.Unlock()
	var all []domain.OverviewRanked
	for id, n := range perHood {
		r := domain.OverviewRanked{ID: id, Kind: domain.NeighborhoodBairro, ActiveListings: n}
		if s.users.hoods != nil {
			if h, ok := s.users.hoods.byID(id); ok {
				r.Name, r.City, r.State, r.Kind = h.Name, h.City, h.State, h.Kind
			}
		}
		all = append(all, r)
	}
	o.TopNeighborhoods = domain.RankNeighborhoods(all, o.Listings.ByStatus[domain.ListingActive])
	o.NeighborhoodsWithActiveListings = len(hoods)
	return o, nil
}
