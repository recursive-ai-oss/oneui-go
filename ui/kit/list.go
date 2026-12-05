package kit

import (
	"fmt"
	"slices"
	"strconv"

	"recursiveai.org/go/oneui/ui"
)

// ListOptions configure a [List]. Items returns the current items; it may be
// called often, so return the same slice while nothing changed. Build
// creates the content of one row and Bind fills it for an item; leave both
// nil and set Text to get a row with a label. RowHeight is the fixed height
// of every row (pixels). OnSelect and OnActivate (both optional) run when the
// selection changes (by keys, click or [List.Select]) and when Enter is
// pressed on the selected row.
type ListOptions[T comparable] struct {
	Items      func() []T
	Text       func(T) string
	Build      func() *ui.Element
	Bind       func(row *ui.Element, item T, index int)
	RowHeight  ui.Length
	OnSelect   func(item T, index int)
	OnActivate func(item T, index int)
	ID         string
	// RowIDPrefix names the rows: "<prefix><index>". It defaults to "<ID>/row/".
	RowIDPrefix string
}

// List is a virtualised, selectable list: only the rows near the visible
// part exist as elements, however many items there are. The list element is
// focusable (role "listbox"); Up and Down move the selection, Home and End
// jump, PageUp and PageDown move a page, Enter activates. Rows have kind
// "ListRow", role "row", the value of their index, and the classes
// "selected" and "odd". The selection follows the item, not the index,
// when the list changes.
type List[T comparable] struct {
	o        ListOptions[T]
	el       *ui.Element
	content  *ui.Element
	rows     map[int]*ui.Element
	items    []T
	rowH     float64
	sel      int
	selItem  T
	first    int
	rowIDPfx string
	src      *T // first element of the slice last read
}

// NewList builds a [List].
func NewList[T comparable](o ListOptions[T]) *List[T] {
	l := &List[T]{o: o, rows: map[int]*ui.Element{}, sel: -1, first: -1, rowH: o.RowHeight.Value}
	if l.rowH <= 0 {
		l.rowH = 24
	}
	l.rowIDPfx = o.RowIDPrefix
	if l.rowIDPfx == "" {
		l.rowIDPfx = o.ID + "/row/"
	}
	l.el = ui.NewElement("List").SetRole("listbox").Focusable(true).Class(FocusableClass)
	if o.ID != "" {
		l.el.Named(o.ID)
	}
	l.el.Style(func(s *ui.Style) {
		s.Overflow(ui.OverflowHidden, ui.OverflowScroll).Direction(ui.DirectionColumn).AlignItems(ui.AlignStretch)
	})
	l.content = ui.NewElement("ListContent")
	l.content.Style(func(s *ui.Style) { s.Position(ui.PositionRelative).Shrink(0) })
	l.content.BindStyle(func(s *ui.Style) { s.Height(ui.Px(float64(len(l.items)) * l.rowH)) })
	_ = l.el.Add(l.content)
	l.el.OnUpdate(func(*ui.Element) { l.refresh() })
	l.el.On(ui.KeyDown, l.key)
	// Focus with nothing selected selects the first item, so the keys have a place to start.
	l.el.OnFocus(func() {
		if l.sel < 0 && l.Count() > 0 {
			_ = l.Select(0)
		}
	})
	l.refresh()
	return l
}

// TextList returns a [List] whose rows show text(item). The other settings
// (RowHeight, OnSelect, OnActivate, ID, RowIDPrefix) come from o; its Items,
// Text, Build and Bind fields are ignored.
func TextList[T comparable](items func() []T, text func(T) string, o ListOptions[T]) *List[T] {
	o.Items, o.Text, o.Build, o.Bind = items, text, nil, nil
	return NewList(o)
}

// VirtualList returns a [List] whose rows are built by build and filled by
// bind. The other settings come from o, as for [TextList].
func VirtualList[T comparable](items func() []T, build func() *ui.Element, bind func(*ui.Element, T, int), o ListOptions[T]) *List[T] {
	o.Items, o.Text, o.Build, o.Bind = items, nil, build, bind
	return NewList(o)
}

