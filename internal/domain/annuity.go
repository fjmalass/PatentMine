package domain

import (
	"fmt"
	"strings"
	"time"
)

// AnnuityAuthority is the office that collects a renewal/annuity.
type AnnuityAuthority string

const (
	AuthorityEPO AnnuityAuthority = "epo"
	AuthorityDE  AnnuityAuthority = "de"
	AuthorityFR  AnnuityAuthority = "fr"
	AuthorityGB  AnnuityAuthority = "gb"
)

// MaxAnnuityYear is the last patent year we generate (EPC 20-year term).
const MaxAnnuityYear = 20

// AnnuityJurisdiction is one implemented annuity calendar. Dates only — fee
// amounts change and are intentionally not encoded; FeeURL points at the live
// official schedule.
type AnnuityJurisdiction struct {
	Authority     AnnuityAuthority
	Country       CountryCode
	Label         string
	FirstYear     int // first payable patent year (1-indexed from filing).
	WindowMonths  int // months before due that payment opens.
	GraceMonths   int // months after due that payment is still accepted (surcharge).
	RequiresGrant bool
	FeeURL        string
}

var annuityJurisdictions = []AnnuityJurisdiction{
	{Authority: AuthorityEPO, Country: CountryEP, Label: "EPO", FirstYear: 3, WindowMonths: 3, GraceMonths: 6, FeeURL: "https://www.epo.org/en/applying/fees"},
	{Authority: AuthorityDE, Country: CountryDE, Label: "DPMA (Germany)", FirstYear: 3, WindowMonths: 12, GraceMonths: 6, FeeURL: "https://www.dpma.de/english/services/fees/patents/index.html"},
	{Authority: AuthorityFR, Country: CountryFR, Label: "INPI (France)", FirstYear: 2, WindowMonths: 12, GraceMonths: 6, FeeURL: "https://www.inpi.fr/"},
	{Authority: AuthorityGB, Country: CountryGB, Label: "UKIPO", FirstYear: 5, WindowMonths: 3, GraceMonths: 6, RequiresGrant: true, FeeURL: "https://www.gov.uk/renew-patent"},
}

var annuityByCountry = func() map[CountryCode]AnnuityJurisdiction {
	out := make(map[CountryCode]AnnuityJurisdiction, len(annuityJurisdictions))
	for _, j := range annuityJurisdictions {
		out[j.Country] = j
	}
	return out
}()

// AnnuityJurisdictionFor returns the implemented calendar for a country code
// (EP, DE, FR, GB/UK). False when the country is not yet implemented.
func AnnuityJurisdictionFor(country CountryCode) (AnnuityJurisdiction, bool) {
	j, ok := annuityByCountry[ParseCountryCode(string(country))]
	return j, ok
}

// ImplementedAnnuityCountries is the FR/DE/GB (+ EPO) set we generate
// schedules for. Other EPC states can be added to the registry later.
func ImplementedAnnuityCountries() []CountryCode {
	out := make([]CountryCode, len(annuityJurisdictions))
	for i, j := range annuityJurisdictions {
		out[i] = j.Country
	}
	return out
}

// PayableNationalCountry reports whether country has an implemented national
// (non-EPO) annuity calendar — DE/FR/GB today.
func PayableNationalCountry(country CountryCode) bool {
	j, ok := AnnuityJurisdictionFor(country)
	return ok && j.Authority != AuthorityEPO
}

// AnnuityOptsFrom copies the dates a schedule needs off a patent record.
func AnnuityOptsFrom(p Patent, country CountryCode, epValidation bool) AnnuityOpts {
	return AnnuityOpts{
		PatentNumber: p.Number.String(),
		FilingDate:   p.ApplicationDate,
		GrantDate:    p.GrantDate,
		Expiration:   p.ExpirationDate,
		Country:      ParseCountryCode(string(country)),
		EPValidation: epValidation,
	}
}

// AnnuityDeadlineID is the stable id for one (patent, authority, year) row so
// re-track upserts instead of duplicating, and paid rows survive a refresh.
func AnnuityDeadlineID(patentNumber, authority string, year int) string {
	return fmt.Sprintf("annuity:%s:%s:%d", patentNumber, strings.ToLower(strings.TrimSpace(authority)), year)
}

