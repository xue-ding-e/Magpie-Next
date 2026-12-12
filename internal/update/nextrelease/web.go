package nextrelease

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// latestWebRecord checks the same published Windows files when the REST API
// is rate limited. Only GitHub chooses Latest. Every subsequent URL uses its
// exact tag, including the independent source commit and published checksums.
func latestWebRecord(ctx context.Context, client *http.Client) (Record, error) {
	var empty Record
	tag, err := webLatestTag(ctx, client)
	if err != nil {
		return empty, err
	}
	commit, err := webTagCommit(ctx, client, tag)
	if err != nil {
		return empty, err
	}
	assets := *client
	assets.CheckRedirect = AssetRedirect
	base := downloadBase + tag + "/"
	sums, err := webFile(ctx, &assets, base+"SHA256SUMS", maxManifestBytes)
	if err != nil {
		return empty, err
	}
	manifest, err := webFile(ctx, &assets, base+"manifest.json", maxManifestBytes)
	if err != nil {
		return empty, err
	}
	record := Record{Tag: tag, CommitSHA: commit, Manifest: manifest}
	record.Assets = append(record.Assets, PublishedAsset{Name: "manifest.json", URL: base + "manifest.json", Size: int64(len(manifest))})
	for _, name := range []string{"Magpie-Next.exe", "magpie-next-cli.exe"} {
		resp, err := webRequest(ctx, &assets, http.MethodHead, base+name, "")
		if err != nil {
			return empty, err
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.ContentLength <= 0 {
			return empty, fmt.Errorf("missing Next release size for %s (HTTP %d)", name, resp.StatusCode)
		}
		record.Assets = append(record.Assets, PublishedAsset{Name: name, URL: base + name, Size: resp.ContentLength})
	}
	candidate, err := Validate(record, "stable")
	if err != nil {
		return empty, err
	}
	if err := checkWebSums(sums, candidate); err != nil {
		return empty, err
	}
	lastSums, err := webFile(ctx, &assets, base+"SHA256SUMS", maxManifestBytes)
	if err != nil {
		return empty, err
	}
	lastCommit, err := webTagCommit(ctx, client, tag)
	if err != nil {
		return empty, err
	}
	lastTag, err := webLatestTag(ctx, client)
	if err != nil {
		return empty, err
	}
	if lastTag != tag || lastCommit != commit || !bytes.Equal(sums, lastSums) {
		return empty, errors.New("Next release changed during the public update check")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return record, nil
}

func webLatestTag(ctx context.Context, client *http.Client) (string, error) {
	resp, err := webRequest(ctx, client, http.MethodHead, repoWeb+"/releases/latest", "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusFound, http.StatusMovedPermanently, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return "", fmt.Errorf("Next Latest did not name a release (HTTP %d)", resp.StatusCode)
	}
	location, err := resp.Location()
	if err != nil {
		return "", err
	}
	tag, ok := strings.CutPrefix(location.String(), repoWeb+"/releases/tag/")
	if !ok || !nextTag.MatchString(tag) {
		return "", errors.New("invalid Next Latest release tag")
	}
	return tag, nil
}

// GitHub serves a commit (including a tag resolved to that commit) as a Git
// format-patch. Next publishes linear history. Read only the first mail header,
// even if GitHub ignores Range and serves the entire diff.
func webTagCommit(ctx context.Context, client *http.Client, tag string) (string, error) {
	const trailer = " Mon Sep 17 00:00:00 2001\n"
	var header [len("From ") + 40 + len(trailer)]byte
	resp, err := webRequest(ctx, client, http.MethodGet, repoWeb+"/commit/"+tag+".patch", fmt.Sprintf("bytes=0-%d", len(header)-1))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && !(resp.StatusCode == http.StatusPartialContent && strings.HasPrefix(resp.Header.Get("Content-Range"), "bytes 0-")) {
		return "", fmt.Errorf("cannot resolve Next release tag (HTTP %d)", resp.StatusCode)
	}
	if _, err := io.ReadFull(resp.Body, header[:]); err != nil {
		return "", err
	}
	sha := string(header[len("From ") : len("From ")+40])
	if !bytes.HasPrefix(header[:], []byte("From ")) || !bytes.HasSuffix(header[:], []byte(trailer)) || !hex40.MatchString(sha) || tagFor(sha) != tag {
		return "", errors.New("Next release tag does not identify its commit")
	}
	return sha, nil
}

func webFile(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, error) {
	resp, err := webRequest(ctx, client, http.MethodGet, address, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Next release file %s returned HTTP %d", path.Base(address), resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return nil, errors.New("Next release file exceeds the metadata size limit")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("Next release file exceeds the metadata size limit")
	}
	return data, nil
}

func webRequest(ctx context.Context, client *http.Client, method, address, byteRange string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Magpie-Next-release-metadata")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	resp, err := client.Do(req)
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		// A release CDN redirect can carry a signed query string.
		return nil, fmt.Errorf("Next release request to %s: %w", req.URL.Host, urlErr.Err)
	}
	return resp, err
}

func checkWebSums(raw []byte, candidate *Candidate) error {
	want := map[string]string{"manifest.json": candidate.Identity.ManifestSHA256}
	for _, asset := range candidate.Manifest.Assets {
		want[asset.Name] = asset.SHA256
	}
	seen := make(map[string]bool)
	for line := range strings.Lines(string(raw)) {
		digest, name, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "  ")
		if !ok || !hex64.MatchString(digest) || name == "" || seen[name] {
			return errors.New("invalid Next release SHA256SUMS")
		}
		seen[name] = true
		if expected, ok := want[name]; ok && expected != digest {
			return fmt.Errorf("Next release checksum differs for %s", name)
		}
	}
	for name := range want {
		if !seen[name] {
			return fmt.Errorf("missing Next release checksum for %s", name)
		}
	}
	return nil
}
