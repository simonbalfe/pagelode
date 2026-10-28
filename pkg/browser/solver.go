package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/pkg/fetch"
)

const googleExemption = "GOOGLE_ABUSE_EXEMPTION"

type Renderer interface {
	Fetch(context.Context, string, fetch.Session) (fetch.Document, error)
	Capture(context.Context, string, fetch.Session, fetch.CaptureOptions) (fetch.Document, error)
}

type Tasks interface {
	Recaptcha(context.Context, RecaptchaTask) (string, error)
	DataDome(context.Context, DataDomeTask) (string, error)
	Widget(context.Context, WidgetTask) (string, error)
}

type Answer struct {
	Vendor fetch.ChallengeVendor `json:"vendor"`
	Token  string                `json:"token"`
}

type answerKey struct{}

func withAnswer(ctx context.Context, answer Answer) context.Context {
	return context.WithValue(ctx, answerKey{}, answer)
}

func answerFrom(ctx context.Context) (Answer, bool) {
	answer, ok := ctx.Value(answerKey{}).(Answer)
	return answer, ok
}

type Submitter interface {
	Submit(context.Context, fetch.Form, fetch.Session) (fetch.Document, error)
}

type Solver struct {
	renderer  Renderer
	tasks     Tasks
	submitter Submitter
}

func NewSolver(renderer Renderer, tasks Tasks, submitter Submitter) *Solver {
	return &Solver{renderer: renderer, tasks: tasks, submitter: submitter}
}

func (s *Solver) Fetch(ctx context.Context, targetURL string, session fetch.Session) (fetch.Document, error) {
	return s.render(ctx, session, func(ctx context.Context, session fetch.Session) (fetch.Document, error) {
		return s.renderer.Fetch(ctx, targetURL, session)
	})
}

func (s *Solver) Capture(ctx context.Context, targetURL string, session fetch.Session, options fetch.CaptureOptions) (fetch.Document, error) {
	return s.render(ctx, session, func(ctx context.Context, session fetch.Session) (fetch.Document, error) {
		return s.renderer.Capture(ctx, targetURL, session, options)
	})
}

func (s *Solver) render(ctx context.Context, session fetch.Session, load func(context.Context, fetch.Session) (fetch.Document, error)) (fetch.Document, error) {
	document, err := load(ctx, session)
	if err != nil || s.tasks == nil || document.Challenge == nil {
		return document, err
	}
	if isWidget(document) {
		token, err := s.solveWidget(ctx, document)
		if err != nil {
			return fetch.Document{}, err
		}
		return load(withAnswer(ctx, Answer{Vendor: document.Challenge.Vendor, Token: token}), session)
	}
	cookies, err := s.solve(ctx, document)
	if err != nil {
		return fetch.Document{}, err
	}
	if len(cookies) == 0 {
		return document, nil
	}
	session.Cookies = merge(session.Cookies, cookies)
	return load(ctx, session)
}

func isWidget(document fetch.Document) bool {
	challenge := document.Challenge
	if challenge.SiteKey == "" {
		return false
	}
	switch challenge.Vendor {
	case fetch.ChallengeTurnstile:
		return true
	case fetch.ChallengeRecaptcha:
		return !googleSorry(document.FinalURL)
	default:
		return false
	}
}

func googleSorry(rawURL string) bool {
	location, err := url.Parse(rawURL)
	return err == nil && strings.HasPrefix(location.Hostname(), "www.google.") && strings.HasPrefix(location.Path, "/sorry")
}

func (s *Solver) solveWidget(ctx context.Context, document fetch.Document) (string, error) {
	challenge := document.Challenge
	token, err := s.tasks.Widget(ctx, WidgetTask{
		Vendor:     challenge.Vendor,
		Version:    challenge.Version,
		Enterprise: challenge.Enterprise,
		WebsiteURL: document.FinalURL,
		WebsiteKey: challenge.SiteKey,
	})
	if err != nil {
		return "", fmt.Errorf("%s captcha: %w", challenge.Vendor, err)
	}
	return token, nil
}

func (s *Solver) solve(ctx context.Context, document fetch.Document) ([]fetch.Cookie, error) {
	challenge := document.Challenge
	if challenge == nil {
		return nil, nil
	}
	location, err := url.Parse(document.FinalURL)
	if err != nil {
		return nil, fmt.Errorf("captcha: parse final URL: %w", err)
	}
	switch {
	case challenge.Vendor == fetch.ChallengeRecaptcha && googleSorry(document.FinalURL):
		return s.solveGoogle(ctx, document, *challenge, location)
	case challenge.Vendor == fetch.ChallengeDataDome:
		return s.solveDataDome(ctx, document, *challenge, location)
	default:
		return nil, nil
	}
}

