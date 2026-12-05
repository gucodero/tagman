package tagman

import (
	"fmt"
	"strconv"
	"strings"
)

// Path is where a value is, from the value that was validated: a field, an
// element of a slice or array, or the value at a key of a map, in turn.
type Path []Segment

// Segment is a step of a Path. Build one with Field, Index or Key.
type Segment struct {
	Kind SegmentKind
	// Name is the name of a field, as in JSON, or the key of a map as text.
	Name string
	// Index is the index of an element.
	Index int
}

// SegmentKind tells a field, an element or a map value apart.
type SegmentKind uint8

const (
	FieldSegment SegmentKind = iota
	IndexSegment
	KeySegment
)

// Field is the segment of the field named name.
func Field(name string) Segment { return Segment{Kind: FieldSegment, Name: name} }

// Index is the segment of the element i of a slice or array.
func Index(i int) Segment { return Segment{Kind: IndexSegment, Index: i} }

// Key is the segment of the value at key k of a map. The key is kept as
// text: fmt formats keys that are not strings.
func Key[K comparable](k K) Segment {
	if s, ok := any(k).(string); ok {
		return Segment{Kind: KeySegment, Name: s}
	}
	return Segment{Kind: KeySegment, Name: fmt.Sprint(k)}
}

// Join returns p followed by sub, in a new Path.
func (p Path) Join(sub Path) Path {
	out := make(Path, 0, len(p)+len(sub))
	return append(append(out, p...), sub...)
}

// String writes p as in "items[2].sku" and "labels[env]": fields joined by
// dots, and indexes and keys in brackets.
func (p Path) String() string {
	var b strings.Builder
	for i, s := range p {
		switch s.Kind {
		case FieldSegment:
			if i > 0 {
				b.WriteByte('.')
			}
			b.WriteString(s.Name)
		case IndexSegment:
			b.WriteByte('[')
			b.WriteString(strconv.Itoa(s.Index))
			b.WriteByte(']')
		default:
			b.WriteByte('[')
			b.WriteString(s.Name)
			b.WriteByte(']')
		}
	}
	return b.String()
}

// Pointer writes p as a JSON Pointer (RFC 6901), such as "/items/2/sku",
// which locates the value in its JSON document, whatever its keys hold. It
// is "" for an empty Path, the whole document.
func (p Path) Pointer() string {
	var b strings.Builder
	escape := strings.NewReplacer("~", "~0", "/", "~1")
	for _, s := range p {
		b.WriteByte('/')
		if s.Kind == IndexSegment {
			b.WriteString(strconv.Itoa(s.Index))
		} else {
			escape.WriteString(&b, s.Name)
		}
	}
	return b.String()
}

// ParsePath reads a path written as String writes it. A number in brackets
// is an index and any other text in brackets a key, up to the next "]": a
// key that holds "]" cannot be written this way.
func ParsePath(s string) Path {
	var p Path
	for s != "" {
		switch {
		case s[0] == '[':
			end := strings.IndexByte(s, ']')
			if end < 0 {
				return append(p, Field(s))
			}
			inner := s[1:end]
			if i, err := strconv.Atoi(inner); err == nil && i >= 0 {
				p = append(p, Index(i))
			} else {
				p = append(p, Segment{Kind: KeySegment, Name: inner})
			}
			s = strings.TrimPrefix(s[end+1:], ".")
		default:
			end := strings.IndexAny(s, ".[")
			if end < 0 {
				end = len(s)
			}
			p = append(p, Field(s[:end]))
			s = strings.TrimPrefix(s[end:], ".")
		}
	}
	return p
}
