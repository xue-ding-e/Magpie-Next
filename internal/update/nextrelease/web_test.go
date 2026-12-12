package nextrelease

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func limitedFixture(t *testing.T, change func(*http.Request, int, *http.Response, *[]byte)) (Record, *http.Client, map[string]int) {
	t.Helper()
	prev := apiResume.Swap(0)
	t.Cleanup(func() { apiResume.Store(prev) })
	calls := make(map[string]int)
	record := fixture(t, strings.Repeat("a", 40), 97, false)
	sums := fmt.Sprintf("%x  manifest.json\r\n%s  Magpie-Next.exe\r\n%s  magpie-next-cli.exe\r\n", sha256.Sum256(record.Manifest), strings.Repeat("a", 64), strings.Repeat("b", 64))
	client := &http.Client{Transport: metadataRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls[req.URL.Path]++
		if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Header.Get("Proxy-Authorization") != "" {
			t.Fatal("release check sent credentials")
		}
		resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Request: req}
		var body []byte
		switch req.URL.String() {
		case githubAPIBase + "/releases/latest":
			resp.StatusCode = http.StatusForbidden
			resp.Header.Set("X-RateLimit-Remaining", "0")
			resp.Header.Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
		case githubAPIBase + "/releases/7":
			resp.StatusCode = http.StatusTooManyRequests
			resp.Header.Set("Retry-After", "600")
		case repoWeb + "/releases/latest":
			resp.StatusCode = http.StatusFound
			resp.Header.Set("Location", repoWeb+"/releases/tag/"+record.Tag)
		case repoWeb + "/commit/" + record.Tag + ".patch":
			body = []byte("From " + record.CommitSHA + " Mon Sep 17 00:00:00 2001\n")
			if want := fmt.Sprintf("bytes=0-%d", len(body)-1); req.Header.Get("Range") != want {
				t.Errorf("commit header range = %q, want %q", req.Header.Get("Range"), want)
			}
			resp.StatusCode = http.StatusPartialContent
			resp.Header.Set("Content-Range", fmt.Sprintf("bytes 0-%d/1761089", len(body)-1))
		case downloadBase + record.Tag + "/SHA256SUMS":
			body = []byte(sums)
		case downloadBase + record.Tag + "/manifest.json":
			body = record.Manifest
		case downloadBase + record.Tag + "/Magpie-Next.exe", downloadBase + record.Tag + "/magpie-next-cli.exe":
			if req.Method != http.MethodHead {
				t.Fatalf("version check downloaded an executable: %s", req.URL)
			}
			for _, asset := range record.Assets {
				if asset.URL == req.URL.String() {
					resp.ContentLength = asset.Size
				}
			}
		default:
			return nil, fmt.Errorf("unexpected request: %s", req.URL)
		}
		if change != nil {
			change(req, calls[req.URL.Path], resp, &body)
		}
		if req.Method != http.MethodHead {
			resp.ContentLength = int64(len(body))
		}
		resp.Body = io.NopCloser(bytes.NewReader(body))
		return resp, nil
	})}
	return record, client, calls
}

func TestLatestRecordWhenGitHubQuotaIsSpent(t *testing.T) {
	record, client, calls := limitedFixture(t, nil)
	for range 2 {
		got, err := LatestRecord(context.Background(), client)
		if err != nil || !reflect.DeepEqual(got, record) {
			t.Fatalf("cannot check the published Next release while the REST quota is exhausted: tag=%q, err=%v", got.Tag, err)
		}
	}
	if calls["/repos/"+repository+"/releases/latest"] != 1 || time.Until(time.Unix(apiResume.Load(), 0)) < 59*time.Minute {
		t.Fatal("repeated update check did not honor GitHub's quota reset")
	}
}

func TestQuotaSpentWhileReadingTheNextRelease(t *testing.T) {
	api := newAdapterFixture(t, 0, false)
	_, client, calls := limitedFixture(t, func(req *http.Request, _ int, resp *http.Response, body *[]byte) {
		if req.URL.String() == githubAPIBase+"/releases/latest" {
			resp.StatusCode, resp.Header, *body = http.StatusOK, make(http.Header), api.routes["/releases/7"].body
		}
	})
	if _, err := LatestRecord(context.Background(), client); err != nil {
		t.Fatal(err)
	}
	if calls["/repos/"+repository+"/releases/7"] != 1 || time.Until(time.Unix(apiResume.Load(), 0)) < 9*time.Minute {
		t.Fatal("missed Retry-After partway through the API check")
	}
}

func TestQuotaFallbackRejectsInconsistentReleases(t *testing.T) {
	for _, failure := range []string{"ordinary 403", "foreign latest", "wrong commit", "corrupt manifest", "missing checksum", "wrong executable size", "changed checksums", "moved latest"} {
		t.Run(failure, func(t *testing.T) {
			_, client, calls := limitedFixture(t, func(req *http.Request, visit int, resp *http.Response, body *[]byte) {
				switch {
				case failure == "ordinary 403" && req.URL.Host == "api.github.com":
					resp.Header = make(http.Header)
				case failure == "foreign latest" && req.URL.String() == repoWeb+"/releases/latest":
					resp.Header.Set("Location", "https://example.invalid/releases/tag/next-aaaaaaaaaaaa")
				case failure == "wrong commit" && strings.HasSuffix(req.URL.Path, ".patch"):
					*body = bytes.Replace(*body, []byte(strings.Repeat("a", 40)), []byte(strings.Repeat("a", 39)+"b"), 1)
				case failure == "corrupt manifest" && strings.HasSuffix(req.URL.Path, "/manifest.json"):
					*body = append(*body, ' ')
				case failure == "missing checksum" && strings.HasSuffix(req.URL.Path, "/SHA256SUMS"):
					*body = bytes.SplitN(*body, []byte("\n"), 2)[1]
				case failure == "wrong executable size" && strings.HasSuffix(req.URL.Path, "/Magpie-Next.exe"):
					resp.ContentLength++
				case failure == "changed checksums" && visit == 2 && strings.HasSuffix(req.URL.Path, "/SHA256SUMS"):
					*body = append(*body, '\n')
				case failure == "moved latest" && visit == 2 && req.URL.String() == repoWeb+"/releases/latest":
					resp.Header.Set("Location", repoWeb+"/releases/tag/next-bbbbbbbbbbbb")
				}
			})
			got, err := LatestRecord(context.Background(), client)
			requireNoRecord(t, got, err, "")
			if failure == "ordinary 403" && len(calls) != 1 {
				t.Fatal("an access denial triggered a public release check")
			}
		})
	}
}
