package oneui

// nodeTable tracks the tree the context has built: enough to destroy a
// subtree's listeners when it is removed, and to ignore a second removal. Ids
// are never reused, so it is indexed by id in fixed chunks; a chunk is freed
// once every node in it is gone, so a long-running application that churns
// through millions of nodes keeps memory proportional to the live ones.
type nodeTable struct {
	chunks []*nodeChunk
}

const chunkBits = 10

type nodeChunk struct {
	live  int
	nodes [1 << chunkBits]nodeInfo
}

type nodeInfo struct {
	parent, first, last, prev, next NodeID
	live                            bool
}

func (t *nodeTable) get(id NodeID) *nodeInfo {
	ci := int(id >> chunkBits)
	if ci >= len(t.chunks) || t.chunks[ci] == nil {
		return nil
	}
	return &t.chunks[ci].nodes[id&(1<<chunkBits-1)]
}

func (t *nodeTable) add(id NodeID) {
	ci := int(id >> chunkBits)
	for ci >= len(t.chunks) {
		t.chunks = append(t.chunks, nil)
	}
	if t.chunks[ci] == nil {
		t.chunks[ci] = new(nodeChunk)
	}
	c := t.chunks[ci]
	c.nodes[id&(1<<chunkBits-1)] = nodeInfo{live: true}
	c.live++
}

func (t *nodeTable) alive(id NodeID) bool {
	n := t.get(id)
	return n != nil && n.live
}

func (t *nodeTable) unlink(id NodeID) {
	n := t.get(id)
	if n == nil || n.parent == 0 {
		return
	}
	if p := t.get(n.parent); p != nil {
		if n.prev != 0 {
			t.get(n.prev).next = n.next
		} else {
			p.first = n.next
		}
		if n.next != 0 {
			t.get(n.next).prev = n.prev
		} else {
			p.last = n.prev
		}
	}
	n.parent, n.prev, n.next = 0, 0, 0
}

// link records child as a child of parent before the sibling before (0 for
// the end). The sink's root container is tracked as a parent on first use.
func (t *nodeTable) link(parent, child, before NodeID) {
	c := t.get(child)
	if c == nil || !c.live {
		return
	}
	t.unlink(child)
	p := t.get(parent)
	if p == nil || !p.live {
		if parent != Root {
			return
		}
		t.add(Root)
		p = t.get(Root)
	}
	c.parent = parent
	b := t.get(before)
	if before != 0 && b != nil && b.live && b.parent == parent {
		c.next = before
		c.prev = b.prev
		if b.prev != 0 {
			t.get(b.prev).next = child
		} else {
			p.first = child
		}
		b.prev = child
		return
	}
	c.prev = p.last
	if p.last != 0 {
		t.get(p.last).next = child
	} else {
		p.first = child
	}
	p.last = child
}

// kill unlinks id and marks it and its descendants dead, calling onDead for
// each.
func (t *nodeTable) kill(id NodeID, onDead func(NodeID)) {
	t.unlink(id)
	stack := []NodeID{id}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := t.get(x)
		if n == nil || !n.live {
			continue
		}
		for ch := n.first; ch != 0; {
			next := t.get(ch).next
			stack = append(stack, ch)
			ch = next
		}
		onDead(x)
		n.live = false
		ci := int(x >> chunkBits)
		c := t.chunks[ci]
		c.live--
		if c.live == 0 && ci < len(t.chunks)-1 {
			t.chunks[ci] = nil
		}
	}
}
