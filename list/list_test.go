package list_test

import (
	"reflect"
	"testing"

	"github.com/mgnsk/evcache/v4/list"
)

func TestPushFront(t *testing.T) {
	var l list.List[int]

	l.PushFront(0)
	assertEqual(t, l.Len(), 1)

	l.PushFront(1)
	assertEqual(t, l.Len(), 2)

	expectValidRing(t, &l)
	expectHasExactElements(t, &l, 1, 0)
	assertEqual(t, l.Front().Value, 1)
	assertEqual(t, l.Back().Value, 0)
}

func TestPushBack(t *testing.T) {
	var l list.List[int]

	l.PushBack(0)
	assertEqual(t, l.Len(), 1)

	l.PushBack(1)
	assertEqual(t, l.Len(), 2)

	expectValidRing(t, &l)
	expectHasExactElements(t, &l, 0, 1)
	assertEqual(t, l.Front().Value, 0)
	assertEqual(t, l.Back().Value, 1)
}

func TestMoveToFront(t *testing.T) {
	t.Run("moving the back element", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.MoveToFront(l.Back())

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 2)
		expectHasExactElements(t, &l, "two", "one")
		assertEqual(t, l.Front().Value, "two")
		assertEqual(t, l.Back().Value, "one")
	})

	t.Run("moving the middle element", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.MoveToFront(l.Front().Next())

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "two", "one", "three")
		assertEqual(t, l.Front().Value, "two")
		assertEqual(t, l.Back().Value, "three")
	})

	t.Run("moving the front element", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.MoveToFront(l.Front())

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "two", "three")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "three")
	})
}

func TestMoveToBack(t *testing.T) {
	t.Run("moving the front element", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.MoveToBack(l.Front())

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 2)
		expectHasExactElements(t, &l, "two", "one")
		assertEqual(t, l.Front().Value, "two")
		assertEqual(t, l.Back().Value, "one")
	})

	t.Run("moving the middle element", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.MoveToBack(l.Front().Next())

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "three", "two")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "two")
	})

	t.Run("moving the back element", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.MoveToBack(l.Back())

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "two", "three")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "three")
	})
}

func TestMoveBefore(t *testing.T) {
	t.Run("before middle", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		two := l.PushBack("two")
		three := l.PushBack("three")
		l.MoveBefore(three, two)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "three", "two")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "two")
	})

	t.Run("before front", func(t *testing.T) {
		var l list.List[string]

		one := l.PushBack("one")
		two := l.PushBack("two")
		l.PushBack("three")
		l.MoveBefore(two, one)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "two", "one", "three")
		assertEqual(t, l.Front().Value, "two")
		assertEqual(t, l.Back().Value, "three")
	})

	t.Run("before itself", func(t *testing.T) {
		var l list.List[string]

		one := l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")

		l.MoveBefore(one, one)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "two", "three")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "three")
	})

	t.Run("single-element list", func(t *testing.T) {
		var l list.List[string]

		one := l.PushBack("one")

		l.MoveBefore(one, one)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 1)
		expectHasExactElements(t, &l, "one")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "one")
	})
}

func TestMoveAfter(t *testing.T) {
	t.Run("after middle", func(t *testing.T) {
		var l list.List[string]

		one := l.PushBack("one")
		two := l.PushBack("two")
		l.PushBack("three")
		l.MoveAfter(one, two)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "two", "one", "three")
		assertEqual(t, l.Front().Value, "two")
		assertEqual(t, l.Back().Value, "three")
	})

	t.Run("after tail", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		two := l.PushBack("two")
		three := l.PushBack("three")
		l.MoveAfter(two, three)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "three", "two")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "two")
	})

	t.Run("after itself", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		three := l.PushBack("three")
		l.MoveAfter(three, three)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "two", "three")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "three")
	})

	t.Run("single-element list", func(t *testing.T) {
		var l list.List[string]

		one := l.PushBack("one")

		l.MoveAfter(one, one)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 1)
		expectHasExactElements(t, &l, "one")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "one")
	})
}

func TestMoveForward(t *testing.T) {
	t.Run("overflow", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.Move(l.Front(), 3)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "two", "three", "one")
		assertEqual(t, l.Front().Value, "two")
		assertEqual(t, l.Back().Value, "one")
	})

	t.Run("not overflow", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.Move(l.Front(), 1)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "two", "one", "three")
		assertEqual(t, l.Front().Value, "two")
		assertEqual(t, l.Back().Value, "three")
	})
	t.Run("back element stays at back", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.Move(l.Back(), 1)
		l.Move(l.Back(), 5)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "two", "three")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "three")
	})
}

