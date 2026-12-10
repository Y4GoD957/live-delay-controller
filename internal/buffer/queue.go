package buffer

// queue is a FIFO with indexed access. The backing array is compacted once the
// consumed prefix dominates it, so memory stays proportional to the length.
type queue[T any] struct {
	data []T
	head int
}

func (q *queue[T]) len() int { return len(q.data) - q.head }

func (q *queue[T]) at(i int) T { return q.data[q.head+i] }

func (q *queue[T]) push(v T) { q.data = append(q.data, v) }

func (q *queue[T]) pop() {
	var zero T
	q.data[q.head] = zero // release the reference for the garbage collector
	q.head++

	if q.head > 1024 && q.head > len(q.data)/2 {
		n := copy(q.data, q.data[q.head:])
		clear(q.data[n:])
		q.data = q.data[:n]
		q.head = 0
	}
}
