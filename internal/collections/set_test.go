package collections_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/imgproxy/imgproxy/v4/internal/collections"
)

func TestSet(t *testing.T) {
	s := collections.Set[int]{1: {}, 2: {}}
	s.Add(3)
	s.Remove(1)

	require.True(t, s.Has(3))
	require.False(t, s.Has(1))
	require.Equal(t, []int{2, 3}, slices.Sorted(s.All()))
}

func TestStringSet(t *testing.T) {
	s := collections.NewStringSet("Foo", "bar")
	s.Add("foo")
	s.Remove("BAR")

	require.True(t, s.Has("Foo"))
	require.False(t, s.Has("FOO"))
	require.Equal(t, []string{"Foo", "bar", "foo"}, slices.Sorted(s.All()))

	s.Remove("bar")
	require.False(t, s.Has("bar"))
}

func TestFoldedStringSet(t *testing.T) {
	s := collections.NewFoldedStringSet("Foo", "bar")
	s.Add("FOO")
	s.Add("Baz")
	s.Remove("BAR")

	require.True(t, s.Has("fOO"))
	require.False(t, s.Has("bar"))
	require.Equal(t, []string{"baz", "foo"}, slices.Sorted(s.All()))
}
