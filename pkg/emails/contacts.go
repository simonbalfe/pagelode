package emails

import (
	"encoding/json"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

type Contacts struct {
	Addresses        []PostalAddress `json:"addresses"`
	Phones           []Phone         `json:"phones"`
	StoreLocator     *StoreLocator   `json:"storeLocator,omitempty"`
	LocationCount    int             `json:"locationCount"`
	ClaimedLocations string          `json:"claimedLocations,omitempty"`
}

type PostalAddress struct {
	Street       string `json:"street,omitempty"`
	City         string `json:"city,omitempty"`
	Region       string `json:"region,omitempty"`
	PostalCode   string `json:"postalCode,omitempty"`
	Country      string `json:"country,omitempty"`
	Raw          string `json:"raw"`
	SourceURL    string `json:"sourceUrl"`
	Method       string `json:"method"`
	Headquarters bool   `json:"headquarters,omitempty"`
}

type Phone struct {
	Number    string `json:"number"`
	SourceURL string `json:"sourceUrl"`
	Method    string `json:"method"`
}

type StoreLocator struct {
	Vendor       string `json:"vendor,omitempty"`
	SourceURL    string `json:"sourceUrl,omitempty"`
	Path         string `json:"path,omitempty"`
	LocationURLs int    `json:"locationUrls,omitempty"`
}

const usStates = `AL|AK|AZ|AR|CA|CO|CT|DE|FL|GA|HI|ID|IL|IN|IA|KS|KY|LA|ME|MD|MA|MI|MN|MS|MO|MT|NE|NV|NH|NJ|NM|NY|NC|ND|OH|OK|OR|PA|RI|SC|SD|TN|TX|UT|VT|VA|WA|WV|WI|WY|DC|PR`

const (
	pageOther = iota
	pageContact
	pageLocations
	pageHome
	pageAbout
)

var (
	usAddress      = regexp.MustCompile(`\b(\d{1,6}[A-Za-z]?\s+(?:[NSEW]\.?\s+)?(?:[A-Za-z0-9.'#-]+\s+){0,5}?(?i:Street|St|Avenue|Ave|Road|Rd|Boulevard|Blvd|Drive|Dr|Lane|Ln|Way|Court|Ct|Place|Pl|Parkway|Pkwy|Highway|Hwy|Circle|Cir|Terrace|Ter|Trail|Trl|Square|Sq|Plaza|Plz|Pike|Loop|Freeway|Fwy|Expressway|Expy|Broadway|Center|Ctr|Centre|Crossing|Xing|Run|Row|Alley|Aly|Walk|Path|Turnpike|Tpke)\b\.?(?:\s+(?:N|S|E|W|NE|NW|SE|SW)\b\.?)?)((?:,?\s*(?i:Suite|Ste|Unit|Floor|Fl|Bldg|Building|Room|Rm|#)\.?\s*[\w-]+)?),?\s+([A-Z][A-Za-z.'-]*(?:\s+[A-Z][A-Za-z.'-]*){0,3}),?\s+(` + usStates + `)\.?,?\s+(\d{5}(?:-\d{4})?)\b`)
	streetish      = regexp.MustCompile(`(?i)\b\d{1,6}[a-z]?\s+[a-z]{3,}`)
	postalCode     = regexp.MustCompile(`(?i)\b\d{5}(-\d{4})?\b|\b[a-z]{1,2}\d[a-z\d]?\s*\d[a-z]{2}\b|\b[a-z]\d[a-z]\s?\d[a-z]\d\b|\b\d{4,6}\b`)
	addressDenied  = regexp.MustCompile(`(?i)\bp\.?\s?o\.?\s+box\b|\bpost office box\b|\bmailing address\b|\bregistered agent\b|\bvirtual mailbox\b|\bvirtual address\b|\bpmb\s+\d`)
	streetStart    = regexp.MustCompile(`\b\d{1,6}[A-Za-z]?\s`)
	hqContext      = regexp.MustCompile(`(?i)\bheadquarter(s|ed)?\b|\bhq\b|\bhead office\b|\bcorporate office\b|\bmain office\b|\bglobal headquarters\b`)
	claimedCount   = regexp.MustCompile(`\b((?:over|more than|nearly|almost|approximately|about)\s+)?\d[\d,]*\+?\s+((?:retail|office|store|branch|service|clinic)\s+)?(offices|locations|branches|stores|clinics|showrooms|studios|warehouses|centers|centres|restaurants|dealerships|facilities)\b|\b(offices|locations|branches|stores|clinics)\s+in\s+((?:over|more than)\s+)?\d+\+?\s+(countries|cities|states|provinces|markets)\b`)
	streetAbbrev   = strings.NewReplacer(" street", " st", " avenue", " ave", " road", " rd", " boulevard", " blvd", " drive", " dr", " lane", " ln", " court", " ct", " place", " pl", " parkway", " pkwy", " highway", " hwy", " circle", " cir", " terrace", " ter", " square", " sq", " north ", " n ", " south ", " s ", " east ", " e ", " west ", " w ")
	addressPunct   = regexp.MustCompile(`[^\pL\pN ]+`)
	suitePart      = regexp.MustCompile(`(?i)\b(suite|ste|unit|floor|fl|bldg|building|room|rm)\b\.?\s*[\w-]+|#\s*[\w-]+`)
	whitespace     = regexp.MustCompile(`\s+`)
	phoneDigits    = regexp.MustCompile(`\D+`)
	locatorVendors = []struct {
		name    string
		needles []string
	}{
		{"Yext", []string{"yextapis.com", "yextpages.net", "sites.yext.com", "yext.com"}},
		{"Brandify", []string{"brandify", "where2getit.com"}},
		{"StoreRocket", []string{"storerocket.io", "storerocket"}},
		{"Storepoint", []string{"storepoint.co"}},
		{"Stockist", []string{"stockist.co"}},
		{"Bullseye", []string{"bullseyelocations.com"}},
		{"SweetIQ", []string{"sweetiq.com"}},
		{"Uberall", []string{"uberall.com"}},
	}
	locatorPrefixes = map[string]bool{"locations": true, "location": true, "stores": true, "store": true, "branches": true, "offices": true}
	locatorIgnored  = map[string]bool{"search": true, "map": true, "all": true, "near-me": true, "find": true, "finder": true, "directory": true, "index": true, "page": true, "list": true, "locator": true, "store-locator": true, "results": true}
	ldDenied        = map[string]bool{"person": true, "event": true, "jobposting": true, "product": true, "offer": true, "aggregateoffer": true, "review": true, "article": true, "blogposting": true, "newsarticle": true, "creativework": true, "webpage": true, "website": true, "breadcrumblist": true, "listitem": true, "faqpage": true, "question": true, "answer": true, "videoobject": true, "imageobject": true, "course": true}
	inlineTags      = map[string]bool{"span": true, "sup": true, "sub": true, "strong": true, "b": true, "em": true, "i": true, "small": true, "a": true, "label": true, "u": true, "mark": true, "abbr": true, "bdi": true, "data": true, "del": true, "s": true, "ins": true, "code": true, "font": true, "big": true}
)

type postalCandidate struct {
	address PostalAddress
	key     string
	street  bool
	hq      bool
	org     bool
	contact bool
	rank    int
}

type phoneCandidate struct {
	phone Phone
	key   string
	rank  int
}

type contactSet struct {
	addresses []postalCandidate
	phones    []phoneCandidate
	vendor    *StoreLocator
	buckets   map[string]*locatorBucket
	claimed   string
}

type locatorBucket struct {
	depth2 map[string]bool
	depth3 map[string]bool
}

func newContactSet() *contactSet {
	return &contactSet{buckets: map[string]*locatorBucket{}}
}

func contactPageKind(rawURL string, depth int) int {
	segments := pathSegments(rawURL)
	switch {
	case segmentPrefix(segments, "contact"):
		return pageContact
	case segmentPrefix(segments, "location", "office", "branch", "find-us", "visit-us", "directions", "stores", "store-locator", "store-finder"):
		return pageLocations
	case depth == 0 || len(segments) == 0:
		return pageHome
	case segmentPrefix(segments, "about", "company", "who-we-are"):
		return pageAbout
	}
	return pageOther
}

func segmentPrefix(segments []string, prefixes ...string) bool {
	for _, segment := range segments {
		for _, prefix := range prefixes {
			if strings.HasPrefix(segment, prefix) {
				return true
			}
		}
	}
	return false
}

func (c *contactSet) scan(rawHTML, pageURL string, kind int, links []target) {
	c.countLocatorLinks(links)
	if kind == pageOther {
		return
	}
	dom, err := goquery.NewDocumentFromReader(strings.NewReader(rawHTML))
	if err != nil {
		return
	}
	source := publicURL(pageURL)
	contact := kind == pageContact || kind == pageLocations
	found, telephones := jsonLDAddresses(dom, source)
	found = append(found, microdataAddresses(dom, source)...)
	found = append(found, elementAddresses(dom, source)...)
	found = append(found, mapAddresses(dom, source)...)
	text := blockText(dom.Find("body"))
	found = append(found, textAddresses(text, source)...)
	for _, candidate := range found {
		candidate.contact = contact
		c.addresses = append(c.addresses, candidate)
	}
	for _, number := range telephones {
		c.addPhone(Phone{Number: number, SourceURL: source, Method: "json_ld"}, 0)
	}
	for _, number := range telLinks(dom) {
		c.addPhone(Phone{Number: number, SourceURL: source, Method: "tel_link"}, kind)
	}
	if c.vendor == nil {
		c.vendor = locatorVendor(dom, source)
	}
	if c.claimed == "" {
		if location := claimedCount.FindStringIndex(text); location != nil {
			c.claimed = strings.TrimSpace(text[location[0]:location[1]])
		}
	}
}

func (c *contactSet) addPhone(phone Phone, rank int) {
	key := phoneDigits.ReplaceAllString(phone.Number, "")
	if len(key) < 6 {
		return
	}
	for i, existing := range c.phones {
		if existing.key == key {
			if rank < existing.rank {
				c.phones[i] = phoneCandidate{phone: phone, key: key, rank: rank}
			}
			return
		}
	}
	c.phones = append(c.phones, phoneCandidate{phone: phone, key: key, rank: rank})
}

func (c *contactSet) countLocatorLinks(links []target) {
	for _, link := range links {
		segments := pathSegments(link.url)
		if len(segments) < 2 || len(segments) > 3 || !locatorPrefixes[segments[0]] {
			continue
		}
		ignored := false
		for _, segment := range segments[1:] {
			if locatorIgnored[segment] || strings.ContainsAny(segment, "?=") {
				ignored = true
			}
		}
		if ignored {
			continue
		}
		bucket := c.buckets[segments[0]]
		if bucket == nil {
			bucket = &locatorBucket{map[string]bool{}, map[string]bool{}}
			c.buckets[segments[0]] = bucket
		}
		key := strings.Join(segments, "/")
		if len(segments) == 2 {
			bucket.depth2[key] = true
		} else {
			bucket.depth3[key] = true
		}
	}
}

func (c *contactSet) result() *Contacts {
	result := &Contacts{Addresses: []PostalAddress{}, Phones: []Phone{}, ClaimedLocations: c.claimed}
	unique := uniqueAddresses(c.addresses)
	if hq := headquarters(unique); hq >= 0 {
		unique[0], unique[hq] = unique[hq], unique[0]
		unique[0].address.Headquarters = true
	}
	for _, candidate := range unique {
		result.Addresses = append(result.Addresses, candidate.address)
	}
	sort.SliceStable(c.phones, func(i, j int) bool { return c.phones[i].rank < c.phones[j].rank })
	for _, candidate := range c.phones {
		result.Phones = append(result.Phones, candidate.phone)
	}
	count, prefix := 0, ""
	for name, bucket := range c.buckets {
		current := len(bucket.depth2)
		if len(bucket.depth3) > 0 {
			current = len(bucket.depth3)
		}
		if current > count || current == count && name < prefix {
			count, prefix = current, name
		}
	}
	if c.vendor != nil || count > 0 {
		locator := StoreLocator{}
		if c.vendor != nil {
			locator = *c.vendor
		}
		if count > 0 {
			locator.Path, locator.LocationURLs = "/"+prefix+"/", count
		}
		result.StoreLocator = &locator
	}
	result.LocationCount = max(len(result.Addresses), count)
	return result
}

func headquarters(addresses []postalCandidate) int {
	for _, pick := range []func(postalCandidate) bool{
		func(a postalCandidate) bool { return a.org && a.street },
		func(a postalCandidate) bool { return a.hq },
		func(a postalCandidate) bool { return a.contact },
		func(postalCandidate) bool { return true },
	} {
		for i, address := range addresses {
			if pick(address) {
				return i
			}
		}
	}
	return -1
}

func uniqueAddresses(addresses []postalCandidate) []postalCandidate {
	index := map[string]int{}
	unique := []postalCandidate{}
	for _, address := range addresses {
		if !address.street || address.key == "" {
			continue
		}
		if i, ok := index[address.key]; ok {
			current := unique[i]
			if address.rank > current.rank {
				address.hq = address.hq || current.hq
				address.contact = address.contact || current.contact
				address.org = address.org || current.org
				unique[i] = address
			} else {
				unique[i].hq = current.hq || address.hq
				unique[i].org = current.org || address.org
				unique[i].contact = current.contact || address.contact
			}
			continue
		}
		index[address.key] = len(unique)
		unique = append(unique, address)
	}
	return unique
}

func jsonLDAddresses(dom *goquery.Document, source string) ([]postalCandidate, []string) {
	var found []postalCandidate
	var telephones []string
	dom.Find(`script[type="application/ld+json"]`).Each(func(_ int, selection *goquery.Selection) {
		var data any
		if json.Unmarshal([]byte(strings.TrimSpace(selection.Text())), &data) != nil {
			return
		}
		ldVisit(data, false, 0, func(object map[string]any) {
			if value := ldString(object["telephone"]); value != "" {
				telephones = append(telephones, value)
			}
			org := false
			for _, kind := range ldTypes(object) {
				if kind != "postaladdress" && kind != "place" && kind != "contactpoint" {
					org = true
				}
			}
			if value, ok := object["address"].(string); ok {
				if address, ok := parseAddressText(value, source, "json_ld", 3); ok {
					address.org = org
					found = append(found, address)
				}
			}
			for _, kind := range ldTypes(object) {
				if kind != "postaladdress" {
					continue
				}
				fields := PostalAddress{Street: ldString(object["streetAddress"]), City: ldString(object["addressLocality"]), Region: ldString(object["addressRegion"]), PostalCode: ldString(object["postalCode"]), Country: ldString(object["addressCountry"])}
				if address, ok := structuredAddress(fields, ldString(object["postOfficeBoxNumber"]) != "", source, "json_ld"); ok {
					address.org = true
					address.rank = 3
					found = append(found, address)
				}
				return
			}
		})
	})
	return found, telephones
}

func structuredAddress(fields PostalAddress, box bool, source, method string) (postalCandidate, bool) {
	fields.Raw = joinParts([]string{fields.Street, fields.City, strings.TrimSpace(fields.Region + " " + fields.PostalCode), fields.Country})
	if fields.Raw == "" || box || addressDenied.MatchString(fields.Raw) {
		return postalCandidate{}, false
	}
	fields.SourceURL, fields.Method = source, method
	return postalCandidate{address: fields, key: addressKey(fields.Street, fields.PostalCode, fields.Raw), street: streetish.MatchString(fields.Street), rank: 2}, true
}

func microdataAddresses(dom *goquery.Document, source string) []postalCandidate {
	var found []postalCandidate
	dom.Find("[itemtype]").Each(func(_ int, selection *goquery.Selection) {
		if !strings.Contains(lowerAttr(selection, "itemtype"), "schema.org/postaladdress") || deniedContext(selection) {
			return
		}
		prop := func(name string) string {
			return blockText(selection.Find(`[itemprop="` + name + `"]`).First())
		}
		fields := PostalAddress{Street: prop("streetAddress"), City: prop("addressLocality"), Region: prop("addressRegion"), PostalCode: prop("postalCode"), Country: prop("addressCountry")}
		if address, ok := structuredAddress(fields, prop("postOfficeBoxNumber") != "", source, "microdata"); ok {
			address.hq = hqContext.MatchString(contextText(selection))
			found = append(found, address)
		}
	})
	return found
}

func elementAddresses(dom *goquery.Document, source string) []postalCandidate {
	var found []postalCandidate
	dom.Find("address").Each(func(_ int, selection *goquery.Selection) {
		if deniedContext(selection) {
			return
		}
		if address, ok := parseAddressText(blockText(selection), source, "address_element", 2); ok {
			address.hq = hqContext.MatchString(contextText(selection))
			found = append(found, address)
		}
	})
	return found
}

func mapAddresses(dom *goquery.Document, source string) []postalCandidate {
	var found []postalCandidate
	dom.Find("iframe[src], iframe[data-src]").Each(func(_ int, selection *goquery.Selection) {
		src := selection.AttrOr("src", selection.AttrOr("data-src", ""))
		lower := strings.ToLower(src)
		if !strings.Contains(lower, "google.com/maps") && !strings.Contains(lower, "maps.google.") {
			return
		}
		query := ""
		if parsed, err := url.Parse(src); err == nil {
			query = parsed.Query().Get("q")
			if query == "" {
				query = parsed.Query().Get("query")
			}
			if query == "" {
				if at := strings.Index(parsed.RawQuery, "!2s"); at >= 0 {
					encoded := parsed.RawQuery[at+3:]
					if end := strings.Index(encoded, "!"); end >= 0 {
						encoded = encoded[:end]
					}
					query, _ = url.QueryUnescape(encoded)
				}
			}
		}
		if query == "" || !streetish.MatchString(query) {
			return
		}
		if address, ok := parseAddressText(query, source, "map_embed", 2); ok {
			found = append(found, address)
		}
	})
	return found
}

func textAddresses(text, source string) []postalCandidate {
	var found []postalCandidate
	for _, match := range usAddress.FindAllStringSubmatchIndex(text, -1) {
		match = tightUSMatch(text, match)
		before := text[max(match[0]-80, 0):match[0]]
		raw := strings.TrimSpace(text[match[0]:match[1]])
		if addressDenied.MatchString(before) || addressDenied.MatchString(raw) {
			continue
		}
		address := usCandidate(text, match, source, "text", 2)
		address.hq = hqContext.MatchString(before)
		found = append(found, address)
	}
	return found
}

func tightUSMatch(text string, match []int) []int {
	starts := streetStart.FindAllStringIndex(text[match[2]:match[3]], -1)
	for i := len(starts) - 1; i > 0; i-- {
		offset := match[2] + starts[i][0]
		inner := usAddress.FindStringSubmatchIndex(text[offset:match[1]])
		if inner == nil || inner[0] != 0 {
			continue
		}
		for j := range inner {
			if inner[j] >= 0 {
				inner[j] += offset
			}
		}
		return inner
	}
	return match
}

func usCandidate(text string, match []int, source, method string, rank int) postalCandidate {
	groups := make([]string, 6)
	for i := range groups {
		if match[2*i] >= 0 {
			groups[i] = text[match[2*i]:match[2*i+1]]
		}
	}
	street := strings.TrimSpace(strings.TrimSpace(groups[1]) + " " + strings.TrimLeft(strings.TrimSpace(groups[2]), ", "))
	raw := strings.TrimSpace(groups[0])
	return postalCandidate{
		address: PostalAddress{Street: street, City: groups[3], Region: groups[4], PostalCode: groups[5], Country: "US", Raw: raw, SourceURL: source, Method: method},
		key:     addressKey(groups[1], groups[5], raw),
		street:  true,
		rank:    rank,
	}
}

func parseAddressText(text, source, method string, rank int) (postalCandidate, bool) {
	text = whitespace.ReplaceAllString(strings.TrimSpace(text), " ")
	if text == "" || addressDenied.MatchString(text) {
		return postalCandidate{}, false
	}
	if match := usAddress.FindStringSubmatchIndex(text); match != nil {
		return usCandidate(text, tightUSMatch(text, match), source, method, rank), true
	}
	if !streetish.MatchString(text) || !postalCode.MatchString(text) {
		return postalCandidate{}, false
	}
	if len(text) > 200 {
		text = strings.ToValidUTF8(text[:200], "")
	}
	return postalCandidate{address: PostalAddress{Raw: text, SourceURL: source, Method: method}, key: addressKey(text, "", text), street: true, rank: rank}, true
}

func telLinks(dom *goquery.Document) []string {
	var numbers []string
	dom.Find("a[href]").Each(func(_ int, selection *goquery.Selection) {
		raw := strings.TrimSpace(selection.AttrOr("href", ""))
		if !strings.HasPrefix(strings.ToLower(raw), "tel:") {
			return
		}
		number, err := url.PathUnescape(raw[4:])
		if err != nil {
			number = raw[4:]
		}
		if number = strings.TrimSpace(number); number != "" {
			numbers = append(numbers, number)
		}
	})
	return numbers
}

func locatorVendor(dom *goquery.Document, source string) *StoreLocator {
	var found *StoreLocator
	dom.Find("script, iframe, link[href], img, a[href], form[action], source[src], embed[src], object[data]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		var value string
		switch goquery.NodeName(selection) {
		case "script":
			value = lowerAttr(selection, "src")
			if value == "" {
				value = strings.ToLower(selection.Text())
				if len(value) > 200000 {
					value = value[:200000]
				}
			}
		case "img":
			value = lowerAttr(selection, "src") + " " + lowerAttr(selection, "data-src")
		case "a", "link":
			value = lowerAttr(selection, "href")
		case "form":
			value = lowerAttr(selection, "action")
		case "object":
			value = lowerAttr(selection, "data")
		default:
			value = lowerAttr(selection, "src")
		}
		for _, vendor := range locatorVendors {
			for _, needle := range vendor.needles {
				if containsBounded(value, needle) {
					found = &StoreLocator{Vendor: vendor.name, SourceURL: source}
					return false
				}
			}
		}
		return true
	})
	return found
}

