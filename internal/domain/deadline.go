package domain

import (
	"fmt"
	"strings"
	"time"
)

// DeadlineKind classifies a tracked due date. The workspace unifies prosecution
// response deadlines and post-grant maintenance/renewal fees behind one model so
// a single reminder engine surfaces them all.
type DeadlineKind string

const (
	// DeadlineOAResponse is the statutory deadline to respond to an office action.
	DeadlineOAResponse DeadlineKind = "oa_response"
	// DeadlineMaintenanceFee is a U.S. post-grant maintenance fee window.
	DeadlineMaintenanceFee DeadlineKind = "maintenance_fee"
	// DeadlineAnnuity is a foreign renewal annuity (jurisdiction-specific).
	DeadlineAnnuity DeadlineKind = "annuity"
	// DeadlineCustom is any other user-entered date.
	DeadlineCustom DeadlineKind = "custom"
)

// Valid reports whether the DeadlineKind is a known value.
func (k DeadlineKind) Valid() bool {
	switch k {
	case DeadlineOAResponse, DeadlineMaintenanceFee, DeadlineAnnuity, DeadlineCustom:
		return true
	default:
		return false
	}
}

// Label returns the human-readable name of a deadline kind for the TUI.
func (k DeadlineKind) Label() string {
	switch k {
	case DeadlineOAResponse:
		return "OA response"
	case DeadlineMaintenanceFee:
		return "Maintenance fee"
	case DeadlineAnnuity:
		return "Annuity"
	case DeadlineCustom:
		return "Custom"
	default:
		return string(k)
	}
}

// DeadlineStatus is the lifecycle of a tracked deadline. A pending deadline is
// reminded; a done (paid/filed) or dismissed one is not.
type DeadlineStatus string

const (
	DeadlinePending   DeadlineStatus = "pending"
	DeadlineDone      DeadlineStatus = "done"
	DeadlineDismissed DeadlineStatus = "dismissed"
)

// Valid reports whether the DeadlineStatus is a known value.
func (s DeadlineStatus) Valid() bool {
	switch s {
	case DeadlinePending, DeadlineDone, DeadlineDismissed:
		return true
	default:
		return false
	}
}

// ParseDeadlineStatus converts a string into a DeadlineStatus.
func ParseDeadlineStatus(s string) (DeadlineStatus, error) {
	v := DeadlineStatus(strings.TrimSpace(strings.ToLower(s)))
	if !v.Valid() {
		return "", fmt.Errorf("domain: unknown deadline status %q", s)
	}
	return v, nil
}

