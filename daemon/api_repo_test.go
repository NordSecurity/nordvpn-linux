package daemon

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/core"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createGzipResponse(content string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.Write([]byte(content))
	gz.Close()
	return buf.Bytes()
}

func TestDebianFileList(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name           string
		debArch        string
		serverResponse string
		statusCode     int
		expectError    bool
		errorContains  string
	}{
		{
			name:           "successful amd64 request",
			debArch:        "amd64",
			serverResponse: "Package: nordvpn\nVersion: 3.16.5\nArchitecture: amd64\n",
			statusCode:     http.StatusOK,
			expectError:    false,
		},
		{
			name:           "successful arm64 request",
			debArch:        "arm64",
			serverResponse: "Package: nordvpn\nVersion: 3.16.5\nArchitecture: arm64\n",
			statusCode:     http.StatusOK,
			expectError:    false,
		},
		{
			name:           "server returns 404",
			debArch:        "amd64",
			serverResponse: "Not Found",
			statusCode:     http.StatusNotFound,
			expectError:    true,
			errorContains:  "Not Found",
		},
		{
			name:           "server returns 500",
			debArch:        "amd64",
			serverResponse: "Internal Server Error",
			statusCode:     http.StatusInternalServerError,
			expectError:    true,
			errorContains:  "Internal Server Error",
		},
		{
			name:           "empty response",
			debArch:        "amd64",
			serverResponse: "",
			statusCode:     http.StatusOK,
			expectError:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				expectedPath := fmt.Sprintf(core.DebFileinfoURLFormat, core.RepoTypeProduction, tt.debArch)

				assert.Equal(t, expectedPath, r.URL.Path)
				assert.Equal(t, "gzip, deflate", r.Header.Get("Accept-Encoding"))

				w.WriteHeader(tt.statusCode)
				if tt.statusCode >= 400 {
					w.Write([]byte(`{"errors": {"code": 0, "message": "error"}}`))
				} else {
					w.Header().Set("Content-Encoding", "gzip")
					w.Write(createGzipResponse(tt.serverResponse))
				}
			}))
			defer server.Close()

			api := NewRepoAPI(
				"test-user-agent",
				server.URL,
				"1.0.0",
				internal.Development,
				"deb",
				"",
				tt.debArch,
				"",
				http.DefaultClient,
			)

			result, err := api.debianFileList()

			if tt.expectError {
				assert.Error(t, err)
				if tt.errorContains != "" {
					assert.Contains(t, err.Error(), tt.errorContains)
				}
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.serverResponse, string(result))
			}
		})
	}
}

func TestRepoFileList_ArchNotSet(t *testing.T) {
	category.Set(t, category.Unit)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s", r.URL.Path)
	}))
	defer server.Close()

	api := NewRepoAPI("test-user-agent", server.URL, "1.0.0", internal.Development, "", "riscv64", "", "",
		http.DefaultClient)

	result, err := api.debianFileList()
	assert.ErrorContains(t, err, `deb repository architecture is not set for build architecture "riscv64"`)
	assert.Nil(t, result)

	result, err = api.rpmFileList()
	assert.ErrorContains(t, err, `rpm repository architecture is not set for build architecture "riscv64"`)
	assert.Nil(t, result)
}

