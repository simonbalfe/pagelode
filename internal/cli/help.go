package cli

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const rootDescription = "PageLode extracts Markdown, checks domains, maps sites, discovers page data endpoints, finds emails, and searches Google."

type commandSpec struct {
	name     string
	summary  string
	long     string
	usage    []string
	examples []string
	flags    func(*flag.FlagSet)
	aliases  map[string]string
}

func commandSpecs() []commandSpec {
	return []commandSpec{
		{
			name:    "extract batch",
			summary: "Scrape millions of URLs through a River job queue in Postgres",
			long: `Queues URLs as River jobs in Postgres and scrapes them with any number of processes on
any number of machines. "run" loads each URL over HTTP first and sends only the pages
that need a browser to the browser stage, which spreads renders over every
PAGELODE_BROWSER_URL node. A full or unreachable browser snoozes the job instead of
failing it. Pages go to rolling gzipped JSONL files in --out; each finished job records
where its page is.

Subcommands:
  import <file|->   add URLs or domains, one per line; queued or finished URLs are skipped
  run               scrape until interrupted, or until empty with --until-empty
  status            count URLs per stage and state
  retry             queue failed (default) or dead URLs again in their stage

The database URL comes from --database or PAGELODE_DATABASE_URL. The flags below are for run.`,
			usage: []string{"pagelode extract batch import [--database URL] <file|->", "pagelode extract batch run [flags]", "pagelode extract batch status [--database URL]", "pagelode extract batch retry [--state failed|dead] [--database URL]"},
			examples: []string{
				"export PAGELODE_DATABASE_URL=postgres://user:pass@host/db",
				"pagelode extract batch import urls.txt",
				"pagelode extract batch run --http-workers 400 --out /data/pages",
				"PAGELODE_BROWSER_URL=http://b1:8090,http://b2:8090 pagelode extract batch run --until-empty",
				"pagelode extract batch status",
			},
			flags: func(flags *flag.FlagSet) { defineBatchRunFlags(flags, Config{}) },
		},
		{
			name:    "map endpoints",
			summary: "Find the data endpoints behind a page",
			long: `Loads a page in the browser service, captures its network traffic, and prints a JSON
report of endpoint groups, request and response field types, authentication signals,
pagination candidates, and data sources. With --har it analyzes a saved capture and
opens no browser. --scripts also scans the page's JavaScript for endpoints the capture
did not call and lists them separately as unverified scriptEndpoints.`,
			usage: []string{"pagelode map endpoints [flags] <URL>", "pagelode map endpoints --har <capture.har> [flags] [<URL>]"},
			examples: []string{
				"pagelode map endpoints https://example.com/listings",
				"pagelode map endpoints --wait-ms 3000 --verbose https://example.com/listings",
				"pagelode map endpoints --scripts https://example.com/app",
				"pagelode map endpoints --har capture.har",
				"pagelode map endpoints --profile account https://example.com/dashboard",
			},
			flags: func(flags *flag.FlagSet) { defineDiscoverFlags(flags) },
		},
		{
			name:    "check",
			summary: "Check whether a domain is live, parked, blocked, or redirected, and what it runs",
			long: `Loads a site's home page over browser-like HTTP, trying https, the www or bare host,
then http, and renders it in the browser service only when the plain page looks like a
JavaScript shell or a bot challenge. Prints a summary: status (live, dead, parked,
placeholder, blocked, or redirected_unrelated), final URL and redirect type, Cloudflare,
anti-bot vendor, JavaScript rendering, language, and DNS, each with its evidence. --tech
adds detected technologies; --english looks for the English version of a non-English
site. Exits zero whatever the status; read it from the output.`,
			usage: []string{"pagelode check [flags] <URL>"},
			examples: []string{
				"pagelode check example.com",
				"pagelode check --tech --json example.com",
				"pagelode check --english --no-render example.de",
			},
			flags:   func(flags *flag.FlagSet) { defineCheckFlags(flags) },
			aliases: map[string]string{"json": "j"},
		},
		{
			name:    "emails",
			summary: "Find published email addresses on a site",
			long: `Crawls a site, prioritizing contact, team, and directory pages, and prints one unique
email address per line. It reads full HTML and captured JSON, and decodes common
obfuscation. Addresses are syntax-checked, not verified for deliverability.

With --input it reads one URL or domain per line from a file, or from standard input
with -, crawls the sites in parallel, and writes the results to the Postgres database
at --database or PAGELODE_DATABASE_URL. Sites already in the database are skipped, so an
interrupted run resumes when you run it again. --input lowers the per-site defaults to
suit large lists.

--addresses also returns postal addresses, phone numbers, location counts, and store
locators found on the home, contact, about, and location pages, as JSON.`,
			usage: []string{"pagelode emails [flags] <URL>", "pagelode emails --input <file|-> [flags]"},
			examples: []string{
				"pagelode emails example.com",
				"pagelode emails --max-pages 10 --max-duration 15s example.com",
				"pagelode emails --verbose example.com",
				"pagelode emails --addresses example.com",
				"pagelode emails --profile account https://app.example.com",
				"pagelode emails --input sites.txt",
				"cat sites.txt | pagelode emails --input - --workers 64 --database postgres://user:pass@host/db",
			},
			flags:   func(flags *flag.FlagSet) { defineEmailsFlags(flags, Config{}) },
			aliases: map[string]string{"json": "j"},
		},
		{
			name:    "extract",
			summary: "Extract a page as clean Markdown (the default command)",
			long: `Loads one page through the fetch waterfall, which tries browser-like HTTP first and
uses the browser service only when the page needs it, and prints clean Markdown.
"pagelode <URL>" is shorthand for "pagelode extract <URL>".`,
			usage: []string{"pagelode extract [flags] <URL>"},
			examples: []string{
				"pagelode example.com",
				"pagelode extract https://example.com/article",
				"pagelode --json example.com",
				"pagelode --max-chars 0 example.com",
				"pagelode extract --image-alt --keep-chrome example.com",
				"pagelode extract --toggles -j https://example.com/pricing",
			},
			flags:   func(flags *flag.FlagSet) { defineExtractFlags(flags) },
			aliases: map[string]string{"json": "j"},
		},
		{
			name:    "google",
			summary: "Search Google and print the organic results, optionally with the AI Overview",
			long: `Searches Google and prints the organic results (position, title, URL, snippet). With
--ai-overview it also returns Google's AI Overview as Markdown with its sources. Google's
google.com/goto links are resolved to the destination URLs. A search normally replays a
pooled Google cookie over browser-like HTTP; the browser service runs only to mint a new
cookie when the pool is empty or every cookie it tried was blocked. Each cookie serves up
to PAGELODE_GOOGLE_COOKIE_SEARCHES searches (default 40). With PAGELODE_DATABASE_URL the
pool survives restarts. --fill-pool <n> mints cookies until the pool holds n usable ones
instead of searching. Exits non-zero when Google returns no results.`,
			usage: []string{"pagelode google [flags] <query>", "pagelode google --fill-pool <n> [--workers 4] [--stop-after-failures 30]"},
			examples: []string{
				"pagelode google best coffee london",
				"pagelode google --ai-overview why is the sky blue",
				"pagelode google --json --ai-overview 'how do tides work'",
				"pagelode google --fill-pool 1000",
			},
			flags: func(flags *flag.FlagSet) { defineGoogleFlags(flags) },
		},
		{
			name:    "map",
			summary: "List a site's pages, page templates, and script endpoints",
			long: `Reads robots.txt, sitemaps (including .xml.gz), and page links breadth-first from the
start page to list the URLs of one site. Every URL is listed, but only a sample of each
URL shape is fetched for more links, near-duplicate pages are not expanded, and pages
robots.txt disallows are never fetched. --json adds the source of each URL, path
templates such as /blog/*, and endpoint paths found in scripts. --types picks the best
about, team, products, contact, pricing, careers, and other typed pages from the start
page's navigation, falling back to sitemap URLs.`,
			usage: []string{"pagelode map [flags] <URL>"},
			examples: []string{
				"pagelode map example.com",
				"pagelode map --depth 3 --limit 2000 example.com",
				"pagelode map --include '/blog/*' --exclude '/blog/tag/*' example.com",
				"pagelode map --render auto --explore https://app.example.com",
				"pagelode map --json example.com",
				"pagelode map --types example.com",
				"pagelode map --types -j example.com",
			},
			flags:   func(flags *flag.FlagSet) { defineMapFlags(flags) },
			aliases: map[string]string{"json": "j"},
		},
		{
			name:    "profile",
			summary: "Manage saved signed-in browser profiles",
			long: `login opens a visible browser session on the browser service at the URL. Sign in, then
press Enter in the terminal to save the profile under <name> and close the session.
Use it later with --profile <name> on map endpoints or emails.`,
			usage: []string{"pagelode profile login <name> <URL>"},
			examples: []string{
				"pagelode profile login account https://example.com/login",
				"pagelode map endpoints --profile account example.com",
			},
		},
		{
			name:    "serve",
			summary: "Run the HTTP API",
			long: `Starts the HTTP API on PORT (default 8083) with POST /extract, /check, /map, /discover,
/emails, and /google, and GET /healthz.`,
			usage:    []string{"pagelode serve"},
			examples: []string{"PORT=8083 pagelode serve"},
		},
		{
			name:    "version",
			summary: "Print the version",
			usage:   []string{"pagelode version"},
		},
	}
}

