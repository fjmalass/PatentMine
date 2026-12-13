package domain

import (
	"fmt"
	"strings"
	"time"
)

// RenewalValidationStatus is the country-phase status used for EP post-grant
// national validations. A designated state is only potential until a legal-status
// or national-register event confirms validation.
type RenewalValidationStatus string

const (
	RenewalValidationPotential RenewalValidationStatus = "potential"
	RenewalValidationValidated RenewalValidationStatus = "validated"
	RenewalValidationLapsed    RenewalValidationStatus = "lapsed"
	RenewalValidationUnknown   RenewalValidationStatus = "unknown"
)

func (s RenewalValidationStatus) Valid() bool {
	switch s {
	case RenewalValidationPotential, RenewalValidationValidated, RenewalValidationLapsed, RenewalValidationUnknown:
		return true
	default:
		return false
	}
}

func ParseRenewalValidationStatus(s string) (RenewalValidationStatus, error) {
	v := RenewalValidationStatus(strings.ToLower(strings.TrimSpace(s)))
	if !v.Valid() {
		return "", fmt.Errorf("domain: unknown validation status %q", s)
	}
	return v, nil
}

// RenewalCertainty describes how strongly a renewal/validation fact is known.
type RenewalCertainty string

const (
	RenewalCertaintyExact     RenewalCertainty = "exact"
	RenewalCertaintyDerived   RenewalCertainty = "derived"
	RenewalCertaintyEstimated RenewalCertainty = "estimated"
	RenewalCertaintyInferred  RenewalCertainty = "inferred"
)

func (c RenewalCertainty) Valid() bool {
	switch c {
	case RenewalCertaintyExact, RenewalCertaintyDerived, RenewalCertaintyEstimated, RenewalCertaintyInferred:
		return true
	default:
		return false
	}
}

// PatentValidation is one country-phase row for a patent, primarily used for EP
// post-grant national validations and country-specific annuity predictions.
type PatentValidation struct {
	PatentNumber  PatentNumber            `json:"patent_number"`
	Country       CountryCode             `json:"country"`
	Status        RenewalValidationStatus `json:"status"`
	Source        string                  `json:"source,omitempty"`
	Certainty     RenewalCertainty        `json:"certainty,omitempty"`
	EventCode     string                  `json:"event_code,omitempty"`
	EventDate     time.Time               `json:"event_date,omitempty"`
	LastCheckedAt time.Time               `json:"last_checked_at,omitempty"`
	Notes         string                  `json:"notes,omitempty"`
}

// Label is the compact catalog/detail form: DE=validated/annuity.
func (v PatentValidation) Label() string {
	s := v.Country.String() + "=" + string(v.Status)
	if v.Status == RenewalValidationValidated && PayableNationalCountry(v.Country) {
		s += "/annuity"
	}
	return s
}

// FormatValidations joins country-phase rows for a status line or detail field.
func FormatValidations(rows []PatentValidation) string {
	if len(rows) == 0 {
		return ""
	}
	parts := make([]string, 0, len(rows))
	for _, v := range rows {
		parts = append(parts, v.Label())
	}
	return strings.Join(parts, ", ")
}

// AnnuityHint is the overlay column: annuity / not payable / status only.
func (v PatentValidation) AnnuityHint() string {
	if PayableNationalCountry(v.Country) {
		if v.Status == RenewalValidationValidated {
			return "annuity"
		}
		return "not payable"
	}
	if _, ok := AnnuityJurisdictionFor(v.Country); ok || v.Country.IsZero() || v.Country == CountryEP {
		return "—"
	}
	return "status only"
}

// RenewalLegalEvent preserves a raw legal-status event from an authority such as
// EPO OPS/INPADOC. PatentValidation rows are derived from these auditable facts.
type RenewalLegalEvent struct {
	PatentNumber PatentNumber `json:"patent_number"`
	Authority    string       `json:"authority"`
	Country      CountryCode  `json:"country,omitempty"`
	Code         string       `json:"code,omitempty"`
	Description  string       `json:"description,omitempty"`
	EventDate    time.Time    `json:"event_date,omitempty"`
	RawXML       string       `json:"raw_xml,omitempty"`
	FetchedAt    time.Time    `json:"fetched_at"`
}
