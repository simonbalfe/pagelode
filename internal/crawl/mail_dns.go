package crawl

import (
	"context"
	"net"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/links"
	"github.com/simonbalfe/pagelode/internal/model"
)

func (r *run) lookupMail(ctx context.Context, resolver *fetch.Resolver) {
	domain := links.RegisteredDomain(r.host)
	if domain == "" || net.ParseIP(domain) != nil {
		return
	}
	records, err := resolver.Mail(ctx, domain)
	if err != nil {
		return
	}
	r.site.MailDNS = &model.MailDNS{Domain: domain, MX: records.MX, TXT: records.TXT, DMARC: records.DMARC}
}