// Deadline is one tracked due date, owned by a patent (maintenance/annuity), a
// matter/project (custom), or an office action (response). It is the single
// thing the reminder engine watches. WindowOpens and GraceEnds bound the period
// around DueDate when relevant (a maintenance fee can be paid in the 6-month
// window before the anniversary and, with a surcharge, in the 6-month grace
// after).
type Deadline struct {
	ID             string         `json:"id"`
	Kind           DeadlineKind   `json:"kind"`
	PatentNumber   string         `json:"patent_number,omitempty"`
	Project        ProjectID      `json:"project,omitempty"`
	OfficeActionID string         `json:"office_action_id,omitempty"`
	Title          string         `json:"title"`
	Country        CountryCode    `json:"country,omitempty"`
	Authority      string         `json:"authority,omitempty"`
	AnnuityYear    int            `json:"annuity_year,omitempty"`
	WindowOpens    time.Time      `json:"window_opens,omitempty"`
	DueDate        time.Time      `json:"due_date"`
	GraceEnds      time.Time      `json:"grace_ends,omitempty"`
	Status         DeadlineStatus `json:"status"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	// Context is computed on read by the engine. It is not stored.
	Context *DeadlineContext `json:"context,omitempty"`
}

// DateBasis names the calendar origin of a due date or patent term.
type DateBasis string

const (
	DateBasisGrant        DateBasis = "grant_date"
	DateBasisFiling       DateBasis = "filing_date"
	DateBasisEarliestTerm DateBasis = "earliest_term_filing"
	DateBasisMail         DateBasis = "mail_date"
)

func (b DateBasis) Label() string {
	switch b {
	case DateBasisGrant:
		return "grant date"
	case DateBasisFiling:
		return "filing date"
	case DateBasisEarliestTerm:
		return "earliest term filing date"
	case DateBasisMail:
		return "office-action mail date"
	default:
		if b == "" {
			return "unknown origin"
		}
		return string(b)
	}
}

// ParentageLink is one hop in a continuity chain (CON / CIP / DIV).
type ParentageLink struct {
	Code        string `json:"code,omitempty"`
	Label       string `json:"label,omitempty"`
	Application string `json:"application,omitempty"`
	Patent      string `json:"patent,omitempty"`
	FilingDate  string `json:"filing_date,omitempty"`
}

// ParentagePath joins hop codes: "CON>CIP". Empty path is "original".
func ParentagePath(chain []ParentageLink) string {
	if len(chain) == 0 {
		return "original"
	}
	parts := make([]string, 0, len(chain))
	for _, hop := range chain {
		if hop.Code != "" {
			parts = append(parts, hop.Code)
		}
	}
	if len(parts) == 0 {
		return "original"
	}
	return strings.Join(parts, ">")
}

// DeadlineContext is the server-built origin story for a due date: what calendar
// the due date was counted from, when the patent expires, and which parent
// (CIP/DIV/CON) the 20-year term is based on.
type DeadlineContext struct {
	DueBasis          DateBasis       `json:"due_basis"`
	DueBasisDate      time.Time       `json:"due_basis_date,omitempty"`
	DueBasisLabel     string          `json:"due_basis_label"`
	ExpirationDate    time.Time       `json:"expiration_date,omitempty"`
	ExpirationSource  string          `json:"expiration_source,omitempty"`
	TermBasis         DateBasis       `json:"term_basis,omitempty"`
	TermBasisDate     time.Time       `json:"term_basis_date,omitempty"`
	OriginApplication string          `json:"origin_application,omitempty"`
	OriginPatent      string          `json:"origin_patent,omitempty"`
	Parentage         string          `json:"parentage,omitempty"`
	ParentageChain    []ParentageLink `json:"parentage_chain,omitempty"`
	Explanation       string          `json:"explanation"`
}

// Explain writes the human sentence TUI/email should display unchanged.
func (c DeadlineContext) Explain(due time.Time, year int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Due %s from %s %s", formatContextDate(due), c.DueBasisLabel, formatContextDate(c.DueBasisDate))
	if year > 0 {
		fmt.Fprintf(&b, " (annuity year %d)", year)
	}
	b.WriteByte('.')
	if exp := c.ExplainTerm(); exp != "" {
		b.WriteByte(' ')
		b.WriteString(exp)
	}
	return b.String()
}

// ExplainTerm is the expiration/parentage clause used by expiration-date --json.
func (c DeadlineContext) ExplainTerm() string {
	if c.ExpirationDate.IsZero() {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Expires %s", formatContextDate(c.ExpirationDate))
	if c.ExpirationSource != "" {
		fmt.Fprintf(&b, " (%s)", c.ExpirationSource)
	}
	origin := strings.TrimSpace(c.OriginPatent)
	if origin == "" {
		origin = strings.TrimSpace(c.OriginApplication)
	}
	switch {
	case c.Parentage != "" && c.Parentage != "original" && origin != "":
		fmt.Fprintf(&b, " based on %s %s", c.Parentage, origin)
		if !c.TermBasisDate.IsZero() {
			fmt.Fprintf(&b, " (term filing %s)", formatContextDate(c.TermBasisDate))
		}
	case !c.TermBasisDate.IsZero():
		fmt.Fprintf(&b, " from this application's %s %s", c.TermBasis.Label(), formatContextDate(c.TermBasisDate))
	}
	b.WriteByte('.')
	return b.String()
}

func formatContextDate(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	return t.UTC().Format(DateLayout)
}

// NormalizeParentageCode maps USPTO continuity codes/descriptions to CON/CIP/DIV.
func NormalizeParentageCode(code, desc string) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	switch c {
	case "CON", "CIP", "DIV":
		return c
	case "PROV":
		return ""
	}
	d := strings.ToLower(desc)
	switch {
	case strings.Contains(d, "continuation-in-part") || strings.Contains(d, "cip"):
		return "CIP"
	case strings.Contains(d, "divisional"):
		return "DIV"
	case strings.Contains(d, "continuation"):
		return "CON"
	}
	return c
}

// ParentageLinkFromContinuity is the one hop constructor used by the walk.
func ParentageLinkFromContinuity(c USPTOContinuity) ParentageLink {
	return ParentageLink{
		Code:        NormalizeParentageCode(c.ClaimParentageTypeCode, c.ClaimParentageTypeDescriptionText),
		Label:       strings.TrimSpace(c.ClaimParentageTypeDescriptionText),
		Application: strings.TrimSpace(c.ParentApplicationNumberText),
		Patent:      c.ParentRecordNumber.String(),
		FilingDate:  strings.TrimSpace(c.ParentApplicationFilingDate),
	}
}

// DaysUntilDue reports whole days from now until the due date (negative when
// overdue). Zero when no due date is set.
func (d Deadline) DaysUntilDue() int {
	if d.DueDate.IsZero() {
		return 0
	}
	return int(time.Until(d.DueDate).Hours() / 24)
}

// usMaintenanceYears are the anniversaries (from grant) at which a U.S. utility
// patent's maintenance fees fall due (37 CFR 1.362).
var usMaintenanceYears = []struct {
	stage  string
	months int // months from grant to the anniversary deadline
}{
	{"1st (3.5 yr)", 42},
	{"2nd (7.5 yr)", 90},
	{"3rd (11.5 yr)", 138},
}

// USMaintenanceDeadlines derives the three U.S. maintenance-fee deadlines for a
// utility patent granted on grantDate. The fee may be paid without surcharge in
// the 6-month window before each anniversary (WindowOpens), is due at the
// anniversary (DueDate), and may still be paid with a surcharge through the
// 6-month grace after (GraceEnds). Dates only — fee amounts depend on entity
// size and the current USPTO schedule and are intentionally not encoded here.
// Returns nil for a zero grant date.
func USMaintenanceDeadlines(patentNumber string, grantDate time.Time) []Deadline {
	if grantDate.IsZero() {
		return nil
	}
	now := time.Now().UTC()
	out := make([]Deadline, 0, len(usMaintenanceYears))
	for _, m := range usMaintenanceYears {
		due := grantDate.AddDate(0, m.months, 0)
		out = append(out, Deadline{
			Kind:         DeadlineMaintenanceFee,
			PatentNumber: patentNumber,
			Title:        patentNumber + " maintenance fee " + m.stage,
			WindowOpens:  due.AddDate(0, -6, 0),
			DueDate:      due,
			GraceEnds:    due.AddDate(0, 6, 0),
			Status:       DeadlinePending,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}
	return out
}
