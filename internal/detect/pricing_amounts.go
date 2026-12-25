package detect

import (
	"regexp"
	"strconv"
	"strings"
)

const (
	priceCurrencyBefore = `us\$|ca\$|au\$|c\$|a\$|\$|€|£|¥|\b(?:usd|eur|gbp|cad|aud)\b`
	priceCurrencyAfter  = `\$|€|£|¥|(?:usd|eur|gbp|cad|aud)\b`
	priceNumber         = `\d{1,3}(?:,\d{3})+(?:\.\d{1,2})?|\d+(?:\.\d{1,6}|,\d{1,2})?`
)

var (
	priceCurrencyNext = regexp.MustCompile(`(?i)^\s?(?:` + priceCurrencyAfter + `)`)
	pricePattern      = regexp.MustCompile(`(?i)(` + priceCurrencyBefore + `)\s?(` + priceNumber + `)|(` + priceNumber + `)\s?(` + priceCurrencyAfter + `)`)
	priceRangeTail    = regexp.MustCompile(`(?i)^\s*(?:-|–|to)\s*(?:` + priceCurrencyBefore + `)?\s?(` + priceNumber + `)\b`)
	priceDecimal      = regexp.MustCompile(`^\d+,\d{1,2}$`)
	pricePeriod       = regexp.MustCompile(`(?i)(/\s*mo\b|/\s*mth\b|/\s*month|\bper\s+month\b|\ba\s+month\b|\bmonthly\b|\bmo\.|/\s*m\b|\bmonth\b|\b(?:jeden|pro)\s+monat\b|\bmonatlich\b|\bpar\s+mois\b|\bmensuel(?:le)?s?\b|\b(?:por|al)\s+mes\b|\bmensual\b|\bper\s+maand\b|\bper\s+mese\b|\bmensile\b|månedlig|\bper\s+månad\b|/\s*mes\b|/\s*mois\b|/\s*monat\b)|(/\s*yr\b|/\s*year\b|\bper\s+year\b|\ba\s+year\b|\bannually\b|\byearly\b|\bper\s+annum\b|/\s*y\b|\bannual\b|\byear\b|\bpro\s+jahr\b|\bjährlich\b|\bpar\s+an\b|\bannuel(?:le)?s?\b|\bpor\s+año\b|\banual\b|\bper\s+jaar\b|\bper\s+anno\b|\bannuale\b|\bårlig\b|\bper\s+år\b|/\s*jahr\b)|(\bone[\s-]time\b|\blifetime\b|\bonce\b)`)
	priceOneOffUnit   = regexp.MustCompile(`(?i)^\s*(?:/|per\b)\s*(?:song|night|day|week|hour|hr|session|class|lesson|item|project|person|guest|adult|child|visit|mile|km|m2|m²|sq|square|foot|page|word|unit|piece|kg|lb)`)
	priceDuration     = regexp.MustCompile(`(?i)\b\d+(?:[.,]\d+)?[\s-]*(?:years?|months?)\b`)
	priceAnnualBill   = regexp.MustCompile(`(?i)\b(billed|paid|charged)\s+(annually|yearly|per\s+year|once\s+a\s+year|every\s+year)\b|\bannual\s+(plan|billing|subscription|commitment)\b`)
	priceSaving       = regexp.MustCompile(`(?i)\b(save|saving|savings|discount|was|regular(ly)?|originally|compare\s+at|value|worth|reduced\s+from)\b[^$€£¥\d]{0,12}$`)
	priceAddon        = regexp.MustCompile(`(?i)(\badd[\s-]?ons?\b|\badditional\b|\bextra\b|\boverage\b)[^.!?]{0,30}$|\+\s*$`)
	priceCharge       = regexp.MustCompile(`(?i)\b(?:service|energy|minimum|monthly|base|fixed|customer|delivery|meter|usage|horsepower|demand)\s+charges?\b[^$€£¥]{0,30}$`)
	priceOff          = regexp.MustCompile(`(?i)^\s*(off|discount|savings?)\b`)
	priceForPrefix    = regexp.MustCompile(`(?i)\bfor\s*$`)
	priceEstimate     = regexp.MustCompile(`(?i)\b(typical|typically|estimated?|example|e\.g\.|average|avg|over|above|more\s+than|exceeding)\b[^$€£¥\d]{0,30}$`)
	priceThousands    = regexp.MustCompile(`^[kK]\b`)
	priceUsageUnit    = regexp.MustCompile(`(?i)^\s*(?:/|\bper\b|\ba\b|\beach\b)\s*(?:\d[\d,.]*\s*[kmb]?\s*)?(?:(?:active|waiting|billable|additional|extra)[\s-]+)?(?:gb|tb|mb|cu|vcpu|request|message|credit|token|minute|min|second|hour|hr|call|sms|text|email|million|thousand|mau|event|conversation|character|word|image|row|record|query|branch|api|check|verification|resolution|compute|storage|capacity|invocation|execution|operation|transaction)s?\b`)
)