func containsBounded(text, needle string) bool {
	for offset := 0; offset <= len(text); {
		index := strings.Index(text[offset:], needle)
		if index < 0 {
			return false
		}
		index += offset
		if index == 0 || needle == "" || !wordByte(needle[0]) || !wordByte(text[index-1]) {
			return true
		}
		offset = index + 1
	}
	return false
}

func wordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func ldVisit(node any, denied bool, depth int, visit func(map[string]any)) {
	if depth > 16 {
		return
	}
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			ldVisit(item, denied, depth+1, visit)
		}
	case map[string]any:
		for _, kind := range ldTypes(value) {
			if ldDenied[kind] {
				denied = true
			}
		}
		if !denied {
			visit(value)
		}
		for key, child := range value {
			if key != "@context" {
				ldVisit(child, denied, depth+1, visit)
			}
		}
	}
}

func ldTypes(object map[string]any) []string {
	var types []string
	switch value := object["@type"].(type) {
	case string:
		types = append(types, strings.ToLower(path.Base(value)))
	case []any:
		for _, item := range value {
			if text, ok := item.(string); ok {
				types = append(types, strings.ToLower(path.Base(text)))
			}
		}
	}
	return types
}

func ldString(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case map[string]any:
		if name, ok := typed["name"].(string); ok {
			return strings.TrimSpace(name)
		}
	case []any:
		if len(typed) > 0 {
			return ldString(typed[0])
		}
	}
	return ""
}

