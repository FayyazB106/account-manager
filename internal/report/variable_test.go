package report

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/FayyazB106/account-manager/internal/store"
)

func payKind(account, day string, amount float64, cur string, kind *string) store.PaymentListItem {
	d, _ := time.Parse("2006-01-02", day)
	return store.PaymentListItem{Payment: store.Payment{AccountID: account, PaidOn: d, Amount: amount, Currency: cur, Type: kind}}
}

func strPtr(s string) *string { return &s }

func varConv() *Converter {
	return NewConverter([]store.Currency{
		{Code: "USD", Active: true, Rate: 1},
		{Code: "SAR", Active: true, Rate: 4},
	})
}

func find(accounts []store.AccountListItem, id string) store.AccountListItem {
	for _, a := range accounts {
		if a.ID == id {
			return a
		}
	}
	return store.AccountListItem{}
}

// Total of the window's subscription payments, divided by the billing cycles the window covers.
func TestVariableBillingAveragesPerCycle(t *testing.T) {
	now := time.Date(2025, 7, 15, 10, 0, 0, 0, time.UTC)
	cfg := VariableConfig{Count: 6, Unit: "cycles"}
	amt := 50.0
	accounts := []store.AccountListItem{
		{ID: "m", BillingPeriodMonths: 1, Currency: "SAR"}, // missed months: 3 payments over 6 cycles
		{ID: "y", BillingPeriodMonths: 1, Currency: "USD"}, // young account: 3 payments over 3 cycles
		{ID: "t", BillingPeriodMonths: 1, Currency: "USD"}, // only subscription payments count
		{ID: "b", BillingPeriodMonths: 1, Currency: "USD", Amount: &amt},
		{ID: "f", BillingPeriodMonths: 0, Currency: "USD"},
		{ID: "n", BillingPeriodMonths: 1, Currency: "USD"}, // no payments
	}
	payments := []store.PaymentListItem{
		// m: the oldest three are on or before the window's start (2025-01-15) and must not count
		payKind("m", "2024-12-01", 1000, "USD", nil), payKind("m", "2025-01-14", 1000, "USD", nil),
		payKind("m", "2025-01-15", 10, "USD", nil), payKind("m", "2025-03-01", 40, "SAR", nil), payKind("m", "2025-06-01", 10, "USD", nil),
		// y: first payment two months ago
		payKind("y", "2025-05-15", 10, "USD", nil), payKind("y", "2025-06-15", 10, "USD", nil), payKind("y", "2025-07-15", 10, "USD", nil),
		// t: 10 + 10 subscription (one with no type) and a 500 top-up and 700 other, which must not count
		payKind("t", "2025-06-01", 10, "USD", strPtr("subscription")), payKind("t", "2025-07-01", 10, "USD", nil),
		payKind("t", "2025-06-10", 500, "USD", strPtr("top_up")), payKind("t", "2025-06-20", 700, "USD", strPtr("other")),
		payKind("b", "2025-06-01", 999, "USD", nil), payKind("f", "2025-06-01", 999, "USD", nil),
	}
	ApplyVariableBilling(accounts, payments, varConv(), cfg, now)

	// m: (10 + 10 USD) / 6 cycles = 3.33 USD = SAR 13.33, from 2 payments
	if a := find(accounts, "m"); a.VariableAmount == nil || *a.VariableAmount != 13.33 || a.VariablePayments != 2 || a.VariableCycles != 6 || !a.VariableRecent {
		t.Errorf("m: %v from %d payments over %d cycles (recent=%v)", a.VariableAmount, a.VariablePayments, a.VariableCycles, a.VariableRecent)
	}
	// y: 30 USD over the 3 cycles it has existed, not over 6
	if a := find(accounts, "y"); a.VariableAmount == nil || *a.VariableAmount != 10 || a.VariableCycles != 3 {
		t.Errorf("y: %v over %d cycles", a.VariableAmount, a.VariableCycles)
	}
	// t: only the two subscription payments count (20 USD); the account has existed for 2 cycles -> 10
	if a := find(accounts, "t"); a.VariableAmount == nil || *a.VariableAmount != 10 || a.VariablePayments != 2 || a.VariableCycles != 2 {
		t.Errorf("t: %v from %d payments over %d cycles (top-ups and other must be ignored)", a.VariableAmount, a.VariablePayments, a.VariableCycles)
	}
	for _, id := range []string{"b", "f", "n"} {
		if find(accounts, id).VariableAmount != nil {
			t.Errorf("%s should not be a variable-billing account", id)
		}
	}
}

