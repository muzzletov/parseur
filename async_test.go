package parseur

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type responseBody string

func (body responseBody) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
}

func TestFetchParseAsyncFinalSnapshot(t *testing.T) {
	url := "https://example.com/"
	for _, html := range []string{"", "<div>first</div><div>last</div>"} {
		c := NewClient()
		c.SetChunkSize(3)
		c.GetHttpClient().Transport = responseBody(html)
		p, err := c.FetchParseAsync(&Request{Url: &url})
		if err != nil {
			t.Fatal(err)
		}
		if !p.Done || string(p.GetBody()) != html {
			t.Fatalf("done = %v, body = %q, want %q", p.Done, p.GetBody(), html)
		}
		if html != "" {
			last := p.Query("div").Last()
			if !last.Exists() || last.InnerText() != "last" {
				t.Fatal("missing final element")
			}
		}
	}
}
