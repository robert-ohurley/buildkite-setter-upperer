// Package steps runs idempotent install steps: each step reports whether it
// is already done, and only steps that aren't get applied.
package steps

import (
	"context"
	"fmt"
	"io"
)

type Step interface {
	Name() string
	Check(ctx context.Context) (done bool, err error)
	Apply(ctx context.Context) error
}

// Func builds a Step from closures.
type Func struct {
	Desc    string
	CheckFn func(context.Context) (bool, error)
	ApplyFn func(context.Context) error
}

func (f Func) Name() string                            { return f.Desc }
func (f Func) Check(ctx context.Context) (bool, error) { return f.CheckFn(ctx) }
func (f Func) Apply(ctx context.Context) error         { return f.ApplyFn(ctx) }

type Runner struct {
	Out    io.Writer
	DryRun bool
}

func (r Runner) Run(ctx context.Context, steps []Step) error {
	for _, s := range steps {
		done, err := s.Check(ctx)
		if err != nil {
			return fmt.Errorf("%s: check: %w", s.Name(), err)
		}
		switch {
		case done:
			fmt.Fprintf(r.Out, "ok:    %s\n", s.Name())
		case r.DryRun:
			fmt.Fprintf(r.Out, "would: %s\n", s.Name())
		default:
			fmt.Fprintf(r.Out, "apply: %s\n", s.Name())
			if err := s.Apply(ctx); err != nil {
				return fmt.Errorf("%s: %w", s.Name(), err)
			}
		}
	}
	return nil
}
