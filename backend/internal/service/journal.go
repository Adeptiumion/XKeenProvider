package service

import "sync"

// journal — потокобезопасный кольцевой буфер записей (новые — в начале).
type journal[T any] struct {
	mu    sync.Mutex
	max   int
	items []T
}

// newJournal создаёт кольцевой буфер на max записей.
func newJournal[T any](max int) *journal[T] {
	return &journal[T]{max: max}
}

// Add добавляет запись в начало буфера, отбрасывая самые старые.
func (j *journal[T]) Add(item T) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.items = append([]T{item}, j.items...)
	if len(j.items) > j.max {
		j.items = j.items[:j.max]
	}
}

// List возвращает копию записей (от новых к старым).
func (j *journal[T]) List() []T {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]T, len(j.items))
	copy(out, j.items)
	return out
}
