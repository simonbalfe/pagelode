package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var replayQueries = []string{
	"how do airplanes stay in the air",
	"why is the ocean salty",
	"how does a refrigerator work",
	"what is inflation",
	"how do solar panels work",
	"why do cats purr",
	"how does the stock market work",
	"what causes thunder",
	"how do noise cancelling headphones work",
	"why is the dead sea so salty",
	"how does gps work",
	"what is quantum computing",
	"how do plants make oxygen",
	"why do onions make you cry",
	"how does a mortgage work",
	"what causes hiccups",
	"how do electric cars work",
	"why do we yawn",
	"how does caffeine affect the brain",
	"what is the greenhouse effect",
	"how do hurricanes form",
	"why do stars twinkle",
	"how does a microwave heat food",
	"what is machine learning",
	"how do antibiotics work",
	"why is the moon red during an eclipse",
	"how does blockchain work",
	"what causes rainbows",
	"how do submarines dive",
	"why do we get goosebumps",
	"how does sleep affect memory",
	"what is dark matter",
	"how do volcanoes erupt",
	"why do birds migrate",
	"how does a nuclear reactor work",
	"what causes muscle cramps",
	"how do touchscreens work",
	"why do we have seasons",
	"how does the immune system fight viruses",
	"what is the speed of light",
}

type storedCookie struct {
	id       int64
	mintedAt time.Time
	replays  int
	headers  map[string]string
	cookies  []cookie
}

type replayOutcome struct {
	id        int64
	searches  int
	results   int
	overviews int
	blockedAt int
	after     time.Duration
	blocked   page
	err       error
}

func runReplay(args []string) error {
	flags := flag.NewFlagSet("replay", flag.ContinueOnError)
	perCookie := flags.Int("per-cookie", 40, "replays each cookie may reach, counting earlier ones")
	interval := flags.Duration("interval", 3*time.Second, "pause between searches on one cookie")
	database := flags.String("database", os.Getenv("PAGELODE_DATABASE_URL"), "Postgres URL (default PAGELODE_DATABASE_URL)")
	fromID := flags.Int64("from-id", 0, "lowest cookie id to replay")
	toID := flags.Int64("to-id", 0, "highest cookie id to replay (0 means no limit)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *database == "" {
		return errors.New("set -database or PAGELODE_DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, *database)
	if err != nil {
		return err
	}
	defer pool.Close()
	stored, err := loadCookies(ctx, pool, *perCookie, *fromID, *toID)
	if err != nil {
		return err
	}
	if len(stored) == 0 {
		return errors.New("no unblocked cookie below the replay limit")
	}
	fmt.Printf("replaying %d cookies up to %d searches each, one search every %s per cookie\n", len(stored), *perCookie, *interval)

	started := time.Now()
	outcomes := make([]replayOutcome, len(stored))
	var workers sync.WaitGroup
	for index, item := range stored {
		workers.Go(func() {
			outcomes[index] = replayCookie(ctx, pool, item, *perCookie, *interval, index)
		})
	}
	workers.Wait()
	elapsed := time.Since(started)

	searches, results, overviews, blocked := 0, 0, 0, 0
	for _, outcome := range outcomes {
		searches += outcome.searches
		results += outcome.results
		overviews += outcome.overviews
		line := fmt.Sprintf("  id %-4d %2d searches, %2d results, %2d AI Overviews", outcome.id, outcome.searches, outcome.results, outcome.overviews)
		switch {
		case outcome.err != nil:
			line += fmt.Sprintf(", stopped: %v", outcome.err)
		case outcome.blockedAt > 0:
			blocked++
			line += fmt.Sprintf(", blocked at replay %d, %s after minting (%d %q)", outcome.blockedAt, outcome.after.Round(time.Second), outcome.blocked.status, outcome.blocked.title)
		}
		fmt.Println(line)
	}
	fmt.Printf("%d searches in %.1fs: %d results (%.0f%%), %d AI Overviews, %.2f searches/s, %d of %d cookies blocked\n",
		searches, elapsed.Seconds(), results, percent(results, searches), overviews, float64(searches)/elapsed.Seconds(), blocked, len(stored))
	return nil
}

func loadCookies(ctx context.Context, pool *pgxpool.Pool, perCookie int, fromID, toID int64) ([]storedCookie, error) {
	rows, err := pool.Query(ctx, `
SELECT id, minted_at, replays, headers, cookies FROM pagelode.google_cookies
WHERE blocked_at IS NULL AND replays < $1 AND id >= $2 AND ($3 = 0 OR id <= $3)
ORDER BY id`, perCookie, fromID, toID)
	if err != nil {
		return nil, fmt.Errorf("load cookies: %w", err)
	}
	defer rows.Close()
	var stored []storedCookie
	for rows.Next() {
		var item storedCookie
		var headers, cookies []byte
		if err := rows.Scan(&item.id, &item.mintedAt, &item.replays, &headers, &cookies); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(headers, &item.headers); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(cookies, &item.cookies); err != nil {
			return nil, err
		}
		stored = append(stored, item)
	}
	return stored, rows.Err()
}

func replayCookie(ctx context.Context, pool *pgxpool.Pool, item storedCookie, perCookie int, interval time.Duration, offset int) replayOutcome {
	outcome := replayOutcome{id: item.id}
	for count := item.replays + 1; count <= perCookie; count++ {
		if outcome.searches > 0 {
			time.Sleep(interval)
		}
		query := replayQueries[(offset*4+count)%len(replayQueries)]
		result, err := replay(query, item.headers, item.cookies)
		if err != nil {
			outcome.err = err
			return outcome
		}
		outcome.searches++
		var blockedAt *time.Time
		if result.searched {
			outcome.results++
			if result.overview != "" {
				outcome.overviews++
			}
		} else {
			now := time.Now()
			blockedAt = &now
		}
		if _, err := pool.Exec(ctx, `
UPDATE pagelode.google_cookies
SET replays = $2, last_replay_status = $3, last_replay_at = now(), blocked_at = $4
WHERE id = $1`, item.id, count, result.status, blockedAt); err != nil {
			outcome.err = fmt.Errorf("save: %w", err)
			return outcome
		}
		if blockedAt != nil {
			outcome.blockedAt = count
			outcome.after = time.Since(item.mintedAt)
			outcome.blocked = result
			return outcome
		}
	}
	return outcome
}

func percent(part, whole int) float64 {
	if whole == 0 {
		return 0
	}
	return 100 * float64(part) / float64(whole)
}
