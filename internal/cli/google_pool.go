package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/simonbalfe/pagelode/pkg/google"
)

var mintQueries = []string{
	"why is the sky blue", "how do tides work", "what causes northern lights", "how does a sourdough starter work",
	"how do vaccines work", "why do leaves change colour", "how does compound interest work", "what is a black hole",
	"how do bees make honey", "why do we dream", "how does wifi work", "what causes earthquakes",
	"how do airplanes stay in the air", "why is the ocean salty", "how does a refrigerator work", "what is inflation",
	"how do solar panels work", "why do cats purr", "how does the stock market work", "what causes thunder",
	"how does gps work", "what is quantum computing", "how do plants make oxygen", "why do onions make you cry",
	"how does a mortgage work", "what causes hiccups", "how do electric cars work", "why do we yawn",
	"what is the greenhouse effect", "how do hurricanes form", "why do stars twinkle", "how does a microwave heat food",
	"how do antibiotics work", "what causes rainbows", "how do submarines dive", "why do we get goosebumps",
	"what is dark matter", "how do volcanoes erupt", "why do birds migrate", "how do touchscreens work",
}

type poolFill struct {
	target    int
	workers   int
	stopAfter int
}

const failureBackoff = 5 * time.Second

func (a *application) fillGooglePool(configuration Config, fill poolFill, stderr io.Writer) error {
	if configuration.DatabaseURL == "" {
		return errors.New("--fill-pool needs PAGELODE_DATABASE_URL so the cookies outlive this process")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	initial := a.google.PoolSize()
	if initial >= fill.target {
		fmt.Fprintf(stderr, "pool already holds %d usable cookies\n", initial)
		return nil
	}
	fmt.Fprintf(stderr, "pool holds %d usable cookies; minting %d with %d workers\n", initial, fill.target-initial, fill.workers)

	started := time.Now()
	var (
		mu          sync.Mutex
		inFlight    int
		next        int
		minted      int
		failed      int
		consecutive int
		workers     sync.WaitGroup
	)
	for range fill.workers {
		workers.Go(func() {
			for {
				mu.Lock()
				if ctx.Err() != nil || consecutive >= fill.stopAfter || a.google.PoolSize()+inFlight >= fill.target {
					mu.Unlock()
					return
				}
				inFlight++
				query := mintQueries[next%len(mintQueries)]
				next++
				mu.Unlock()

				mintCtx, cancel := context.WithTimeout(ctx, configuration.RequestTimeout)
				err := a.google.Mint(mintCtx, query)
				cancel()

				mu.Lock()
				inFlight--
				switch {
				case err == nil:
					minted++
					consecutive = 0
				case ctx.Err() != nil:
				default:
					failed++
					consecutive++
					fmt.Fprintf(stderr, "mint failed: %v\n", err)
				}
				if err == nil && minted%10 == 0 {
					fmt.Fprintf(stderr, "minted %d, failed %d, pool %d/%d, %.1f per minute\n", minted, failed, a.google.PoolSize(), fill.target, float64(minted)/time.Since(started).Minutes())
				}
				mu.Unlock()
				if err != nil && !errors.Is(err, google.ErrBlocked) {
					select {
					case <-ctx.Done():
					case <-time.After(failureBackoff):
					}
				}
			}
		})
	}
	workers.Wait()

	elapsed := time.Since(started)
	fmt.Fprintf(stderr, "minted %d, failed %d in %s (%.1f per minute); pool holds %d usable cookies\n", minted, failed, elapsed.Round(time.Second), float64(minted)/elapsed.Minutes(), a.google.PoolSize())
	switch {
	case consecutive >= fill.stopAfter:
		return fmt.Errorf("stopped after %d failed mints in a row; check the browser service, or Google is blocking this exit IP", consecutive)
	case ctx.Err() != nil:
		return errors.New("interrupted")
	}
	return nil
}
