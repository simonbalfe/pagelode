package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	stdhttp "net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const cookieSchema = `
CREATE SCHEMA IF NOT EXISTS pagelode;
CREATE TABLE IF NOT EXISTS pagelode.google_cookies (
    id bigserial PRIMARY KEY,
    minted_at timestamptz NOT NULL DEFAULT now(),
    exit_ip text NOT NULL,
    harvest_query text NOT NULL,
    user_agent text NOT NULL,
    headers jsonb NOT NULL,
    cookies jsonb NOT NULL,
    enid_length integer NOT NULL,
    replays integer NOT NULL DEFAULT 0,
    last_replay_status integer,
    last_replay_at timestamptz,
    blocked_at timestamptz
)`

var mintQueries = []string{
	"why is the sky blue",
	"how do tides work",
	"what causes northern lights",
	"how does a sourdough starter work",
	"how do vaccines work",
	"why do leaves change colour",
	"how does compound interest work",
	"what is a black hole",
	"how do bees make honey",
	"why do we dream",
	"how does wifi work",
	"what causes earthquakes",
}

type mintResult struct {
	id       int64
	query    string
	enid     int
	verified page
	took     time.Duration
	err      error
}

func runMint(args []string) error {
	flags := flag.NewFlagSet("mint", flag.ContinueOnError)
	count := flags.Int("count", 10, "cookies to mint")
	concurrency := flags.Int("concurrency", 2, "browser searches at once")
	database := flags.String("database", os.Getenv("PAGELODE_DATABASE_URL"), "Postgres URL (default PAGELODE_DATABASE_URL)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *database == "" {
		return errors.New("set -database or PAGELODE_DATABASE_URL")
	}
	if *count < 1 || *concurrency < 1 {
		return errors.New("-count and -concurrency must be at least 1")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, *database)
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, cookieSchema); err != nil {
		return fmt.Errorf("create table: %w", err)
	}
	ip, err := exitIP()
	if err != nil {
		return err
	}
	fmt.Printf("minting %d cookies from %s, %d at a time\n", *count, ip, *concurrency)

	browser := newService()
	jobs := make(chan int)
	results := make(chan mintResult)
	var workers sync.WaitGroup
	for range *concurrency {
		workers.Go(func() {
			for index := range jobs {
				results <- mint(ctx, pool, browser, ip, index)
			}
		})
	}
	started := time.Now()
	go func() {
		for index := range *count {
			jobs <- index
		}
		close(jobs)
		workers.Wait()
		close(results)
	}()

	minted := 0
	for result := range results {
		if result.err != nil {
			fmt.Printf("  failed  %-36q %5.1fs  %v\n", result.query, result.took.Seconds(), result.err)
			continue
		}
		minted++
		fmt.Printf("  id %-4d %-36q %5.1fs  ENID %d chars, verify replay %d %q\n",
			result.id, result.query, result.took.Seconds(), result.enid, result.verified.status, result.verified.title)
	}
	elapsed := time.Since(started)
	fmt.Printf("minted %d of %d in %.1fs (%.1f per minute)\n", minted, *count, elapsed.Seconds(), float64(minted)/elapsed.Minutes())
	if minted == 0 {
		return errors.New("no cookie minted")
	}
	return nil
}

func mint(ctx context.Context, pool *pgxpool.Pool, browser service, ip string, index int) (result mintResult) {
	started := time.Now()
	result.query = mintQueries[index%len(mintQueries)]
	defer func() { result.took = time.Since(started) }()

	identity := "mint-" + randomHex()
	defer browser.forget(identity)
	harvested, err := browser.harvest(identity, result.query)
	if err != nil {
		result.err = err
		return result
	}
	harvestedPage, err := parse(harvested.StatusCode, harvested.HTML)
	if err != nil {
		result.err = err
		return result
	}
	if !harvestedPage.searched {
		result.err = fmt.Errorf("browser got %d at %s", harvested.StatusCode, harvested.FinalURL)
		return result
	}
	for _, item := range harvested.Cookies {
		if item.Name == clearanceCookie {
			result.enid = len(item.Value)
		}
	}
	if result.enid == 0 {
		result.err = fmt.Errorf("browser set no %s cookie", clearanceCookie)
		return result
	}

	verifyQuery := mintQueries[(index+len(mintQueries)/2)%len(mintQueries)]
	if result.verified, err = replay(verifyQuery, harvested.Replay.Headers, harvested.Cookies); err != nil {
		result.err = err
		return result
	}
	headers, err := json.Marshal(harvested.Replay.Headers)
	if err != nil {
		result.err = err
		return result
	}
	cookies, err := json.Marshal(harvested.Cookies)
	if err != nil {
		result.err = err
		return result
	}
	var blockedAt *time.Time
	if !result.verified.searched {
		now := time.Now()
		blockedAt = &now
	}
	err = pool.QueryRow(ctx, `
INSERT INTO pagelode.google_cookies
    (exit_ip, harvest_query, user_agent, headers, cookies, enid_length, replays, last_replay_status, last_replay_at, blocked_at)
VALUES ($1, $2, $3, $4, $5, $6, 1, $7, now(), $8)
RETURNING id`,
		ip, result.query, harvested.UserAgent, headers, cookies, result.enid, result.verified.status, blockedAt).Scan(&result.id)
	if err != nil {
		result.err = fmt.Errorf("save: %w", err)
	}
	return result
}

func exitIP() (string, error) {
	response, err := (&stdhttp.Client{Timeout: 10 * time.Second}).Get("https://api.ipify.org")
	if err != nil {
		return "", fmt.Errorf("exit ip: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return "", fmt.Errorf("exit ip: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}