// PatentYear reports the 1-indexed patent year of `at` relative to filingDate.
// Year 1 starts on the filing date; year N starts on the (N-1)th anniversary.
// Returns 0 when either date is zero or at is before filing.
func PatentYear(filingDate, at time.Time) int {
	if filingDate.IsZero() || at.IsZero() {
		return 0
	}
	filingDate = filingDate.UTC().Truncate(24 * time.Hour)
	at = at.UTC().Truncate(24 * time.Hour)
	if at.Before(filingDate) {
		return 0
	}
	years := at.Year() - filingDate.Year()
	anniversary := filingDate.AddDate(years, 0, 0)
	if at.Before(anniversary) {
		years--
	}
	return years + 1
}

// MonthEndDue is the last day of the month containing the (year-1)th
// anniversary of filing — the EPO / DE / FR / GB due-date rule.
func MonthEndDue(filingDate time.Time, year int) time.Time {
	if filingDate.IsZero() || year < 1 {
		return time.Time{}
	}
	anniversary := filingDate.UTC().Truncate(24*time.Hour).AddDate(year-1, 0, 0)
	return time.Date(anniversary.Year(), anniversary.Month()+1, 0, 0, 0, 0, 0, time.UTC)
}

// AnnuityOpts selects which annuity calendar to generate.
type AnnuityOpts struct {
	PatentNumber string
	FilingDate   time.Time
	GrantDate    time.Time // zero if still pending
	Expiration   time.Time // optional cap; defaults to year 20
	Country      CountryCode
	// EPValidation is true when this is a post-grant national validation of an
	// EP patent (EPO already collected years up to the grant year). Standalone
	// national patents leave this false.
	EPValidation bool
}

// AnnuityDeadlines derives pending annuity deadlines for one jurisdiction.
// Returns nil when the country is unknown, required dates are missing, or no
// years remain. Dates only — dollar/euro amounts are not encoded.
func AnnuityDeadlines(opts AnnuityOpts) []Deadline {
	j, ok := AnnuityJurisdictionFor(opts.Country)
	if !ok || opts.FilingDate.IsZero() || strings.TrimSpace(opts.PatentNumber) == "" {
		return nil
	}
	first, last := annuityYearRange(j, opts)
	if first == 0 || last < first {
		return nil
	}
	now := time.Now().UTC()
	out := make([]Deadline, 0, last-first+1)
	for year := first; year <= last; year++ {
		due := MonthEndDue(opts.FilingDate, year)
		if due.IsZero() {
			continue
		}
		out = append(out, Deadline{
			ID:           AnnuityDeadlineID(opts.PatentNumber, string(j.Authority), year),
			Kind:         DeadlineAnnuity,
			PatentNumber: opts.PatentNumber,
			Country:      j.Country,
			Authority:    string(j.Authority),
			AnnuityYear:  year,
			Title:        fmt.Sprintf("%s %s annuity year %d", opts.PatentNumber, j.Country, year),
			WindowOpens:  due.AddDate(0, -j.WindowMonths, 0),
			DueDate:      due,
			GraceEnds:    due.AddDate(0, j.GraceMonths, 0),
			Status:       DeadlinePending,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}
	return out
}

func annuityYearRange(j AnnuityJurisdiction, opts AnnuityOpts) (first, last int) {
	last = MaxAnnuityYear
	if !opts.Expiration.IsZero() {
		if y := PatentYear(opts.FilingDate, opts.Expiration.AddDate(0, 0, -1)); y > 0 && y < last {
			last = y
		}
	}

	switch {
	case j.Authority == AuthorityEPO:
		first = j.FirstYear
		if !opts.GrantDate.IsZero() {
			// Art. 86 / 141 EPC: no EPO renewal for the year in which grant is
			// published. National offices take the following years.
			grantYear := PatentYear(opts.FilingDate, opts.GrantDate)
			if grantYear > 0 {
				last = min(last, grantYear-1)
			}
		}
	case opts.EPValidation:
		if opts.GrantDate.IsZero() {
			return 0, 0
		}
		grantYear := PatentYear(opts.FilingDate, opts.GrantDate)
		first = j.FirstYear
		if grantYear > 0 && grantYear+1 > first {
			first = grantYear + 1
		}
	default:
		if j.RequiresGrant && opts.GrantDate.IsZero() {
			return 0, 0
		}
		first = j.FirstYear
	}
	if first < 1 {
		return 0, 0
	}
	return first, last
}
