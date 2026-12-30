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
	githubAPI      = "https://api.github.com/repos/Seirai-Haraguchi/Project-Carminium"
	gitlabAPI      = "https://gitlab.com/api/v4/projects/Seirai-Haraguchi%2Fcarminium"
	githubReleases = "https://github.com/Seirai-Haraguchi/Project-Carminium/releases"
	gitlabProject  = "https://gitlab.com/Seirai-Haraguchi/carminium"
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

// Link to the publisher's release, never install an Electron asset as a MyGo build.
func latestRelease(ctx context.Context, api string, gitlab bool) (release, error) {
	var r release
	var err error
	if gitlab {
		var list []release
		err = fetchReleaseJSON(ctx, api+"/releases?per_page=1", &list)
		if len(list) > 0 {
			r = list[0]
		}
	} else {
		err = fetchReleaseJSON(ctx, api+"/releases/latest", &r)
	}
	if err != nil && !errors.Is(err, errReleaseMissing) {
		return release{}, err
	}
	if r.Tag == "" {
		endpoint := "/tags?per_page=1"
		if gitlab {
			endpoint = "/repository" + endpoint
		}
		var tags []struct {
			Name string `json:"name"`
		}
		if err := fetchReleaseJSON(ctx, api+endpoint, &tags); err != nil {
			return release{}, err
		}
		if len(tags) == 0 {
			return release{}, errReleaseMissing
		}
		r.Tag = tags[0].Name
		if gitlab {
			r.URL = gitlabProject + "/-/tags/" + url.PathEscape(r.Tag)
		}
	}
	if compareVersions(r.Tag, "") <= 0 {
		return release{}, errReleaseMissing
	}
	if r.URL == "" {
		base := githubReleases + "/tag/"
		if gitlab {
			base = gitlabProject + "/-/releases/"
		}
		r.URL = base + url.PathEscape(r.Tag)
	}
	return r, nil
}

func checkReleaseSources(ctx context.Context, github, gitlab string) (release, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	type result struct {
		r   release
		err error
	}
	results := make(chan result, 2)
	for i, api := range []string{github, gitlab} {
		go func() {
			r, err := latestRelease(ctx, api, i == 1)
			results <- result{r, err}
		}()
	}
	var best release
	var failure error
	for range 2 {
		res := <-results
		if res.err != nil {
			if failure == nil || errors.Is(res.err, errReleaseMissing) {
				failure = res.err
			}
			continue
		}
		if c := compareVersions(res.r.Tag, best.Tag); c > 0 || c == 0 && strings.HasPrefix(res.r.URL, githubReleases) {
			best = res.r
		}
	}
	if best.Tag != "" {
		return best, nil
	}
	return release{}, failure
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