func TestRepoAPI_Versions(t *testing.T) {
	category.Set(t, category.Unit)

	debPath := fmt.Sprintf(core.DebFileinfoURLFormat, core.RepoTypeProduction, "arm64")
	repomdPath := fmt.Sprintf(core.RpmRepoMdURLFormat, core.RepoTypeProduction, "aarch64", core.RpmRepoMdURL)
	filelistsPath := fmt.Sprintf(core.RpmRepoMdURLFormat, core.RepoTypeProduction, "aarch64",
		"1234567890-filelists.xml.gz")
	responses := map[string]string{
		debPath: "Package: nordvpn\nVersion: 1.33.7\nArchitecture: arm64\n",
		repomdPath: `<repomd xmlns="http://linux.duke.edu/metadata/repo">
  <data type="filelists">
    <location href="repodata/1234567890-filelists.xml.gz"/>
  </data>
</repomd>`,
		filelistsPath: `<filelists xmlns="http://linux.duke.edu/metadata/filelists">
<package name="nordvpn" arch="aarch64">
  <version epoch="0" ver="9.9.9" rel="1"/>
</package>
</filelists>`,
	}

	tests := []struct {
		name             string
		packageType      internal.PackageType
		failingPath      string
		expectedVersions []string
		expectedErr      string
	}{
		{
			name:             "deb",
			packageType:      internal.PackageTypeDeb,
			expectedVersions: []string{"1.33.7-0"},
		},
		{
			name:             "rpm",
			packageType:      internal.PackageTypeRpm,
			expectedVersions: []string{"9.9.9-1"},
		},
		{
			name:             "unknown falls back to deb",
			packageType:      internal.PackageTypeUnknown,
			expectedVersions: []string{"1.33.7-0"},
		},
		{
			name:        "deb request failure",
			packageType: internal.PackageTypeDeb,
			failingPath: debPath,
			expectedErr: "failed to fetch debian fileinfo",
		},
		{
			name:        "rpm request failure",
			packageType: internal.PackageTypeRpm,
			failingPath: filelistsPath,
			expectedErr: "failed to fetch rpm fileinfo",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, ok := responses[r.URL.Path]
				if !ok || r.URL.Path == tt.failingPath {
					w.WriteHeader(http.StatusNotFound)
					w.Write([]byte(`{"errors": {"code": 0, "message": "error"}}`))
					return
				}
				w.Header().Set("Content-Encoding", "gzip")
				w.Write(createGzipResponse(body))
			}))
			defer server.Close()

			api := NewRepoAPI("test-user-agent", server.URL, "1.0.0", internal.Development, tt.packageType,
				"", "arm64", "aarch64", http.DefaultClient)

			versions, err := api.Versions()

			if tt.expectedErr != "" {
				assert.ErrorContains(t, err, tt.expectedErr)
				assert.Nil(t, versions)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedVersions, versions)
		})
	}
}

func TestDebianFileList_NetworkError(t *testing.T) {
	category.Set(t, category.Unit)

	api := NewRepoAPI(
		"test-user-agent",
		"http://invalid-url-that-does-not-exist.local",
		"1.0.0",
		internal.Development,
		"deb",
		"",
		"amd64",
		"",
		http.DefaultClient,
	)

	result, err := api.debianFileList()

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to fetch debian fileinfo")
	assert.Nil(t, result)
}

func TestRpmFileList(t *testing.T) {
	category.Set(t, category.Unit)

	repomdContent := `<?xml version="1.0" encoding="UTF-8"?>
<repomd xmlns="http://linux.duke.edu/metadata/repo">
  <data type="filelists">
    <location href="repodata/1234567890-filelists.xml.gz"/>
  </data>
</repomd>`

	filelistContent := `<?xml version="1.0" encoding="UTF-8"?>
<filelists xmlns="http://linux.duke.edu/metadata/filelists">
  <package name="nordvpn">
    <version ver="3.16.5"/>
    <file>/usr/bin/nordvpn</file>
  </package>
</filelists>`

	tests := []struct {
		name             string
		rpmArch          string
		filelistResponse string
		filelistStatus   int
		expectError      bool
		errorContains    string
	}{
		{
			name:             "successful x86_64 request",
			rpmArch:          "x86_64",
			filelistResponse: filelistContent,
			filelistStatus:   http.StatusOK,
			expectError:      false,
		},
		{
			name:             "successful aarch64 request",
			rpmArch:          "aarch64",
			filelistResponse: filelistContent,
			filelistStatus:   http.StatusOK,
			expectError:      false,
		},
		{
			name:             "filelist 404 error",
			rpmArch:          "x86_64",
			filelistResponse: "Not Found",
			filelistStatus:   http.StatusNotFound,
			expectError:      true,
			errorContains:    "Not Found",
		},
		{
			name:             "filelist 500 error",
			rpmArch:          "x86_64",
			filelistResponse: "Internal Server Error",
			filelistStatus:   http.StatusInternalServerError,
			expectError:      true,
			errorContains:    "Internal Server Error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requestCount := 0

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestCount++

				if requestCount == 1 { //nolint:staticcheck
					// First request is always for repomd.xml
					assert.Equal(t, fmt.Sprintf(core.RpmRepoMdURLFormat, core.RepoTypeProduction,
						tt.rpmArch, core.RpmRepoMdURL), r.URL.Path)
					w.Header().Set("Content-Encoding", "gzip")
					w.WriteHeader(http.StatusOK)
					w.Write(createGzipResponse(repomdContent))
				} else if requestCount == 2 {
					// Second request for filelists.xml.gz
					assert.Equal(t, fmt.Sprintf(core.RpmRepoMdURLFormat, core.RepoTypeProduction,
						tt.rpmArch, "1234567890-filelists.xml.gz"), r.URL.Path)

					w.WriteHeader(tt.filelistStatus)
					if tt.filelistStatus >= 400 {
						w.Write([]byte(`{"errors": {"code": 0, "message": "error"}}`))
					} else {
						w.Header().Set("Content-Encoding", "gzip")
						w.Write(createGzipResponse(tt.filelistResponse))
					}
				}
			}))
			defer server.Close()

			api := NewRepoAPI(
				"test-user-agent",
				server.URL,
				"1.0.0",
				internal.Development,
				"rpm",
				"",
				"",
				tt.rpmArch,
				http.DefaultClient,
			)

			result, err := api.rpmFileList()

			if tt.expectError {
				assert.Error(t, err)
				if tt.errorContains != "" {
					assert.Contains(t, err.Error(), tt.errorContains)
				}
			} else {
				assert.NoError(t, err)
				if tt.filelistResponse != "" {
					assert.Equal(t, tt.filelistResponse, string(result))
				}
			}
		})
	}
}

