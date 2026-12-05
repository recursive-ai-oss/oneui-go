package reloadimpl

import (
	"reflect"
	"strconv"
	"strings"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/rt"
)

// State reads the state or parameter called name of component c. It reports false when c has no
// such member.
func State(c oneui.Component, name string) (any, bool) {
	rv := reflect.ValueOf(c)
	if rv.Kind() != reflect.Pointer || rv.Elem().Kind() != reflect.Struct {
		return nil, false
	}
	for _, f := range fieldsOf(rv) {
		if f == name {
			return rv.Elem().FieldByName(name).Interface(), true
		}
	}
	return nil, false
}

// SetState sets the state or parameter called name of component c through its generated setter, so
// the nodes bound to it update. value is converted to the field's type when Go allows it. It
// reports false when c has no such member or the value does not fit.
func SetState(c oneui.Component, name string, value any) (ok bool) {
	rv := reflect.ValueOf(c)
	if _, found := State(c, name); !found {
		return false
	}
	m := rv.MethodByName("Set" + name)
	if !m.IsValid() {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	v := reflect.ValueOf(value)
	t := m.Type().In(0)
	if !v.IsValid() {
		v = reflect.Zero(t)
	} else if !v.Type().AssignableTo(t) {
		if !v.Type().ConvertibleTo(t) || t.Kind() == reflect.String && v.Kind() != reflect.String {
			return false
		}
		v = v.Convert(t)
	}
	m.Call([]reflect.Value{v})
	return true
}

// ContextState reads a state value by a path from a root component: the root's type name, then
// the type names of children (Child or Child[0] for the first, Child[1] for the second), and
// last the state name, for example "App/Child[2]/Title". It reports false when nothing is there.
func ContextState(root oneui.Component, path string) (any, bool) {
	segs := strings.Split(path, "/")
	if len(segs) < 2 || segs[0] != typeName(root) {
		return nil, false
	}
	cur := root
	for _, seg := range segs[1 : len(segs)-1] {
		name, idx := seg, 0
		if i := strings.IndexByte(seg, '['); i > 0 && strings.HasSuffix(seg, "]") {
			n, err := strconv.Atoi(seg[i+1 : len(seg)-1])
			if err != nil || n < 0 {
				return nil, false
			}
			name, idx = seg[:i], n
		}
		var next oneui.Component
		if s := rt.ScopeOf(cur); s != nil {
			count := 0
			for _, ch := range s.Components() {
				if typeName(ch) == name {
					if count == idx {
						next = ch
						break
					}
					count++
				}
			}
		}
		if next == nil {
			return nil, false
		}
		cur = next
	}
	return State(cur, segs[len(segs)-1])
}
