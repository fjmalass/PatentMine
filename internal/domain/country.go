package domain

import "strings"

// CountryCode is an ISO-2 office/country code. Use the constants below in
// code; parse free text (EPO XML, :set, DB) at the boundary with ParseCountryCode.
type CountryCode string

const (
	CountryUnspecified CountryCode = ""
	CountryUS          CountryCode = "US"
	CountryEP          CountryCode = "EP"
	CountryDE          CountryCode = "DE"
	CountryFR          CountryCode = "FR"
	CountryGB          CountryCode = "GB"
	CountryWO          CountryCode = "WO"
)

// ParseCountryCode uppercases an ISO-2 code and maps UK → GB.
func ParseCountryCode(s string) CountryCode {
	c := CountryCode(strings.ToUpper(strings.TrimSpace(s)))
	if c == "UK" {
		return CountryGB
	}
	return c
}

func (c CountryCode) String() string { return string(c) }

func (c CountryCode) IsZero() bool { return c == CountryUnspecified }

// IsISO2 reports whether c looks like an ISO-2 / WIPO office code.
// JoinCountryCodes is for error messages: "EP, DE, FR, GB".
func JoinCountryCodes(cs []CountryCode) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = c.String()
	}
	return strings.Join(parts, ", ")
}

func (c CountryCode) IsISO2() bool {
	if len(c) != 2 {
		return false
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
