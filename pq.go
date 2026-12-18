package fsst

// Item identifies a candidate by its source codes. A second code of -1
// denotes a single symbol. Materialize the bytes only for the winners.
type Item struct {
	priority      int64
	first, second int16
}

// This max-heap stores candidates by value. Prefer the left child on
// ties and leave equal priorities in place, as in the v0.1 heap.
type priorityQueue []Item

func (pq *priorityQueue) push(item Item) {
	q := append(*pq, item)
	i := len(q) - 1
	for i > 0 {
		p := (i - 1) / 2
		if q[p].priority >= item.priority {
			break
		}
		q[i] = q[p]
		i = p
	}
	q[i] = item
	*pq = q
}

func (pq *priorityQueue) pop() Item {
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
