package epo

import (
	"testing"

	"patentmine/internal/domain"
)

func TestInferValidationStatus(t *testing.T) {
	cases := []struct {
		code, desc string
		want       domain.RenewalValidationStatus
	}{
		{"PGFP", "annual fee paid", domain.RenewalValidationValidated},
		{"PG25", "lapsed due to non-payment", domain.RenewalValidationLapsed},
		{"LAPS", "", domain.RenewalValidationLapsed},
		{"RIN", "designated states", domain.RenewalValidationPotential},
		{"", "translation filed in Germany", domain.RenewalValidationValidated},
		{"", "patent lapsed in France", domain.RenewalValidationLapsed},
		{"XYZ", "some other event", domain.RenewalValidationUnknown},
	}
	for _, tc := range cases {
		if got := inferValidationStatus(tc.code, tc.desc); got != tc.want {
			t.Errorf("inferValidationStatus(%q, %q) = %q, want %q", tc.code, tc.desc, got, tc.want)
		}
	}
}