type priceMatch struct {
	Raw          string
	Start, End   int
	Low, High    float64
	Currency     string
	Period       string
	AnnualBilled bool
	Usage        bool
}

func PricingTextAmounts(text string) []string {
	return pricePattern.FindAllString(text, -1)
}

func priceLocations(text string) [][]int {
	var locations [][]int
	offset := 0
	for offset < len(text) {
		found := pricePattern.FindStringSubmatchIndex(text[offset:])
		if found == nil {
			break
		}
		for i := range found {
			if found[i] >= 0 {
				found[i] += offset
			}
		}
		numberFirst := found[6] >= 0
		if numberFirst && found[1] < len(text) && text[found[1]] >= '0' && text[found[1]] <= '9' {
			offset = found[7]
			continue
		}
		locations = append(locations, found)
		offset = found[1]
	}
	return locations
}

func pricesIn(text string) []priceMatch {
	locations := priceLocations(text)
	var matches []priceMatch
	for i, location := range locations {
		match, ok := priceAt(text, location)
		if !ok {
			continue
		}
		window := text[match.End:windowEnd(match.End, len(text), locations, i)]
		match.Period = periodOf(window)
		match.AnnualBilled = match.Period == "month" && priceAnnualBill.MatchString(window)
		matches = append(matches, match)
	}
	return matches
}

func priceAt(text string, location []int) (priceMatch, bool) {
	start, end := location[0], location[1]
	before := text[max(start-40, 0):start]
	if priceSaving.MatchString(before) || priceAddon.MatchString(before) || priceEstimate.MatchString(before) || priceCharge.MatchString(before) || priceOff.MatchString(text[end:]) {
		return priceMatch{}, false
	}
	symbol, doubled := priceParts(text, location)
	number := undoubled(doubled, text[end:])
	if strings.HasSuffix(text[start:end], doubled) {
		end -= len(doubled) - len(number)
	}
	low, ok := parseAmount(number)
	if !ok {
		return priceMatch{}, false
	}
	if location[2] >= 0 && priceThousands.MatchString(text[end:]) {
		low *= 1000
		end++
	}
	match := priceMatch{Raw: text[start:end], Start: start, End: end, Low: low, High: low, Currency: currencyCode(symbol), Usage: priceUsageUnit.MatchString(text[end:])}
	if tail := priceRangeTail.FindStringSubmatchIndex(text[end:]); tail != nil {
		if high, ok := parseAmount(text[end+tail[2] : end+tail[3]]); ok && high > low {
			match.High = high
			match.End = end + tail[1]
			match.Raw = text[start:match.End]
		}
	}
	return match, true
}

func undoubled(number string, after string) string {
	half := len(number) / 2
	if half > 0 && len(number)%2 == 0 && number[:half] == number[half:] && priceCurrencyNext.MatchString(after) {
		return number[:half]
	}
	return number
}

func priceParts(text string, location []int) (string, string) {
	if location[2] >= 0 {
		return text[location[2]:location[3]], text[location[4]:location[5]]
	}
	return text[location[8]:location[9]], text[location[6]:location[7]]
}

func windowEnd(from int, length int, locations [][]int, i int) int {
	limit := min(from+40, length)
	if i+1 < len(locations) && locations[i+1][0] < limit && locations[i+1][0] >= from {
		return locations[i+1][0]
	}
	return limit
}

func parseAmount(number string) (float64, bool) {
	number = strings.ReplaceAll(number, " ", "")
	if priceDecimal.MatchString(number) {
		number = strings.Replace(number, ",", ".", 1)
	} else {
		number = strings.ReplaceAll(number, ",", "")
	}
	value, err := strconv.ParseFloat(number, 64)
	return value, err == nil
}

func currencyCode(symbol string) string {
	switch strings.ToLower(symbol) {
	case "$", "us$", "usd":
		return "USD"
	case "ca$", "c$", "cad":
		return "CAD"
	case "a$", "au$", "aud":
		return "AUD"
	case "€", "eur":
		return "EUR"
	case "£", "gbp":
		return "GBP"
	case "¥":
		return "JPY"
	}
	return strings.ToUpper(symbol)
}

func periodOf(text string) string {
	text = priceDuration.ReplaceAllString(text, " ")
	location := pricePeriod.FindStringSubmatchIndex(text)
	switch {
	case location == nil:
		return ""
	case location[2] >= 0:
		return "month"
	case location[4] >= 0:
		return "year"
	}
	return "one_time"
}