func TestVariableBillingUnitsAndFallback(t *testing.T) {
	now := time.Date(2025, 7, 15, 10, 0, 0, 0, time.UTC)

	// years: 1 year on a quarterly account = 4 cycles window; first payment 6 months ago -> 3 cycles
	q := []store.AccountListItem{{ID: "q", BillingPeriodMonths: 3, Currency: "USD"}}
	ApplyVariableBilling(q, []store.PaymentListItem{
		payKind("q", "2025-01-10", 90, "USD", nil), payKind("q", "2025-04-10", 90, "USD", nil), payKind("q", "2025-07-10", 90, "USD", nil),
	}, varConv(), VariableConfig{Count: 1, Unit: "years"}, now)
	if q[0].VariableAmount == nil || *q[0].VariableAmount != 90 || q[0].VariableCycles != 3 {
		t.Errorf("quarterly, last 1 year: %v over %d cycles", q[0].VariableAmount, q[0].VariableCycles)
	}

	// months: the last 3 months of a monthly bill (long history): 3 payments / 3 cycles
	m := []store.AccountListItem{{ID: "m", BillingPeriodMonths: 1, Currency: "USD"}}
	ApplyVariableBilling(m, []store.PaymentListItem{
		payKind("m", "2024-01-01", 999, "USD", nil), payKind("m", "2025-04-20", 20, "USD", nil),
		payKind("m", "2025-05-20", 40, "USD", nil), payKind("m", "2025-06-20", 60, "USD", nil),
	}, varConv(), VariableConfig{Count: 3, Unit: "months"}, now)
	if m[0].VariableAmount == nil || *m[0].VariableAmount != 40 || m[0].VariablePayments != 3 || m[0].VariableCycles != 3 {
		t.Errorf("monthly, last 3 months: %v from %d over %d", m[0].VariableAmount, m[0].VariablePayments, m[0].VariableCycles)
	}

	// nothing inside the window: the latest subscription payment stands in, flagged not recent
	y := []store.AccountListItem{{ID: "y", BillingPeriodMonths: 12, Currency: "USD"}}
	ApplyVariableBilling(y, []store.PaymentListItem{
		payKind("y", "2023-11-01", 120, "USD", nil), payKind("y", "2022-11-01", 100, "USD", nil),
		payKind("y", "2024-02-01", 5000, "USD", strPtr("top_up")), // newer, but not a subscription payment
	}, varConv(), VariableConfig{Count: 1, Unit: "cycles"}, now)
	if y[0].VariableAmount == nil || *y[0].VariableAmount != 120 || y[0].VariableRecent || y[0].VariableCycles != 1 {
		t.Errorf("yearly with nothing in the window: %v recent=%v", y[0].VariableAmount, y[0].VariableRecent)
	}

	// no subscription payments at all: no average
	n := []store.AccountListItem{{ID: "n", BillingPeriodMonths: 1, Currency: "USD"}}
	ApplyVariableBilling(n, []store.PaymentListItem{payKind("n", "2025-06-01", 50, "USD", strPtr("top_up"))}, varConv(), VariableConfig{Count: 6, Unit: "cycles"}, now)
	if n[0].VariableAmount != nil {
		t.Errorf("an account with only top-ups has no average, got %v", *n[0].VariableAmount)
	}
}

// The projection counts a variable-billing account at its average and marks it; the email
// shows the ~ and explains it.
func TestUpcomingUsesVariableAverages(t *testing.T) {
	conv := NewConverter([]store.Currency{{Code: "USD", Active: true, Rate: 1}})
	next := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	avg, fixed := 42.5, 10.0
	accounts := []store.AccountListItem{
		{ID: "a", Service: "Usage", Status: "active", BillingPeriodMonths: 1, Currency: "USD", NextPaymentDate: &next, VariableAmount: &avg},
		{ID: "b", Service: "Fixed", Status: "active", BillingPeriodMonths: 1, Currency: "USD", Amount: &fixed, NextPaymentDate: &next},
		{ID: "c", Service: "NoData", Status: "active", BillingPeriodMonths: 1, Currency: "USD", NextPaymentDate: &next},
	}
	month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	items := ProjectMonth(accounts, month)
	if len(items) != 2 {
		t.Fatalf("expected the variable and the fixed account, got %+v", items)
	}
	byName := map[string]UpcomingItem{}
	for _, it := range items {
		byName[it.Service] = it
	}
	if !byName["Usage"].Estimated || byName["Usage"].Amount != 42.5 || byName["Fixed"].Estimated {
		t.Errorf("flags/amounts wrong: %+v", byName)
	}
	m := upcomingMessage(Recipient{Name: "Alice", Email: "a@example.com", Lang: LangEN}, month, items, conv)
	for _, want := range []string{"~$42.50", "$10.00", "Amounts marked ~ are averages", "$52.50 in total"} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("email missing %q:\n%s", want, m.Body)
		}
	}
}

