package collections

import (
	"iter"
	"maps"
	"strings"
)

type set[K comparable] map[K]struct{}

func (s set[K]) Add(key K) {
	s[key] = struct{}{}
}

func (s set[K]) Remove(key K) {
	delete(s, key)
}

func (s set[K]) Has(key K) bool {
	_, ok := s[key]

	return ok
}

// All iterates over the keys in no particular order.
func (s set[K]) All() iter.Seq[K] {
	return maps.Keys(s)
}

// StringSet is a case-sensitive set of strings.
type StringSet struct {
	set[string]
}

func NewStringSet(keys ...string) StringSet {
	s := StringSet{make(set[string], len(keys))}

	for _, key := range keys {
		s.Add(key)
	}

	return s
}

// FoldedStringSet is a case-insensitive set of strings. Keys are stored in lower case.
// It must override every set method that takes a key.
type FoldedStringSet struct {
	set[string]
}

func NewFoldedStringSet(keys ...string) FoldedStringSet {
	s := FoldedStringSet{make(set[string], len(keys))}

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