func lowerAttr(selection *goquery.Selection, name string) string {
	value, _ := selection.Attr(name)
	return strings.ToLower(strings.TrimSpace(value))
}

func deniedContext(selection *goquery.Selection) bool {
	return addressDenied.MatchString(contextText(selection))
}

func contextText(selection *goquery.Selection) string {
	text := blockText(selection.Prev()) + " " + blockText(selection)
	if parent := selection.Parent(); parent.Length() > 0 {
		if parentText := blockText(parent); len(parentText) < 400 {
			text += " " + parentText
		}
	}
	return text
}

func blockText(selection *goquery.Selection) string {
	var builder strings.Builder
	for _, node := range selection.Nodes {
		writeBlockText(&builder, node)
	}
	return strings.TrimSpace(whitespace.ReplaceAllString(builder.String(), " "))
}

func writeBlockText(builder *strings.Builder, node *html.Node) {
	switch node.Type {
	case html.TextNode:
		builder.WriteString(node.Data)
		return
	case html.ElementNode:
		switch node.Data {
		case "script", "style", "noscript", "template", "svg", "head":
			return
		}
	}
	block := node.Type == html.ElementNode && !inlineTags[node.Data]
	if block {
		builder.WriteByte(' ')
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		writeBlockText(builder, child)
	}
	if block {
		builder.WriteByte(' ')
	}
}

func joinParts(parts []string) string {
	var kept []string
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, ", ")
}

func addressKey(street, zip, display string) string {
	base := street
	if strings.TrimSpace(base) == "" {
		base = display
	}
	base = suitePart.ReplaceAllString(strings.ToLower(base), " ")
	base = addressPunct.ReplaceAllString(base, " ")
	base = " " + whitespace.ReplaceAllString(base, " ") + " "
	base = strings.TrimSpace(whitespace.ReplaceAllString(streetAbbrev.Replace(base), " "))
	if base == "" {
		return ""
	}
	if zip = strings.TrimSpace(zip); len(zip) >= 5 {
		base += " " + strings.ToLower(zip[:5])
	}
	return base
}

func pathSegments(raw string) []string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil
	}
	var segments []string
	for _, segment := range strings.Split(strings.ToLower(parsed.EscapedPath()), "/") {
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	return segments
}
