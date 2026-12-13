package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"patentmine/internal/domain"
	"patentmine/internal/store"
)

func (e *Engine) resolveNumber(ctx context.Context, raw string) (domain.PatentNumber, error) {
	n, err := domain.ParsePatentNumber(raw)
	if err != nil {
		return n, err
	}
	if rec, err := e.repo.RecordOf(ctx, n); err == nil {
		return rec, nil
	}
	return n, nil
}

// PatentValidations returns EP/national country-phase validation rows for one patent.
func (e *Engine) PatentValidations(ctx context.Context, patentNumber string) ([]domain.PatentValidation, error) {
	n, err := e.resolveNumber(ctx, patentNumber)
	if err != nil {
		return nil, fmt.Errorf("engine: list patent validations: %w", err)
	}
	return e.repo.PatentValidations(ctx, n)
}

// SetPatentValidation records a manually reviewed country-phase status. This is
// the safe fallback when EPO only exposes designated states or a national register
// must be checked by a human/agent.
func (e *Engine) SetPatentValidation(ctx context.Context, patentNumber, country string, status domain.RenewalValidationStatus) error {
	n, err := e.resolveNumber(ctx, patentNumber)
	if err != nil {
		return fmt.Errorf("engine: set patent validation: %w", err)
	}
	if !status.Valid() {
		return fmt.Errorf("engine: invalid validation status %q", status)
	}
	cc := domain.ParseCountryCode(country)
	if cc.IsZero() {
		return fmt.Errorf("engine: validation country required")
	}
	now := time.Now().UTC()
	if err := e.repo.SavePatentValidations(ctx, []domain.PatentValidation{{
		PatentNumber:  n,
		Country:       cc,
		Status:        status,
		Source:        "manual",
		Certainty:     domain.RenewalCertaintyExact,
		LastCheckedAt: now,
		Notes:         "manual country-phase review",
	}}); err != nil {
		return err
	}
	if err := e.syncAnnuitiesIfTracked(ctx, n); err != nil {
		return err
	}
	e.announceChange()
	return nil
}

// FetchEPOPatentValidations pulls EPO OPS legal-status events for an EP patent,
// stores the raw events, and upserts derived country-phase validations.
func (e *Engine) FetchEPOPatentValidations(ctx context.Context, patentNumber string) ([]domain.PatentValidation, []domain.RenewalLegalEvent, error) {
	if e.epoValidations == nil {
		return nil, nil, fmt.Errorf("engine: EPO validation fetcher is not configured")
	}
	n, err := e.resolveNumber(ctx, patentNumber)
	if err != nil {
		return nil, nil, fmt.Errorf("engine: fetch EPO validations: %w", err)
	}
	validations, events, err := e.epoValidations(ctx, n)
	if err != nil {
		return nil, nil, err
	}
	if err := e.repo.SaveRenewalLegalEvents(ctx, events); err != nil {
		return nil, nil, err
	}
	if err := e.repo.SavePatentValidations(ctx, validations); err != nil {
		return nil, nil, err
	}
	if err := e.syncAnnuitiesIfTracked(ctx, n); err != nil {
		return nil, nil, err
	}
	e.announceChange()
	return validations, events, nil
}

func (e *Engine) syncAnnuitiesIfTracked(ctx context.Context, n domain.PatentNumber) error {
	ren, err := e.repo.PatentRenewal(ctx, n)
	if err != nil || !ren.IsTracked {
		return nil
	}
	if _, ok := domain.AnnuityJurisdictionFor(domain.ParseCountryCode(n.Country)); !ok {
		return nil
	}
	patent, err := e.repo.Patent(ctx, n)
	if err != nil {
		return err
	}
	_, err = e.syncAnnuities(ctx, patent, false)
	return err
}

