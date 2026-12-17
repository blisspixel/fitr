package updater

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
)

// Exercise the official client, including repository and tag checks, without
// making network requests. Both downloads are inert text.
type receiptFixture struct {
	name, body, sums, data string
}

func newReceiptFixture(t *testing.T) *receiptFixture {
	t.Helper()
	name, err := AssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	f := &receiptFixture{name: name, data: "fixture"}
	f.sums = fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(f.data)), name)
	const prefix = RepositoryURL + "/releases/download/v1.2.3/"
	f.body = fmt.Sprintf(`{"tag_name":"v1.2.3","draft":false,"prerelease":false,"assets":[
		{"name":%q,"browser_download_url":%q,"size":7,"digest":"sha256:%x"},
		{"name":"SHA256SUMS","browser_download_url":%q,"size":%d,"digest":"sha256:%x"}]}`,
		name, prefix+name, sha256.Sum256([]byte(f.data)), prefix+checksumsAsset,
		len(f.sums), sha256.Sum256([]byte(f.sums)))
	return f
}

func (f *receiptFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	var body string
	switch req.URL.String() {
	case LatestReleaseURL:
		body = f.body
	case RepositoryURL + "/releases/download/v1.2.3/SHA256SUMS":
		body = f.sums
	case RepositoryURL + "/releases/download/v1.2.3/" + f.name:
		body = f.data
	default:
		return nil, fmt.Errorf("unexpected URL %s", req.URL)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), ContentLength: -1}, nil
}

func TestOfficialReleaseReceipt(t *testing.T) {
	for _, test := range []struct{ name, from, to string }{
		{"valid", "", ""},
		{"missing draft", `"draft":false,`, ""},
		{"null prerelease", `"prerelease":false`, `"prerelease":null`},
		{"alias", `"draft":false`, `"draft":true,"DRAFT":false`},
		{"duplicate", `"draft":false`, `"draft":true,"draft":false`},
		{"extra v", `"v1.2.3"`, `"vv1.2.3"`},
		{"noncanonical tag", `"v1.2.3"`, `"v1.2.3 "`},
		{"other repository", "blisspixel/fitr", "other/fitr"},
		{"other tag", "/v1.2.3/SHA256SUMS", "/v1.2.2/SHA256SUMS"},
		{"wrong filename", "/v1.2.3/fitr-", "/v1.2.3/prefix-fitr-"},
		{"other origin", "github.com/", "github.com.invalid/"},
		{"missing asset digest", `"digest":`, `"unused":`},
		{"malformed digest", "sha256:", "sha1:"},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newReceiptFixture(t)
			f.body = strings.Replace(f.body, test.from, test.to, 1)
			client := NewClient("1.2.2")
			client.HTTPClient.Transport = f
			plan, err := client.Lookup(t.Context(), "1.2.2")
			if test.name != "valid" {
				if err == nil {
					t.Fatal("accepted invalid receipt")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := client.Validate(t.Context(), plan); err != nil {
				t.Fatal(err)
			}
			if _, _, err := client.Download(t.Context(), plan, t.TempDir()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUpdateBindsReceiptToDownloads(t *testing.T) {
	for _, change := range []string{"manifest", "asset digest", "asset size"} {
		t.Run(change, func(t *testing.T) {
			f := newReceiptFixture(t)
			switch change {
			case "manifest":
				f.sums = strings.Replace(f.sums, "  ", " *", 1)
			case "asset digest":
				f.body = strings.Replace(f.body, strings.Fields(f.sums)[0], strings.Repeat("0", 64), 1)
			case "asset size":
				f.body = strings.Replace(f.body, `"size":7`, `"size":8`, 1)
			}
			client := NewClient("1.2.2")
			client.HTTPClient.Transport = f
			plan, err := client.Lookup(t.Context(), "1.2.2")
			if err != nil {
				t.Fatal(err)
			}
			if change != "asset size" && client.Validate(t.Context(), plan) == nil {
				t.Error("check accepted inconsistent release")
			}
			if _, _, err := client.Download(t.Context(), plan, t.TempDir()); err == nil {
				t.Error("download accepted inconsistent release")
			}
		})
	}
}

func TestReleaseHoldChecksWindowsDigestsBeforeDownload(t *testing.T) {
	for _, digest := range []string{
		"ced17a8f95b2fcb5474d53bf3d3ef4ea47fa4d302a3185739f10ac2dd011ae0e",
		"d312dbbffb41f1efdb9e64f39bbe0a63b1abe96fcd49b6d1f40fe08bc73f8e9b",
	} {
		f := newReceiptFixture(t)
		f.sums = strings.ToUpper(digest) + "  " + f.name + "\n"
		client := NewClient("1.2.2")
		client.HTTPClient.Transport = f
		plan := Plan{AssetName: f.name, ChecksumsURL: RepositoryURL + "/releases/download/v1.2.3/SHA256SUMS",
			assetDigest: "sha256:" + digest, checksumsDigest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(f.sums)))}
		if err := client.Validate(t.Context(), plan); err == nil || !strings.Contains(err.Error(), "release hold") {
			t.Errorf("expected release hold, got %v", err)
		}
	}
}
