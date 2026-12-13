package domain

import (
	"testing"
	"time"
)

func TestPatentYear(t *testing.T) {
	filing := time.Date(2020, 6, 15, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		at   time.Time
		want int
	}{
		{filing, 1},
		{time.Date(2021, 6, 14, 0, 0, 0, 0, time.UTC), 1},
		{time.Date(2021, 6, 15, 0, 0, 0, 0, time.UTC), 2},
		{time.Date(2025, 3, 10, 0, 0, 0, 0, time.UTC), 5},
		{time.Date(2025, 6, 15, 0, 0, 0, 0, time.UTC), 6},
	}
	for _, tc := range cases {
		if got := PatentYear(filing, tc.at); got != tc.want {
			t.Errorf("PatentYear(%s) = %d, want %d", tc.at.Format(DateLayout), got, tc.want)
		}
	}
	if got := PatentYear(time.Time{}, filing); got != 0 {
		t.Errorf("zero filing: got %d", got)
	}
}

func TestMonthEndDue(t *testing.T) {
	filing := time.Date(2020, 6, 15, 0, 0, 0, 0, time.UTC)
	// Year 3 is due at the end of the month of the 2nd anniversary.
	got := MonthEndDue(filing, 3)
	want := time.Date(2022, 6, 30, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("year 3 due = %v, want %v", got, want)
	}
	jan := time.Date(2020, 1, 31, 0, 0, 0, 0, time.UTC)
	if got := MonthEndDue(jan, 2); !got.Equal(time.Date(2021, 1, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("jan 31 anniversary due = %v", got)
	}
}

func TestAnnuityDeadlinesEPOPending(t *testing.T) {
	filing := time.Date(2020, 6, 15, 0, 0, 0, 0, time.UTC)
	ds := AnnuityDeadlines(AnnuityOpts{
		PatentNumber: "EP1234567A1",
		FilingDate:   filing,
		Country:      CountryEP,
	})
	if len(ds) != 18 { // years 3..20
		t.Fatalf("pending EPO years = %d, want 18", len(ds))
	}
	if ds[0].AnnuityYear != 3 || ds[0].Country != CountryEP || ds[0].Authority != string(AuthorityEPO) {
		t.Fatalf("first = %+v", ds[0])
	}
	if ds[0].Kind != DeadlineAnnuity {
		t.Fatalf("kind = %q", ds[0].Kind)
	}
	if !ds[0].DueDate.Equal(time.Date(2022, 6, 30, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("year 3 due = %v", ds[0].DueDate)
	}
	if !ds[0].WindowOpens.Equal(ds[0].DueDate.AddDate(0, -3, 0)) {
		t.Fatalf("EPO window = %v", ds[0].WindowOpens)
	}
	if ds[0].ID != "annuity:EP1234567A1:epo:3" {
		t.Fatalf("id = %q", ds[0].ID)
	}
}

func TestAnnuityDeadlinesEPOStopsAtGrantYear(t *testing.T) {
	filing := time.Date(2020, 6, 15, 0, 0, 0, 0, time.UTC)
	grant := time.Date(2025, 3, 10, 0, 0, 0, 0, time.UTC) // patent year 5
	ds := AnnuityDeadlines(AnnuityOpts{
		PatentNumber: "EP1234567B1",
		FilingDate:   filing,
		GrantDate:    grant,
		Country:      CountryEP,
	})
	if len(ds) != 2 { // years 3 and 4
		t.Fatalf("granted EPO years = %d, want 2", len(ds))
	}
	if ds[0].AnnuityYear != 3 || ds[1].AnnuityYear != 4 {
		t.Fatalf("years = %d, %d", ds[0].AnnuityYear, ds[1].AnnuityYear)
	}
}

func TestAnnuityDeadlinesEPValidationDEFRGB(t *testing.T) {
	filing := time.Date(2020, 6, 15, 0, 0, 0, 0, time.UTC)
	grant := time.Date(2025, 3, 10, 0, 0, 0, 0, time.UTC) // year 5 → national from year 6
	for _, country := range []CountryCode{CountryDE, CountryFR, CountryGB} {
		ds := AnnuityDeadlines(AnnuityOpts{
			PatentNumber: "EP1234567B1",
			FilingDate:   filing,
			GrantDate:    grant,
			Country:      country,
			EPValidation: true,
		})
		if len(ds) == 0 {
			t.Fatalf("%s: no national deadlines", country)
		}
		if ds[0].AnnuityYear != 6 {
			t.Fatalf("%s first year = %d, want 6 (grant year 5 + 1)", country, ds[0].AnnuityYear)
		}
		if ds[0].Country != country {
			t.Fatalf("%s country = %q", country, ds[0].Country)
		}
	}
}

func TestAnnuityDeadlinesUKStandaloneNeedsGrant(t *testing.T) {
	filing := time.Date(2020, 6, 15, 0, 0, 0, 0, time.UTC)
	if ds := AnnuityDeadlines(AnnuityOpts{PatentNumber: "GB1234567", FilingDate: filing, Country: CountryGB}); ds != nil {
		t.Fatalf("UK pending should yield no deadlines, got %d", len(ds))
	}
	ds := AnnuityDeadlines(AnnuityOpts{
		PatentNumber: "GB1234567",
		FilingDate:   filing,
		GrantDate:    time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC),
		Country:      ParseCountryCode("UK"),
	})
	if len(ds) == 0 || ds[0].AnnuityYear != 5 || ds[0].Country != CountryGB {
		t.Fatalf("UK granted first = %+v", ds)
	}
}

func TestAnnuityDeadlinesUnknownCountry(t *testing.T) {
	filing := time.Date(2020, 6, 15, 0, 0, 0, 0, time.UTC)
	if ds := AnnuityDeadlines(AnnuityOpts{PatentNumber: "EP1B1", FilingDate: filing, Country: "IT"}); ds != nil {
		t.Fatalf("IT should be unimplemented, got %d", len(ds))
	}
}

func TestParseCountryCode(t *testing.T) {
	if got := ParseCountryCode(" uk "); got != CountryGB {
		t.Fatalf("UK = %q", got)
	}
	if _, ok := AnnuityJurisdictionFor(ParseCountryCode("uk")); !ok {
		t.Fatal("UK should resolve to GB jurisdiction")
	}
}

func TestFormatValidationsAndHint(t *testing.T) {
	rows := []PatentValidation{
		{Country: CountryDE, Status: RenewalValidationValidated},
		{Country: "IT", Status: RenewalValidationPotential},
	}
	if got := FormatValidations(rows); got != "DE=validated/annuity, IT=potential" {
		t.Fatalf("FormatValidations = %q", got)
	}
	if got := rows[0].AnnuityHint(); got != "annuity" {
		t.Fatalf("DE hint = %q", got)
	}
	if got := rows[1].AnnuityHint(); got != "status only" {
		t.Fatalf("IT hint = %q", got)
	}
	if PayableNationalCountry(CountryEP) || !PayableNationalCountry(CountryGB) {
		t.Fatal("PayableNationalCountry EP/GB")
	}
}
