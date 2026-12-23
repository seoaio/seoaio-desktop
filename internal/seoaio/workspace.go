package seoaio

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"seoaio/desktop/internal/adopt"
	"seoaio/desktop/internal/fault"
	"seoaio/desktop/internal/secret"
	"seoaio/desktop/internal/store"
)

// lastSite remembers the website chosen in a workspace, for the next sign-in.
const lastSite = "seoaio.site."

// Overview reads the workspace, its websites and credits from SEOAIO, and chooses the website
// to work on when there is no choice to make. When SEOAIO cannot be reached, it shows the
// websites of the last visit and no credits. It changes nothing on SEOAIO.
func (s *Service) Overview(ctx context.Context, language string) (Overview, error) {
	a, server, key, err := s.current(ctx, language)
	if err != nil {
		return Overview{}, err
	}
	a.SignedIn = true
	out := Overview{Account: a}
	info, err := s.API.Key(ctx, server, key)
	var sites []Site
	if err == nil {
		sites, err = s.API.Sites(ctx, server, key, a.WorkspaceID)
	}
	email := ""
	if err == nil {
		email, err = s.person(ctx, server, key)
	}
	switch {
	case fault.CodeOf(err) == "seoaio.signed_out":
		return Overview{}, s.signedOut(ctx, err)
	case err != nil:
		if ctx.Err() != nil {
			return Overview{}, ctx.Err()
		}
		out.Problem = fault.CodeOf(err)
		if out.Problem == "" {
			out.Problem = "seoaio.unreachable"
		}
		if sites, err = s.Sites(ctx); err != nil {
			return Overview{}, err
		}
		if out.Plan, err = s.Plan(ctx); err != nil {
			return Overview{}, err
		}
	default:
		out.Credits, out.Plan = &info.Credits, info.Plan
		if info.WorkspaceName != "" {
			out.Account.WorkspaceName = info.WorkspaceName
		}
		if err := s.keep(ctx, out.Account.WorkspaceName, info.Plan, email, sites); err != nil {
			return Overview{}, err
		}
	}
	out.Sites = sites
	if out.Site, err = s.settle(ctx, a, sites); err != nil {
		return Overview{}, err
	}
	out.Earlier, err = s.Earlier.Count(ctx)
	return out, err
}

// person asks SEOAIO who signed the app in. An older SEOAIO does not say, and then the email
// of the last visit stays; only a key SEOAIO no longer knows stops the visit.
func (s *Service) person(ctx context.Context, server Server, key secret.Text) (string, error) {
	email, err := s.API.Person(ctx, server, key)
	switch {
	case err == nil:
		return email, nil
	case fault.CodeOf(err) == "seoaio.signed_out" || ctx.Err() != nil:
		return "", err
	}
	return s.Email(ctx)
}

// Email is the email of the person who let the app sign in, as SEOAIO said last; empty when it
// never said or nobody is signed in.
func (s *Service) Email(ctx context.Context) (string, error) {
	var email string
	err := s.DB.QueryRowContext(ctx, "SELECT email FROM seoaio_account WHERE id = 1").Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read email: %w", err)
	}
	return email, nil
}

// keep stores the websites, the plan and the email as SEOAIO gave them, for working offline.
func (s *Service) keep(ctx context.Context, workspaceName string, plan Plan, email string, sites []Site) error {
	return store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM seoaio_site"); err != nil {
			return fmt.Errorf("keep websites: %w", err)
		}
		for i, site := range sites {
			_, err := tx.ExecContext(ctx, "INSERT INTO seoaio_site (id, name, domain, url, position) VALUES (?, ?, ?, ?, ?)",
				site.ID, site.Name, site.Domain, site.URL, i)
			if err != nil {
				return fmt.Errorf("keep websites: %w", err)
			}
		}
		_, err := tx.ExecContext(ctx, "UPDATE seoaio_account SET workspace_name = ?, plan_code = ?, plan_name = ?, plan_paid = ?, email = ? WHERE id = 1",
			workspaceName, plan.Code, plan.Name, plan.Paid, email)
		if err != nil {
			return fmt.Errorf("keep workspace: %w", err)
		}
		return nil
	})
}

// settle keeps the chosen website while it is still in the workspace. Otherwise it takes the one
// chosen last time in this workspace, or the only one there is.
func (s *Service) settle(ctx context.Context, a Account, sites []Site) (*Site, error) {
	var chosen, last string
	if err := s.DB.QueryRowContext(ctx, "SELECT site_id FROM seoaio_account WHERE id = 1").Scan(&chosen); err != nil {
		return nil, fmt.Errorf("read website: %w", err)
	}
	err := s.DB.QueryRowContext(ctx, "SELECT value FROM setting WHERE key = ?", lastSite+a.WorkspaceID).Scan(&last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("read website: %w", err)
	}
	for _, id := range []string{chosen, last} {
		if i := slices.IndexFunc(sites, func(site Site) bool { return site.ID == id }); id != "" && i >= 0 {
			return &sites[i], s.choose(ctx, a.WorkspaceID, id)
		}
	}
	if len(sites) == 1 {
		return &sites[0], s.choose(ctx, a.WorkspaceID, sites[0].ID)
	}
	return nil, s.choose(ctx, a.WorkspaceID, "")
}

