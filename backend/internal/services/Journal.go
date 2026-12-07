package services

import "sync"

// Journal — потокобезопасный кольцевой буфер записей (новые — в начале).
type Journal[T any] struct {
	mu    sync.Mutex
	max   int
	items []T
}

// NewJournal создаёт кольцевой буфер на max записей.
func NewJournal[T any](max int) *Journal[T] {
	return &Journal[T]{max: max}
}

// Add добавляет запись в начало буфера, отбрасывая самые старые.
func (j *Journal[T]) Add(item T) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.items = append([]T{item}, j.items...)
	if len(j.items) > j.max {
		j.items = j.items[:j.max]
	}
}

// List возвращает копию записей (от новых к старым).
func (j *Journal[T]) List() []T {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]T, len(j.items))
	copy(out, j.items)
	return out
}
