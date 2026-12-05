package dom

import "recursiveai.org/go/oneui/changeset"

// maxIDGap bounds how far past the end of the dense table an id may land and
// still be stored there. Ids come from a producer that counts up from one, so
// they are almost always dense; a producer that jumps (or a hostile change
// set) goes to the map and cannot make the table grow by more than this per
// node it creates.
const maxIDGap = 64

// nodeMap maps node ids to nodes. It is a slice indexed by id for the dense
// run of ids a producer allocates, which makes a lookup an index and a create
// an append, with a map behind it for ids far past that run.
type nodeMap struct {
	dense  []*Node
	sparse map[changeset.NodeID]*Node
	n      int
}

func (m *nodeMap) get(id changeset.NodeID) *Node {
	if uint64(id) < uint64(len(m.dense)) {
		return m.dense[id]
	}
	return m.sparse[id]
}

func (m *nodeMap) put(id changeset.NodeID, n *Node) {
	if m.get(id) == nil {
		m.n++
	}
	switch {
	case uint64(id) < uint64(len(m.dense)):
		m.dense[id] = n
	case uint64(id) <= uint64(len(m.dense))+maxIDGap:
		for uint64(len(m.dense)) <= uint64(id) {
			m.dense = append(m.dense, nil)
		}
		m.dense[id] = n
	default:
		if m.sparse == nil {
			m.sparse = map[changeset.NodeID]*Node{}
		}
		m.sparse[id] = n
	}
}

func (m *nodeMap) del(id changeset.NodeID) {
	if m.get(id) == nil {
		return
	}
	m.n--
	if uint64(id) < uint64(len(m.dense)) {
		m.dense[id] = nil
		return
	}
	delete(m.sparse, id)
}

func (m *nodeMap) len() int { return m.n }
