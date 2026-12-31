package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	Version        = "1.3.367.2"
	buildNumber    = "538.133672"
	codename       = "五月猫"
	githubRepo     = "wwiinnddyy/Carminium-MyGo"
	githubAPI      = "https://api.github.com/repos/" + githubRepo
	githubReleases = "https://github.com/" + githubRepo + "/releases"
)

// Upstream uses four numeric components, including version numbers that are
// invalid semver. Missing trailing components compare equal to zero.
func compareVersions(a, b string) int {
	sep := func(r rune) bool { return r < '0' || r > '9' }
	left, right := strings.FieldsFunc(a, sep), strings.FieldsFunc(b, sep)
	part := func(parts []string, i int) string {
		if i >= len(parts) {
			return ""
		}
		return strings.TrimLeft(parts[i], "0")
	}
	for i := range max(len(left), len(right)) {
		x, y := part(left, i), part(right, i)
		if c := cmp.Compare(len(x), len(y)); c != 0 {
			return c
		}
		if c := strings.Compare(x, y); c != 0 {
			return c
		}
	}
	return 0
}

type release struct {
	Tag       string `json:"tag_name"`
	Name      string `json:"name"`
	Body      string `json:"body"`
	Published string `json:"published_at"`
	URL       string `json:"-"`
}

func (r release) version() string { return strings.TrimLeft(r.Tag, "vV") }

var errReleaseMissing = errors.New("no release")

func fetchReleaseJSON(ctx context.Context, path string, data any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Carminium-MyGo/"+Version)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errReleaseMissing
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("release metadata: %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(data)
}

// latestRelease reads the newest release of the fork's GitHub repository, or
// its newest tag when no release has been published yet.
func latestRelease(ctx context.Context, api string) (release, error) {
	var r release
	err := fetchReleaseJSON(ctx, api+"/releases/latest", &r)
	if err != nil && !errors.Is(err, errReleaseMissing) {
		return release{}, err
	}
	if r.Tag == "" {
		var tags []struct {
			Name string `json:"name"`
		}
		if err := fetchReleaseJSON(ctx, api+"/tags?per_page=1", &tags); err != nil {
			return release{}, err
		}
		if len(tags) == 0 {
			return release{}, errReleaseMissing
		}
		r.Tag = tags[0].Name
	}
	if compareVersions(r.Tag, "") <= 0 {
		return release{}, errReleaseMissing
	}
	if r.URL == "" {
		r.URL = githubReleases + "/tag/" + url.PathEscape(r.Tag)
	}
	return r, nil
}

func checkLatestRelease(ctx context.Context, api string) (release, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return latestRelease(ctx, api)
}

func currentRelease(ctx context.Context, api string) (release, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for _, tag := range []string{"v" + Version, Version} {
		var r release
		err := fetchReleaseJSON(ctx, api+"/releases/tags/"+tag, &r)
		if errors.Is(err, errReleaseMissing) {
			continue
		}
		if err != nil {
			return release{}, err
		}
		if r.version() == Version {
			r.URL = githubReleases + "/tag/" + url.PathEscape(r.Tag)
			return r, nil
		}
	}
	return release{}, errReleaseMissing
}
