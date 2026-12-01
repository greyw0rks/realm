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
	if !repositoryName.MatchString(in.Repository) || !commit.MatchString(in.Revision) ||
		len(in.Repository) > 120 || len(in.Directory) > 256 ||
		(in.Directory != "" && !directoryName.MatchString(in.Directory)) ||
		strings.Contains(in.Repository+in.Directory, "..") {
		return nil, errors.New("use owner/repository, a 40-character commit SHA, and an optional package directory")
	}
	base := "https://api.github.com/repos/" + in.Repository + "/contents/"
	path := strings.Trim(in.Directory, "/")
	if path != "" {
		path += "/"
	}
	var listing []struct{ Name, Type string }
	if err := githubJSON(ctx, client, base+path+"?ref="+url.QueryEscape(in.Revision), &listing); err != nil {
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
		if err := githubJSON(ctx, client, base+path+entry.Name+"?ref="+url.QueryEscape(in.Revision), &file); err != nil {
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

func githubJSON(ctx context.Context, client *http.Client, endpoint string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub returned %d for this public repository and revision", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 2*1024*1024)).Decode(dst)
}
