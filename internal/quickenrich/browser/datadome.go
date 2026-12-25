package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
)

var errDataDomeBanned = errors.New("datadome captcha: IP is banned (t=bv)")

func solveDataDome(ctx context.Context, tasks Tasks, task DataDomeTask, hosts ...string) ([]fetch.Cookie, error) {
	captcha, err := url.Parse(task.CaptchaURL)
	if err != nil {
		return nil, fmt.Errorf("datadome captcha: parse captcha URL: %w", err)
	}
	if captcha.Query().Get("t") == "bv" {
		return nil, errDataDomeBanned
	}
	solved, err := tasks.DataDome(ctx, task)
	if err != nil {
		return nil, fmt.Errorf("datadome captcha: %w", err)
	}
	cookie, err := http.ParseSetCookie(solved)
	if err != nil {
		return nil, fmt.Errorf("datadome captcha: parse solved cookie: %w", err)
	}
	var cookies []fetch.Cookie
	for _, host := range slices.Compact(slices.Sorted(slices.Values(hosts))) {
		if host != "" {
			cookies = append(cookies, fetch.Cookie{Name: cookie.Name, Value: cookie.Value, Domain: host, Path: "/"})
		}
	}
	return cookies, nil
}
