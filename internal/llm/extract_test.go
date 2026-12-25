package llm

import "testing"

func TestIntegrationNameFilters(t *testing.T) {
	cases := []struct {
		name    string
		generic bool
		own     bool
	}{
		{"HMI & PLC", true, false},
		{"DCS", true, false},
		{"iOS", true, false},
		{"SIMRS / HIS", true, false},
		{"payment gateways", true, false},
		{"Salesforce", false, false},
		{"SAP", false, false},
		{"ZentraConnector", false, true},
		{"Zentra Connector", false, true},
		{"ERP or accounting system", true, false},
	}
	for _, item := range cases {
		if got := genericIntegration.MatchString(item.name); got != item.generic {
			t.Errorf("generic %q = %v, want %v", item.name, got, item.generic)
		}
		if got := ownProduct(item.name, "zentra-voice"); got != item.own {
			t.Errorf("own %q = %v, want %v", item.name, got, item.own)
		}
	}
}