func (s *Solver) solveGoogle(ctx context.Context, document fetch.Document, challenge fetch.Challenge, location *url.URL) ([]fetch.Cookie, error) {
	if challenge.SiteKey == "" {
		return nil, nil
	}
	html, err := goquery.NewDocumentFromReader(strings.NewReader(document.HTML))
	if err != nil {
		return nil, fmt.Errorf("google captcha: parse page: %w", err)
	}
	form := html.Find("textarea[name='g-recaptcha-response']").First().Closest("form")
	if form.Length() == 0 {
		form = html.Find("form").First()
	}
	if form.Length() == 0 {
		return nil, errors.New("google captcha: form not found")
	}
	action, err := location.Parse(form.AttrOr("action", ""))
	if err != nil {
		return nil, fmt.Errorf("google captcha: parse form action: %w", err)
	}
	token, err := s.tasks.Recaptcha(ctx, RecaptchaTask{
		WebsiteURL: document.FinalURL,
		WebsiteKey: challenge.SiteKey,
		DataS:      challenge.DataS,
		ProxyURL:   document.Session.ProxyURL,
	})
	if err != nil {
		return nil, fmt.Errorf("google captcha: %w", err)
	}
	values := formValues(form)
	values.Set("g-recaptcha-response", token)
	submitted, err := s.submitter.Submit(ctx, fetch.Form{
		Method:  form.AttrOr("method", ""),
		Action:  action.String(),
		Values:  values,
		Referer: document.FinalURL,
	}, document.Session)
	if err != nil {
		return nil, fmt.Errorf("google captcha: submit answer: %w", err)
	}
	granted := changedCookies(document.Session.Cookies, submitted.Session.Cookies)
	if !hasCookie(granted, googleExemption) {
		return nil, fmt.Errorf("google captcha: answer rejected with HTTP %d", submitted.StatusCode)
	}
	return granted, nil
}

func (s *Solver) solveDataDome(ctx context.Context, document fetch.Document, challenge fetch.Challenge, location *url.URL) ([]fetch.Cookie, error) {
	captchaURL := challenge.URL
	if captchaURL == "" || document.Session.ProxyURL == "" {
		return nil, nil
	}
	captcha, err := url.Parse(captchaURL)
	if err != nil {
		return nil, fmt.Errorf("datadome captcha: parse captcha URL: %w", err)
	}
	if captcha.Query().Get("t") == "bv" {
		return nil, nil
	}
	solved, err := s.tasks.DataDome(ctx, DataDomeTask{
		CaptchaURL: captchaURL,
		UserAgent:  document.Session.UserAgent,
		ProxyURL:   document.Session.ProxyURL,
	})
	if err != nil {
		return nil, fmt.Errorf("datadome captcha: %w", err)
	}
	cookie, err := http.ParseSetCookie(solved)
	if err != nil {
		return nil, fmt.Errorf("datadome captcha: parse solved cookie: %w", err)
	}
	return []fetch.Cookie{{Name: cookie.Name, Value: cookie.Value, Domain: location.Hostname(), Path: "/"}}, nil
}

func formValues(form *goquery.Selection) url.Values {
	values := url.Values{}
	form.Find("input[name]").Each(func(_ int, input *goquery.Selection) {
		switch strings.ToLower(input.AttrOr("type", "text")) {
		case "hidden", "text":
			values.Add(input.AttrOr("name", ""), input.AttrOr("value", ""))
		}
	})
	return values
}

func changedCookies(before []fetch.Cookie, after []fetch.Cookie) []fetch.Cookie {
	known := make(map[string]string, len(before))
	for _, cookie := range before {
		known[cookie.Name] = cookie.Value
	}
	var changed []fetch.Cookie
	for _, cookie := range after {
		if value, ok := known[cookie.Name]; !ok || value != cookie.Value {
			changed = append(changed, cookie)
		}
	}
	return changed
}

func merge(base []fetch.Cookie, solved []fetch.Cookie) []fetch.Cookie {
	merged := append([]fetch.Cookie(nil), base...)
	indexes := make(map[string]int, len(merged))
	for index, cookie := range merged {
		indexes[cookie.Name] = index
	}
	for _, cookie := range solved {
		if index, ok := indexes[cookie.Name]; ok {
			merged[index] = cookie
			continue
		}
		indexes[cookie.Name] = len(merged)
		merged = append(merged, cookie)
	}
	return merged
}

func hasCookie(cookies []fetch.Cookie, name string) bool {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return true
		}
	}
	return false
}
