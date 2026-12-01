package guard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/greyw0rks/realm/internal/gnochain"
)

var repositoryName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+$`)
var commit = regexp.MustCompile(`^[a-f0-9]{40}$`)
var directoryName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+(/[a-zA-Z0-9_.-]+)*$`)

func FromGitHub(ctx context.Context, client *http.Client, in Input) (map[string]string, error) {
	return FromGitHubInstallation(ctx, client, in, "")
}

func ValidGitHubSource(repository, directory string) bool {
	return repositoryName.MatchString(repository) && len(repository) <= 120 && len(directory) <= 256 &&
		(directory == "" || directoryName.MatchString(directory)) && !strings.Contains(repository+directory, "..") &&
		!strings.Contains("/"+repository+"/"+directory+"/", "/./")
}

func FromGitHubInstallation(ctx context.Context, client *http.Client, in Input, token string) (map[string]string, error) {
	if !ValidGitHubSource(in.Repository, in.Directory) || !commit.MatchString(in.Revision) {
		return nil, errors.New("use owner/repository, a 40-character commit SHA, and an optional package directory")
	}
	base := "https://api.github.com/repos/" + in.Repository + "/contents"
	if in.Directory != "" {
		base += "/" + in.Directory
	}
	ref := "?ref=" + url.QueryEscape(in.Revision)
	var listing []struct{ Name, Type string }
	if err := githubJSON(ctx, client, base+ref, token, &listing); err != nil {
		return nil, err
	}
	files := map[string]string{}
	total := 0
	for _, entry := range listing {
		if entry.Type != "file" || !gnochain.ValidFile(entry.Name) {
			continue
		}
		if len(files) >= 40 {
			return nil, errors.New("package has more than 40 Gno source files")
		}
		var file struct{ Content, Encoding string }
		if err := githubJSON(ctx, client, base+"/"+entry.Name+ref, token, &file); err != nil {
			return nil, err
		}
		if file.Encoding != "base64" {
			return nil, errors.New("GitHub did not return inline source")
		}
		b, err := base64.StdEncoding.DecodeString(file.Content)
		if err != nil {
			return nil, err
		}
		total += len(b)
		if total > MaxSource {
			return nil, errors.New("Gno sources exceed 256 KiB")
		}
		files[entry.Name] = string(b)
	}
	return files, nil
}

type githubStatusError int

func (e githubStatusError) Error() string {
	return fmt.Sprintf("GitHub returned %d for this repository and revision", e)
}

func RetryableGitHubError(err error) bool {
	var status githubStatusError
	if errors.As(err, &status) {
		return status == 429 || status >= 500
	}
	var transport *url.Error
	return errors.As(err, &transport)
}

func githubJSON(ctx context.Context, client *http.Client, endpoint, token string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		if res.StatusCode == http.StatusForbidden && res.Header.Get("X-RateLimit-Remaining") == "0" {
			return githubStatusError(http.StatusTooManyRequests)
		}
		return githubStatusError(res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 2*1024*1024)).Decode(dst)
}
