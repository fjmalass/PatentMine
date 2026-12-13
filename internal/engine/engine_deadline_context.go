package engine

import (
	"context"
	"time"

	"patentmine/internal/domain"
	"patentmine/internal/uspto"
)

// hydrateDeadlineContexts attaches due-date origin, expiration, and CIP/DIV
// parentage on the server. The TUI/CLI only render Context.Explanation / JSON.
func (e *Engine) hydrateDeadlineContexts(ctx context.Context, deadlines []domain.Deadline) {
	cache := make(map[string]*patentTermFacts, 8)
	for i := range deadlines {
		if deadlines[i].Context != nil && deadlines[i].PatentNumber == "" {
			continue
		}
		deadlines[i].Context = e.deadlineContext(ctx, deadlines[i], cache)
	}
}

type patentTermFacts struct {
	patent domain.Patent
	app    *domain.USPTOApplication
	path   []domain.ParentageLink
}

func (e *Engine) deadlineContext(ctx context.Context, d domain.Deadline, cache map[string]*patentTermFacts) *domain.DeadlineContext {
	c := &domain.DeadlineContext{}
	switch d.Kind {
	case domain.DeadlineMaintenanceFee:
		c.DueBasis = domain.DateBasisGrant
	case domain.DeadlineAnnuity:
		c.DueBasis = domain.DateBasisFiling
	case domain.DeadlineOAResponse:
		c.DueBasis = domain.DateBasisMail
		if d.Context != nil {
			c.DueBasisDate = d.Context.DueBasisDate
		}
	default:
		c.DueBasis = domain.DateBasisFiling
	}
	c.DueBasisLabel = c.DueBasis.Label()

	facts := e.termFacts(ctx, d.PatentNumber, cache)
	if facts != nil {
		switch c.DueBasis {
		case domain.DateBasisGrant:
			c.DueBasisDate = facts.patent.GrantDate
		case domain.DateBasisFiling:
			c.DueBasisDate = facts.patent.ApplicationDate
		}
		c.ExpirationDate = facts.patent.ExpirationDate
		c.ExpirationSource = facts.patent.ExpirationSource
		if facts.app != nil {
			if exp := parseUSPTODateHelper(facts.app.ComputedExpirationDate); !exp.IsZero() {
				c.ExpirationDate = exp
				c.ExpirationSource = "uspto_computed"
			}
			if term := parseUSPTODateHelper(facts.app.EarliestTermFilingDate); !term.IsZero() {
				c.TermBasisDate = term
				own := facts.patent.ApplicationDate.UTC().Truncate(24 * time.Hour)
				if !own.IsZero() && term.Equal(own) {
					c.TermBasis = domain.DateBasisFiling
				} else {
					c.TermBasis = domain.DateBasisEarliestTerm
				}
			}
		}
		if len(facts.path) > 0 {
			c.ParentageChain = facts.path
			c.Parentage = domain.ParentagePath(facts.path)
			last := facts.path[len(facts.path)-1]
			c.OriginApplication = last.Application
			c.OriginPatent = last.Patent
		} else if facts.app != nil {
			c.Parentage = "original"
			c.OriginApplication = facts.app.ApplicationNumber
			if c.TermBasis == "" && !facts.patent.ApplicationDate.IsZero() {
				c.TermBasis = domain.DateBasisFiling
				c.TermBasisDate = facts.patent.ApplicationDate
			}
		}
	}
	c.Explanation = c.Explain(d.DueDate, d.AnnuityYear)
	return c
}

func (e *Engine) termFacts(ctx context.Context, patentNumber string, cache map[string]*patentTermFacts) *patentTermFacts {
	if patentNumber == "" {
		return nil
	}
	if f, ok := cache[patentNumber]; ok {
		return f
	}
	n, err := domain.ParsePatentNumber(patentNumber)
	if err != nil {
		return nil
	}
	if rec, err := e.repo.RecordOf(ctx, n); err == nil {
		n = rec
	}
	p, err := e.repo.Patent(ctx, n)
	if err != nil {
		return nil
	}
	f := &patentTermFacts{patent: p}
	if app, err := e.repo.USPTOApplication(ctx, n); err == nil {
		f.app = &app
		if app.ApplicationNumber != "" && !p.ApplicationDate.IsZero() {
			if _, stats, werr := uspto.ComputeEarliestTermFilingDate(ctx, e.repo, app.ApplicationNumber, p.ApplicationDate, nil); werr == nil {
				f.path = stats.Path
			}
		}
	}
	cache[patentNumber] = f
	return f
}
