package daemon

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/NordSecurity/nordvpn-linux/core"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/request"
)

type RepoAPI struct {
	userAgent   string
	baseURL     string
	version     string
	env         internal.Environment
	packageType internal.PackageType
	buildArch   string
	debArch     string
	rpmArch     string
	client      *http.Client
	sync.Mutex
}

type RepoAPIResponse struct {
	Headers http.Header
	Body    []byte
}

func NewRepoAPI(
	userAgent string,
	baseURL string,
	version string,
	env internal.Environment,
	packageType internal.PackageType,
	buildArch string,
	debArch string,
	rpmArch string,
	client *http.Client,
) *RepoAPI {
	return &RepoAPI{
		userAgent:   userAgent,
		baseURL:     baseURL,
		version:     version,
		env:         env,
		packageType: packageType,
		buildArch:   buildArch,
		debArch:     debArch,
		rpmArch:     rpmArch,
		client:      client,
	}
}

func (api *RepoAPI) Versions() ([]string, error) {
	if api.packageType == internal.PackageTypeRpm {
		data, err := api.rpmFileList()
		if err != nil {
			return nil, err
		}
		return ParseRpmVersions(data), nil
	}
	// deb is default, so for unknown package type we fallback to it
	data, err := api.debianFileList()
	if err != nil {
		return nil, err
	}
	return ParseDebianVersions(data), nil
}

func (api *RepoAPI) debianFileList() ([]byte, error) {
	if api.debArch == "" {
		return nil, fmt.Errorf("deb repository architecture is not set for build architecture %q", api.buildArch)
	}
	repoType := core.RepoTypeProduction

	resp, err := api.request(fmt.Sprintf(core.DebFileinfoURLFormat, repoType, api.debArch))
	if err != nil {
		return nil, fmt.Errorf("failed to fetch debian fileinfo: %w", err)
	}

	return resp.Body, nil
}

func (api *RepoAPI) rpmFileList() ([]byte, error) {
	if api.rpmArch == "" {
		return nil, fmt.Errorf("rpm repository architecture is not set for build architecture %q", api.buildArch)
	}
	repoType := core.RepoTypeProduction

	resp, err := api.request(fmt.Sprintf(core.RpmRepoMdURLFormat, repoType, api.rpmArch, core.RpmRepoMdURL))
	if err != nil {
		return nil, fmt.Errorf("failed to fetch repomd: %w", err)
	}

	filelistPattern := regexp.MustCompile(`/.*filelists\.xml\.gz`)
	filepath := strings.TrimLeft(filelistPattern.FindString(string(resp.Body)), "/")

	resp, err = api.request(fmt.Sprintf(core.RpmRepoMdURLFormat, repoType, api.rpmArch, filepath))
	if err != nil {
		return nil, fmt.Errorf("failed to fetch rpm fileinfo: %w", err)
	}

	return resp.Body, nil
}

func (api *RepoAPI) request(path string) (*RepoAPIResponse, error) {
	req, err := request.NewRequest(http.MethodGet, api.userAgent, api.baseURL, path, "", "", "gzip, deflate", nil)
	if err != nil {
		return nil, err
	}
	resp, err := api.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := core.ExtractError(resp); err != nil {
		return nil, err
	}

	// Read the response body with size limit applied to the compressed data
	body, err := core.MaxBytesReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	// Decompress after applying the size limit, capping the decompressed size too
	body, err = core.DecompressGzip(body)
	if err != nil {
		return nil, err
	}

	return &RepoAPIResponse{
		Headers: resp.Header,
		Body:    body,
	}, nil
}