func findCommand(words []string) (commandSpec, int, bool) {
	specs := commandSpecs()
	if len(words) > 1 {
		for _, spec := range specs {
			if spec.name == words[0]+" "+words[1] {
				return spec, 2, true
			}
		}
	}
	for _, spec := range specs {
		if len(words) > 0 && spec.name == words[0] {
			return spec, 1, true
		}
	}
	return commandSpec{}, 0, false
}

func subcommandsOf(name string) [][2]string {
	var subcommands [][2]string
	for _, spec := range commandSpecs() {
		if rest, ok := strings.CutPrefix(spec.name, name+" "); ok {
			subcommands = append(subcommands, [2]string{rest, spec.summary})
		}
	}
	return subcommands
}

func writeNameList(output io.Writer, entries [][2]string) {
	width := 0
	for _, entry := range entries {
		width = max(width, len(entry[0]))
	}
	for _, entry := range entries {
		fmt.Fprintf(output, "  %-*s  %s\n", width, entry[0], entry[1])
	}
}

func newFlagSet(name string, output io.Writer) *flag.FlagSet {
	command := "pagelode"
	if name != "" {
		command += " " + name
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {
		fmt.Fprintf(output, "Run '%s --help' for usage.\n", command)
	}
	return flags
}

func asksForHelp(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "-h" || arg == "--help" || arg == "-help" {
			return true
		}
	}
	return false
}

