package audit

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

type screen struct {
	out   io.Writer
	color bool
	live  bool
}

func newScreen(out io.Writer) *screen {
	s := &screen{out: out}
	file, isFile := out.(*os.File)
	if isFile {
		info, err := file.Stat()
		s.live = err == nil && info.Mode()&os.ModeCharDevice != 0
	}
	s.color = s.live
	if os.Getenv("FORCE_COLOR") != "" {
		s.color, s.live = true, true
	}
	if os.Getenv("NO_COLOR") != "" {
		s.color = false
	}
	return s
}

func (s *screen) paint(code string, text string) string {
	if !s.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s *screen) bold(text string) string   { return s.paint("1", text) }
func (s *screen) dim(text string) string    { return s.paint("2", text) }
func (s *screen) green(text string) string  { return s.paint("32", text) }
func (s *screen) red(text string) string    { return s.paint("31", text) }
func (s *screen) yellow(text string) string { return s.paint("33", text) }
func (s *screen) cyan(text string) string   { return s.paint("36", text) }

func (s *screen) line(format string, args ...any) {
	fmt.Fprintf(s.out, format+"\n", args...)
}

func (s *screen) blank() {
	fmt.Fprintln(s.out)
}

func (s *screen) banner(title string, details ...string) {
	width := 74
	s.blank()
	s.line("%s", s.cyan("╭"+strings.Repeat("─", width)+"╮"))
	s.line("%s %s%s %s", s.cyan("│"), s.bold(title), strings.Repeat(" ", max(width-1-utf8.RuneCountInString(title), 0)), s.cyan("│"))
	for _, detail := range details {
		detail = shorten(detail, width-2)
		s.line("%s %s%s %s", s.cyan("│"), s.dim(detail), strings.Repeat(" ", max(width-1-utf8.RuneCountInString(detail), 0)), s.cyan("│"))
	}
	s.line("%s", s.cyan("╰"+strings.Repeat("─", width)+"╯"))
}

func (s *screen) step(number int, total int, title string) {
	s.blank()
	s.line("%s %s", s.cyan(fmt.Sprintf("▸ %d/%d", number, total)), s.bold(title))
	s.line("%s", s.dim(strings.Repeat("─", 76)))
}

func (s *screen) status(level string) string {
	switch level {
	case levelPass:
		return s.green("✔ PASS")
	case levelWarn:
		return s.yellow("▲ WARN")
	}
	return s.red("✘ FAIL")
}

func (s *screen) bar(done int, total int, width int) string {
	if total <= 0 {
		return strings.Repeat("░", width)
	}
	filled := min(done*width/total, width)
	return s.cyan(strings.Repeat("█", filled)) + s.dim(strings.Repeat("░", width-filled))
}

func (s *screen) progress(text string) {
	if s.live {
		fmt.Fprintf(s.out, "\r\x1b[2K%s", text)
		return
	}
	fmt.Fprintln(s.out, text)
}

func (s *screen) endProgress() {
	if s.live {
		fmt.Fprint(s.out, "\r\x1b[2K")
	}
}

func pad(text string, width int) string {
	length := utf8.RuneCountInString(text)
	if length >= width {
		return text
	}
	return text + strings.Repeat(" ", width-length)
}

func padLeft(text string, width int) string {
	length := utf8.RuneCountInString(text)
	if length >= width {
		return text
	}
	return strings.Repeat(" ", width-length) + text
}

func shorten(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit-1]) + "…"
}

func thousands(value int) string {
	digits := fmt.Sprint(value)
	for index := len(digits) - 3; index > 0; index -= 3 {
		digits = digits[:index] + "," + digits[index:]
	}
	return digits
}

func share(part int, whole int) string {
	if whole == 0 {
		return "  –"
	}
	return fmt.Sprintf("%.0f%%", float64(part)*100/float64(whole))
}
