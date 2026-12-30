package parseur

import (
	"strings"
	"testing"
)

func TestFirstStopsAfterCompleteMatch(t *testing.T) {
	html := []byte(`<main><div></div><div><p>first</p></div></main>`)
	p := NewParser(&html, false, nil)
	main := p.Query("main").First()
	// A traversal that keeps looking for divs after matching p will hit this sentinel.
	main.Children = append(main.Children, nil)
	got := p.Query("main div > p").First()
	if !got.Exists() || got.InnerText() != "first" {
		t.Fatal("expected the first complete match under the second div")
	}
}

func TestFirstMatchesGet(t *testing.T) {
	html := []byte(`<main id="root"><div><div class="item"><p>a</p></div></div><div class="item"><p>b</p></div></main>`)
	for _, selector := range []string{
		"div", "*", ".item", "div.item", "#root div p", "main > div.item > p",
		"main p", "main > p", "main > div > span", "missing", "missing p", "div.none p", "",
	} {
		t.Run(selector, func(t *testing.T) {
			p := NewParser(&html, false, nil)
			got := p.Query(selector).First()
			all := p.Query(selector).Get()
			if all == nil || len(*all) == 0 {
				if got.Tag != nil {
					t.Fatal("expected an empty QueryTag")
				}
			} else if got.Tag != (*all)[0].Tag || got.parser != p {
				t.Fatal("First and Get disagree")
			}
		})
	}
}

func TestFirstPreservesQueryScope(t *testing.T) {
	html := []byte(`<div><p>a</p></div><div><p>b</p></div>`)
	p := NewParser(&html, false, nil)
	q := p.Query("div > p")
	if first := q.First(); !first.Exists() || q.First().Tag != first.Tag {
		t.Fatal("repeated First calls should find the same child")
	}
	if divs := p.GetTags("div"); divs == nil || len(*divs) != 2 || (*divs)[0].Name != "div" {
		t.Fatal("First modified the tag index")
	}
	if all := q.Get(); all == nil || len(*all) != 2 {
		t.Fatal("First truncated the result of Get")
	}
}

func TestFirstChainedQuery(t *testing.T) {
	html := []byte(`<main><p>outside</p><div></div><div><p>inside</p></div></main>`)
	p := NewParser(&html, false, nil)
	q := p.Query("main").Query("div")
	if !q.First().Exists() {
		t.Fatal("expected a div")
	}
	got := q.Query("p").First()
	if !got.Exists() || got.InnerText() != "inside" {
		t.Fatal("expected a paragraph within the second div")
	}
}

func TestGetEmptySelection(t *testing.T) {
	html := []byte(`<main></main>`)
	p := NewParser(&html, false, nil)
	if got := p.Query("main > div p").Get(); got != nil {
		t.Fatal("a missing direct child should return nil")
	}
	if got := p.Query("main div p").Get(); got == nil || len(*got) != 0 {
		t.Fatal("missing descendants should return an empty slice")
	}
}

func BenchmarkQueryFirst(b *testing.B) {
	html := []byte("<main>" + strings.Repeat("<div><p>text</p></div>", 1000) + "</main>")
	p := NewParser(&html, false, nil)
	for _, selector := range []string{"p", "main div p", "main div span"} {
		b.Run(selector, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				p.Query(selector).First()
			}
		})
	}
}