// Element returns the list's element.
func (l *List[T]) Element() *ui.Element { return l.el }

// Count returns the number of items.
func (l *List[T]) Count() int { l.loadItems(false); return len(l.items) }

// RealizedRowCount returns how many rows currently exist as elements.
func (l *List[T]) RealizedRowCount() int { return len(l.rows) }

// FirstRealizedIndex returns the index of the first row that exists, -1 when none.
func (l *List[T]) FirstRealizedIndex() int { return l.first }

// SelectedIndex returns the selected index, -1 when nothing is selected.
func (l *List[T]) SelectedIndex() int { return l.sel }

// SelectedItem returns the selected item; ok is false when nothing is selected.
func (l *List[T]) SelectedItem() (item T, ok bool) {
	if l.sel < 0 {
		return item, false
	}
	return l.selItem, true
}

// loadItems reads the items. A slice that is the one already read (same
// first element, same length) is not compared again, so a very long list
// costs nothing per frame; [List.Invalidate] forces the comparison for items
// changed in place.
func (l *List[T]) loadItems(force bool) {
	items := l.o.Items()
	if !force && len(items) == len(l.items) && len(items) > 0 && l.src == &items[0] {
		return
	}
	if len(items) > 0 {
		l.src = &items[0]
	} else {
		l.src = nil
	}
	if !slices.Equal(items, l.items) {
		l.items = slices.Clone(items)
		l.reselect()
	}
}

// reselect finds the selected item again after the items changed.
func (l *List[T]) reselect() {
	if l.sel < 0 {
		return
	}
	if l.sel < len(l.items) && l.items[l.sel] == l.selItem {
		return
	}
	if i := slices.Index(l.items, l.selItem); i >= 0 {
		l.sel = i
		return
	}
	l.sel = -1
}

// Invalidate re-reads the items and rebinds every row in place. Call it when
// the items changed without the slice changing identity.
func (l *List[T]) Invalidate() { l.loadItems(true); l.refresh() }

func (l *List[T]) clientHeight() float64 {
	h := l.el.AbsoluteBounds().H
	if h <= 0 {
		if t := l.el.Tree(); t != nil {
			h = t.Height()
		} else {
			h = 600
		}
	}
	return h
}

func (l *List[T]) refresh() {
	l.loadItems(false)
	h := l.clientHeight()
	scroll := l.el.Scroll().Y
	first := int(scroll/l.rowH) - 2
	last := int((scroll+h)/l.rowH) + 2
	first = max(first, 0)
	last = min(last, len(l.items)-1)
	for i, r := range l.rows {
		if i < first || i > last {
			l.content.Remove(r)
			delete(l.rows, i)
		}
	}
	for i := first; i <= last; i++ {
		r, ok := l.rows[i]
		if !ok {
			r = l.newRow(i)
			l.rows[i] = r
			_ = l.content.Add(r)
		}
		l.bindRow(r, i)
	}
	l.first = -1
	for i := range l.rows {
		if l.first < 0 || i < l.first {
			l.first = i
		}
	}
}

func (l *List[T]) newRow(i int) *ui.Element {
	r := ui.NewElement("ListRow").SetRole("row").Named(fmt.Sprintf("%s%d", l.rowIDPfx, i))
	r.Style(func(s *ui.Style) {
		s.Position(ui.PositionAbsolute).Left(ui.Px(0)).Right(ui.Px(0)).Top(ui.Px(float64(i) * l.rowH)).Height(ui.Px(l.rowH)).AlignItems(ui.AlignCenter)
	})
	switch {
	case l.o.Build != nil:
		_ = r.Add(l.o.Build())
	default:
		_ = r.Add(ui.Label(""))
	}
	r.OnClick(func() { _ = l.Select(i) })
	return r
}

