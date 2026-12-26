package modules

import (
	"aegis/core/capabilities"
	"context"
	"errors"
	"testing"
)

type fake struct {
	id          string
	start, stop int
	fail        bool
	failStop    bool
}

func (f *fake) ID() string { return f.id }
func (f *fake) Start(context.Context) error {
	f.start++
	if f.fail {
		return errors.New("failed")
	}
	return nil
}
func (f *fake) Stop(context.Context) error {
	f.stop++
	if f.failStop {
		return errors.New("stop failed")
	}
	return nil
}
func (f *fake) Status(context.Context) capabilities.ModuleStatus {
	return capabilities.ModuleStatus{FeatureID: f.id}
}
func TestLifecycle(t *testing.T) {
	a := &fake{id: "a"}
	m, e := New(a)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	m.Start(ctx)
	m.Start(ctx)
	if a.start != 1 {
		t.Fatal(a)
	}
	m.Stop(ctx)
	m.Stop(ctx)
	if a.stop != 1 {
		t.Fatal(a)
	}
	m.Start(ctx)
	m.Stop(ctx)
	if a.start != 2 || a.stop != 2 {
		t.Fatal(a)
	}
}
func TestFailureRollback(t *testing.T) {
	a, b := &fake{id: "a"}, &fake{id: "b", fail: true}
	m, _ := New(a, b)
	if m.Start(context.Background()) == nil {
		t.Fatal("failure masked")
	}
	if a.stop != 1 || b.stop != 1 {
		t.Fatal("rollback missing")
	}
	if _, e := New(a, a); e == nil {
		t.Fatal("duplicate")
	}
}

func TestRetryFailedStop(t *testing.T) {
	f := &fake{id: "a", failStop: true}
	m, _ := New(f)
	m.Start(context.Background())
	if m.Stop(context.Background()) == nil {
		t.Fatal("failure hidden")
	}
	if m.Start(context.Background()) == nil {
		t.Fatal("started during pending shutdown")
	}
	f.failStop = false
	if e := m.Stop(context.Background()); e != nil {
		t.Fatal(e)
	}
	if f.stop != 2 {
		t.Fatal("stop not retried")
	}
}
