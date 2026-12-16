package daemon

import (
	"context"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/NordSecurity/nordvpn-linux/test/mock"
	analyticsMock "github.com/NordSecurity/nordvpn-linux/test/mock/events"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// consentAtInitAnalytics records the saved consent when Init is called. Moose needs it to still be undefined on the first consent.
type consentAtInitAnalytics struct {
	*analyticsMock.Analytics
	cm            *mock.ConfigManager
	consentAtInit config.AnalyticsConsent
}

func (a *consentAtInitAnalytics) Init(consent config.AnalyticsConsent) error {
	a.consentAtInit = a.cm.Cfg.AnalyticsConsent
	return a.Analytics.Init(consent)
}

func TestSetAnalytics_InitRunsBeforeConsentIsSaved(t *testing.T) {
	category.Set(t, category.Unit)

	cm := mock.NewMockConfigManager()
	inner := analyticsMock.NewAnalytics(config.ConsentUndefined)
	analytics := &consentAtInitAnalytics{Analytics: &inner, cm: cm, consentAtInit: config.ConsentGranted}
	r := RPC{analytics: analytics, cm: cm}

	resp, err := r.SetAnalytics(context.Background(), &pb.SetGenericRequest{Enabled: false})

	require.NoError(t, err)
	assert.Equal(t, internal.CodeSuccess, resp.Type)
	assert.Equal(t, config.ConsentUndefined, analytics.consentAtInit, "Init must run before consent is saved, or moose misses the first consent")
	assert.Equal(t, config.ConsentDenied, cm.Cfg.AnalyticsConsent)
}

func TestSetConsentGranted_InitRunsBeforeConsentIsSaved(t *testing.T) {
	category.Set(t, category.Unit)

	cm := mock.NewMockConfigManager()
	inner := analyticsMock.NewAnalytics(config.ConsentUndefined)
	analytics := &consentAtInitAnalytics{Analytics: &inner, cm: cm, consentAtInit: config.ConsentDenied}
	acc := &AnalyticsConsentChecker{analytics: analytics, cm: cm}

	require.NoError(t, acc.setConsentGranted())

	assert.Equal(t, config.ConsentUndefined, analytics.consentAtInit, "Init must run before consent is saved, or moose misses the first consent")
	assert.Equal(t, config.ConsentGranted, cm.Cfg.AnalyticsConsent)
}
