package common

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/jfrog/jfrog-cli-core/v2/artifactory/utils"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/artifactory"
	"github.com/jfrog/jfrog-client-go/artifactory/services"
	clientutils "github.com/jfrog/jfrog-client-go/utils"
	"github.com/jfrog/jfrog-client-go/utils/errorutils"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// artifactoryPropertySearchAPI is the Artifactory REST path for GET property search.
// See https://jfrog.com/help/r/jfrog-rest-apis/property-search
const artifactoryPropertySearchAPI = "api/search/prop"

// artifactoryStorageURIInfix is the "/api/storage/" segment in item URIs returned by property search.
// Built from jfrog-client-go StorageRestApi (Artifactory Storage REST API path).
const artifactoryStorageURIInfix = "/" + services.StorageRestApi

// PropertySearchResult is one artifact hit from Artifactory GET api/search/prop.
type PropertySearchResult struct {
	Repo    string
	Name    string
	Version string
	URI     string
}

// PropertySearchOptions configures a property search by package name key.
type PropertySearchOptions struct {
	NamePropertyKey string
	Query           string
	RepoKey         string
}

type propSearchResponse struct {
	Results []propSearchResultItem `json:"results"`
}

type propSearchResultItem struct {
	URI string `json:"uri"`
}

// HTTP client settings for property search: same defaults as jfrog-client-go config.NewConfigBuilder
// (3 retries, 0 ms retry wait) and standard CLI lightweight API calls via utils.CreateServiceManager.
const (
	propertySearchHTTPRetries            = 3
	propertySearchHTTPRetryWaitMilliSecs = 0
)

func createPropertySearchServiceManager(serverDetails *config.ServerDetails) (artifactory.ArtifactoryServicesManager, error) {
	return utils.CreateServiceManager(
		serverDetails,
		propertySearchHTTPRetries,
		propertySearchHTTPRetryWaitMilliSecs,
		false,
	)
}

// SearchByProperty calls GET api/search/prop?{namePropertyKey}={query}[&repos={repoKey}].
func SearchByProperty(serverDetails *config.ServerDetails, opts PropertySearchOptions) ([]PropertySearchResult, error) {
	query, err := validatePropertySearchOpts(opts)
	if err != nil {
		return nil, err
	}
	serviceManager, err := createPropertySearchServiceManager(serverDetails)
	if err != nil {
		return nil, err
	}
	artURL := clientutils.AddTrailingSlashIfNeeded(serviceManager.GetConfig().GetServiceDetails().GetUrl())
	searchURL := propertySearchRequestURL(artURL, opts, query)
	uris, err := fetchPropertySearchURIs(serviceManager, searchURL)
	if err != nil {
		return nil, err
	}
	return propertySearchResultsFromURIs(uris), nil
}

func validatePropertySearchOpts(opts PropertySearchOptions) (string, error) {
	if strings.TrimSpace(opts.NamePropertyKey) == "" {
		return "", fmt.Errorf("name property key is required for property search")
	}
	query := strings.TrimSpace(opts.Query)
	if query == "" {
		return "", fmt.Errorf("search query is required for property search")
	}
	return query, nil
}

func propertySearchRequestURL(artURL string, opts PropertySearchOptions, query string) string {
	searchURL := fmt.Sprintf("%s%s?%s=%s", artURL, artifactoryPropertySearchAPI, opts.NamePropertyKey, url.QueryEscape(query))
	if strings.TrimSpace(opts.RepoKey) != "" {
		searchURL += "&repos=" + url.QueryEscape(opts.RepoKey)
	}
	return searchURL
}

func fetchPropertySearchURIs(serviceManager artifactory.ArtifactoryServicesManager, searchURL string) ([]string, error) {
	log.Debug("Property search request:", searchURL)

	httpDetails := serviceManager.GetConfig().GetServiceDetails().CreateHttpClientDetails()
	resp, body, _, err := serviceManager.Client().SendGet(searchURL, true, &httpDetails)
	if err != nil {
		return nil, err
	}
	if err = errorutils.CheckResponseStatusWithBody(resp, body, http.StatusOK); err != nil {
		return nil, err
	}
	var wrapper propSearchResponse
	if err = json.Unmarshal(body, &wrapper); err != nil {
		return nil, errorutils.CheckErrorf("failed to parse property search response: %s", err.Error())
	}
	uris := make([]string, len(wrapper.Results))
	for i, item := range wrapper.Results {
		uris[i] = item.URI
	}
	return uris, nil
}

func propertySearchResultsFromURIs(uris []string) []PropertySearchResult {
	results := make([]PropertySearchResult, 0, len(uris))
	for _, uri := range uris {
		parsed, ok := parsePropertySearchURI(uri)
		if !ok {
			log.Debug(fmt.Sprintf("Skipping property search result with an unknown path layout: %s", uri))
			continue
		}
		results = append(results, parsed)
	}
	return results
}

