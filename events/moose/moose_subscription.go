//go:build moose

package moose

import (
	"fmt"
	"math"
	moose "moose/events"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/core"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/log"
)

// NotifyPurchases is the handler of the purchases events
func (s *Subscriber) NotifyPurchases(purchases []core.Purchase) error {
	cfg, err := s.getConfig()
	if err != nil {
		return fmt.Errorf("loading config for subscription data: %w", err)
	}

	if cfg.AnalyticsConsent == config.ConsentUndefined {
		return nil
	}

	var e AccError
	formattedData := formatPurchases(purchases)
	e.Add("setting subscription history", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionHistory(formattedData)))

	dipFields := computeDipFields(purchases)
	e.Add("setting dip is first subscription", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateDipIsFirstSubscription(dipFields.IsFirstSubscription)))
	e.Add("setting dip plan length", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateDipPlanLength(dipFields.PlanLength)))
	e.Add("setting dip plan type", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateDipPlanType(dipFields.PlanType)))
	e.Add("setting dip is active", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateDipIsActive(int32(dipFields.IsActive))))

	currentSubscription, err := currentSubscription(purchases)
	if err != nil {
		e.AddWithoutMessage(err)
		return e.Err()
	}
	e.Add("setting subscription activation date", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateActivationDate(currentSubscription.PaymentDate)))
	e.Add("setting subscription frequency interval", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateFrequencyInterval(currentSubscription.FrequencyInterval)))
	e.Add("setting subscription frequency unit", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateFrequencyUnit(currentSubscription.FrequencyUnit)))
	e.Add("setting is new customer", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateIsNewCustomer(currentSubscription.IsNewCustomer)))
	e.Add("setting subscription merchant id", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateMerchantId(currentSubscription.MerchantID)))
	e.Add("setting subscription payment amount", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStatePaymentAmount(currentSubscription.PaymentAmount)))
	e.Add("setting subscription payment currency", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStatePaymentCurrency(currentSubscription.PaymentCurrency)))
	e.Add("setting subscription payment provider", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStatePaymentProvider(currentSubscription.PaymentProvider)))
	e.Add("setting subscription payment status", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStatePaymentStatus(currentSubscription.PaymentStatus)))
	e.Add("setting subscription status", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateSubscriptionStatus(currentSubscription.SubscriptionStatus)))
	if currentSubscription.PlanID != 0 {
		e.Add("setting subscription plan id", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStatePlanId(currentSubscription.PlanID)))
	}
	if currentSubscription.PlanType != "" {
		e.Add("setting subscription plan type", s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStatePlanType(currentSubscription.PlanType)))
	}

	return e.Err()
}

func (s *Subscriber) setDedicatedIPCountriesActivated(services core.ServicesResponse) error {
	if s.dm == nil {
		// There is no scenario where dm is nil except some tests
		return nil
	}
	servers := s.dm.GetServersData().Servers
	dipCountries, err := dipCountryActivated(services, time.Now().UTC(), countriesByServer(servers))
	if err != nil {
		return fmt.Errorf("dip countries: %w", err)
	}

	if err := s.response(moose.NordvpnappSetContextUserNordvpnappSubscriptionCurrentStateDipCountryActivated(dipCountries)); err != nil {
		return fmt.Errorf("setting dip country activated: %w", err)
	}
	return nil
}

// formats the purchases according to NordvpnappSetContextUserNordvpnappSubscriptionHistory documentation
func formatPurchases(purchases []core.Purchase) string {
	var elements []string

	for _, p := range purchases {
		var plan core.PurchasePlan
		if len(p.Plans) == 0 {
			log.Warn("formatting purchases: no plan in purchases")
			continue
		}
		if len(p.Plans) > 1 {
			log.Warn("formatting purchases: there are multiple plans, will use the first one")
		}
		plan = p.Plans[0]

		subsById := make(map[int64]core.PurchaseSubscription, len(p.Subscriptions))
		for _, s := range p.Subscriptions {
			subsById[s.ID] = s
		}

		for _, pay := range p.Payments {
			if !isAcceptedPaymentStatus(pay.Status) {
				continue
			}

			sub, ok := subsById[pay.SubscriptionID]
			if !ok {
				log.Warn("formatting purchases: no subscription for payment")
				continue
			}

			t, err := time.Parse(internal.ServerDateFormat, pay.CreatedAt)
			if err != nil {
				log.Warn("formatting purchases: bad created_at for payment", err)
				continue
			}

			element := strings.Join([]string{
				t.Format(internal.YearMonthDateFormat),
				strconv.FormatInt(plan.ID, 10),
				strconv.FormatInt(sub.FrequencyInterval, 10),
				sub.FrequencyUnit,
				plan.Type,
				pay.Status,
				pay.Amount,
				pay.Currency,
				pay.Provider,
			}, ":")

			elements = append(elements, element)
		}
	}

	return strings.Join(elements, ",")
}