func (l *List[T]) bindRow(r *ui.Element, i int) {
	item := l.items[i]
	r.SetValue(strconv.Itoa(i))
	r.SetClass("selected", i == l.sel)
	r.SetClass("odd", i%2 == 1)
	switch {
	case l.o.Bind != nil:
		l.o.Bind(r.ChildAt(0), item, i)
	case l.o.Text != nil:
		r.ChildAt(0).SetText(l.o.Text(item))
	}
}

// Select selects the item at index (-1 clears the selection), scrolls it
// into view and calls OnSelect when the selection changed. An index outside
// [-1, Count) returns [ui.ErrInvalidArgument].
func (l *List[T]) Select(index int) error {
	l.loadItems(false)
	if index < -1 || index >= len(l.items) {
		return fmt.Errorf("%w: list index %d out of range [-1,%d)", ui.ErrInvalidArgument, index, len(l.items))
	}
	if index == l.sel {
		return nil
	}
	l.sel = index
	if index >= 0 {
		l.selItem = l.items[index]
		l.reveal(index)
	}
	l.refresh()
	if index >= 0 && l.o.OnSelect != nil {
		l.o.OnSelect(l.selItem, index)
	}
	return nil
}

func (l *List[T]) reveal(i int) {
	top, bottom := float64(i)*l.rowH, float64(i+1)*l.rowH
	s := l.el.Scroll().Y
	h := l.clientHeight()
	switch {
	case top < s:
		l.el.ScrollTo(0, top)
	case bottom > s+h:
		l.el.ScrollTo(0, bottom-h)
	}
}

// ScrollToIndex scrolls so that the item at index is the first visible row
// (as far as the content allows).
func (l *List[T]) ScrollToIndex(index int) {
	l.el.ScrollTo(0, float64(index)*l.rowH)
	l.refresh()
}

func (l *List[T]) key(_ *ui.Element, ev *ui.Event) bool {
	n := len(l.items)
	if n == 0 {
		return false
	}
	page := max(1, int(l.clientHeight()/l.rowH))
	var target int
	switch ev.Key {
	case "ArrowDown":
		target = l.sel + 1
		if l.sel < 0 {
			target = 0
		}
		if target >= n {
			return false
		}
	case "ArrowUp":
		if l.sel <= 0 {
			return false
		}
		target = l.sel - 1
	case "Home":
		target = 0
	case "End":
		target = n - 1
	case "PageDown":
		target = min(n-1, max(l.sel, 0)+page)
	case "PageUp":
		target = max(0, l.sel-page)
	case "Enter":
		if l.sel >= 0 && l.o.OnActivate != nil {
			l.o.OnActivate(l.selItem, l.sel)
			return true
		}
		return false
	default:
		return false
	}
	_ = l.Select(target)
	return true
}

// ColumnWidth is how a table column gets its width: a fixed length, or a
// share of the free space.
type ColumnWidth struct {
	fixed ui.Length
	grow  float64
	isFix bool
}

// FixedWidth gives a column a fixed width.
func FixedWidth(l ui.Length) ColumnWidth { return ColumnWidth{fixed: l, isFix: true} }

// FlexWidth gives a column a share (grow factor) of the free width.
func FlexWidth(grow float64) ColumnWidth { return ColumnWidth{grow: grow} }

// Column describes one column of a [Table].
type Column[T any] struct {
	Title    string
	Cell     func(T) string
	Width    ColumnWidth
	Sortable bool
	AlignEnd bool
}

// Table is a [List] under a header row: columns with fixed or flexible
// widths, optional sortable headers and a selectable, virtualised body. The
// table does not reorder rows: a click on a sortable header calls OnSort
// with the column and direction (ascending first, then toggling) and the
// application supplies the rows in that order.
type Table[T comparable] struct {
	el      *ui.Element
	body    *List[T]
	headers []*ui.Element
	sortCol int
	sortDes bool
	onSort  func(col int, desc bool)
}

