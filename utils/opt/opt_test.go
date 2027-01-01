package opt_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Ryooooooga/git-wx/utils/opt"
)

func TestNone(t *testing.T) {
	t.Parallel()

	t.Run("int", func(t *testing.T) {
		t.Parallel()

		value, ok := opt.None[int]().Unwrap()
		assert.False(t, ok)
		assert.Zero(t, value)
	})

	t.Run("string", func(t *testing.T) {
		t.Parallel()

		value, ok := opt.None[string]().Unwrap()
		assert.False(t, ok)
		assert.Empty(t, value)
	})

	t.Run("pointer", func(t *testing.T) {
		t.Parallel()

		value, ok := opt.None[*int]().Unwrap()
		assert.False(t, ok)
		assert.Nil(t, value)
	})

	t.Run("zero value of Opt equals None", func(t *testing.T) {
		t.Parallel()

		var o opt.Opt[string]
		assert.Equal(t, opt.None[string](), o)
	})
}

func TestSome(t *testing.T) {
	t.Parallel()

	t.Run("int", func(t *testing.T) {
		t.Parallel()

		value, ok := opt.Some(42).Unwrap()
		assert.True(t, ok)
		assert.Equal(t, 42, value)
	})

	t.Run("string", func(t *testing.T) {
		t.Parallel()

		value, ok := opt.Some("hello").Unwrap()
		assert.True(t, ok)
		assert.Equal(t, "hello", value)
	})

	t.Run("zero value is still present", func(t *testing.T) {
		t.Parallel()

		value, ok := opt.Some(0).Unwrap()
		assert.True(t, ok)
		assert.Zero(t, value)
		assert.NotEqual(t, opt.None[int](), opt.Some(0))
	})

	t.Run("nil pointer is still present", func(t *testing.T) {
		t.Parallel()

		value, ok := opt.Some[*int](nil).Unwrap()
		assert.True(t, ok)
		assert.Nil(t, value)
	})

	t.Run("struct", func(t *testing.T) {
		t.Parallel()

		type point struct{ X, Y int }

		value, ok := opt.Some(point{X: 1, Y: 2}).Unwrap()
		assert.True(t, ok)
		assert.Equal(t, point{X: 1, Y: 2}, value)
	})
}
