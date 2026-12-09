//go:build moose

package moose

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/NordSecurity/nordvpn-linux/core"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"gotest.tools/v3/assert"
)

func TestFormatPurchases(t *testing.T) {
	category.Set(t, category.Unit)
	tests := []struct {
		name      string
		purchases []core.Purchase
		want      string
	}{
		{
			name:      "empty input returns empty string",
			purchases: nil,
			want:      "",
		},
		{
			name:      "empty slice returns empty string",
			purchases: []core.Purchase{},
			want:      "",
		},
		{
			name: "single valid purchase",
			purchases: []core.Purchase{{
				Plans:         []core.PurchasePlan{plan(384, "web")},
				Payments:      []core.PurchasePayment{payment("2020-01-15 10:30:00", "done")},
				Subscriptions: []core.PurchaseSubscription{subscription(1, 2, "year")},
			}},
			want: "2020-01:384:2:year:web:done:100.00:USD:stripe",
		},
		{
			name: "purchase with no plans is skipped",
			purchases: []core.Purchase{{
				Plans:         nil,
				Payments:      []core.PurchasePayment{payment("2020-01-15 10:30:00", "done")},
				Subscriptions: []core.PurchaseSubscription{subscription(1, 2, "year")},
			}},
			want: "",
		},
		{
			name: "disallowed status is skipped",
			purchases: []core.Purchase{{
				Plans:         []core.PurchasePlan{plan(384, "web")},
				Payments:      []core.PurchasePayment{payment("2020-01-15 10:30:00", "waiting_for_confirmation")},
				Subscriptions: []core.PurchaseSubscription{subscription(1, 2, "year")},
			}},
			want: "",
		},
		{
			name: "payment with no matching subscription is skipped",
			purchases: []core.Purchase{{
				Plans:         []core.PurchasePlan{plan(384, "web")},
				Payments:      []core.PurchasePayment{payment("2020-01-15 10:30:00", "done")},
				Subscriptions: []core.PurchaseSubscription{subscription(999, 2, "year")},
			}},
			want: "",
		},
		{
			name: "payment with unparseable created_at is skipped",
			purchases: []core.Purchase{{
				Plans:         []core.PurchasePlan{plan(384, "web")},
				Payments:      []core.PurchasePayment{payment("not-a-date", "done")},
				Subscriptions: []core.PurchaseSubscription{subscription(1, 2, "year")},
			}},
			want: "",
		},
		{
			name: "multiple payments in one purchase produce multiple elements",
			purchases: []core.Purchase{{
				Plans: []core.PurchasePlan{plan(384, "web")},
				Payments: []core.PurchasePayment{
					payment("2020-01-15 10:30:00", "trial"),
					payment("2020-02-15 10:30:00", "done"),
				},
				Subscriptions: []core.PurchaseSubscription{subscription(1, 2, "year")},
			}},
			want: "2020-01:384:2:year:web:trial:100.00:USD:stripe," +
				"2020-02:384:2:year:web:done:100.00:USD:stripe",
		},
		{
			name: "multiple purchases are all included",
			purchases: []core.Purchase{
				{
					Plans:         []core.PurchasePlan{plan(384, "web")},
					Payments:      []core.PurchasePayment{payment("2020-01-15 10:30:00", "done")},
					Subscriptions: []core.PurchaseSubscription{subscription(1, 2, "year")},
				},
				{
					Plans:         []core.PurchasePlan{plan(864, "android")},
					Payments:      []core.PurchasePayment{payment("2022-01-15 10:30:00", "done")},
					Subscriptions: []core.PurchaseSubscription{subscription(1, 1, "month")},
				},
			},
			want: "2020-01:384:2:year:web:done:100.00:USD:stripe," +
				"2022-01:864:1:month:android:done:100.00:USD:stripe",
		},
		{
			name: "only first plan is used when several exist, not sure how to handle this",
			purchases: []core.Purchase{{
				Plans: []core.PurchasePlan{
					plan(111, "web"),
					plan(222, "android"),
				},
				Payments:      []core.PurchasePayment{payment("2020-01-15 10:30:00", "done")},
				Subscriptions: []core.PurchaseSubscription{subscription(1, 2, "year")},
			}},
			want: "2020-01:111:2:year:web:done:100.00:USD:stripe",
		},
		{
			name: "allowed status mixed with disallowed keeps only allowed",
			purchases: []core.Purchase{{
				Plans: []core.PurchasePlan{plan(384, "web")},
				Payments: []core.PurchasePayment{
					payment("2020-01-15 10:30:00", "done"),
					payment("2020-02-15 10:30:00", "expired"),
					payment("2020-03-15 10:30:00", "refunded"),
				},
				Subscriptions: []core.PurchaseSubscription{subscription(1, 2, "year")},
			}},
			want: "2020-01:384:2:year:web:done:100.00:USD:stripe," +
				"2020-03:384:2:year:web:refunded:100.00:USD:stripe",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatPurchases(tt.purchases)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFormatPurchases_StatusFiltering(t *testing.T) {
	category.Set(t, category.Unit)
	tests := []struct {
		status  string
		allowed bool
	}{
		{"done", true},
		{"chargeback", true},
		{"refunded", true},
		{"partially_refunded", true},
		{"trial", true},
		{"waiting_for_confirmation", false},
		{"expired", false},
		{"pending", false},
		{"failed", false},
		{"cancelled", false},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			purchases := []core.Purchase{{
				Plans:         []core.PurchasePlan{plan(384, "web")},
				Payments:      []core.PurchasePayment{payment("2020-01-15 10:30:00", tt.status)},
				Subscriptions: []core.PurchaseSubscription{subscription(1, 2, "year")},
			}}

			got := formatPurchases(purchases)

			if tt.allowed {
				assert.Assert(t, got != "", "payment status %q should produce output", tt.status)
			} else {
				assert.Equal(t, got, "", "payment status %q should be filtered out", tt.status)
			}
		})
	}
}

// dipPurchase is an order whose plan includes Dedicated IP.
func dipPurchase(id int64, status string, paidAt string, sub ...core.PurchaseSubscription) core.Purchase {
	p := core.Purchase{
		Order: core.PurchaseOrder{ID: id, Status: status},
		Plans: []core.PurchasePlan{{
			Identifier: "nordsec_bundle_basic_year_1_0",
			Type:       "WEB",
			Services: []core.PurchaseService{
				{Identifier: serviceDedicatedIP},
				{Identifier: "vpn"},
			},
		}},
		Subscriptions: sub,
	}
	if paidAt != "" {
		p.Payments = []core.PurchasePayment{{CreatedAt: paidAt}}
	}
	return p
}

// vpnPurchase is an order without Dedicated IP.
func vpnPurchase(id int64, status string) core.Purchase {
	return core.Purchase{
		Order: core.PurchaseOrder{ID: id, Status: status},
		Plans: []core.PurchasePlan{{
			Identifier: "nordvpn_year_1_0",
			Type:       "WEB",
			Services:   []core.PurchaseService{{Identifier: "vpn"}},
		}},
	}
}

func yearly() core.PurchaseSubscription {
	return core.PurchaseSubscription{FrequencyInterval: 1, FrequencyUnit: "year", Status: "active"}
}

func monthly() core.PurchaseSubscription {
	return core.PurchaseSubscription{FrequencyInterval: 1, FrequencyUnit: "month", Status: "active"}
}

func TestComputeDipFields(t *testing.T) {
	tests := []struct {
		name      string
		purchases []core.Purchase
		want      DipFields
	}{
		{
			name: "no purchases",
			want: DipFields{},
		},
		{
			name:      "no Dedicated IP",
			purchases: []core.Purchase{vpnPurchase(1, "active"), vpnPurchase(2, "done")},
			want:      DipFields{},
		},
		{
			name:      "one active order is the first subscription",
			purchases: []core.Purchase{dipPurchase(10, "active", "2026-03-13 10:14:45", yearly())},
			want:      DipFields{IsFirstSubscription: true, PlanLength: "1-year", PlanType: "web", IsActive: 1},
		},
		{
			name: "an older finished order: the current one is not the first",
			purchases: []core.Purchase{
				dipPurchase(5, "done", "2024-01-10 08:00:00", yearly()),
				dipPurchase(10, "active", "2026-03-13 10:14:45", yearly()),
			},
			want: DipFields{IsFirstSubscription: false, PlanLength: "1-year", PlanType: "web", IsActive: 1},
		},
		{
			name: "only Dedicated IP orders that are not active: nothing active",
			purchases: []core.Purchase{
				dipPurchase(5, "done", "2024-01-10 08:00:00", yearly()),
				dipPurchase(6, "canceled", "2025-01-10 08:00:00", yearly()),
			},
			want: DipFields{IsFirstSubscription: false, PlanLength: "", PlanType: "", IsActive: 0},
		},
		{
			name: "several active: oldest first, current is the newest",
			purchases: []core.Purchase{
				dipPurchase(10, "active", "2025-05-01 09:00:00", yearly()),
				dipPurchase(20, "active", "2026-01-01 09:00:00", monthly()),
			},
			want: DipFields{IsFirstSubscription: false, PlanLength: "1-year,1-month", PlanType: "web,web", IsActive: 2},
		},
		{
			name: "the API order does not matter",
			purchases: []core.Purchase{
				dipPurchase(20, "active", "2026-01-01 09:00:00", monthly()),
				vpnPurchase(1, "done"),
				dipPurchase(10, "active", "2025-05-01 09:00:00", yearly()),
			},
			want: DipFields{IsFirstSubscription: false, PlanLength: "1-year,1-month", PlanType: "web,web", IsActive: 2},
		},
		{
			name: "a cancelled subscription on an active order still counts",
			purchases: []core.Purchase{dipPurchase(10, "active", "2026-03-13 10:14:45",
				core.PurchaseSubscription{FrequencyInterval: 1, FrequencyUnit: "year", Status: "cancelled"})},
			want: DipFields{IsFirstSubscription: true, PlanLength: "1-year", PlanType: "web", IsActive: 1},
		},
		{
			name: "VPN orders around do not change the first subscription",
			purchases: []core.Purchase{
				vpnPurchase(1, "done"),
				vpnPurchase(2, "canceled"),
				dipPurchase(10, "active", "2026-03-13 10:14:45", yearly()),
			},
			want: DipFields{IsFirstSubscription: true, PlanLength: "1-year", PlanType: "web", IsActive: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := computeDipFields(tt.purchases); got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestHasService(t *testing.T) {
	plans := func(services ...[]string) core.Purchase {
		p := core.Purchase{}
		for _, ids := range services {
			plan := core.PurchasePlan{}
			for _, id := range ids {
				plan.Services = append(plan.Services, core.PurchaseService{Identifier: id})
			}
			p.Plans = append(p.Plans, plan)
		}
		return p
	}
	tests := []struct {
		name string
		p    core.Purchase
		want bool
	}{
		{"in the only plan", plans([]string{"vpn", "dedicated_ip"}), true},
		{"not there", plans([]string{"vpn", "meshnet"}), false},
		{"in the second plan", plans([]string{"vpn"}, []string{"dedicated_ip"}), true},
		{"similar name is not a match", plans([]string{"dedicated_ip_addon"}), false},
		{"no plans", core.Purchase{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasService(tt.p, serviceDedicatedIP); got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsActive(t *testing.T) {
	for status, want := range map[string]bool{
		"active": true, "done": false, "canceled": false, "cancelled": false, "": false, "ACTIVE": false,
	} {
		p := core.Purchase{Order: core.PurchaseOrder{Status: status}}
		if got := isActive(p); got != want {
			t.Errorf("status %q: got %v, want %v", status, got, want)
		}
	}
}

func TestPlanLength(t *testing.T) {
	plan := func(identifier string) []core.PurchasePlan { return []core.PurchasePlan{{Identifier: identifier}} }
	tests := []struct {
		name string
		p    core.Purchase
		want string
	}{
		{"from the subscription", core.Purchase{Subscriptions: []core.PurchaseSubscription{yearly()}}, "1-year"},
		{"unit in lower case", core.Purchase{Subscriptions: []core.PurchaseSubscription{{FrequencyInterval: 6, FrequencyUnit: "Month"}}}, "6-month"},
		{"the subscription wins over the identifier", core.Purchase{
			Subscriptions: []core.PurchaseSubscription{monthly()}, Plans: plan("nordvpn_year_1_0")}, "1-month"},
		{"several subscriptions: the first complete one", core.Purchase{Subscriptions: []core.PurchaseSubscription{
			{FrequencyInterval: 0, FrequencyUnit: "year"},
			{FrequencyInterval: 1, FrequencyUnit: ""},
			monthly(),
			yearly(),
		}}, "1-month"},
		{"no subscription: from the identifier", core.Purchase{Plans: plan("nordvpn_year_1_0")}, "1-year"},
		{"identifier with months", core.Purchase{Plans: plan("nordvpn_month_1_0")}, "1-month"},
		{"identifier with more than one unit", core.Purchase{Plans: plan("nordsec_bundle_basic_year_2_0")}, "2-year"},
		{"identifier without a length", core.Purchase{Plans: plan("special_offer")}, "unknown"},
		{"nothing at all", core.Purchase{}, "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := planLength(tt.p); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPlanType(t *testing.T) {
	plans := func(types ...string) core.Purchase {
		p := core.Purchase{}
		for _, ty := range types {
			p.Plans = append(p.Plans, core.PurchasePlan{Type: ty})
		}
		return p
	}
	tests := []struct {
		name string
		p    core.Purchase
		want string
	}{
		{"lower case", plans("WEB"), "web"},
		{"same type twice: once", plans("WEB", "web"), "web"},
		{"different types: sorted, joined with +", plans("WEB", "APP"), "app+web"},
		{"empty type ignored", plans("", "WEB"), "web"},
		{"no type", plans(""), "unknown"},
		{"no plans", core.Purchase{}, "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := planType(tt.p); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFirstPaymentAt(t *testing.T) {
	p := core.Purchase{Payments: []core.PurchasePayment{
		{CreatedAt: "2026-03-13 10:14:45"},
		{CreatedAt: "not a date"}, // skipped
		{CreatedAt: "2025-03-12 12:06:15"},
	}}
	got, ok := firstPaymentAt(p)
	if !ok || got.Format("2006-01-02 15:04:05") != "2025-03-12 12:06:15" {
		t.Errorf("got %v, %v; want the earliest valid payment", got, ok)
	}

	if _, ok := firstPaymentAt(core.Purchase{}); ok {
		t.Error("no payments: want false")
	}
	if _, ok := firstPaymentAt(core.Purchase{Payments: []core.PurchasePayment{{CreatedAt: ""}}}); ok {
		t.Error("only unreadable dates: want false")
	}
}

func TestCompareAge(t *testing.T) {
	older := dipPurchase(50, "done", "2024-01-01 00:00:00")
	newer := dipPurchase(10, "done", "2025-01-01 00:00:00")
	unpaidLow := dipPurchase(5, "done", "")
	unpaidHigh := dipPurchase(7, "done", "")
	samePaymentLowID := dipPurchase(3, "done", "2024-01-01 00:00:00")

	tests := []struct {
		name string
		a, b core.Purchase
		want int
	}{
		{"payment date wins over a lower id", older, newer, -1},
		{"reversed", newer, older, 1},
		{"no payments: by id", unpaidLow, unpaidHigh, -1},
		{"one without payment: by id", unpaidLow, older, -1},
		{"same payment time: by id", samePaymentLowID, older, -1},
		{"same order", older, older, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := compareAge(tt.a, tt.b); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

var testNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func TestDedicatedIPServerIDs(t *testing.T) {
	dip := func(serverIDs ...int64) core.ServiceData {
		s := core.ServiceData{
			ExpiresAt: "2027-03-13 00:00:00",
			Service:   core.Service{ID: serviceIDDedicatedIP, Name: "Dedicated IP"},
		}
		for _, id := range serverIDs {
			s.Details.Servers = append(s.Details.Servers, core.ServiceServer{ID: id})
		}
		return s
	}
	expiredDip := func(serverIDs ...int64) core.ServiceData {
		s := dip(serverIDs...)
		s.ExpiresAt = "2026-03-12 12:06:17"
		return s
	}
	other := func(serviceID int64, serverIDs ...int64) core.ServiceData {
		s := dip(serverIDs...)
		s.Service = core.Service{ID: serviceID, Name: "Other"}
		return s
	}
	const vpn, meshnet = 1, 19

	tests := []struct {
		name     string
		services core.ServicesResponse
		want     []int64
	}{
		{"empty response", nil, nil},
		{"no Dedicated IP", core.ServicesResponse{other(vpn), other(meshnet)}, nil},
		{"Dedicated IP without servers", core.ServicesResponse{dip()}, nil},
		{"several Dedicated IPs, response order", core.ServicesResponse{dip(30), other(vpn), dip(10, 20)}, []int64{30, 10, 20}},
		{"servers of other services are ignored", core.ServicesResponse{other(vpn, 99), dip(10)}, []int64{10}},
		{"expired Dedicated IPs are ignored", core.ServicesResponse{expiredDip(10), dip(20)}, []int64{20}},
		{"only expired: nothing", core.ServicesResponse{expiredDip(10)}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dedicatedIPServerIDs(tt.services, testNow); !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsServiceActive(t *testing.T) {
	service := func(expiresAt string) core.ServiceData {
		return core.ServiceData{ExpiresAt: expiresAt}
	}
	tests := []struct {
		name string
		s    core.ServiceData
		want bool
	}{
		{"expires later", service("2027-03-13 10:14:46"), true},
		{"expired", service("2026-03-12 12:06:17"), false},
		{"expires right now: not active", service("2026-11-29 12:00:00"), false},
		{"one second left", service("2026-11-29 12:00:01"), true},
		{"no expiry", service(""), false},
		{"unreadable expiry", service("soon"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isServiceActive(tt.s, testNow); got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDipCountryActivated(t *testing.T) {
	active := func(serverIDs ...int64) core.ServiceData {
		s := core.ServiceData{
			ExpiresAt: "2027-03-13 00:00:00",
			Service:   core.Service{ID: serviceIDDedicatedIP},
		}
		for _, id := range serverIDs {
			s.Details.Servers = append(s.Details.Servers, core.ServiceServer{ID: id})
		}
		return s
	}
	expired := active(4)
	expired.ExpiresAt = "2026-01-01 00:00:00"

	servers := []core.Server{
		server(1, "US"),
		server(2, "fr"),
		server(3, " ro "),
		server(4, "AT"),
		server(5, ""),
		{ID: 6}, // no locations
	}
	lookup := countriesByServer(servers)

	tests := []struct {
		name     string
		services core.ServicesResponse
		want     string
		wantErr  string
	}{
		{name: "no Dedicated IP", services: nil, want: ""},
		{name: "response order, repeats kept", services: core.ServicesResponse{active(1), active(1, 2)}, want: "US,US,FR"},
		{name: "expired ones are left out", services: core.ServicesResponse{expired, active(3)}, want: "RO"},
		{name: "server not in the list", services: core.ServicesResponse{active(1, 99)}, wantErr: "country of server 99: not in the server list"},
		{name: "server without locations", services: core.ServicesResponse{active(6)}, wantErr: "country of server 6: no countries in specified location"},
		{name: "empty code", services: core.ServicesResponse{active(5)}, wantErr: "country of server 5: empty code"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dipCountryActivated(tt.services, testNow, lookup)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func server(id int64, countryCode string) core.Server {
	return core.Server{
		ID:        id,
		Locations: core.Locations{{Country: core.Country{Code: countryCode}}},
	}
}

func day(t *testing.T, createdAt string) string {
	t.Helper()
	at, err := time.Parse(internal.ServerDateFormat, createdAt)
	if err != nil {
		t.Fatal(err)
	}
	return at.Format(internal.YearMonthDateFormat)
}

func csPurchase(planID int64, sub core.PurchaseSubscription, payments ...core.PurchasePayment) core.Purchase {
	for i := range payments {
		payments[i].SubscriptionID = sub.ID
	}
	return core.Purchase{
		Order:         core.PurchaseOrder{ID: planID, Status: orderStatusActive},
		Plans:         []core.PurchasePlan{{ID: planID, Type: "WEB"}},
		Subscriptions: []core.PurchaseSubscription{sub},
		Payments:      payments,
	}
}

func csInactive(p core.Purchase, status string) core.Purchase {
	p.Order.Status = status
	return p
}

func csPayment(id int64, createdAt, status string) core.PurchasePayment {
	return core.PurchasePayment{ID: id, CreatedAt: createdAt, Status: status, Amount: "9.99", Currency: "EUR", Provider: "stripe"}
}

var (
	csYearly  = core.PurchaseSubscription{ID: 100, FrequencyInterval: 1, FrequencyUnit: "year", Status: "active", MerchantID: "25"}
	csMonthly = core.PurchaseSubscription{ID: 200, FrequencyInterval: 1, FrequencyUnit: "month", Status: "cancelled", MerchantID: "3"}
)

func TestCurrentSubscription(t *testing.T) {
	tests := []struct {
		name      string
		purchases []core.Purchase
		want      CurrentSubscription
	}{
		{
			name:      "one payment in all orders: new customer",
			purchases: []core.Purchase{csPurchase(183, csYearly, csPayment(1, "2026-01-01 10:00:00", "authorized"))},
			want: CurrentSubscription{
				PaymentDate: "2026-01-01 10:00:00", PaymentAmount: "9.99", PaymentCurrency: "EUR",
				PaymentProvider: "stripe", PaymentStatus: "authorized", IsNewCustomer: true,
				PlanID: 183, PlanType: "WEB",
				FrequencyInterval: 1, FrequencyUnit: "year", SubscriptionStatus: "active", MerchantID: 25,
			},
		},
		{
			name: "a newer payment of a finished order is not the current one",
			purchases: []core.Purchase{
				csPurchase(1, csYearly, csPayment(10, "2025-05-01 10:00:00", "authorized")),
				csInactive(csPurchase(2, csMonthly, csPayment(20, "2026-05-01 10:00:00", "authorized")), "done"),
			},
			want: CurrentSubscription{
				PaymentDate: "2025-05-01 10:00:00", PaymentAmount: "9.99", PaymentCurrency: "EUR",
				PaymentProvider: "stripe", PaymentStatus: "authorized", IsNewCustomer: false, // two payments in all
				PlanID: 1, PlanType: "WEB",
				FrequencyInterval: 1, FrequencyUnit: "year", SubscriptionStatus: "active", MerchantID: 25,
			},
		},
		{
			name: "newest across active orders, whatever their order",
			purchases: []core.Purchase{
				csPurchase(2, csMonthly, csPayment(20, "2026-05-01 10:00:00", "authorized")),
				csPurchase(1, csYearly, csPayment(10, "2025-05-01 10:00:00", "authorized")),
			},
			want: CurrentSubscription{
				PaymentDate: "2026-05-01 10:00:00", PaymentAmount: "9.99", PaymentCurrency: "EUR",
				PaymentProvider: "stripe", PaymentStatus: "authorized", IsNewCustomer: false,
				PlanID: 2, PlanType: "WEB",
				FrequencyInterval: 1, FrequencyUnit: "month", SubscriptionStatus: "cancelled", MerchantID: 3,
			},
		},
		{
			name: "same time: the higher payment id",
			purchases: []core.Purchase{
				csPurchase(2, csMonthly, csPayment(21, "2026-05-01 10:00:00", "authorized")),
				csPurchase(1, csYearly, csPayment(20, "2026-05-01 10:00:00", "authorized")),
			},
			want: CurrentSubscription{
				PaymentDate: "2026-05-01 10:00:00", PaymentAmount: "9.99", PaymentCurrency: "EUR",
				PaymentProvider: "stripe", PaymentStatus: "authorized",
				PlanID: 2, PlanType: "WEB",
				FrequencyInterval: 1, FrequencyUnit: "month", SubscriptionStatus: "cancelled", MerchantID: 3,
			},
		},
		{
			name: "payment with an unreadable date is skipped (and not counted)",
			purchases: []core.Purchase{csPurchase(1, csYearly,
				csPayment(1, "2026-01-01 10:00:00", "authorized"),
				csPayment(2, "tomorrow", "authorized"),
			)},
			want: CurrentSubscription{
				PaymentDate: "2026-01-01 10:00:00", PaymentAmount: "9.99", PaymentCurrency: "EUR",
				PaymentProvider: "stripe", PaymentStatus: "authorized", IsNewCustomer: true,
				PlanID: 1, PlanType: "WEB",
				FrequencyInterval: 1, FrequencyUnit: "year", SubscriptionStatus: "active", MerchantID: 25,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.want.PaymentDate = day(t, tt.want.PaymentDate)
			got, err := currentSubscription(tt.purchases)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestCurrentSubscription_Subscription(t *testing.T) {
	t.Run("the subscription of the payment, not the first one", func(t *testing.T) {
		p := csPurchase(1, csYearly, csPayment(1, "2026-01-01 10:00:00", "authorized"))
		p.Subscriptions = []core.PurchaseSubscription{csYearly, csMonthly}
		p.Payments[0].SubscriptionID = csMonthly.ID
		got, err := currentSubscription([]core.Purchase{p})
		if err != nil {
			t.Fatal(err)
		}
		if got.FrequencyUnit != "month" || got.MerchantID != 3 || got.SubscriptionStatus != "cancelled" {
			t.Fatalf("got %+v, want subscription 200", got)
		}
	})

	t.Run("no subscription for the payment: payment and plan only", func(t *testing.T) {
		p := csPurchase(1, csYearly, csPayment(1, "2026-01-01 10:00:00", "authorized"))
		p.Payments[0].SubscriptionID = 999
		got, err := currentSubscription([]core.Purchase{p})
		if err != nil {
			t.Fatal(err)
		}
		if got.PlanID != 1 || got.PaymentAmount != "9.99" {
			t.Fatalf("payment and plan: got %+v", got)
		}
		if got.FrequencyInterval != 0 || got.FrequencyUnit != "" || got.SubscriptionStatus != "" || got.MerchantID != 0 {
			t.Fatalf("subscription fields: got %+v, want empty", got)
		}
	})

	t.Run("no merchant id: 0", func(t *testing.T) {
		sub := csYearly
		sub.MerchantID = ""
		got, err := currentSubscription([]core.Purchase{csPurchase(1, sub, csPayment(1, "2026-01-01 10:00:00", "authorized"))})
		if err != nil || got.MerchantID != 0 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})

	t.Run("purchase without plans: plan fields empty", func(t *testing.T) {
		p := csPurchase(1, csYearly, csPayment(1, "2026-01-01 10:00:00", "authorized"))
		p.Plans = nil
		got, err := currentSubscription([]core.Purchase{p})
		if err != nil || got.PlanID != 0 || got.PlanType != "" || got.FrequencyUnit != "year" {
			t.Fatalf("got %+v, %v", got, err)
		}
	})

	t.Run("largest int32 values are fine", func(t *testing.T) {
		sub := csYearly
		sub.MerchantID = "2147483647"
		sub.FrequencyInterval = math.MaxInt32
		got, err := currentSubscription([]core.Purchase{csPurchase(math.MaxInt32, sub, csPayment(1, "2026-01-01 10:00:00", "authorized"))})
		if err != nil || got.PlanID != math.MaxInt32 || got.MerchantID != math.MaxInt32 || got.FrequencyInterval != math.MaxInt32 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})

	t.Run("the input is not reordered", func(t *testing.T) {
		ps := []core.Purchase{
			csPurchase(1, csYearly, csPayment(10, "2025-05-01 10:00:00", "authorized")),
			csPurchase(2, csMonthly, csPayment(20, "2026-05-01 10:00:00", "authorized")),
		}
		if _, err := currentSubscription(ps); err != nil {
			t.Fatal(err)
		}
		if ps[0].Plans[0].ID != 1 || ps[1].Plans[0].ID != 2 {
			t.Fatal("purchases were reordered")
		}
	})
}

func TestCurrentSubscription_Errors(t *testing.T) {
	valid := csPayment(1, "2026-01-01 10:00:00", "authorized")
	tests := []struct {
		name      string
		purchases []core.Purchase
		wantErr   string
	}{
		{"no purchases", nil, "no payment in an active order"},
		{"no payments", []core.Purchase{csPurchase(1, csYearly)}, "no payment in an active order"},
		{"only unreadable dates", []core.Purchase{csPurchase(1, csYearly,
			csPayment(2, "bad date", "authorized"),
		)}, "no payment in an active order"},
		{"payments only in finished orders", []core.Purchase{
			csInactive(csPurchase(1, csYearly, valid), "done"),
			csInactive(csPurchase(2, csYearly, csPayment(2, "2025-01-01 10:00:00", "authorized")), "canceled"),
		}, "no payment in an active order"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := currentSubscription(tt.purchases)
			if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
			if got != (CurrentSubscription{}) {
				t.Fatalf("on error got %+v, want an empty CurrentSubscription", got)
			}
		})
	}
}

func TestConvertToInt32(t *testing.T) {
	tests := []struct {
		in      int64
		want    int32
		wantErr bool
	}{
		{0, 0, false},
		{8856, 8856, false},
		{-25, -25, false},
		{math.MaxInt32, math.MaxInt32, false},
		{math.MinInt32, math.MinInt32, false},
		{math.MaxInt32 + 1, 0, true},
		{math.MinInt32 - 1, 0, true},
		{math.MaxInt64, 0, true},
	}
	for _, tt := range tests {
		got, err := convertToInt32(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("convertToInt32(%d) = %d, %v; want %d, error %v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
	if _, err := convertToInt32(3_000_000_000); err == nil || err.Error() != "3000000000 does not fit in int32" {
		t.Errorf("error message: %v", err)
	}
}
