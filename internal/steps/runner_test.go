package steps

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

type fake struct {
	name    string
	done    bool
	err     error
	applied bool
}

func (f *fake) step() Step {
	return Func{
		Desc:    f.name,
		CheckFn: func(context.Context) (bool, error) { return f.done, nil },
		ApplyFn: func(context.Context) error {
			f.applied = true
			return f.err
		},
	}
}

func TestRunnerSkipsDoneAndAppliesRest(t *testing.T) {
	a, b := &fake{name: "a", done: true}, &fake{name: "b"}
	var out bytes.Buffer
	if err := (Runner{Out: &out}).Run(context.Background(), []Step{a.step(), b.step()}); err != nil {
		t.Fatal(err)
	}
	if a.applied {
		t.Error("a was done, should not apply")
	}
	if !b.applied {
		t.Error("b should apply")
	}
}

func TestRunnerDryRunAppliesNothing(t *testing.T) {
	a := &fake{name: "create user"}
	var out bytes.Buffer
	if err := (Runner{Out: &out, DryRun: true}).Run(context.Background(), []Step{a.step()}); err != nil {
		t.Fatal(err)
	}
	if a.applied {
		t.Error("dry run applied a step")
	}
	if !strings.Contains(out.String(), "would: create user") {
		t.Errorf("output %q missing dry-run line", out.String())
	}
}

func TestRunnerStopsOnError(t *testing.T) {
	a, b := &fake{name: "a", err: errors.New("boom")}, &fake{name: "b"}
	var out bytes.Buffer
	err := (Runner{Out: &out}).Run(context.Background(), []Step{a.step(), b.step()})
	if err == nil || !strings.Contains(err.Error(), "a: boom") {
		t.Fatalf("got err %v", err)
	}
	if b.applied {
		t.Error("b ran after a failed")
	}
}
