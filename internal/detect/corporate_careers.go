package detect

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	careersRule = linkRule{
		name:       "careers",
		subdomains: []string{"careers", "jobs", "karriere", "karjera"},
		paths: []string{
			"/career", "/vacancies", "/employment", "/job-openings", "/job-opportunities", "/employment-opportunities", "/kariyer", "/karir", "/ledige-stillinger", "/stellen", "/empleos", "/offres-d-emploi", "/carriere",
			"/careers", "/jobs", "/join-us", "/work-with-us", "/open-positions",
			"/karriere", "/stellenangebote", "/emplois", "/carrieres", "/recrutement", "/empleo", "/trabaja-con-nosotros",
			"/carreiras", "/trabalhe-conosco", "/lavora-con-noi", "/vacatures", "/werken-bij", "/karriar", "/jobba-hos-oss", "/kariera",
		},
		anchors: words(
			"careers", "jobs", "we're hiring", "we are hiring", "join our team", "open roles",
			"karriere", "stellenangebote", "offene stellen", "emplois", "carrières", "recrutement", "nous rejoindre",
			"empleo", "bolsa de trabajo", "trabaja con nosotros", "trabajá con nosotros", "carreiras", "trabalhe conosco", "vagas de emprego",
			"lavora con noi", "vacatures", "werken bij", "karriär", "lediga tjänster", "jobba hos oss", "kariera", "oferty pracy",
			"vacancies", "job openings", "job opportunities", "employment opportunities", "career opportunities", "employment", "work with us", "now hiring", "current openings", "open positions",
			"kariéra", "karjera", "karir", "ledige stillinger", "empleos", "ofertas de empleo", "offres d'emploi", "jobangebote", "stellenanzeigen", "kariyer", "iş ilanları", "työpaikat", "praca", "lavora con noi",
		),
		denyAnchor: words("law", "lawyer", "lawyers", "attorney", "attorneys", "solicitor", "solicitors", "discrimination", "claim", "claims", "tribunal", "rights", "agency", "agencies", "insurance", "visa", "services", "screening"),
	}
	atsSignatures = signatures(
		"greenhouse", `\bboards\.greenhouse\.io|\bjob-boards\.greenhouse\.io|\bboards-api\.greenhouse\.io`,
		"lever", `\bjobs\.lever\.co\b`,
		"workable", `\bapply\.workable\.com`,
		"ashby", `\b(jobs|api)\.ashbyhq\.com`,
		"bamboohr", `\.bamboohr\.com/(careers|jobs|js/embed)`,
		"workday", `\.myworkdayjobs\.com`,
		"smartrecruiters", `\bcareers\.smartrecruiters\.com|\bjobs\.smartrecruiters\.com`,
		"jazzhr", `\.applytojob\.com`,
		"recruitee", `\.recruitee\.com`,
		"breezy", `\.breezy\.hr\b`,
		"icims", `\bicims\.com`,
		"teamtailor", `\.teamtailor\.com\b`,
		"personio", `\.jobs\.personio\.(?:de|com)\b`,
		"homerun", `\.homerun\.co\b`,
		"join", `\bjoin\.com/(?:api/widget|companies/)`,
		"jobvite", `\bjobs\.jobvite\.com|\.jobvite\.com/`,
		"taleo", `\.taleo\.net\b`,
		"successfactors", `\bcareer\d*\.successfactors\.(?:com|eu)|\.jobs2web\.com`,
		"zoho recruit", `\.zohorecruit\.(?:com|eu|in)\b`,
		"pinpoint", `\.pinpointhq\.com\b`,
		"comeet", `\bcomeet\.(?:com|co)/jobs`,
		"rippling", `\bats\.rippling\.com`,
		"freshteam", `\.freshteam\.com/jobs`,
		"adp", `\bworkforcenow\.adp\.com|\brecruiting\.adp\.com`,
		"paycom", `\bpaycomonline\.net/v4/ats`,
		"paylocity", `\brecruiting\.paylocity\.com`,
		"ukg", `\brecruiting\d*\.ultipro\.com|\.rec\.pro\.ukg\.net`,
		"dayforce", `\.dayforcehcm\.com/CandidatePortal`,
		"avature", `\.avature\.net\b`,
		"workstream", `\bworkstream\.us/j/`,
		"applicantpro", `\.applicantpro\.com\b`,
		"jobsoid", `\.jobsoid\.com\b`,
		"isolved", `\.isolvedhire\.com\b`,
		"trinet", `\bapp\.trinethire\.com`,
		"recruiterflow", `\brecruiterflow\.com/[^/"' ]+/jobs`,
		"hiringthing", `\.hiringthing\.com\b`,
		"applitrack", `\bapplitrack\.com/`,
		"civicplus", `\.civicplushrms\.com\b`,
		"tedk12", `\.tedk12\.com/hire`,
		"softgarden", `\.softgarden\.(?:io|de)\b`,
		"dvinci", `\.dvinci-hr\.com\b|\.dvinci\.de\b`,
		"rexx", `\.rexx-systems\.com\b`,
		"concludis", `\.concludis\.de\b`,
		"digitalrecruiters", `\.digitalrecruiters\.com\b`,
		"factorial", `\.factorialhr\.com/(?:job|career)`,
		"peopleforce", `\.peopleforce\.io/careers`,
		"keka", `\.keka\.com/careers`,
		"avionte", `\bhire\.myavionte\.com`,
		"tempworks", `\bjobboard\.ontempworks\.com`,
		"indeed", `\bindeedjobs\.com/`,
		"wp job manager", `/plugins/wp-job-manager/`,
		"wp job openings", `/plugins/wp-job-openings/|\bawsm_job_openings\b`,
	)
)

type careersScan struct {
	result tally
	vendor tally
}

func (s *careersScan) ats(vendor string, method model.Method, evidence model.Proof) {
	s.result.add(model.ConfidenceHigh, method, evidence)
	if s.vendor.add(model.ConfidenceHigh, method, evidence) {
		s.vendor.value = vendor
	}
}

func (inv inventory) careers() {
	var scan careersScan
	for _, link := range inv.snapshot.Links {
		if hits := matchSignatures(strings.ToLower(linkURL(link)), atsSignatures); len(hits) > 0 {
			scan.ats(hits[0].vendor, model.MethodLink, linkProof(link, "careers.ats_link", hits[0].matched))
			continue
		}
		if confidence, hit, ok := careersRule.match(link, inv.domain); ok {
			scan.result.add(confidence, model.MethodLink, careersRule.proof(link, hit))
		}
	}
	for _, page := range inv.pages {
		for _, hit := range matchSignatures(codeCorpus(page), atsSignatures) {
			scan.ats(hit.vendor, model.MethodCode, hit.proof("careers.ats_code", pageURL(page)))
		}
	}
	scan.result.set(inv.findings, "has_careers_page")
	scan.vendor.setText(inv.findings, "ats_vendor")
}
