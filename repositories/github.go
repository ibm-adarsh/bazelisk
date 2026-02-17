package repositories

import (
	"encoding/json"
	"fmt"

	"github.com/bazelbuild/bazelisk/config"
	"github.com/bazelbuild/bazelisk/httputil"
	"github.com/bazelbuild/bazelisk/platforms"
	"github.com/golang/glog"
)

const (
	urlPattern = "https://github.com/%s/bazel/releases/download/%s/%s"
)

// GitHubRepo represents a fork of Bazel hosted on GitHub, and provides a list of all available Bazel binaries in that repo, as well as the ability to download them.
type GitHubRepo struct {
	token string
}

// CreateGitHubRepo instantiates a new GitHubRepo.
func CreateGitHubRepo(token string) *GitHubRepo {
	return &GitHubRepo{token}
}

// ForkRepo

// GetVersions returns the versions of all available Bazel binaries in the given fork.
func (gh *GitHubRepo) GetVersions(bazeliskHome, bazelFork string) ([]string, error) {
	glog.Infof("Fetching versions from GitHub fork: %s", bazelFork)
	return gh.getFilteredVersions(bazeliskHome, bazelFork, false)
}

func (gh *GitHubRepo) getFilteredVersions(bazeliskHome, bazelFork string, wantPrerelease bool) ([]string, error) {
	releaseType := "releases"
	if wantPrerelease {
		releaseType = "pre-releases"
	}
	glog.Infof("Fetching GitHub %s for fork: %s", releaseType, bazelFork)

	parse := func(data []byte) ([]gitHubRelease, error) {
		var releases []gitHubRelease
		if err := json.Unmarshal(data, &releases); err != nil {
			glog.Errorf("Failed to parse GitHub releases JSON: %v", err)
			return nil, fmt.Errorf("could not parse JSON into list of releases: %v", err)
		}
		return releases, nil
	}

	var releases []gitHubRelease

	merger := func(chunks [][]byte) ([]byte, error) {
		for _, chunk := range chunks {
			current, err := parse(chunk)
			if err != nil {
				return nil, err
			}
			releases = append(releases, current...)
		}
		glog.V(2).Infof("Merged %d chunks, total releases: %d", len(chunks), len(releases))
		return json.Marshal(releases)
	}

	url := fmt.Sprintf("https://api.github.com/repos/%s/bazel/releases", bazelFork)
	glog.V(2).Infof("GitHub API URL: %s", url)

	auth := ""
	if gh.token != "" {
		auth = fmt.Sprintf("token %s", gh.token)
		glog.V(2).Infof("Using GitHub authentication token for fork: %s", bazelFork)
	}

	releasesJSON, err := httputil.MaybeDownload(bazeliskHome, url, bazelFork+"-releases.json", "list of Bazel releases from github.com/"+bazelFork, auth, merger)
	if err != nil {
		glog.Errorf("Failed to download releases from GitHub fork %s: %v", bazelFork, err)
		return []string{}, fmt.Errorf("unable to determine '%s' releases: %v", bazelFork, err)
	}

	if len(releases) == 0 {
		releases, err = parse(releasesJSON)
		if err != nil {
			return nil, err
		}
	}

	var tags []string
	for _, release := range releases {
		if release.Prerelease != wantPrerelease {
			continue
		}
		tags = append(tags, release.TagName)
	}

	glog.Infof("Fetched %d %s from GitHub fork %s", len(tags), releaseType, bazelFork)
	return tags, nil
}

type gitHubRelease struct {
	TagName    string `json:"tag_name"`
	Prerelease bool   `json:"prerelease"`
}

// DownloadVersion downloads a Bazel binary for the given version and fork to the specified location and returns the absolute path.
func (gh *GitHubRepo) DownloadVersion(fork, version, destDir, destFile string, config config.Config) (string, error) {
	glog.Infof("Downloading Bazel version %s from GitHub fork %s", version, fork)

	filename, err := platforms.DetermineBazelFilename(version, true, config)
	if err != nil {
		glog.Errorf("Failed to determine Bazel filename for version %s: %v", version, err)
		return "", err
	}

	url := fmt.Sprintf(urlPattern, fork, version, filename)
	glog.V(2).Infof("GitHub download URL: %s", url)
	return httputil.DownloadBinary(url, destDir, destFile, config)
}
