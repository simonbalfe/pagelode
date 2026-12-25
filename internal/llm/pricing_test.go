package llm

import "testing"

func TestThousandsSuffixAmount(t *testing.T) {
	month := periodMonth
	for _, given := range []float64{5, 5000} {
		amount := given
		entry := plan{Amount: &amount, BillingPeriod: &month, RawPriceText: "$5K"}
		if !validAmount(entry.Amount, entry.RawPriceText) {
			t.Fatalf("amount %v for $5K rejected", given)
		}
		if got := normalizePrice(entry, entry.RawPriceText, "").amount; got != 5000 {
			t.Fatalf("amount %v for $5K read as %v, want 5000", given, got)
		}
	}
}

func TestPriceBlockKeepsBillingNote(t *testing.T) {
	lines := []string{"### Standard", "$28", "$24", "/ monthly", "Billed annually, you save 14%.", "Essential tools for new businesses"}
	text, last := priceBlock(lines, 1)
	if text != "### Standard $28 $24 / monthly Billed annually, you save 14%." || last != 4 {
		t.Fatalf("block %q ending at %d", text, last)
	}
}
