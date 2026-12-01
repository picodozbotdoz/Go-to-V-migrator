package stream

import "errors"

type Stream[T any] struct {
	cur  T
	err  error
	done bool
}

func New[T any](v T) *Stream[T] { return &Stream[T]{cur: v} }

func (s *Stream[T]) Next() bool {
	if s.err != nil || s.done {
		return false
	}
	s.done = true
	return true
}

func (s *Stream[T]) Fail(msg string) { s.err = errors.New(msg) }
func (s *Stream[T]) Err() error     { return s.err }
func (s *Stream[T]) Cur() T         { return s.cur }