// syncAnnuities rebuilds payable annuity rows. EP pending → EPO calendar;
// EP granted → leftover EPO years plus validated DE/FR/GB; standalone
// DE/FR/GB → that office's calendar.
func (e *Engine) syncAnnuities(ctx context.Context, patent domain.Patent, requireSomething bool) ([]domain.Deadline, error) {
	if patent.ApplicationDate.IsZero() {
		return nil, errors.New("engine: patent has no application/filing date; cannot derive annuities")
	}
	country := domain.ParseCountryCode(patent.Number.Country)
	var next []domain.Deadline
	replaceCountry := country
	switch country {
	case domain.CountryEP:
		replaceCountry = domain.CountryUnspecified
		next = append(next, domain.AnnuityDeadlines(domain.AnnuityOptsFrom(patent, domain.CountryEP, false))...)
		if !patent.GrantDate.IsZero() {
			validations, err := e.repo.PatentValidations(ctx, patent.Number)
			if err != nil {
				return nil, err
			}
			for _, v := range validations {
				if v.Status != domain.RenewalValidationValidated || !domain.PayableNationalCountry(v.Country) {
					continue
				}
				next = append(next, domain.AnnuityDeadlines(domain.AnnuityOptsFrom(patent, v.Country, true))...)
			}
		}
		if requireSomething && len(next) == 0 && patent.GrantDate.IsZero() {
			return nil, errors.New("engine: no EPO annuity years remain")
		}
	default:
		j, ok := domain.AnnuityJurisdictionFor(country)
		if !ok {
			return nil, fmt.Errorf("engine: no annuity schedule for country %s (implemented: US, %s)",
				country, domain.JoinCountryCodes(domain.ImplementedAnnuityCountries()))
		}
		if j.RequiresGrant && patent.GrantDate.IsZero() {
			return nil, fmt.Errorf("engine: %s renewals require a grant date", j.Label)
		}
		next = domain.AnnuityDeadlines(domain.AnnuityOptsFrom(patent, country, false))
		if requireSomething && len(next) == 0 {
			return nil, fmt.Errorf("engine: no %s annuity years remain", country)
		}
	}
	if err := e.replaceAnnuityDeadlines(ctx, patent.Number.String(), replaceCountry, next); err != nil {
		return nil, err
	}
	return next, nil
}

// replaceAnnuityDeadlines upserts next, preserves done/dismissed rows with the
// same id, and deletes leftover pending annuity rows (optionally one country).
func (e *Engine) replaceAnnuityDeadlines(ctx context.Context, patentNumber string, country domain.CountryCode, next []domain.Deadline) error {
	existing, err := e.repo.ListDeadlinesForPatent(ctx, patentNumber)
	if err != nil {
		return err
	}
	keepPaid := make(map[string]struct{})
	for _, d := range existing {
		if d.Kind != domain.DeadlineAnnuity {
			continue
		}
		if !country.IsZero() && d.Country != country {
			continue
		}
		if d.Status == domain.DeadlineDone || d.Status == domain.DeadlineDismissed {
			keepPaid[d.ID] = struct{}{}
		}
	}
	if err := e.repo.DeletePendingAnnuityDeadlines(ctx, patentNumber, country.String()); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i := range next {
		if _, paid := keepPaid[next[i].ID]; paid {
			continue
		}
		if next[i].CreatedAt.IsZero() {
			next[i].CreatedAt = now
		}
		next[i].UpdatedAt = now
		if err := e.repo.SaveDeadline(ctx, next[i]); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) upsertRenewal(ctx context.Context, n domain.PatentNumber, tracked bool, entitySize string) error {
	now := time.Now().UTC()
	ren, err := e.repo.PatentRenewal(ctx, n)
	switch {
	case err == nil:
		if entitySize != "" {
			ren.EntitySize = entitySize
		}
	case errors.Is(err, store.ErrNotFound):
		if entitySize == "" {
			entitySize = "large"
		}
		ren = domain.PatentRenewal{PatentNumber: n, EntitySize: entitySize, CreatedAt: now}
	default:
		return err
	}
	ren.IsTracked = tracked
	ren.UpdatedAt = now
	return e.repo.SavePatentRenewal(ctx, ren)
}
