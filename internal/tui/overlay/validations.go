package overlay

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"patentmine/internal/command"
	"patentmine/internal/domain"
	"patentmine/internal/proto"
	"patentmine/internal/rpc"
	"patentmine/internal/tui/render"
)

const (
	valWidthPct  = 82
	valHeightPct = 64
	valMinWidth  = 72
	valMinHeight = 14
)

type validationsLoadedMsg struct {
	items []domain.PatentValidation
	err   error
	note  string
}

// Validations is the EP/national country-phase table: fetch EPO legal status,
// set a country by hand, and kick :renewal.track from here.
type Validations struct {
	client     *rpc.Client
	theme      render.Theme
	number     string
	fetchFirst bool
	items      []domain.PatentValidation
	cursor     int
	loading    bool
	loadErr    string
	msg        string
	jump       JumpNavigator
}

func NewValidations(client *rpc.Client, theme render.Theme, number string, fetchFirst bool) *Validations {
	return &Validations{client: client, theme: theme, number: number, fetchFirst: fetchFirst, loading: true}
}

func (o *Validations) Title() string { return "Validations · " + o.number }

func (o *Validations) Handles() []command.ID { return nil }

func (o *Validations) Command(command.ID, int) (Overlay, tea.Cmd) { return o, nil }

func (o *Validations) OverlaySize(termW, termH int) (int, int) {
	return PctSize(termW, termH, valWidthPct, valHeightPct, valMinWidth, valMinHeight)
}

func (o *Validations) Init() tea.Cmd {
	if o.fetchFirst {
		return o.fetchCmd()
	}
	return o.loadCmd()
}

func (o *Validations) rpc(timeout time.Duration, fn func(context.Context) (proto.PatentValidationResult, string, error)) tea.Cmd {
	o.loading = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		res, note, err := fn(ctx)
		return validationsLoadedMsg{items: res.Validations, err: err, note: note}
	}
}

func (o *Validations) loadCmd() tea.Cmd {
	client, number := o.client, o.number
	return o.rpc(10*time.Second, func(ctx context.Context) (proto.PatentValidationResult, string, error) {
		var res proto.PatentValidationResult
		err := client.Call(ctx, proto.MethodValidationList, proto.PatentValidationParams{PatentNumber: number}, &res)
		return res, "", err
	})
}

func (o *Validations) fetchCmd() tea.Cmd {
	client, number := o.client, o.number
	return o.rpc(25*time.Second, func(ctx context.Context) (proto.PatentValidationResult, string, error) {
		var res proto.PatentValidationResult
		err := client.Call(ctx, proto.MethodValidationFetchEPO, proto.PatentValidationParams{PatentNumber: number}, &res)
		note := ""
		if err == nil {
			note = fmt.Sprintf("fetched %d event(s), %d country row(s)", len(res.Events), len(res.Validations))
		}
		return res, note, err
	})
}

func (o *Validations) setCmd(status domain.RenewalValidationStatus) tea.Cmd {
	if o.cursor < 0 || o.cursor >= len(o.items) {
		return nil
	}
	client, number, country := o.client, o.number, o.items[o.cursor].Country.String()
	return o.rpc(10*time.Second, func(ctx context.Context) (proto.PatentValidationResult, string, error) {
		var res proto.PatentValidationResult
		err := client.Call(ctx, proto.MethodValidationSet,
			proto.PatentValidationSetParams{PatentNumber: number, Country: country, Status: status}, &res)
		return res, country + "=" + string(status), err
	})
}

func (o *Validations) trackCmd() tea.Cmd {
	client, number := o.client, o.number
	return o.rpc(15*time.Second, func(ctx context.Context) (proto.PatentValidationResult, string, error) {
		var tracked proto.DeadlineListResult
		if err := client.Call(ctx, proto.MethodTrackRenewals, proto.TrackRenewalsParams{PatentNumber: number}, &tracked); err != nil {
			return proto.PatentValidationResult{}, "", err
		}
		var res proto.PatentValidationResult
		err := client.Call(ctx, proto.MethodValidationList, proto.PatentValidationParams{PatentNumber: number}, &res)
		return res, fmt.Sprintf("tracking %d renewal deadline(s)", len(tracked.Deadlines)), err
	})
}