func TestMoveBackwards(t *testing.T) {
	t.Run("overflow", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.Move(l.Back(), -3)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "three", "one", "two")
		assertEqual(t, l.Front().Value, "three")
		assertEqual(t, l.Back().Value, "two")
	})

	t.Run("not overflow", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.Move(l.Back(), -1)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "three", "two")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "two")
	})

	t.Run("front element stays at front", func(t *testing.T) {
		var l list.List[string]

		l.PushBack("one")
		l.PushBack("two")
		l.PushBack("three")
		l.Move(l.Front(), -1)
		l.Move(l.Front(), -5)

		expectValidRing(t, &l)
		assertEqual(t, l.Len(), 3)
		expectHasExactElements(t, &l, "one", "two", "three")
		assertEqual(t, l.Front().Value, "one")
		assertEqual(t, l.Back().Value, "three")
	})
}

func TestForeignAndNilGuards(t *testing.T) {
	var l1, l2, empty list.List[string]
	a := l1.PushBack("a")
	b := l1.PushBack("b")
	x := l2.PushBack("x")
	detached := list.NewElement("d")

	// Empty list operations with nil/foreign elements are no-ops.
	empty.Remove(nil)
	empty.Remove(a)
	empty.MoveToFront(nil)
	empty.MoveToFront(a)
	empty.MoveToBack(nil)
	empty.MoveToBack(a)
	empty.Move(nil, 1)
	empty.Move(a, 1)
	assertEqual(t, empty.Len(), 0)

	// PushBackElem / PushFrontElem ignore nil or already-linked elements.
	l1.PushBackElem(nil)
	l1.PushFrontElem(nil)
	l1.PushBackElem(a)
	l1.PushFrontElem(x)
	assertEqual(t, l1.Len(), 2)
	assertEqual(t, l2.Len(), 1)

	// Move operations with nil, detached, or foreign elements are no-ops.
	l1.MoveAfter(nil, b)
	l1.MoveAfter(a, nil)
	l1.MoveAfter(x, b)
	l1.MoveAfter(a, x)
	l1.MoveAfter(detached, b)
	l1.MoveBefore(nil, a)
	l1.MoveBefore(b, nil)
	l1.MoveBefore(x, a)
	l1.MoveBefore(b, x)
	l1.MoveBefore(detached, a)
	l1.MoveToFront(x)
	l1.MoveToBack(x)
	l1.Move(x, 1)
	l1.Move(detached, -1)
	expectValidRing(t, &l1)
	expectHasExactElements(t, &l1, "a", "b")
	expectValidRing(t, &l2)
	expectHasExactElements(t, &l2, "x")

	// Removing foreign element or double-removing is a no-op.
	l1.Remove(x)
	l1.Remove(detached)
	l1.Remove(nil)
	assertEqual(t, l1.Len(), 2)
	assertEqual(t, l2.Len(), 1)

	l1.Remove(a)
	l1.Remove(a)
	assertEqual(t, l1.Len(), 1)
	expectValidRing(t, &l1)
	expectHasExactElements(t, &l1, "b")
}

func TestEmptyList(t *testing.T) {
	var l list.List[int]

	assertEqual(t, l.Len(), 0)
	assertEqual(t, l.Front(), (*list.Element[int])(nil))
	assertEqual(t, l.Back(), (*list.Element[int])(nil))
}

func TestNewElementDetached(t *testing.T) {
	e := list.NewElement(1)

	assertEqual(t, e.Value, 1)
	assertEqual(t, e.Next(), (*list.Element[int])(nil))
	assertEqual(t, e.Prev(), (*list.Element[int])(nil))
}

func TestDo(t *testing.T) {
	var l list.List[string]

	l.PushBack("one")
	l.PushBack("two")
	l.PushBack("three")

	assertEqual(t, l.Len(), 3)

	var elems []string
	l.Do(func(e *list.Element[string]) bool {
		elems = append(elems, e.Value)
		return true
	})

	assertEqual(t, elems, []string{"one", "two", "three"})
}

func expectValidRing[T any](t testing.TB, l *list.List[T]) {
	t.Helper()

	if l.Len() == 0 {
		assertEqual(t, l.Front(), (*list.Element[T])(nil))
		assertEqual(t, l.Back(), (*list.Element[T])(nil))
		return
	}

	assertEqual(t, l.Front().Prev(), nil)
	assertEqual(t, l.Back().Next(), nil)

	var fwd []*list.Element[T]
	for e := l.Front(); e != nil; e = e.Next() {
		fwd = append(fwd, e)
	}
	assertEqual(t, len(fwd), l.Len())

	var bwd []*list.Element[T]
	for e := l.Back(); e != nil; e = e.Prev() {
		bwd = append(bwd, e)
	}
	assertEqual(t, len(bwd), l.Len())
	for i := range fwd {
		assertEqual(t, fwd[i], bwd[len(bwd)-1-i])
	}
}

func expectHasExactElements[T any](t testing.TB, l *list.List[T], elements ...T) {
	t.Helper()

	var elems []T

	l.Do(func(e *list.Element[T]) bool {
		elems = append(elems, e.Value)

		return true
	})

	assertEqual(t, elems, elements)
}

func assertEqual[T any](t testing.TB, a, b T) {
	t.Helper()

	if !reflect.DeepEqual(a, b) {
		t.Fatalf("expected '%v' to equal '%v'", a, b)
	}
}