func handleHelp(args []string, stdout io.Writer) (bool, error) {
	switch args[0] {
	case "help":
		return true, writeHelp(stdout, args[1:])
	case "-h", "--help", "-help":
		writeRootHelp(stdout)
		return true, nil
	}
	if spec, consumed, ok := findCommand(args); ok {
		if asksForHelp(args[consumed:]) {
			writeCommandHelp(stdout, spec)
			return true, nil
		}
		return false, nil
	}
	if strings.HasPrefix(args[0], "-") && asksForHelp(args) {
		writeRootHelp(stdout)
		return true, nil
	}
	return false, nil
}

func writeHelp(output io.Writer, topic []string) error {
	if len(topic) == 0 {
		writeRootHelp(output)
		return nil
	}
	if topic[0] == "help" {
		writeHelpCommandHelp(output)
		return nil
	}
	spec, _, ok := findCommand(topic)
	if !ok {
		return fmt.Errorf("unknown help topic %q; run 'pagelode help' for the list of commands", topic[0])
	}
	writeCommandHelp(output, spec)
	return nil
}

func writeRootHelp(output io.Writer) {
	fmt.Fprintln(output, rootDescription)
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Usage:")
	fmt.Fprintln(output, "  pagelode <URL> [flags]")
	fmt.Fprintln(output, "  pagelode [command]")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Examples:")
	for _, example := range []string{"pagelode example.com", "pagelode --json example.com", "pagelode map example.com", "pagelode emails example.com"} {
		fmt.Fprintf(output, "  %s\n", example)
	}
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Available Commands:")
	names := make([][2]string, 0, 10)
	for _, spec := range commandSpecs() {
		if !strings.Contains(spec.name, " ") {
			names = append(names, [2]string{spec.name, spec.summary})
		}
	}
	names = append(names, [2]string{"help", "Help about any command"})
	sort.Slice(names, func(i, j int) bool { return names[i][0] < names[j][0] })
	writeNameList(output, names)
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Flags:")
	root := flag.NewFlagSet("pagelode", flag.ContinueOnError)
	defineExtractFlags(root)
	writeFlagLines(output, root, map[string]string{"json": "j"}, flagLine{short: "h", long: "help", usage: "help for pagelode"}, flagLine{short: "v", long: "version", usage: "print the version"})
	fmt.Fprintln(output)
	fmt.Fprintln(output, `Use "pagelode [command] --help" for more information about a command.`)
	fmt.Fprintln(output, "Settings come from environment variables; see docs/configuration.md.")
}

