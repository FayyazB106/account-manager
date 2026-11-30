package report

import (
	"math"
	"sort"
	"time"

	"github.com/FayyazB106/account-manager/internal/store"
)

// Variable billing: a recurring account with a billing period but no amount of its own (a bill
// that changes every time). Its cost per billing cycle is worked out from its payment history:
// the subscription payments made in the last N cycles/months/years, added up and divided by the
// number of billing cycles that period covers. An account can have its own N and unit; otherwise DefaultVariableConfig applies.

// VariableConfig is "the last Count Units".
type VariableConfig struct {
	Count int    // 1..120
	Unit  string // "cycles", "months" or "years"
}

// DefaultVariableConfig applies to an account that has no range of its own: the last 6 cycles.
var DefaultVariableConfig = VariableConfig{Count: 6, Unit: "cycles"}

// forAccount is the account's own period when it has one, otherwise the global setting.
func (c VariableConfig) forAccount(a *store.AccountListItem) VariableConfig {
	if a.VariableCount != nil && a.VariableUnit != nil && *a.VariableCount >= 1 && *a.VariableCount <= 120 {
		switch *a.VariableUnit {
		case "cycles", "months", "years":
			return VariableConfig{Count: *a.VariableCount, Unit: *a.VariableUnit}
		}
	}
	return c
}

// windowMonths is how many months the period covers for an account billed every `period`
// months, never less than one billing cycle.
func (c VariableConfig) windowMonths(period int) int {
	m := c.Count * period // cycles
	switch c.Unit {
	case "months":
		m = c.Count
	case "years":
		m = c.Count * 12
	}
	if m < period {
		m = period
	}
	return m
}

// isSubscription: only subscription payments count; one with no type recorded counts as one.
func isSubscription(p store.PaymentListItem) bool {
	return p.Type == nil || *p.Type == "subscription"
}

// ApplyVariableBilling fills the Variable* fields on every recurring account that has no
// amount of its own (accounts with an amount, free and one-time accounts are left alone).
//
//   - Only subscription payments count (see isSubscription).
//   - The window is the configured last N cycles/months/years (at least one cycle).
//   - The cost per cycle is the window's payments, converted through the saved rates and added up
//     in USD, divided by the number of billing cycles the window covers, then shown in the
//     account's own currency. A young account isn't divided by cycles it hasn't lived yet: the
//     window is cut back to start at its first subscription payment.
//   - If nothing was paid inside the window the latest subscription payment stands in
//     (VariableRecent is false).
//
// Nothing is stored; callers apply this to a freshly read list each time.
func ApplyVariableBilling(accounts []store.AccountListItem, payments []store.PaymentListItem, conv *Converter, cfg VariableConfig, now time.Time) {
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	byAccount := map[string][]store.PaymentListItem{}
	for _, p := range payments {
		if isSubscription(p) {
			byAccount[p.AccountID] = append(byAccount[p.AccountID], p)
		}
	}
	for i := range accounts {
		a := &accounts[i]
		if a.BillingPeriodMonths <= 0 || (a.Amount != nil && *a.Amount > 0) {
			continue
		}
		ps := byAccount[a.ID]
		if len(ps) == 0 {
			continue
		}
		sort.SliceStable(ps, func(x, y int) bool {
			if !ps[x].PaidOn.Equal(ps[y].PaidOn) {
				return ps[x].PaidOn.After(ps[y].PaidOn)
			}
			return ps[x].CreatedAt.After(ps[y].CreatedAt)
		})
		period := a.BillingPeriodMonths
		window := cfg.forAccount(a).windowMonths(period)
		start := today.AddDate(0, -window, 0)

		var used []store.PaymentListItem
		for _, p := range ps {
			if p.PaidOn.After(start) { // the window's own start date belongs to the cycle before it
				used = append(used, p)
			}
		}
		recent := len(used) > 0
		cycles := 1
		if recent {
			// cut the window back to the account's own history so a young account isn't
			// spread over cycles it hasn't had
			first := ps[len(ps)-1].PaidOn
			spanMonths := today.Sub(first).Hours() / 24 / 30.4375
			effective := math.Min(float64(window), spanMonths+float64(period))
			cycles = int(math.Max(1, math.Round(effective/float64(period))))
		} else {
			used = ps[:1] // nothing in the window: the latest payment stands in
		}

		sum := 0.0
		for _, p := range used {
			sum += conv.ToUSD(p.Amount, p.Currency)
		}
		cur := a.Currency
		if cur == "" {
			cur = "USD"
		}
		per := Round2(conv.FromUSD(sum/float64(cycles), cur))
		if per <= 0 {
			continue
		}
		a.VariableAmount = &per
		a.VariablePayments = len(used)
		a.VariableCycles = cycles
		a.VariableRecent = recent
	}
}
