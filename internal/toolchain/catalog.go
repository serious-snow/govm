package toolchain

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/serious-snow/govm/internal/state"
	"github.com/serious-snow/govm/pkg/utils/httpc"
	"github.com/serious-snow/govm/pkg/version"
)

type archive struct {
	Filename string `json:"filename"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Version  string `json:"version"`
	Sha256   string `json:"sha256"`
	Size     int    `json:"size"`
	Kind     string `json:"kind"`
}

func FetchCatalog(ctx context.Context, baseURL, goos, goarch string) ([]*state.GoRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, err := httpc.Open(ctx, baseURL+"?mode=json&include=all")
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	var releases []struct {
		Files []archive `json:"files"`
	}
	if err := json.NewDecoder(body).Decode(&releases); err != nil {
		return nil, err
	}
	var result []*state.GoRelease
	seen := make(map[string]bool)
	for _, release := range releases {
		for _, file := range release.Files {
			if file.Kind != "archive" || file.OS != goos || file.Arch != goarch {
				continue
			}
			v := version.New(strings.TrimPrefix(file.Version, "go"))
			if !v.Valid() || seen[v.String()] {
				continue
			}
			seen[v.String()] = true
			result = append(result, &state.GoRelease{Filename: file.Filename, Version: *v, Sha256: file.Sha256, Size: file.Size})
		}
	}
	slices.SortFunc(result, func(a, b *state.GoRelease) int { return version.Compare(b.Version, a.Version) })
	return result, nil
}
