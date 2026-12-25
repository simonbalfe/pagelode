package config

import (
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

func integer(name string, fallback int, minimum int) (int, error) {
	raw := value(name, strconv.Itoa(fallback))
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed < minimum {
		return 0, fmt.Errorf("config: %s must be an integer of at least %d", name, minimum)
	}
	return parsed, nil
}

func choice(name string, options ...string) (string, error) {
	current := strings.ToLower(value(name, options[0]))
	if slices.Contains(options, current) {
		return current, nil
	}
	return "", fmt.Errorf("config: %s must be one of %s", name, strings.Join(options, ", "))
}

func choiceIs(name string, selected string, options ...string) (bool, error) {
	current, err := choice(name, options...)
	return current == selected, err
}

func boolean(name string) (bool, error) {
	parsed, err := strconv.ParseBool(value(name, "false"))
	if err != nil {
		return false, fmt.Errorf("config: %s must be true or false", name)
	}
	return parsed, nil
}

func duration(name string, fallback time.Duration) (time.Duration, error) {
	raw := value(name, fallback.String())
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("config: %s must be a positive duration", name)
	}
	return parsed, nil
}

func value(name string, fallback string) string {
	if current := os.Getenv(name); current != "" {
		return current
	}
	return fallback
}

func domains(raw string) []string {
	result := List(raw)
	for index, current := range result {
		result[index] = strings.ToLower(current)
	}
	return result
}

func List(raw string) []string {
	values := strings.Split(raw, ",")
	result := make([]string, 0, len(values))
	for _, current := range values {
		if current = strings.TrimSpace(current); current != "" {
			result = append(result, current)
		}
	}
	return result
}

func validateURL(raw string, schemes ...string) error {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil {
		return err
	}
	if parsed.Host == "" {
		return fmt.Errorf("URL must include a host")
	}
	for _, scheme := range schemes {
		if parsed.Scheme == scheme {
			return nil
		}
	}
	return fmt.Errorf("URL uses unsupported scheme %q", parsed.Scheme)
}
