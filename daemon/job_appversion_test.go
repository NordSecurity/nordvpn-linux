package daemon

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/core"
	daemonEvents "github.com/NordSecurity/nordvpn-linux/daemon/events"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/daemon/state"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const versionCheckDebArch = "amd64"

// fakeDebRepo is a debian package repository, a test can change the versions it lists between checks
type fakeDebRepo struct {
	url      string
	mu       sync.Mutex
	versions []string
}

func newFakeDebRepo(t *testing.T, versions ...string) *fakeDebRepo {
	t.Helper()

	repo := &fakeDebRepo{versions: versions}
	packageListPath := fmt.Sprintf(core.DebFileinfoURLFormat, core.RepoTypeProduction, versionCheckDebArch)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, packageListPath, r.URL.Path)
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(createGzipResponse(repo.packageList()))
	}))
	t.Cleanup(server.Close)
	repo.url = server.URL

	return repo
}

func (repo *fakeDebRepo) setVersions(versions ...string) {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	repo.versions = versions
}

// packageList returns the content of the debian Packages file for the listed versions
func (repo *fakeDebRepo) packageList() string {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	packages := []string{}
	for _, version := range repo.versions {
		pkg := fmt.Sprintf("Package: nordvpn\nVersion: %s\nArchitecture: %s\n", version, versionCheckDebArch)
		packages = append(packages, pkg)
	}
	return strings.Join(packages, "\n")
}

// newVersionCheckDataManager returns a data manager with no saved data that keeps its files in a temporary folder
func newVersionCheckDataManager(t *testing.T) *DataManager {
	t.Helper()

	dataDir := t.TempDir()
	return NewDataManager(
		filepath.Join(dataDir, "insights.dat"),
		filepath.Join(dataDir, "servers.dat"),
		filepath.Join(dataDir, "countries.dat"),
		filepath.Join(dataDir, "version.dat"),
		daemonEvents.NewDataUpdateEvents(),
	)
}

// newVersionCheck returns the version check of an app that runs runningVersion and reads the given repository
func newVersionCheck(
	runningVersion string,
	repo *fakeDebRepo,
	dm *DataManager,
	publisher *state.StatePublisher,
) func() {
	api := NewRepoAPI(
		"test-user-agent",
		repo.url,
		runningVersion,
		internal.Development,
		internal.PackageTypeDeb,
		"",
		versionCheckDebArch,
		"",
		http.DefaultClient,
	)
	return JobVersionCheck(dm, api, publisher)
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

func TestJobVersionCheck_NewerVersionInRepo_LateSubscriberGetsOutdated(t *testing.T) {
	category.Set(t, category.Unit)

	repo := newFakeDebRepo(t, "4.1.0", "4.3.0", "4.2.0", "4.2.1")
	dm := newVersionCheckDataManager(t)
	publisher := state.NewState()
	checkVersion := newVersionCheck("4.2.0", repo, dm, publisher)

	checkVersion()

	lateSubscriber, _ := publisher.AddSubscriber()
	assert.Equal(t, []int64{internal.CodeOutdated}, receivedVersionHealth(t, lateSubscriber))
	versionData := dm.GetVersionData()
	assert.True(t, versionData.newerVersionAvailable)
	// the repository lists no package revision, so the parser adds -0
	assert.Equal(t, "4.3.0-0", versionData.version.String())
}

func TestJobVersionCheck_NewerVersionAppearsLater_SubscribersGetOutdated(t *testing.T) {
	category.Set(t, category.Unit)

	repo := newFakeDebRepo(t, "4.2.0")
	dm := newVersionCheckDataManager(t)
	publisher := state.NewState()
	checkVersion := newVersionCheck("4.2.0", repo, dm, publisher)

	checkVersion()
	existingSubscriber, _ := publisher.AddSubscriber()
	assert.Equal(t, []int64{internal.CodeSuccess}, receivedVersionHealth(t, existingSubscriber),
		"up to date before the newer version appears")

	repo.setVersions("4.2.0", "4.3.0")
	checkVersion()

	assert.Equal(t, []int64{internal.CodeOutdated}, receivedVersionHealth(t, existingSubscriber),
		"the existing subscriber is notified of the change")
	newSubscriber, _ := publisher.AddSubscriber()
	assert.Equal(t, []int64{internal.CodeOutdated}, receivedVersionHealth(t, newSubscriber),
		"a new subscriber gets only the latest status")
	versionData := dm.GetVersionData()
	assert.True(t, versionData.newerVersionAvailable)
	assert.Equal(t, "4.3.0-0", versionData.version.String())
}
