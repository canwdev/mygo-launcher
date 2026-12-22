package main

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

const (
	updateRepo        = "canwdev/mygo-launcher"
	updateAtomURL     = "https://github.com/" + updateRepo + "/releases.atom"
	updateDownloadURL = "https://github.com/" + updateRepo + "/releases/download/"
	updateLatestURL   = "https://github.com/" + updateRepo + "/releases/latest/download/"
)

// releaseSource serves the update manifests and files straight from GitHub
// instead of letting the updater list releases through the GitHub REST API.
// The API allows 60 unauthenticated requests an hour per address, which a
// shared proxy exhausts, so every beta check there ends in 403 Forbidden. The
// stable channel uses releases/latest/download, and the beta channel reads the
// public releases.atom feed, neither of which has that limit.
type releaseSource struct {
	client      *http.Client
	atomURL     string
	downloadURL string
	latestURL   string
	target      string
}

// newReleaseSource returns the source of the updates published for this
// build's platform, downloads through the system's proxy settings.
func newReleaseSource() *releaseSource {
	return &releaseSource{
		client:      &http.Client{Transport: netproxy.Transport()},
		atomURL:     updateAtomURL,
		downloadURL: updateDownloadURL,
		latestURL:   updateLatestURL,
		target:      runtime.GOOS + "-" + runtime.GOARCH,
	}
}

// Manifest returns the signed manifest for this platform. Stable reads the
// latest official release directly; beta picks the highest version from the
// releases feed, prereleases included.
func (s *releaseSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	name := "update-" + s.target + ".json"
	if !prereleases {
		return s.get(ctx, s.latestURL+name)
	}
	tag, err := s.latestTag(ctx)
	if err != nil {
		return nil, err
	}
	return s.get(ctx, s.downloadURL+url.PathEscape(tag)+"/"+name)
}

// Open returns the file the manifest names: its archive or a delta.
func (s *releaseSource) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	return s.get(ctx, url)
}

func (s *releaseSource) latestTag(ctx context.Context) (string, error) {
	body, err := s.get(ctx, s.atomURL)
	if err != nil {
		return "", err
	}
	defer body.Close()
	return highestReleaseTag(body, updateRepo)
}

func (s *releaseSource) get(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	if !strings.HasPrefix(rawURL, "https://") {
		return nil, fmt.Errorf("updates: refusing to fetch non-HTTPS URL %q", rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mygo-launcher/"+appVersion)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("updates: %s: %s", rawURL, resp.Status)
	}
	return resp.Body, nil
}

// atomFeed is the part of GitHub's releases.atom that names release tags.
type atomFeed struct {
	Entries []struct {
		Links []struct {
			Href string `xml:"href,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}

// highestReleaseTag returns the tag of the highest version among the entries
// of a repository's releases.atom feed. Tags are v<version>; entries whose
// tags are not version tags (misplaced releases or other tags) are ignored.
func highestReleaseTag(r io.Reader, repo string) (string, error) {
	var feed atomFeed
	if err := xml.NewDecoder(io.LimitReader(r, 4<<20)).Decode(&feed); err != nil {
		return "", fmt.Errorf("updates: reading releases feed: %w", err)
	}
	prefix := "https://github.com/" + repo + "/releases/tag/"
	best, bestVersion := "", ""
	for _, e := range feed.Entries {
		for _, l := range e.Links {
			rest, ok := strings.CutPrefix(l.Href, prefix)
			if !ok || rest == "" || strings.ContainsAny(rest, "/?#") {
				continue
			}
			tag, err := url.PathUnescape(rest)
			if err != nil {
				continue
			}
			version, ok := strings.CutPrefix(tag, "v")
			if !ok || version == "" || version[0] < '0' || version[0] > '9' {
				continue
			}
			if best == "" || mygo.CompareUpdateVersions(version, bestVersion) > 0 {
				best, bestVersion = tag, version
			}
		}
	}
	if best == "" {
		return "", errors.New("updates: no published release found in the releases feed")
	}
	return best, nil
}