// parsePropertySearchURI extracts repo, slug, and version from a storage URI like:
// https://host/artifactory/api/storage/{repo}/{slug}/{version}/{slug}-{version}.zip
func parsePropertySearchURI(uri string) (PropertySearchResult, bool) {
	idx := strings.Index(uri, artifactoryStorageURIInfix)
	if idx == -1 {
		return PropertySearchResult{}, false
	}
	path := uri[idx+len(artifactoryStorageURIInfix):]
	parts := strings.SplitN(path, "/", 4)
	if len(parts) < 4 {
		return PropertySearchResult{}, false
	}
	// Only the layout {repo}/{slug}/{version}/{slug}-{version}.zip is known. A GitHub skill cached in a remote
	// repository has a longer path ({repo}-cache/{owner}/{repo}/...) and must not be read as a slug and version.
	if parts[3] != parts[1]+"-"+parts[2]+".zip" {
		return PropertySearchResult{}, false
	}
	return PropertySearchResult{
		Repo:    parts[0],
		Name:    parts[1],
		Version: parts[2],
		URI:     uri,
	}, true
}

// GetItemPropertyDescription returns the first non-empty value among descriptionPropertyKeys on repoPath.
func GetItemPropertyDescription(
	serverDetails *config.ServerDetails,
	repoPath string,
	descriptionPropertyKeys []string,
) (string, error) {
	serviceManager, err := createPropertySearchServiceManager(serverDetails)
	if err != nil {
		return "", err
	}
	props, err := serviceManager.GetItemProps(repoPath)
	if err != nil {
		return "", err
	}
	if props == nil {
		return "", nil
	}
	for _, key := range descriptionPropertyKeys {
		if descs, ok := props.Properties[key]; ok && len(descs) > 0 {
			return descs[0], nil
		}
	}
	return "", nil
}

// SearchRowsByProperty runs property search and resolves optional description properties per hit.
func SearchRowsByProperty(
	serverDetails *config.ServerDetails,
	opts PropertySearchOptions,
	descriptionPropertyKeys []string,
) ([]SearchResultRow, error) {
	hits, err := SearchByProperty(serverDetails, opts)
	if err != nil {
		return nil, err
	}
	return rowsFromPropertySearchHits(serverDetails, hits, descriptionPropertyKeys)
}

// SearchLatestRowsByProperty is SearchRowsByProperty, but keeps only the highest-semver hit per
// plugin name before resolving descriptions — one row per name instead of one per published
// version. Skips a GetItemPropertyDescription call for every non-latest version, so it also cuts
// the number of description lookups down to one per unique name.
func SearchLatestRowsByProperty(
	serverDetails *config.ServerDetails,
	opts PropertySearchOptions,
	descriptionPropertyKeys []string,
) ([]SearchResultRow, error) {
	hits, err := SearchByProperty(serverDetails, opts)
	if err != nil {
		return nil, err
	}
	return rowsFromPropertySearchHits(serverDetails, dedupeToLatestPerName(hits), descriptionPropertyKeys)
}

func rowsFromPropertySearchHits(
	serverDetails *config.ServerDetails,
	hits []PropertySearchResult,
	descriptionPropertyKeys []string,
) ([]SearchResultRow, error) {
	rows := make([]SearchResultRow, 0, len(hits))
	for _, hit := range hits {
		desc := ""
		repoPath := fmt.Sprintf("%s/%s/%s/%s-%s.zip", hit.Repo, hit.Name, hit.Version, hit.Name, hit.Version)
		d, err := GetItemPropertyDescription(serverDetails, repoPath, descriptionPropertyKeys)
		if err != nil {
			log.Debug(fmt.Sprintf("Could not fetch description for %s: %s", repoPath, err.Error()))
		} else {
			desc = d
		}
		rows = append(rows, SearchResultRow{
			Name:        hit.Name,
			Version:     hit.Version,
			Repository:  hit.Repo,
			Description: desc,
		})
	}
	return rows, nil
}

// dedupeToLatestPerName groups hits by Name and keeps only the highest-semver Version for each,
// preserving first-seen order. A hit whose version can't be compared against the one already
// kept is left as-is (first-seen wins) rather than dropped, so a malformed version doesn't
// silently disappear from results.
func dedupeToLatestPerName(hits []PropertySearchResult) []PropertySearchResult {
	latestByName := make(map[string]PropertySearchResult, len(hits))
	order := make([]string, 0, len(hits))
	for _, hit := range hits {
		existing, ok := latestByName[hit.Name]
		if !ok {
			latestByName[hit.Name] = hit
			order = append(order, hit.Name)
			continue
		}
		cmp, err := CompareSemver(hit.Version, existing.Version)
		if err != nil {
			continue
		}
		if cmp > 0 {
			latestByName[hit.Name] = hit
		}
	}
	result := make([]PropertySearchResult, 0, len(order))
	for _, name := range order {
		result = append(result, latestByName[name])
	}
	return result
}
