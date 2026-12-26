package sub

import (
	"testing"

	"github.com/mdaltoon10/D-UI/v3/internal/database/model"
	"github.com/mdaltoon10/D-UI/v3/internal/xray"
)

func TestFormatInboundRemarkWithMultiplier(t *testing.T) {
	cases := []struct {
		name string
		ib   *model.Inbound
		want string
	}{
		{name: "nil inbound", ib: nil, want: ""},
		{name: "omitted multiplier", ib: &model.Inbound{Remark: "Germany"}, want: "Germany"},
		{name: "1x multiplier", ib: &model.Inbound{Remark: "Germany", TrafficMultiplier: 1}, want: "Germany"},
		{name: "5x multiplier", ib: &model.Inbound{Remark: "Germany", TrafficMultiplier: 5}, want: "Germany (5x)"},
		{name: "2.5x multiplier", ib: &model.Inbound{Remark: "Germany", TrafficMultiplier: 2.5}, want: "Germany (2.5x)"},
		{name: "0.5x multiplier", ib: &model.Inbound{Remark: "Germany", TrafficMultiplier: 0.5}, want: "Germany (0.5x)"},
		{name: "empty remark with 5x", ib: &model.Inbound{Remark: "", TrafficMultiplier: 5}, want: "(5x)"},
	}

	for _, tc := range cases {
		if got := formatInboundRemarkWithMultiplier(tc.ib); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRemarkTemplatesAndFallbacksWithMultiplier(t *testing.T) {
	client := model.Client{Email: "alice@example.com"}
	stats := xray.ClientTraffic{Email: "alice@example.com", Enable: true, Total: 50 * gb, Up: 0, Down: 0}

	ib5 := &model.Inbound{Remark: "Germany", TrafficMultiplier: 5, ClientStats: []xray.ClientTraffic{stats}}
	ib4 := &model.Inbound{Remark: "Gcore🇬🇧", TrafficMultiplier: 4, ClientStats: []xray.ClientTraffic{stats}}
	ib1 := &model.Inbound{Remark: "Germany", TrafficMultiplier: 1, ClientStats: []xray.ClientTraffic{stats}}
	ibEmpty5 := &model.Inbound{Remark: "", TrafficMultiplier: 5, ClientStats: []xray.ClientTraffic{stats}}

	// Templated remark ({{INBOUND}}-{{EMAIL}}|📊{{TRAFFIC_LEFT}})
	sTempl := &SubService{remarkTemplate: "{{INBOUND}}-{{EMAIL}}|📊{{TRAFFIC_LEFT}}", subscriptionBody: true}
	if got := sTempl.genTemplatedRemark(ib5, client, "", "tcp"); got != "Germany-alice@example.com (5x)|📊50.00GB" {
		t.Errorf("templated 5x = %q, want %q", got, "Germany-alice@example.com (5x)|📊50.00GB")
	}

	sTemplSpaced := &SubService{remarkTemplate: "{{INBOUND}}-{{EMAIL}} | 📊{{TRAFFIC_LEFT}}", subscriptionBody: true}
	if got := sTemplSpaced.genTemplatedRemark(ib5, client, "", "tcp"); got != "Germany-alice@example.com (5x) | 📊50.00GB" {
		t.Errorf("templated spaced 5x = %q, want %q", got, "Germany-alice@example.com (5x) | 📊50.00GB")
	}

	sTemplHost := &SubService{remarkTemplate: "{{HOST}}-{{EMAIL}}", subscriptionBody: false}
	if got := sTemplHost.genTemplatedRemark(ib4, model.Client{Email: "Daltoon"}, "CDN", "tcp"); got != "CDN-Daltoon (4x)" {
		t.Errorf("templated host 4x = %q, want %q", got, "CDN-Daltoon (4x)")
	}

	sTempl2 := &SubService{remarkTemplate: "{{INBOUND}}-{{EMAIL}}|📊{{TRAFFIC_LEFT}}", subscriptionBody: true}
	if got := sTempl2.genTemplatedRemark(ib1, client, "", "tcp"); got != "Germany-alice@example.com|📊50.00GB" {
		t.Errorf("templated 1x = %q, want %q", got, "Germany-alice@example.com|📊50.00GB")
	}

	// Untemplated fallbacks (genRemark & genHostRemark)
	sRaw := &SubService{}
	if got := sRaw.genRemark(ib4, "Daltoon", "", ""); got != "Gcore🇬🇧-Daltoon (4x)" {
		t.Errorf("genRemark fallback 4x = %q, want %q", got, "Gcore🇬🇧-Daltoon (4x)")
	}
	if got := sRaw.genRemark(ibEmpty5, client.Email, "", ""); got != "alice@example.com (5x)" {
		t.Errorf("genRemark empty inbound 5x = %q, want %q", got, "alice@example.com (5x)")
	}
	if got := sRaw.genHostRemark(ib5, client, "CDN", ""); got != "Germany-CDN-alice@example.com (5x)" {
		t.Errorf("genHostRemark fallback 5x = %q, want %q", got, "Germany-CDN-alice@example.com (5x)")
	}
	if got := sRaw.genRemark(ib1, client.Email, "", ""); got != "Germany-alice@example.com" {
		t.Errorf("genRemark fallback 1x = %q, want %q", got, "Germany-alice@example.com")
	}

	// When hideTrafficMultiplier is true, multiplier badges must be omitted everywhere.
	sHiddenTempl := &SubService{remarkTemplate: "{{INBOUND}}-{{EMAIL}}|📊{{TRAFFIC_LEFT}}", subscriptionBody: true, hideTrafficMultiplier: true}
	if got := sHiddenTempl.genTemplatedRemark(ib4, client, "", "tcp"); got != "Gcore🇬🇧-alice@example.com|📊50.00GB" {
		t.Errorf("hidden templated 4x = %q, want %q", got, "Gcore🇬🇧-alice@example.com|📊50.00GB")
	}
	sHiddenRaw := &SubService{hideTrafficMultiplier: true}
	if got := sHiddenRaw.genRemark(ib4, "Daltoon", "", ""); got != "Gcore🇬🇧-Daltoon" {
		t.Errorf("hidden genRemark 4x = %q, want %q", got, "Gcore🇬🇧-Daltoon")
	}
	if got := sHiddenRaw.genHostRemark(ib5, client, "CDN", ""); got != "Germany-CDN-alice@example.com" {
		t.Errorf("hidden genHostRemark 5x = %q, want %q", got, "Germany-CDN-alice@example.com")
	}
}
