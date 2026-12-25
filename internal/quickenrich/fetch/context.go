package fetch

import "context"

const MaximumScrollSteps = 50

type scrollKey struct{}

func WithScroll(ctx context.Context, steps int) context.Context {
	if steps <= 0 {
		return ctx
	}
	return context.WithValue(ctx, scrollKey{}, steps)
}

func ScrollFrom(ctx context.Context) int {
	steps, _ := ctx.Value(scrollKey{}).(int)
	return steps
}

type togglesKey struct{}

func WithToggles(ctx context.Context, enabled bool) context.Context {
	if !enabled {
		return ctx
	}
	return context.WithValue(ctx, togglesKey{}, true)
}

func TogglesFrom(ctx context.Context) bool {
	enabled, _ := ctx.Value(togglesKey{}).(bool)
	return enabled
}

type waitForKey struct{}

func WithWaitFor(ctx context.Context, selector string) context.Context {
	if selector == "" {
		return ctx
	}
	return context.WithValue(ctx, waitForKey{}, selector)
}

func WaitForFrom(ctx context.Context) string {
	selector, _ := ctx.Value(waitForKey{}).(string)
	return selector
}

type blockAssetsKey struct{}

func WithBlockAssets(ctx context.Context, enabled bool) context.Context {
	if !enabled {
		return ctx
	}
	return context.WithValue(ctx, blockAssetsKey{}, true)
}

func BlockAssetsFrom(ctx context.Context) bool {
	enabled, _ := ctx.Value(blockAssetsKey{}).(bool)
	return enabled
}
