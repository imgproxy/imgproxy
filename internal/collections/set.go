package collections

import (
	"iter"
	"maps"
	"strings"
)

// Set is a generic set. Use make or a map literal to create it.
type Set[K comparable] map[K]struct{}

func (s Set[K]) Add(key K) {
	s[key] = struct{}{}
}

func (s Set[K]) Remove(key K) {
	delete(s, key)
}

func (s Set[K]) Has(key K) bool {
	_, ok := s[key]

	return ok
}

// All iterates over the keys in no particular order.
func (s Set[K]) All() iter.Seq[K] {
	return maps.Keys(s)
}

// StringSet is a case-sensitive set of strings.
type StringSet = Set[string]

func NewStringSet(keys ...string) StringSet {
	s := make(StringSet, len(keys))

	for _, key := range keys {
		s.Add(key)
	}

	return s
}

// FoldedStringSet is a case-insensitive set of strings. Keys are stored in lower case.
type FoldedStringSet struct {
	set Set[string] // not embedded, so that folding can't be bypassed
}

func NewFoldedStringSet(keys ...string) FoldedStringSet {
	s := FoldedStringSet{make(Set[string], len(keys))}

	for _, key := range keys {
		s.Add(key)
	}

	return s
}

func (s FoldedStringSet) Add(key string) {
	s.set.Add(strings.ToLower(key))
}

func (s FoldedStringSet) Remove(key string) {
	s.set.Remove(strings.ToLower(key))
}

func (s FoldedStringSet) Has(key string) bool {
	return s.set.Has(strings.ToLower(key))
}

// All iterates over the lowercase keys in no particular order.
func (s FoldedStringSet) All() iter.Seq[string] {
	return s.set.All()
}
