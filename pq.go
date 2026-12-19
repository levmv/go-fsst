package fsst

type item struct {
	priority int64
	// Source symbol codes; second == -1 denotes a single symbol.
	first, second int16
}

// This max-heap stores candidates by value. Prefer the left child on
// ties and leave equal priorities in place, as in the v0.1 heap.
type priorityQueue []item

func (pq *priorityQueue) push(it item) {
	q := append(*pq, it)
	i := len(q) - 1
	for i > 0 {
		p := (i - 1) / 2
		if q[p].priority >= it.priority {
			break
		}
		q[i] = q[p]
		i = p
	}
	q[i] = it
	*pq = q
}

func (pq *priorityQueue) pop() item {
	q := *pq
	top, last := q[0], q[len(q)-1]
	n := len(q) - 1
	i := 0
	for 2*i+1 < n {
		child := 2*i + 1
		if child+1 < n && q[child+1].priority > q[child].priority {
			child++
		}
		if q[child].priority <= last.priority {
			break
		}
		q[i] = q[child]
		i = child
	}
	q[i] = last
	*pq = q[:n]
	return top
}
