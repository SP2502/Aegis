package events

import (
	"fmt"
	"testing"
)

func TestBoundedRing(t *testing.T) {
	r := New(2)
	for i := 0; i < 3; i++ {
		r.Add(Event{ReasonCode: fmt.Sprint(i)})
	}
	v := r.Recent()
	if len(v) != 2 || v[0].ReasonCode != "1" {
		t.Fatal(v)
	}
	v[0].ReasonCode = "modified"
	if r.Recent()[0].ReasonCode != "1" {
		t.Fatal("mutable snapshot")
	}
	r.Clear()
	if len(r.Recent()) != 0 {
		t.Fatal("clear")
	}
}