func (s *Service) choose(ctx context.Context, workspaceID, siteID string) error {
	return store.WithinTx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE seoaio_account SET site_id = ? WHERE id = 1", siteID); err != nil {
			return fmt.Errorf("choose website: %w", err)
		}
		if siteID == "" {
			return nil
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, lastSite+workspaceID, siteID)
		if err != nil {
			return fmt.Errorf("choose website: %w", err)
		}
		return nil
	})
}

// ChooseSite makes the app work for another website of the workspace. It reads only this
// computer: the websites of the last overview.
func (s *Service) ChooseSite(ctx context.Context, siteID string) (Site, error) {
	a, err := s.stored(ctx)
	if errors.Is(err, sql.ErrNoRows) || err == nil && a.WorkspaceID == "" {
		return Site{}, fault.New("seoaio.not_signed_in")
	}
	if err != nil {
		return Site{}, err
	}
	sites, err := s.Sites(ctx)
	if err != nil {
		return Site{}, err
	}
	i := slices.IndexFunc(sites, func(site Site) bool { return site.ID == siteID })
	if i < 0 {
		return Site{}, fault.New("seoaio.unknown_site")
	}
	return sites[i], s.choose(ctx, a.WorkspaceID, siteID)
}

// Plan is the plan of the workspace as SEOAIO said at the last visit. It reads only this
// computer.
func (s *Service) Plan(ctx context.Context) (Plan, error) {
	var p Plan
	err := s.DB.QueryRowContext(ctx, "SELECT plan_code, plan_name, plan_paid FROM seoaio_account WHERE id = 1").Scan(&p.Code, &p.Name, &p.Paid)
	if errors.Is(err, sql.ErrNoRows) {
		return Plan{}, nil
	}
	if err != nil {
		return Plan{}, fmt.Errorf("read plan: %w", err)
	}
	return p, nil
}

// Paid tells whether the workspace was on a paid plan at the last visit to SEOAIO. Reload the
// overview to ask again.
func (s *Service) Paid(ctx context.Context) (bool, error) {
	p, err := s.Plan(ctx)
	return p.Paid, err
}

// Sites are the websites of the workspace as SEOAIO listed them last.
func (s *Service) Sites(ctx context.Context) ([]Site, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id, name, domain, url FROM seoaio_site ORDER BY position, id")
	if err != nil {
		return nil, fmt.Errorf("list websites: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Site{}
	for rows.Next() {
		var site Site
		if err := rows.Scan(&site.ID, &site.Name, &site.Domain, &site.URL); err != nil {
			return nil, fmt.Errorf("list websites: %w", err)
		}
		out = append(out, site)
	}
	return out, rows.Err()
}

// Site is the website the app works for. Posts, conversations, links and the progress in
// directories belong to it. It reads only this computer.
func (s *Service) Site(ctx context.Context) (Site, error) {
	var site Site
	var workspace string
	err := s.DB.QueryRowContext(ctx, `
		SELECT a.workspace_id, COALESCE(w.id, ''), COALESCE(w.name, ''), COALESCE(w.domain, ''), COALESCE(w.url, '')
		FROM seoaio_account a LEFT JOIN seoaio_site w ON w.id = a.site_id WHERE a.id = 1`).
		Scan(&workspace, &site.ID, &site.Name, &site.Domain, &site.URL)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && workspace == "":
		return Site{}, fault.New("seoaio.not_signed_in")
	case err != nil:
		return Site{}, fmt.Errorf("read website: %w", err)
	case site.ID == "":
		return Site{}, fault.New("seoaio.no_site")
	}
	return site, nil
}

// Adopt gives what was kept before signing in was required to the website the app works for,
// or to the website of the workspace that a link or an own website belongs to. It returns how
// much it moved.
func (s *Service) Adopt(ctx context.Context) (adopt.Counts, error) {
	site, err := s.Site(ctx)
	if err != nil {
		return adopt.Counts{}, err
	}
	sites, err := s.Sites(ctx)
	if err != nil {
		return adopt.Counts{}, err
	}
	all := make([]adopt.Site, 0, len(sites))
	for _, w := range sites {
		all = append(all, adopt.Site{ID: w.ID, Domain: w.Domain})
	}
	return s.Earlier.Move(ctx, site.ID, all)
}
