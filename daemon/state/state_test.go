package state

import (
	"testing"

	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatePublisher_DoneSubscribersRemoval(t *testing.T) {
	category.Set(t, category.Unit)

	state := NewState()
	state.AddSubscriber()
	eventsChan, doneChan := state.AddSubscriber()
	state.AddSubscriber()

	close(doneChan)

	state.AddSubscriber()

	_, isOpen := <-eventsChan
	assert.False(t, isOpen, "Event channel remains open for unsubscribed subscriber.")
	assert.Len(t, state.subscribers, 3, "Unexpected number of subscribers.")
}

func versionHealth(statusCode int64) *pb.VersionHealthStatus {
	return &pb.VersionHealthStatus{StatusCode: int32(statusCode)}
}

// receivedVersionHealth returns the status codes waiting for the subscriber, without blocking
func receivedVersionHealth(t *testing.T, stateChan <-chan any) []int64 {
	t.Helper()

	statusCodes := []int64{}
	for {
		select {
		case value := <-stateChan:
			healthStatus, ok := value.(*pb.VersionHealthStatus)
			require.True(t, ok, "unexpected value for the subscriber: %v", value)
			statusCodes = append(statusCodes, int64(healthStatus.StatusCode))
		default:
			return statusCodes
		}
	}
}

func TestStatePublisher_NewSubscriberStartsWithCurrentVersionHealth(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name      string
		published []int64
		expected  []int64
	}{
		{
			name:      "nothing before the first version check",
			published: []int64{},
			expected:  []int64{},
		},
		{
			name:      "outdated, published before subscribing",
			published: []int64{internal.CodeOutdated},
			expected:  []int64{internal.CodeOutdated},
		},
		{
			name:      "up to date, published before subscribing",
			published: []int64{internal.CodeSuccess},
			expected:  []int64{internal.CodeSuccess},
		},
		{
			name:      "only the latest status",
			published: []int64{internal.CodeOutdated, internal.CodeSuccess},
			expected:  []int64{internal.CodeSuccess},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			publisher := NewState()
			for _, statusCode := range test.published {
				publisher.SetVersionHealth(versionHealth(statusCode))
			}

			firstChan, _ := publisher.AddSubscriber()
			secondChan, _ := publisher.AddSubscriber()

			assert.Equal(t, test.expected, receivedVersionHealth(t, firstChan))
			assert.Equal(t, test.expected, receivedVersionHealth(t, secondChan))
		})
	}
}

func TestStatePublisher_SubscriberFromBeforeTheFirstVersionCheckGetsVersionHealth(t *testing.T) {
	category.Set(t, category.Unit)

	publisher := NewState()
	// the subscriber is added, but is not reading yet, as a client that is still being set up
	stateChan, _ := publisher.AddSubscriber()

	publisher.SetVersionHealth(versionHealth(internal.CodeOutdated))

	assert.Equal(t, []int64{internal.CodeOutdated}, receivedVersionHealth(t, stateChan))
}

func TestStatePublisher_VersionHealthNotifiedOnlyWhenItChanges(t *testing.T) {
	category.Set(t, category.Unit)

	publisher := NewState()
	publisher.SetVersionHealth(versionHealth(internal.CodeSuccess))
	stateChan, _ := publisher.AddSubscriber()
	require.Equal(t, []int64{internal.CodeSuccess}, receivedVersionHealth(t, stateChan))

	publisher.SetVersionHealth(versionHealth(internal.CodeOutdated))
	assert.Equal(t, []int64{internal.CodeOutdated}, receivedVersionHealth(t, stateChan), "a change is notified")

	publisher.SetVersionHealth(versionHealth(internal.CodeOutdated))
	assert.Empty(t, receivedVersionHealth(t, stateChan), "the same status again is not notified")

	publisher.SetVersionHealth(versionHealth(internal.CodeSuccess))
	assert.Equal(t, []int64{internal.CodeSuccess}, receivedVersionHealth(t, stateChan), "a change back is notified")
}