// An account's own period overrides the global setting; clearing it falls back again.
func TestVariableBillingPerAccountRange(t *testing.T) {
	now := time.Date(2025, 7, 15, 10, 0, 0, 0, time.UTC)
	cfg := VariableConfig{Count: 6, Unit: "cycles"}
	payments := []store.PaymentListItem{
		payKind("a", "2024-08-01", 100, "USD", nil), // outside the last 3 months, inside the last 12
		payKind("a", "2025-05-20", 30, "USD", nil), payKind("a", "2025-06-20", 30, "USD", nil), payKind("a", "2025-07-10", 30, "USD", nil),
	}
	three, months := 3, "months"
	accounts := []store.AccountListItem{
		{ID: "a", BillingPeriodMonths: 1, Currency: "USD", VariableCount: &three, VariableUnit: &months},
	}
	ApplyVariableBilling(accounts, payments, varConv(), cfg, now)
	if a := accounts[0]; a.VariableAmount == nil || *a.VariableAmount != 30 || a.VariablePayments != 3 || a.VariableCycles != 3 {
		t.Errorf("own range (last 3 months): %v from %d over %d cycles", a.VariableAmount, a.VariablePayments, a.VariableCycles)
	}

	// no own range: the global 6 cycles apply (the 100 from last August is still outside it)
	global := []store.AccountListItem{{ID: "a", BillingPeriodMonths: 1, Currency: "USD"}}
	ApplyVariableBilling(global, payments, varConv(), cfg, now)
	if a := global[0]; a.VariableAmount == nil || a.VariablePayments != 3 {
		t.Errorf("global range: %v from %d", a.VariableAmount, a.VariablePayments)
	}

	// a longer own range pulls the old payment in
	yr, years := 2, "years"
	long := []store.AccountListItem{{ID: "a", BillingPeriodMonths: 1, Currency: "USD", VariableCount: &yr, VariableUnit: &years}}
	ApplyVariableBilling(long, payments, varConv(), cfg, now)
	if a := long[0]; a.VariablePayments != 4 {
		t.Errorf("last 2 years should include all 4 payments, got %d", a.VariablePayments)
	}
}

// Every unit × count × billing period, on an account paid exactly once per cycle with a long
// history: the average must equal the payment (10) however the window is expressed, and the
// number of payments used must equal the number of cycles the window covers.
func TestVariableBillingAllCombinations(t *testing.T) {
	now := time.Date(2025, 7, 15, 10, 0, 0, 0, time.UTC)
	for _, period := range []int{1, 2, 3, 6, 12} {
		var payments []store.PaymentListItem
		for k := 0; k <= 200/period; k++ { // payments every `period` months back ~16 years, on the 15th
			d := time.Date(2025, 7, 15, 0, 0, 0, 0, time.UTC).AddDate(0, -k*period, 0)
			payments = append(payments, payKind("a", d.Format("2006-01-02"), 10, "USD", nil))
		}
		for _, unit := range []string{"cycles", "months", "years"} {
			for _, count := range []int{1, 2, 3, 6, 12} {
				cfg := VariableConfig{Count: count, Unit: unit}
				months := cfg.windowMonths(period)
				// a window that isn't a whole number of cycles is rounded to the nearest one
				wantCycles := int(math.Round(float64(months) / float64(period)))
				if wantCycles < 1 {
					wantCycles = 1
				}
				accounts := []store.AccountListItem{{ID: "a", BillingPeriodMonths: period, Currency: "USD"}}
				ApplyVariableBilling(accounts, append([]store.PaymentListItem(nil), payments...), varConv(), cfg, now)
				a := accounts[0]
				if a.VariableAmount == nil || *a.VariableAmount != 10 || (months%period == 0 && a.VariablePayments != wantCycles) || a.VariableCycles != wantCycles || !a.VariableRecent {
					t.Errorf("period %d, last %d %s: got %v from %d payments over %d cycles; want 10 from %d over %d",
						period, count, unit, a.VariableAmount, a.VariablePayments, a.VariableCycles, wantCycles, wantCycles)
				}
			}
		}
	}
}
