package keyring

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ExpiryNever indicates a key with no scheduled expiration date.
const ExpiryNever = "never"

// ExpiryDateLayout is the canonical YYYY-MM-DD date format stored in keyrings.
const ExpiryDateLayout = "2006-01-02"

// ReminderDaysBefore defines the day thresholds before expiry at which keys
// trigger reminders and are marked "soon" in status/list views.
var ReminderDaysBefore = []int{60, 30, 7}

// ExpiryState classifies a key version's expiration status relative to today.
type ExpiryState string

const (
	ExpiryStateNever   ExpiryState = "never"
	ExpiryStateUnset   ExpiryState = "unset"
	ExpiryStateOK      ExpiryState = "ok"
	ExpiryStateSoon    ExpiryState = "soon"
	ExpiryStateExpired ExpiryState = "expired"
)

var spanPattern = regexp.MustCompile(`^(\d+)\s*(d|day|days|mo|mon|month|months|y|yr|yrs|year|years)$`)

// ParseExpiry parses an operator-provided expiry string into its canonical
// stored form ("YYYY-MM-DD" or "never"). Accepted inputs:
//   - "never"
//   - "YYYY-MM-DD"
//   - a relative span from now: e.g. "30d", "90 days", "6mo", "1y", "2 years"
func ParseExpiry(raw string, now time.Time) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", fmt.Errorf("expiry is required (use YYYY-MM-DD, a span like 90d/6mo/1y, or never)")
	}
	if s == ExpiryNever {
		return ExpiryNever, nil
	}
	if t, err := time.Parse(ExpiryDateLayout, s); err == nil {
		return t.Format(ExpiryDateLayout), nil
	}
	m := spanPattern.FindStringSubmatch(s)
	if m == nil {
		return "", fmt.Errorf("invalid expiry %q: use YYYY-MM-DD, a span (e.g. 30d, 6mo, 1y), or never", raw)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return "", fmt.Errorf("invalid expiry span %q: count must be positive", raw)
	}
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch m[2] {
	case "d", "day", "days":
		return base.AddDate(0, 0, n).Format(ExpiryDateLayout), nil
	case "mo", "mon", "month", "months":
		return base.AddDate(0, n, 0).Format(ExpiryDateLayout), nil
	case "y", "yr", "yrs", "year", "years":
		return base.AddDate(n, 0, 0).Format(ExpiryDateLayout), nil
	default:
		return "", fmt.Errorf("unsupported expiry unit in %q", raw)
	}
}

// ValidateStoredExpiry checks that a stored expires field is empty, "never",
// or a valid YYYY-MM-DD date.
func ValidateStoredExpiry(expires string) error {
	if expires == "" || expires == ExpiryNever {
		return nil
	}
	if _, err := time.Parse(ExpiryDateLayout, expires); err != nil {
		return fmt.Errorf("invalid stored expiry %q (want YYYY-MM-DD or never)", expires)
	}
	return nil
}

// EvaluateExpiry classifies a stored expiry value against now and returns the
// number of whole days remaining (negative if expired; 0 for never/unset).
func EvaluateExpiry(expires string, now time.Time) (ExpiryState, int) {
	switch strings.TrimSpace(expires) {
	case "":
		return ExpiryStateUnset, 0
	case ExpiryNever:
		return ExpiryStateNever, 0
	}
	target, err := time.Parse(ExpiryDateLayout, expires)
	if err != nil {
		return ExpiryStateUnset, 0
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	days := int(target.Sub(today).Hours() / 24)
	if days < 0 {
		return ExpiryStateExpired, days
	}
	soonThreshold := 0
	for _, d := range ReminderDaysBefore {
		if d > soonThreshold {
			soonThreshold = d
		}
	}
	if days <= soonThreshold {
		return ExpiryStateSoon, days
	}
	return ExpiryStateOK, days
}