// TableOptions are the optional settings of a [Table]. RowHeight, OnSelect,
// OnActivate and ID are as for [ListOptions]; OnSort runs when a sortable
// column header is activated, with the column and whether it is now
// descending.
type TableOptions[T comparable] struct {
	RowHeight  ui.Length
	OnSort     func(col int, desc bool)
	OnSelect   func(item T, index int)
	OnActivate func(item T, index int)
	ID         string
}

// NewTable builds a [Table] of the columns over the rows that rows returns.
func NewTable[T comparable](cols []Column[T], rows func() []T, o TableOptions[T]) *Table[T] {
	rowHeight, onSort, onSelect, onActivate, id := o.RowHeight, o.OnSort, o.OnSelect, o.OnActivate, o.ID
	t := &Table[T]{sortCol: -1, onSort: onSort}
	t.el = ui.NewElement("Table").SetRole("table").Column()
	if id != "" {
		t.el.Named(id)
	}
	size := func(e *ui.Element, c Column[T]) {
		e.Style(func(s *ui.Style) {
			if c.Width.isFix {
				s.Width(c.Width.fixed).Shrink(0)
			} else {
				g := c.Width.grow
				if g <= 0 {
					g = 1
				}
				s.Grow(g).Basis(ui.Px(0)).MinWidth(ui.Px(0))
			}
			if c.AlignEnd {
				s.JustifyContent(ui.AlignEnd)
			}
		})
	}
	head := ui.NewElement("TableHeader").Row()
	for i, c := range cols {
		h := ui.NewElement("HeaderCell").Named(fmt.Sprintf("%s/header/%d", id, i)).SetRole("columnheader")
		_ = h.Add(ui.Label(c.Title))
		size(h, c)
		if c.Sortable {
			h.Focusable(true).Class(FocusableClass)
			h.OnClick(func() {
				if t.sortCol == i {
					t.sortDes = !t.sortDes
				} else {
					t.sortCol, t.sortDes = i, false
				}
				t.markSort()
				if t.onSort != nil {
					t.onSort(i, t.sortDes)
				}
			})
		}
		t.headers = append(t.headers, h)
		_ = head.Add(h)
	}
	t.body = NewList(ListOptions[T]{
		Items: rows, RowHeight: rowHeight, OnSelect: onSelect, OnActivate: onActivate, ID: id + "/body", RowIDPrefix: id + "/row/",
		Build: func() *ui.Element {
			r := ui.NewElement("TableRow").Row()
			for _, c := range cols {
				cell := ui.NewElement("Cell")
				_ = cell.Add(ui.Label(""))
				size(cell, c)
				_ = r.Add(cell)
			}
			return r
		},
		Bind: func(row *ui.Element, item T, _ int) {
			for i, c := range cols {
				row.ChildAt(i).ChildAt(0).SetText(c.Cell(item))
			}
		},
	})
	t.body.Element().Grow(1)
	_ = t.el.Add(head, t.body.Element())
	return t
}

func (t *Table[T]) markSort() {
	for i, h := range t.headers {
		h.SetClass("sorted", i == t.sortCol)
		h.SetClass("asc", i == t.sortCol && !t.sortDes)
		h.SetClass("desc", i == t.sortCol && t.sortDes)
	}
}

// Element returns the table's element.
func (t *Table[T]) Element() *ui.Element { return t.el }

// Body returns the list of rows.
func (t *Table[T]) Body() *List[T] { return t.body }

// SortColumn returns the column the header shows as sorted, -1 for none.
func (t *Table[T]) SortColumn() int { return t.sortCol }

// SortDescending reports whether the sorted column shows descending.
func (t *Table[T]) SortDescending() bool { return t.sortDes }

// SetSort sets the sort indicator without calling OnSort; column -1 clears it.
func (t *Table[T]) SetSort(col int, desc bool) {
	if col < 0 || col >= len(t.headers) {
		col, desc = -1, false
	}
	t.sortCol, t.sortDes = col, desc
	t.markSort()
}