func repoArchs(t *testing.T) (deb []string, rpm []string) {
	t.Helper()
	out, err := exec.Command("bash", "-c",
		`set -eu; source ../ci/archs.sh; for a in "${ARCHS[@]}"; do echo "$a ${ARCHS_DEB[$a]} ${ARCHS_RPM[$a]}"; done`,
	).CombinedOutput()
	require.NoError(t, err, string(out))

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	require.NotEmpty(t, lines)
	for _, line := range lines {
		fields := strings.Fields(line)
		require.Len(t, fields, 3, "build architecture without repository architecture: %q", line)
		deb = append(deb, fields[1])
		rpm = append(rpm, fields[2])
	}
	return deb, rpm
}

func TestDebianFileList_RealURL(t *testing.T) {
	category.Set(t, category.Integration)

	debArchs, _ := repoArchs(t)
	for _, arch := range debArchs {
		t.Run(arch, func(t *testing.T) {
			testDebianFileListRealURL(t, arch)
		})
	}
}

func testDebianFileListRealURL(t *testing.T, arch string) {
	api := NewRepoAPI(
		"nordvpn-test/1.0.0",
		"https://repo.nordvpn.com",
		"1.0.0",
		internal.Production,
		"deb",
		"",
		arch,
		"",
		http.DefaultClient,
	)

	result, err := api.debianFileList()

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.NotEmpty(t, result)

	content := string(result)

	assert.Contains(t, content, "Package: nordvpn")
	assert.Contains(t, content, "Version:")
	assert.Contains(t, content, "Architecture:")
	assert.Contains(t, content, "Maintainer:")
	assert.Contains(t, content, "Description:")

	// Verify it contains multiple package entries (should have multiple versions)
	packageCount := strings.Count(content, "Package: nordvpn")
	assert.Greater(t, packageCount, 0, "Should contain at least one package entry")

	versions := ParseDebianVersions(result)
	assert.Greater(t, len(versions), 0, "Should contain at least one version entry")
}

func TestRpmFileList_RealURL(t *testing.T) {
	category.Set(t, category.Integration)

	_, rpmArchs := repoArchs(t)
	for _, arch := range rpmArchs {
		t.Run(arch, func(t *testing.T) {
			testRpmFileListRealURL(t, arch)
		})
	}
}

func testRpmFileListRealURL(t *testing.T, arch string) {
	api := NewRepoAPI(
		"nordvpn-test/1.0.0",
		"https://repo.nordvpn.com",
		"1.0.0",
		internal.Production,
		"rpm",
		"",
		"",
		arch,
		http.DefaultClient,
	)

	result, err := api.rpmFileList()

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.NotEmpty(t, result)

	content := string(result)

	assert.Contains(t, content, "<?xml")
	assert.Contains(t, content, "<filelists")
	assert.Contains(t, content, "nordvpn")
	assert.Contains(t, content, "</filelists>")

	packageCount := strings.Count(content, "<package ")
	assert.Greater(t, packageCount, 0, "Should contain at least one package entry")

	versions := ParseRpmVersions(result)
	assert.Greater(t, len(versions), 0, "Should contain at least one version entry")
}