const (
	serviceDedicatedIP         = "dedicated_ip"
	orderStatusActive          = "active"
	serviceIDDedicatedIP int64 = 11
)

type DipFields struct {
	IsFirstSubscription bool   `json:"dip_is_first_subscription"`
	PlanLength          string `json:"dip_plan_length"`
	PlanType            string `json:"dip_plan_type"`
	IsActive            int    `json:"dip_is_active"`
}

func computeDipFields(purchases []core.Purchase) DipFields {
	var dip []core.Purchase
	for _, p := range purchases {
		if hasService(p, serviceDedicatedIP) {
			dip = append(dip, p)
		}
	}
	slices.SortStableFunc(dip, compareAge)

	var active []core.Purchase
	for _, p := range dip {
		if isActive(p) {
			active = append(active, p)
		}
	}

	fields := DipFields{IsActive: len(active)}
	if len(active) > 0 {
		current := active[len(active)-1]
		fields.IsFirstSubscription = current.Order.ID == dip[0].Order.ID
	}

	lengths := make([]string, len(active))
	types := make([]string, len(active))
	for i, p := range active {
		lengths[i] = planLength(p)
		types[i] = planType(p)
	}
	fields.PlanLength = strings.Join(lengths, ",")
	fields.PlanType = strings.Join(types, ",")
	return fields
}

// hasService reports whether any plan of the purchase includes the service.
func hasService(p core.Purchase, identifier string) bool {
	for _, plan := range p.Plans {
		for _, s := range plan.Services {
			if s.Identifier == identifier {
				return true
			}
		}
	}
	return false
}

// isActive reports whether the order is in force.
func isActive(p core.Purchase) bool {
	return p.Order.Status == orderStatusActive
}

var planLengthInIdentifier = regexp.MustCompile(`_(day|week|month|year)_(\d+)_`)

// planLength is "<interval>-<unit>", e.g. "1-year"
// for orders without subscription, take it from the plan identifier (nordvpn_year_1_0).
func planLength(p core.Purchase) string {
	// usually there is only one subscription or none at all
	for _, s := range p.Subscriptions {
		if s.FrequencyInterval > 0 && s.FrequencyUnit != "" {
			return fmt.Sprintf("%d-%s", s.FrequencyInterval, strings.ToLower(s.FrequencyUnit))
		}
	}
	// when subscription is missing, try to take the length from the plan
	for _, plan := range p.Plans {
		if m := planLengthInIdentifier.FindStringSubmatch(plan.Identifier); m != nil {
			return m[2] + "-" + m[1]
		}
	}

	return "unknown"
}

// planType is the plan type in lower case, e.g. "web"
func planType(p core.Purchase) string {
	var types []string
	for _, plan := range p.Plans {
		if t := strings.ToLower(plan.Type); t != "" && !slices.Contains(types, t) {
			types = append(types, t)
		}
	}
	if len(types) == 0 {
		return "unknown"
	}
	slices.Sort(types)
	return strings.Join(types, "+")
}

// firstPaymentAt is the time of the order's first payment, if any.
func firstPaymentAt(p core.Purchase) (time.Time, bool) {
	var first time.Time
	found := false
	for _, pay := range p.Payments {
		t, err := time.Parse(internal.ServerDateFormat, pay.CreatedAt)
		if err != nil {
			continue
		}
		if !found || t.Before(first) {
			first, found = t, true
		}
	}
	return first, found
}

// compareAge orders purchases oldest first: by first payment when both have
// one, else by order id (ids grow over time).
func compareAge(a, b core.Purchase) int {
	ta, okA := firstPaymentAt(a)
	tb, okB := firstPaymentAt(b)
	if okA && okB && !ta.Equal(tb) {
		return ta.Compare(tb)
	}
	switch {
	case a.Order.ID < b.Order.ID:
		return -1
	case a.Order.ID > b.Order.ID:
		return 1
	}
	return 0
}

