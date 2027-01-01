package opt

type Opt[T any] struct {
	value  T
	exists bool
}

func None[T any]() Opt[T] {
	var zero T
	return Opt[T]{value: zero, exists: false}
}

func Some[T any](value T) Opt[T] {
	return Opt[T]{value: value, exists: true}
}

func (o Opt[T]) Unwrap() (T, bool) {
	return o.value, o.exists
}