func (o *Validations) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	m, ok := msg.(validationsLoadedMsg)
	if !ok {
		return o, nil
	}
	o.loading = false
	if m.err != nil {
		o.loadErr = m.err.Error()
		return o, nil
	}
	o.items, o.loadErr = m.items, ""
	if m.note != "" {
		o.msg = m.note
	}
	if o.cursor >= len(o.items) {
		o.cursor = max(len(o.items)-1, 0)
	}
	return o, nil
}

func (o *Validations) HandleKey(msg tea.KeyMsg) (Overlay, tea.Cmd, bool) {
	if o.loading {
		return o, nil, true
	}
	if newCursor, handled := o.jump.HandleKey(msg, o.cursor, len(o.items)); handled {
		o.cursor = newCursor
		return o, nil, true
	}
	switch msg.String() {
	case "esc", "q":
		return o, func() tea.Msg { return CloseOverlayMsg{} }, true
	case "up", "k":
		o.move(-1)
	case "down", "j":
		o.move(1)
	case "f":
		return o, o.fetchCmd(), true
	case "t":
		return o, o.trackCmd(), true
	case "v":
		return o, o.setCmd(domain.RenewalValidationValidated), true
	case "p":
		return o, o.setCmd(domain.RenewalValidationPotential), true
	case "l":
		return o, o.setCmd(domain.RenewalValidationLapsed), true
	case "u":
		return o, o.setCmd(domain.RenewalValidationUnknown), true
	}
	return o, nil, true
}

func (o *Validations) move(delta int) {
	if n := len(o.items); n > 0 {
		o.cursor = max(0, min(o.cursor+delta, n-1))
	}
}

func (o *Validations) View(maxW, maxH int) string {
	if o.loading {
		return o.theme.Dim.Render("loading validations…")
	}
	if o.loadErr != "" {
		return o.theme.Error.Render("error: " + o.loadErr)
	}

	var b strings.Builder
	b.WriteString(o.theme.Dim.Render(render.Truncate(
		"Designated ≠ validated. Only validated DE/FR/GB become payable annuities after :renewal.track.", maxW)) + "\n\n")
	if len(o.items) == 0 {
		b.WriteString(o.theme.Dim.Render(render.Truncate(
			"No country rows. Fetch EPO legal status (f) or :renewal.validation.set <num> <CC> validated.", maxW)) + "\n")
	} else {
		for i := 0; i < len(o.items) && i < max(maxH-5, 1); i++ {
			v := o.items[i]
			checked := "—"
			if !v.LastCheckedAt.IsZero() {
				checked = v.LastCheckedAt.Format(domain.DateLayout)
			}
			row := fmt.Sprintf("%s%-4s %-11s %-8s %-11s %s", o.jump.GutterPrefix(i+1),
				v.Country.String(), v.Status, v.Certainty, v.AnnuityHint(), checked)
			cell := render.Pad(render.Truncate(row, maxW), maxW)
			if i == o.cursor {
				b.WriteString(o.theme.Selected.Render(cell))
			} else {
				b.WriteString(o.theme.Row.Render(cell))
			}
			b.WriteByte('\n')
		}
	}
	hint := "f fetch EPO · v validated · p potential · l lapsed · u unknown · t track · esc close"
	if o.jump.Active {
		hint = o.jump.HintSuffix(o.cursor, -1, false)
	}
	if o.msg != "" {
		hint = o.msg + " · " + hint
	}
	b.WriteString(o.theme.Dim.Render(render.Truncate(hint, maxW)))
	return b.String()
}
