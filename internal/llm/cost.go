package llm

import (
	"context"
	"sync"
)

type costMeter struct {
	mu  sync.Mutex
	usd float64
}

type costKey struct{}

func MeterCost(ctx context.Context) (context.Context, func() float64) {
	meter := &costMeter{}
	return context.WithValue(ctx, costKey{}, meter), func() float64 {
		meter.mu.Lock()
		defer meter.mu.Unlock()
		return meter.usd
	}
}

func addCost(ctx context.Context, usd float64) {
	meter, ok := ctx.Value(costKey{}).(*costMeter)
	if !ok || usd == 0 {
		return
	}
	meter.mu.Lock()
	meter.usd += usd
	meter.mu.Unlock()
}
