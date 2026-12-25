package detect

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var bookingSignatures = signatures(
	"calendly", `\bassets\.calendly\.com|\bcalendly\.com/`,
	"hubspot_meetings", `\bmeetings\.hubspot\.com`,
	"chili_piper", `\bjs\.chilipiper\.com|\bchilipiper\.com/`,
	"acuity", `\bacuityscheduling\.com`,
	"cal.com", `//(app\.)?cal\.com/`,
	"savvycal", `\bsavvycal\.com`,
	"microsoft_bookings", `\boutlook\.office365\.com/book|\boutlook\.office\.com/book`,
	"google_appointments", `\bcalendar\.app\.google\b`,
	"square_appointments", `\bsquareup\.com/appointments|\bsquare\.site/book`,
	"setmore", `\bsetmore\.com`,
	"mindbody", `\bmindbodyonline\.com|\bmindbody\.io`,
	"zocdoc", `\bzocdoc\.com`,
	"vagaro", `\bvagaro\.com`,
	"jane_app", `\bjaneapp\.com`,
	"opentable", `\bopentable\.com`,
	"resy", `\bresy\.com`,
	"fresha", `\bfresha\.com/`,
	"treatwell", `\btreatwell\.[a-z.]+/(?:salon|place|ort|institut)`,
	"booksy", `\bbooksy\.com/`,
	"salonized", `\bsalonized\.com\b`,
	"doctolib", `\bdoctolib\.(?:fr|de|it)/`,
	"simplybook", `\bsimplybook\.(?:me|it|asia)\b`,
	"tidycal", `\btidycal\.com/`,
	"youcanbookme", `\byoucanbook\.me\b`,
	"nexhealth", `\bnexhealth\.com/appt`,
	"wellnessliving", `\bwellnessliving\.com/[^"' ]*appointment`,
	"synxis", `\bbe\.synxis\.com\b`,
	"siteminder", `\bbook-directonline\.com\b|\bdirect-book\.com\b`,
	"simplebooking", `\bsimplebooking\.it/ibe\b`,
	"cloudbeds", `\bhotels\.cloudbeds\.com/reservation`,
	"thefork", `\bwidget\.thefork\.com\b`,
	"sevenrooms", `\bsevenrooms\.com/(?:reservations|explore)`,
	"tock", `\bexploretock\.com/`,
	"quandoo", `\bquandoo\.[a-z.]+/(?:place|widget)`,
	"zenchef", `\bbookings\.zenchef\.com\b`,
	"fareharbor", `\bfareharbor\.com/(?:embeds/book|[^"' ]*/items)`,
	"checkfront", `\.checkfront\.com/reserve`,
	"bookeo", `\bbookeo\.com/`,
	"pitchup", `\bpitchup\.com/campsites`,
	"phorest", `\bphorest\.com/book`,
	"gettimely", `\bbook\.gettimely\.com\b`,
)

var contactPagePath = regexp.MustCompile(`^/(?:[a-z0-9-]+/)?(?:contact|contacts|contact-us|contactus|contacto|contactez-nous|contatti|contato|kontakt|kontaktieren|kontakt-os|contacten)(?:$|[/.])`)

var bookingCTARule = linkRule{
	name: "booking",
	anchors: words(
		"book a call", "schedule a call", "book a consultation", "schedule a consultation", "book a free consultation", "book an appointment", "schedule an appointment", "book a meeting", "schedule a meeting",
		"termin buchen", "online buchen", "prendre rendez-vous", "réserver un rendez-vous", "reservar cita", "reservar agora", "agendar horário", "marcar consulta",
		"prenota un appuntamento", "afspraak maken", "boka tid", "umów wizytę",
		"book now", "book online", "book a table", "book your table", "book your stay", "book a room", "book appointment", "book a consult", "book a session", "book a lesson", "book a tour", "book a tasting",
		"schedule online", "online booking", "online reservation", "online reservations", "reserve a table", "reserve online", "make a reservation", "make an appointment",
		"jetzt buchen", "termin online", "boek nu", "boek online", "online afspraak", "maak een afspraak", "reserveer", "réserver en ligne", "réservez en ligne", "réservation en ligne", "réserver une table", "prenez rendez-vous",
		"reservar online", "reserva ahora", "reserva online", "pedir cita online", "prenota ora", "prenota online", "prenota appuntamento", "prenotazione online", "rezervace", "rezervovat",
		"bestill time", "bestill bord", "bordbestilling", "boka nu", "boka bord", "book tid", "zarezerwuj", "agende agora", "agendar online", "randevu al", "online randevu",
	),
}

func detectBooking(snapshot model.Snapshot, pages []model.Page, techs []techHit, findings *Findings) {
	var result tally
	for _, page := range pages {
		for _, hit := range matchSignatures(codeCorpus(page), bookingSignatures) {
			result.add(model.ConfidenceHigh, model.MethodCode, hit.proof("booking.vendor_script", pageURL(page)))
		}
	}
	domain := companyDomain(snapshot)
	for _, link := range snapshot.Links {
		target := strings.ToLower(linkURL(link))
		for _, sig := range bookingSignatures {
			if loc := sig.pattern.FindStringIndex(target, target); loc != nil {
				result.add(model.ConfidenceHigh, model.MethodLink, linkProof(link, "booking.vendor_link", target[loc[0]:loc[1]]))
			}
		}
		if contactLink(link) || ownLink(link, domain) && contactPagePath.MatchString(linkURLPath(link)) {
			continue
		}
		if confidence, hit, ok := bookingCTARule.match(link, domain); ok {
			result.add(confidence, model.MethodLink, bookingCTARule.proof(link, hit))
		}
	}
	for _, hit := range techs {
		if hit.in("Appointment scheduling") {
			result.add(model.ConfidenceHigh, model.MethodCode, techProof(hit))
		}
	}
	result.set(findings, "has_booking_calendar")
}
