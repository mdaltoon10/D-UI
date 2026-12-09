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
		{name: "5x multiplier", ib: &model.Inbound{Remark: "Germany", TrafficMultiplier: 5}, want: "Germany 5x"},
		{name: "2.5x multiplier", ib: &model.Inbound{Remark: "Germany", TrafficMultiplier: 2.5}, want: "Germany 2.5x"},
		{name: "0.5x multiplier", ib: &model.Inbound{Remark: "Germany", TrafficMultiplier: 0.5}, want: "Germany 0.5x"},
		{name: "empty remark with 5x", ib: &model.Inbound{Remark: "", TrafficMultiplier: 5}, want: "5x"},
	}

	for _, tc := range cases {
		if got := formatInboundRemarkWithMultiplier(tc.ib); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRemarkTemplatesAndFallbacksWithMultiplier(t *testing.T) {
	client := model.Client{Email: "alice@example.com"}
	stats := xray.ClientTraffic{Enable: true, Total: 50 * gb, Up: 0, Down: 0}

	ib5 := &model.Inbound{Remark: "Germany", TrafficMultiplier: 5, ClientStats: []xray.ClientTraffic{stats}}
	ib1 := &model.Inbound{Remark: "Germany", TrafficMultiplier: 1, ClientStats: []xray.ClientTraffic{stats}}

	// Templated remark ({{INBOUND}})
	sTempl := &SubService{remarkTemplate: "{{INBOUND}}-{{EMAIL}}|📊{{TRAFFIC_LEFT}}", subscriptionBody: true}
	if got := sTempl.genTemplatedRemark(ib5, client, "", "tcp"); got != "Germany 5x-alice@example.com|📊50.00GB" {
		t.Errorf("templated 5x = %q, want %q", got, "Germany 5x-alice@example.com|📊50.00GB")
	}

	sTempl2 := &SubService{remarkTemplate: "{{INBOUND}}-{{EMAIL}}|📊{{TRAFFIC_LEFT}}", subscriptionBody: true}
	if got := sTempl2.genTemplatedRemark(ib1, client, "", "tcp"); got != "Germany-alice@example.com|📊50.00GB" {
		t.Errorf("templated 1x = %q, want %q", got, "Germany-alice@example.com|📊50.00GB")
	}

	// Untemplated fallbacks (genRemark & genHostRemark)
	sRaw := &SubService{}
	if got := sRaw.genRemark(ib5, client.Email, "", ""); got != "Germany 5x-alice@example.com" {
		t.Errorf("genRemark fallback 5x = %q, want %q", got, "Germany 5x-alice@example.com")
	}
	if got := sRaw.genHostRemark(ib5, client, "CDN", ""); got != "Germany 5x-CDN-alice@example.com" {
		t.Errorf("genHostRemark fallback 5x = %q, want %q", got, "Germany 5x-CDN-alice@example.com")
	}
	if got := sRaw.genRemark(ib1, client.Email, "", ""); got != "Germany-alice@example.com" {
		t.Errorf("genRemark fallback 1x = %q, want %q", got, "Germany-alice@example.com")
	}
}