func writeCommandHelp(output io.Writer, spec commandSpec) {
	if spec.long != "" {
		fmt.Fprintln(output, spec.long)
		fmt.Fprintln(output)
	} else {
		fmt.Fprintln(output, spec.summary)
		fmt.Fprintln(output)
	}
	fmt.Fprintln(output, "Usage:")
	for _, usage := range spec.usage {
		fmt.Fprintf(output, "  %s\n", usage)
	}
	if subcommands := subcommandsOf(spec.name); len(subcommands) > 0 {
		fmt.Fprintln(output)
		fmt.Fprintln(output, "Subcommands:")
		writeNameList(output, subcommands)
		fmt.Fprintf(output, "Run \"pagelode %s <subcommand> --help\" for details.\n", spec.name)
	}
	if len(spec.examples) > 0 {
		fmt.Fprintln(output)
		fmt.Fprintln(output, "Examples:")
		for _, example := range spec.examples {
			fmt.Fprintf(output, "  %s\n", example)
		}
	}
	if spec.flags != nil {
		fmt.Fprintln(output)
		fmt.Fprintln(output, "Flags:")
		flags := flag.NewFlagSet(spec.name, flag.ContinueOnError)
		spec.flags(flags)
		writeFlagLines(output, flags, spec.aliases, flagLine{short: "h", long: "help", usage: "help for " + spec.name})
	}
	fmt.Fprintln(output)
	fmt.Fprintln(output, `Use "pagelode help" to list every command.`)
}

func writeHelpCommandHelp(output io.Writer) {
	fmt.Fprintln(output, "Help provides help for any command in the application.")
	fmt.Fprintln(output, "Type pagelode help [command] for full details.")
	fmt.Fprintln(output)
	fmt.Fprintln(output, "Usage:")
	fmt.Fprintln(output, "  pagelode help [command]")
}

type flagLine struct {
	short string
	long  string
	kind  string
	usage string
}

func writeFlagLines(output io.Writer, flags *flag.FlagSet, aliases map[string]string, extra ...flagLine) {
	hidden := map[string]bool{}
	for _, alias := range aliases {
		hidden[alias] = true
	}
	lines := append([]flagLine{}, extra...)
	flags.VisitAll(func(entry *flag.Flag) {
		if hidden[entry.Name] {
			return
		}
		kind, usage := flag.UnquoteUsage(entry)
		if !zeroDefault(entry.DefValue) {
			defaultValue := entry.DefValue
			if kind == "string" {
				defaultValue = strconv.Quote(defaultValue)
			}
			usage += fmt.Sprintf(" (default %s)", defaultValue)
		}
		lines = append(lines, flagLine{short: aliases[entry.Name], long: entry.Name, kind: kind, usage: usage})
	})
	slices.SortFunc(lines, func(a, b flagLine) int { return strings.Compare(a.long, b.long) })

	left := make([]string, len(lines))
	width := 0
	for i, line := range lines {
		prefix := "    "
		if line.short != "" {
			prefix = "-" + line.short + ", "
		}
		left[i] = prefix + "--" + line.long
		if line.kind != "" {
			left[i] += " " + line.kind
		}
		width = max(width, len(left[i]))
	}
	for i, line := range lines {
		fmt.Fprintf(output, "  %-*s   %s\n", width, left[i], line.usage)
	}
}

func zeroDefault(value string) bool {
	switch value {
	case "", "0", "false", "0s":
		return true
	}
	return false
}
