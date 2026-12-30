package parseur

import (
	"iter"
	"log"
	"slices"
	"sort"
	"strings"
)

type Query struct {
	query  string
	tags   *[]*Tag
	parser *Parser
}

func (p *Parser) Query(query string) *Query {
	q := Query{query: query, parser: p}
	return &q
}

func (q *Query) Query(query string) *Query {
	// Keep the whole selector lazy so First can stop even in a chained query.
	q.query += " " + query
	return q
}

func (q *Query) Last() *QueryTag {
	tags := q.Get()

	if tags == nil {
		return &QueryTag{}
	}

	length := len(*tags)

	if length == 0 {
		return &QueryTag{}
	}

	return (*tags)[length-1]
}

func (q *Query) First() *QueryTag {
	tags, steps := q.plan()
	if tags != nil {
		for tag := range steps.matches(*tags) {
			return &QueryTag{tag, q.parser}
		}
	}

	return &QueryTag{}
}

type QueryTag struct {
	*Tag
	parser *Parser
}

func (qt *QueryTag) InnerText() string {
		builder := strings.Builder{}
		var reduce func(*Tag) = nil

		reduce = func(tag *Tag) {
			offset := tag.Body.Start
			for _, child := range tag.Children {
				length := child.Tag.Start - offset

				if length > 0 {
					builder.WriteString(qt.parser.value(offset, offset+length))
				}

				reduce(child)

				offset = child.Tag.End
			}

			if offset < tag.Body.End {
				builder.WriteString(qt.parser.value(offset, tag.Body.End))
			}
		}

		reduce(qt.Tag)

		return builder.String()
}

func (qt *QueryTag) OuterText() string {
	return qt.parser.value(qt.Tag.Tag.Start, qt.Tag.Tag.End)
}

func (qt *QueryTag) Exists() bool {
	return qt.Tag != nil && qt.Body.End != PARSING
}

func (qt *QueryTag) Query(query string) *Query {
	tags := []*Tag{qt.Tag}
	q := &Query{
		parser: qt.parser,
		query:  " " + query,
		tags:   &tags,
	}

	return q
}

func (q *Query) Get() *[]*QueryTag {
	tags, steps := q.plan()
	if tags == nil {
		return nil
	}

	// Preserve Get's distinction between a missing child (nil) and an
	// empty descendant selection (an empty slice) at each step.
	for _, step := range steps {
		filtered := slices.Collect(querySteps{step}.matches(*tags))
		if len(filtered) == 0 && step.relation != ' ' {
			return nil
		}
		tags = &filtered
	}

	result := make([]*QueryTag, len(*tags))
	for i, tag := range *tags {
		result[i] = &QueryTag{tag, q.parser}
	}
	return &result
}

type queryStep struct {
	relation   byte // 0 for the indexed selector, space for descendants, > for children
	qualifiers *[]string
}

type querySteps []queryStep

// Start with the parser's index (or the roots of a subquery) and defer
// traversal until the caller asks for matches.
func (q *Query) plan() (*[]*Tag, querySteps) {
	tags := q.tags
	var steps querySteps
	if q.parser == nil {
		return tags, nil
	}

	for i := 0; i < len(q.query); i++ {
		switch relation := q.query[i]; relation {
		case ' ', '>':
			i++
			for i < len(q.query) && q.query[i] == ' ' {
				i++
			}
			qualifiers, end := q.parseQualifiers(i)
			i = end
			if relation == ' ' && len(*qualifiers) == 0 {
				continue
			}
			steps = append(steps, queryStep{relation, qualifiers})
		case '*':
			tags = q.parser.GetTags("*")
			steps = nil
		default:
			qualifiers, end := q.parseQualifiers(i)
			i = end
			if len(*qualifiers) == 0 {
				log.Panicf("invalid query '%s'", q.query)
			}

			tags = q.parser.GetTags((*qualifiers)[0])
			steps = nil
			if len(*qualifiers) > 1 {
				*qualifiers = (*qualifiers)[1:]
				steps = append(steps, queryStep{0, qualifiers})
			}
		}
	}
	return tags, steps
}

func (steps querySteps) matches(tags []*Tag) iter.Seq[*Tag] {
	return func(yield func(*Tag) bool) {
		for _, tag := range tags {
			if !steps.matchFrom(tag, yield) {
				return
			}
		}
	}
}

func (steps querySteps) matchFrom(tag *Tag, yield func(*Tag) bool) bool {
	if len(steps) == 0 {
		return yield(tag)
	}
	// Additional qualifiers on the indexed selector include the root itself.
	if steps[0].relation == 0 {
		return steps.matchTree(tag, yield)
	}
	for _, child := range tag.Children {
		if !steps.matchTree(child, yield) {
			return false
		}
	}
	return true
}

func (steps querySteps) matchTree(tag *Tag, yield func(*Tag) bool) bool {
	if matchQualifiersDeep(steps[0].qualifiers, tag) && !steps[1:].matchFrom(tag, yield) {
		return false
	}
	if steps[0].relation != '>' {
		for _, child := range tag.Children {
			if !steps.matchTree(child, yield) {
				return false
			}
		}
	}
	return true
}

func getQualifier(query *string, i int) int {
	length := len(*query)

	for ; length > i && isValidQualifierChar((*query)[i]); i++ {

	}

	return i
}

func isValidQualifierChar(c uint8) bool {
	return ('0' <= c && c <= '9') ||
		('A' <= c && c <= 'Z') ||
		('a' <= c && c <= 'z') ||
		c == '-' || c == '_'
}

func cmpQualifier(qualifiers *[]string) func(int, int) bool {
	return func(a, b int) bool {
		return (*qualifiers)[a][0] == '#'
	}
}

func (q *Query) parseQualifiers(i int) (*[]string, int) {
	var qualifiers []string

	length := len(q.query)

	for i < length {
		start := i

		if q.query[i] == '.' || q.query[i] == '#' {
			i += 1
		}

		i = getQualifier(&q.query, i)

		if i == start {
			break
		}

		qualifier := q.query[start:i]

		qualifiers = append(qualifiers, qualifier)

	}

	sort.Slice(qualifiers, cmpQualifier(&qualifiers))
	return &qualifiers, i - 1
}

func matchQualifiersDeep(qualifiers *[]string, t *Tag) bool {
	length := len(*qualifiers)

	for i := 0; i < length; i++ {
		qualifier := (*qualifiers)[i]

		if qualifier[0] == '.' {
			if !hasSubstr(t.Attributes["class"], qualifier[1:]) {
				return false
			}
		} else if qualifier[0] == '#' {
			if t.Attributes["id"] != qualifier[1:] {
				return false
			}
		} else if t.Name != qualifier {
			return false
		}
	}

	return true
}

func hasSubstr(hay string, needle string) bool {
	lengthNeedle := len(needle)
	length := len(hay)

	if lengthNeedle > length {
		return false
	}

	for i := 0; i < length; i++ {
		if hay[i] == needle[0] {
			if length-i < lengthNeedle {
				break
			}

			p := 0

			for z := i; p < lengthNeedle && needle[p] == hay[z]; {
				p++
				z++
			}

			stringMatched := p == length &&
				i+p >= length || !isValidQualifierChar(hay[i+p])
			if stringMatched {
				return true
			}
		}

		for i < length && hay[i] != ' ' {
			i++
		}

		for z := i + 1; z < length && hay[z] == ' '; {
			z++
			i++
		}
	}

	return false
}