// dedicatedIPServerIDs extracts from services api response the dedicated ip server ids
func dedicatedIPServerIDs(services core.ServicesResponse, now time.Time) []int64 {
	var ids []int64
	for _, s := range services {
		if s.Service.ID != serviceIDDedicatedIP || !isServiceActive(s, now) {
			continue
		}
		for _, server := range s.Details.Servers {
			ids = append(ids, server.ID)
		}
	}
	return ids
}

// isServiceActive checks if the service hasn't expired
func isServiceActive(s core.ServiceData, now time.Time) bool {
	expires, err := time.Parse(internal.ServerDateFormat, s.ExpiresAt)
	if err != nil {
		return false
	}
	return now.Before(expires)
}

type countryLookup func(serverID int64) (string, error)

func countriesByServer(servers []core.Server) countryLookup {
	locations := make(map[int64]core.Locations, len(servers))
	for _, s := range servers {
		locations[s.ID] = s.Locations
	}
	return func(serverID int64) (string, error) {
		l, ok := locations[serverID]
		if !ok {
			return "", fmt.Errorf("not in the server list")
		}
		country, err := l.Country()
		if err != nil {
			return "", err
		}
		return country.Code, nil
	}
}

func dipCountryActivated(services core.ServicesResponse, now time.Time, lookup countryLookup) (string, error) {
	ids := dedicatedIPServerIDs(services, now)
	countries := make([]string, 0, len(ids))
	for _, id := range ids {
		raw, err := lookup(id)
		if err != nil {
			return "", fmt.Errorf("country of server %d: %w", id, err)
		}
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" {
			return "", fmt.Errorf("country of server %d: empty code", id)
		}
		countries = append(countries, code)
	}
	return strings.Join(countries, ","), nil
}

type CurrentSubscription struct {
	PaymentDate        string
	PaymentAmount      string
	PaymentCurrency    string
	PaymentProvider    string
	PaymentStatus      string
	IsNewCustomer      bool
	PlanID             int32
	PlanType           string
	FrequencyInterval  int32
	FrequencyUnit      string
	SubscriptionStatus string
	MerchantID         int32
}

// currentSubscription finds the newest valid payment across all purchases
// and returns it with its plan and subscription.
func currentSubscription(purchases []core.Purchase) (CurrentSubscription, error) {
	var (
		latest     *core.PurchasePayment
		latestAt   time.Time
		latestFrom core.Purchase
		payments   int
	)
	for _, p := range purchases {
		for i := range p.Payments {
			pay := &p.Payments[i]
			at, err := time.Parse(internal.ServerDateFormat, pay.CreatedAt)
			if err != nil {
				continue
			}
			payments++
			if !isActive(p) {
				continue
			}
			if latest == nil || at.After(latestAt) || (at.Equal(latestAt) && pay.ID > latest.ID) {
				latest, latestAt, latestFrom = pay, at, p
			}
		}
	}
	if latest == nil {
		return CurrentSubscription{}, fmt.Errorf("no payment in an active order")
	}

	cs := CurrentSubscription{
		PaymentDate:     latestAt.Format(internal.YearMonthDateFormat),
		PaymentAmount:   latest.Amount,
		PaymentCurrency: latest.Currency,
		PaymentProvider: latest.Provider,
		PaymentStatus:   latest.Status,
		IsNewCustomer:   payments == 1,
	}

	if len(latestFrom.Plans) > 0 {
		plan := latestFrom.Plans[0]
		id, err := convertToInt32(plan.ID)
		if err != nil {
			log.Moose.Warnf("plan id conversion to int32 failed: %w", err)
		} else {
			cs.PlanID = id
		}
		cs.PlanType = plan.Type
	}
	for _, s := range latestFrom.Subscriptions {
		if s.ID == latest.SubscriptionID {
			interval, err := convertToInt32(s.FrequencyInterval)
			if err != nil {
				log.Moose.Warnf("frequency interval conversion to int32 failed: %w", err)
			} else {
				cs.FrequencyInterval = interval
			}
			cs.FrequencyUnit = s.FrequencyUnit
			cs.SubscriptionStatus = s.Status
			if s.MerchantID != "" {
				id, err := strconv.ParseInt(s.MerchantID, 10, 32)
				if err != nil {
					log.Moose.Warnf("merchant id conversion to int32 failed: %w", err)
				} else {
					cs.MerchantID = int32(id)
				}
			}
			break
		}
	}
	return cs, nil
}

func convertToInt32(n int64) (int32, error) {
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, fmt.Errorf("%d does not fit in int32", n)
	}
	return int32(n), nil
}
