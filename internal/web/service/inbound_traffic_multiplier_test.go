package service

import (
	"math"
	"testing"

	"github.com/mdaltoon10/D-UI/v3/internal/database"
	"github.com/mdaltoon10/D-UI/v3/internal/database/model"
	"github.com/mdaltoon10/D-UI/v3/internal/web/runtime"
	"github.com/mdaltoon10/D-UI/v3/internal/xray"
)

func makeInboundWithMultiplier(tag string, port int, mult float64) *model.Inbound {
	return &model.Inbound{
		UserId:            1,
		Tag:               tag,
		Enable:            true,
		Listen:            "0.0.0.0",
		Port:              port,
		Protocol:          model.VLESS,
		StreamSettings:    `{"network":"tcp"}`,
		Settings:          `{"clients":[]}`,
		TrafficMultiplier: mult,
	}
}

func TestInboundTrafficMultiplier_NormalizeAndApply(t *testing.T) {
	for _, invalid := range []float64{0, -1, -0.25, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got := normalizeTrafficMultiplier(invalid); got != 1 {
			t.Fatalf("normalizeTrafficMultiplier(%v) = %v, want 1", invalid, got)
		}
	}
	if got := normalizeTrafficMultiplier(0.5); got != 0.5 {
		t.Fatalf("normalizeTrafficMultiplier(0.5) = %v, want 0.5", got)
	}
	if got := applyTrafficMultiplier(0, 3); got != 0 {
		t.Fatalf("applyTrafficMultiplier(0, 3) = %d, want 0", got)
	}
	if got := applyTrafficMultiplier(-5, 3); got != 0 {
		t.Fatalf("applyTrafficMultiplier(-5, 3) = %d, want 0", got)
	}
	if got := applyTrafficMultiplier(123, 1); got != 123 {
		t.Fatalf("applyTrafficMultiplier(123, 1) = %d, want 123", got)
	}
	if got := applyTrafficMultiplier(100, 1.5); got != 150 {
		t.Fatalf("applyTrafficMultiplier(100, 1.5) = %d, want 150", got)
	}
	if got := applyTrafficMultiplier(3, 0.5); got != 2 {
		t.Fatalf("applyTrafficMultiplier(3, 0.5) = %d, want 2", got)
	}
	if got := applyTrafficMultiplier(math.MaxInt64, 2); got != math.MaxInt64 {
		t.Fatalf("applyTrafficMultiplier(MaxInt64, 2) = %d, want MaxInt64", got)
	}
}

func TestAddAndUpdateInbound_TrafficMultiplier(t *testing.T) {
	setupConflictDB(t)
	svc := &InboundService{}

	// Omitted/zero multiplier clamps to 1 on create.
	ibZero := makeInboundWithMultiplier("in-8101-tcp", 8101, 0)
	gotZero, _, err := svc.AddInbound(ibZero)
	if err != nil {
		t.Fatalf("AddInbound(0): %v", err)
	}
	if gotZero.TrafficMultiplier != 1 {
		t.Fatalf("AddInbound(0) returned TrafficMultiplier=%v, want 1", gotZero.TrafficMultiplier)
	}

	// Custom fractional multiplier persists on create.
	ibCustom := makeInboundWithMultiplier("in-8102-tcp", 8102, 2.5)
	gotCustom, _, err := svc.AddInbound(ibCustom)
	if err != nil {
		t.Fatalf("AddInbound(2.5): %v", err)
	}
	if gotCustom.TrafficMultiplier != 2.5 {
		t.Fatalf("AddInbound(2.5) returned TrafficMultiplier=%v, want 2.5", gotCustom.TrafficMultiplier)
	}

	// UpdateInbound updates to 0.5 and clamps <= 0 back to 1.
	update := *gotCustom
	update.TrafficMultiplier = 0.5
	updated, _, err := svc.UpdateInbound(&update)
	if err != nil {
		t.Fatalf("UpdateInbound(0.5): %v", err)
	}
	if updated.TrafficMultiplier != 0.5 {
		t.Fatalf("UpdateInbound(0.5) returned %v, want 0.5", updated.TrafficMultiplier)
	}

	var reloaded model.Inbound
	if err := database.GetDB().First(&reloaded, gotCustom.Id).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.TrafficMultiplier != 0.5 {
		t.Fatalf("persisted TrafficMultiplier = %v, want 0.5", reloaded.TrafficMultiplier)
	}

	updateClamp := reloaded
	updateClamp.TrafficMultiplier = -2
	clamped, _, err := svc.UpdateInbound(&updateClamp)
	if err != nil {
		t.Fatalf("UpdateInbound(-2): %v", err)
	}
	if clamped.TrafficMultiplier != 1 {
		t.Fatalf("UpdateInbound(-2) returned %v, want 1", clamped.TrafficMultiplier)
	}
}

func TestAddInboundTraffic_AppliesMultiplierWithoutMutatingInput(t *testing.T) {
	setupConflictDB(t)
	db := database.GetDB()

	localDouble := makeInboundWithMultiplier("in-mult-25", 8201, 2.5)
	localHalf := makeInboundWithMultiplier("in-mult-05", 8202, 0.5)
	nodeID := 10
	nodeInbound := makeInboundWithMultiplier("in-node-mult", 8203, 3)
	nodeInbound.NodeID = &nodeID

	for _, ib := range []*model.Inbound{localDouble, localHalf, nodeInbound} {
		if err := db.Create(ib).Error; err != nil {
			t.Fatalf("create inbound %s: %v", ib.Tag, err)
		}
	}

	traffics := []*xray.Traffic{
		{IsInbound: true, Tag: "in-mult-25", Up: 100, Down: 200},
		{IsInbound: true, Tag: "in-mult-05", Up: 100, Down: 200},
		{IsInbound: true, Tag: "in-node-mult", Up: 100, Down: 200},
	}

	svc := &InboundService{}
	if err := svc.addInboundTraffic(db, traffics); err != nil {
		t.Fatalf("addInboundTraffic: %v", err)
	}

	// Input structs must stay unscaled for live speed telemetry / outbound accounting.
	if traffics[0].Up != 100 || traffics[0].Down != 200 {
		t.Fatalf("input traffic mutated: got %+v, want Up=100 Down=200", traffics[0])
	}

	var gotDouble, gotHalf, gotNode model.Inbound
	if err := db.First(&gotDouble, localDouble.Id).Error; err != nil {
		t.Fatalf("reload localDouble: %v", err)
	}
	if gotDouble.Up != 250 || gotDouble.Down != 500 {
		t.Errorf("localDouble up/down = %d/%d, want 250/500", gotDouble.Up, gotDouble.Down)
	}

	if err := db.First(&gotHalf, localHalf.Id).Error; err != nil {
		t.Fatalf("reload localHalf: %v", err)
	}
	if gotHalf.Up != 50 || gotHalf.Down != 100 {
		t.Errorf("localHalf up/down = %d/%d, want 50/100", gotHalf.Up, gotHalf.Down)
	}

	if err := db.First(&gotNode, nodeInbound.Id).Error; err != nil {
		t.Fatalf("reload nodeInbound: %v", err)
	}
	if gotNode.Up != 0 || gotNode.Down != 0 {
		t.Errorf("nodeInbound locally modified: up/down = %d/%d, want 0/0", gotNode.Up, gotNode.Down)
	}
}

func TestAddTraffic_ScalesClientAndTriggersDisable(t *testing.T) {
	setupConflictDB(t)
	db := database.GetDB()

	const email = "mult-quota-user"
	const uid = "ce8d33df-3a64-4f10-8f9b-91c3a8e0d111"

	client := model.Client{Email: email, ID: uid, Enable: true, TotalGB: 300}
	ib := &model.Inbound{
		UserId:            1,
		Tag:               "in-quota-2x",
		Enable:            true,
		Listen:            "0.0.0.0",
		Port:              8301,
		Protocol:          model.VLESS,
		Total:             300,
		TrafficMultiplier: 2,
		StreamSettings:    `{"network":"tcp"}`,
		Settings:          clientsSettings(t, []model.Client{client}),
	}
	if err := db.Create(ib).Error; err != nil {
		t.Fatalf("create inbound: %v", err)
	}

	svc := &InboundService{}
	if err := svc.clientService.SyncInbound(db, ib.Id, []model.Client{client}); err != nil {
		t.Fatalf("SyncInbound: %v", err)
	}
	if err := db.Create(&xray.ClientTraffic{
		InboundId: ib.Id,
		Email:     email,
		Enable:    true,
		Total:     300,
	}).Error; err != nil {
		t.Fatalf("create client_traffics: %v", err)
	}

	// Raw 160 bytes * 2 = 320 bytes (>= 300 quota).
	_, clientsDisabled, err := svc.AddTraffic(
		[]*xray.Traffic{{IsInbound: true, Tag: ib.Tag, Up: 60, Down: 100}},
		[]*xray.ClientTraffic{{Email: email, Up: 60, Down: 100}},
	)
	if err != nil {
		t.Fatalf("AddTraffic: %v", err)
	}
	if !clientsDisabled {
		t.Errorf("expected clientsDisabled=true after multiplied quota exhaustion")
	}

	var gotClient xray.ClientTraffic
	if err := db.Model(&xray.ClientTraffic{}).Where("email = ?", email).First(&gotClient).Error; err != nil {
		t.Fatalf("reload client traffic: %v", err)
	}
	if gotClient.Up != 120 || gotClient.Down != 200 {
		t.Errorf("client up/down = %d/%d, want 120/200", gotClient.Up, gotClient.Down)
	}
	if gotClient.Enable {
		t.Errorf("expected depleted client to be disabled")
	}

	var gotInbound model.Inbound
	if err := db.First(&gotInbound, ib.Id).Error; err != nil {
		t.Fatalf("reload inbound: %v", err)
	}
	if gotInbound.Up != 120 || gotInbound.Down != 200 {
		t.Errorf("inbound up/down = %d/%d, want 120/200", gotInbound.Up, gotInbound.Down)
	}
	if gotInbound.Enable {
		t.Errorf("expected depleted inbound to be disabled")
	}
}

func TestAddClientTraffic_MultiAttachedPicksActiveOrMax(t *testing.T) {
	setupConflictDB(t)
	db := database.GetDB()

	const email = "mult-shared-user"
	const uid = "ce8d33df-3a64-4f10-8f9b-91c3a8e0d222"

	client := model.Client{Email: email, ID: uid, Enable: true}
	settings := clientsSettings(t, []model.Client{client})

	ibHalf := &model.Inbound{
		UserId: 1, Tag: "in-shared-half", Enable: true, Port: 8401, Protocol: model.VLESS,
		TrafficMultiplier: 0.5, Settings: settings,
	}
	ibDouble := &model.Inbound{
		UserId: 1, Tag: "in-shared-double", Enable: true, Port: 8402, Protocol: model.VLESS,
		TrafficMultiplier: 2, Settings: settings,
	}
	if err := db.Create(ibHalf).Error; err != nil {
		t.Fatalf("create ibHalf: %v", err)
	}
	if err := db.Create(ibDouble).Error; err != nil {
		t.Fatalf("create ibDouble: %v", err)
	}

	svc := &InboundService{}
	if err := svc.clientService.SyncInbound(db, ibHalf.Id, []model.Client{client}); err != nil {
		t.Fatalf("SyncInbound half: %v", err)
	}
	if err := svc.clientService.SyncInbound(db, ibDouble.Id, []model.Client{client}); err != nil {
		t.Fatalf("SyncInbound double: %v", err)
	}
	if err := db.Create(&xray.ClientTraffic{
		InboundId: ibHalf.Id,
		Email:     email,
		Enable:    true,
	}).Error; err != nil {
		t.Fatalf("create client_traffics: %v", err)
	}

	// Only the 0.5x inbound recorded bytes -> should scale by 0.5x.
	if err := svc.addClientTrafficWithInbounds(
		db,
		[]*xray.Traffic{{IsInbound: true, Tag: ibHalf.Tag, Up: 100, Down: 200}},
		[]*xray.ClientTraffic{{Email: email, Up: 100, Down: 200}},
	); err != nil {
		t.Fatalf("addClientTrafficWithInbounds (active half): %v", err)
	}

	var row xray.ClientTraffic
	if err := db.Model(&xray.ClientTraffic{}).Where("email = ?", email).First(&row).Error; err != nil {
		t.Fatalf("reload row after half: %v", err)
	}
	if row.Up != 50 || row.Down != 100 {
		t.Fatalf("after 0.5x tick: up/down = %d/%d, want 50/100", row.Up, row.Down)
	}

	// Both tags active -> picks max (2x).
	if err := svc.addClientTrafficWithInbounds(
		db,
		[]*xray.Traffic{
			{IsInbound: true, Tag: ibHalf.Tag, Up: 10, Down: 10},
			{IsInbound: true, Tag: ibDouble.Tag, Up: 90, Down: 190},
		},
		[]*xray.ClientTraffic{{Email: email, Up: 100, Down: 200}},
	); err != nil {
		t.Fatalf("addClientTrafficWithInbounds (both active): %v", err)
	}

	if err := db.Model(&xray.ClientTraffic{}).Where("email = ?", email).First(&row).Error; err != nil {
		t.Fatalf("reload row after max: %v", err)
	}
	if row.Up != 250 || row.Down != 500 {
		t.Fatalf("after 2x tick: up/down = %d/%d, want 250/500", row.Up, row.Down)
	}
}

func TestAddTraffic_FiftyGBFiveXTenGBDepletesClient(t *testing.T) {
	setupConflictDB(t)
	db := database.GetDB()

	const gb = int64(1024 * 1024 * 1024)
	const email = "client-50g-5x@example.test"
	const uid = "ce8d33df-3a64-4f10-8f9b-91c3a8e0d333"

	client := model.Client{Email: email, ID: uid, Enable: true, TotalGB: 50 * gb}
	ib := &model.Inbound{
		UserId:            1,
		Tag:               "in-50g-5x",
		Remark:            "VIP",
		Enable:            true,
		Listen:            "0.0.0.0",
		Port:              8501,
		Protocol:          model.VLESS,
		TrafficMultiplier: 5,
		StreamSettings:    `{"network":"tcp"}`,
		Settings:          clientsSettings(t, []model.Client{client}),
	}
	if err := db.Create(ib).Error; err != nil {
		t.Fatalf("create inbound: %v", err)
	}

	svc := &InboundService{}
	if err := svc.clientService.SyncInbound(db, ib.Id, []model.Client{client}); err != nil {
		t.Fatalf("SyncInbound: %v", err)
	}
	if err := db.Create(&xray.ClientTraffic{
		InboundId: ib.Id,
		Email:     email,
		Enable:    true,
		Total:     50 * gb,
	}).Error; err != nil {
		t.Fatalf("create client_traffics: %v", err)
	}

	// Raw 10GB (2GB up + 8GB down) at 5x -> 50GB billed == 50GB quota -> expired/depleted.
	_, clientsDisabled, err := svc.AddTraffic(
		[]*xray.Traffic{{IsInbound: true, Tag: ib.Tag, Up: 2 * gb, Down: 8 * gb}},
		[]*xray.ClientTraffic{{Email: email, Up: 2 * gb, Down: 8 * gb}},
	)
	if err != nil {
		t.Fatalf("AddTraffic: %v", err)
	}
	if !clientsDisabled {
		t.Fatalf("expected clientsDisabled=true when 10GB raw * 5x reaches 50GB quota")
	}

	var gotClient xray.ClientTraffic
	if err := db.Model(&xray.ClientTraffic{}).Where("email = ?", email).First(&gotClient).Error; err != nil {
		t.Fatalf("reload client_traffics: %v", err)
	}
	if gotClient.Up+gotClient.Down != 50*gb {
		t.Fatalf("billed client traffic = %d, want %d (50GB)", gotClient.Up+gotClient.Down, 50*gb)
	}
	if gotClient.Enable {
		t.Fatalf("expected client_traffics.enable = false after depletion")
	}

	var rec model.ClientRecord
	if err := db.Model(&model.ClientRecord{}).Where("email = ?", email).First(&rec).Error; err != nil {
		t.Fatalf("reload clients record: %v", err)
	}
	if rec.Enable {
		t.Fatalf("expected clients.enable = false after depletion")
	}
}

func TestSetRemoteTraffic_TrafficMultiplierSync(t *testing.T) {
	setupConflictDB(t)
	db := database.GetDB()

	const gb = int64(1024 * 1024 * 1024)
	node := &model.Node{Name: "edge-1", Address: "1.2.3.4", Port: 2053, Enable: true, Status: "online"}
	if err := db.Create(node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}
	nodeID := node.Id

	const email = "remote-5x@example.test"
	const uid = "ce8d33df-3a64-4f10-8f9b-91c3a8e0d444"
	client := model.Client{Email: email, ID: uid, Enable: true, TotalGB: 50 * gb}
	settings := clientsSettings(t, []model.Client{client})

	ib := &model.Inbound{
		UserId:            1,
		NodeID:            &nodeID,
		Tag:               "in-remote-5x",
		Remark:            "NodeDE",
		Enable:            true,
		Listen:            "0.0.0.0",
		Port:              8601,
		Protocol:          model.VLESS,
		TrafficMultiplier: 5,
		StreamSettings:    `{"network":"tcp"}`,
		Settings:          settings,
	}
	if err := db.Create(ib).Error; err != nil {
		t.Fatalf("create central inbound: %v", err)
	}

	svc := &InboundService{}
	if err := svc.clientService.SyncInbound(db, ib.Id, []model.Client{client}); err != nil {
		t.Fatalf("SyncInbound: %v", err)
	}
	if err := db.Create(&xray.ClientTraffic{
		InboundId: ib.Id,
		Email:     email,
		Enable:    true,
		Total:     50 * gb,
	}).Error; err != nil {
		t.Fatalf("create client_traffics: %v", err)
	}
	if err := svc.upsertNodeBaseline(db, nodeID, email, 0, 0); err != nil {
		t.Fatalf("upsertNodeBaseline: %v", err)
	}

	makeSnap := func(mult float64, ibUp, ibDown, csUp, csDown int64) *runtime.TrafficSnapshot {
		return &runtime.TrafficSnapshot{
			Inbounds: []*model.Inbound{{
				Tag:               ib.Tag,
				Remark:            ib.Remark,
				Enable:            true,
				Listen:            "0.0.0.0",
				Port:              ib.Port,
				Protocol:          model.VLESS,
				TrafficMultiplier: mult,
				StreamSettings:    `{"network":"tcp"}`,
				Settings:          settings,
				Up:                ibUp,
				Down:              ibDown,
				ClientStats: []xray.ClientTraffic{{
					Email:  email,
					Enable: true,
					Total:  50 * gb,
					Up:     csUp,
					Down:   csDown,
				}},
			}},
		}
	}

	// Legacy remote node omits TrafficMultiplier (0): master keeps 5x and scales raw 4GB delta -> 20GB.
	if _, err := svc.SetRemoteTraffic(nodeID, makeSnap(0, gb, 3*gb, gb, 3*gb), false); err != nil {
		t.Fatalf("SetRemoteTraffic (legacy node): %v", err)
	}

	var afterLegacyIb model.Inbound
	if err := db.First(&afterLegacyIb, ib.Id).Error; err != nil {
		t.Fatalf("reload inbound after legacy sync: %v", err)
	}
	if afterLegacyIb.TrafficMultiplier != 5 {
		t.Fatalf("legacy sync overwrote TrafficMultiplier to %v, want 5", afterLegacyIb.TrafficMultiplier)
	}
	if afterLegacyIb.Up != 5*gb || afterLegacyIb.Down != 15*gb {
		t.Fatalf("legacy sync inbound up/down = %d/%d, want 5GB/15GB", afterLegacyIb.Up, afterLegacyIb.Down)
	}
	var afterLegacyCt xray.ClientTraffic
	if err := db.Where("email = ?", email).First(&afterLegacyCt).Error; err != nil {
		t.Fatalf("reload client traffic after legacy sync: %v", err)
	}
	if afterLegacyCt.Up != 5*gb || afterLegacyCt.Down != 15*gb {
		t.Fatalf("legacy sync client up/down = %d/%d, want 5GB/15GB", afterLegacyCt.Up, afterLegacyCt.Down)
	}

	// Updated remote node reports TrafficMultiplier: 5 and already-scaled counters (+30GB scaled delta over 4GB baseline).
	if err := svc.upsertNodeBaseline(db, nodeID, email, gb, 3*gb); err != nil {
		t.Fatalf("reset baseline for updated node: %v", err)
	}
	if _, err := svc.SetRemoteTraffic(nodeID, makeSnap(5, 10*gb, 40*gb, 7*gb, 27*gb), false); err != nil {
		t.Fatalf("SetRemoteTraffic (updated node): %v", err)
	}
	var afterUpdatedCt xray.ClientTraffic
	if err := db.Where("email = ?", email).First(&afterUpdatedCt).Error; err != nil {
		t.Fatalf("reload client traffic after updated sync: %v", err)
	}
	if afterUpdatedCt.Up+afterUpdatedCt.Down != 50*gb {
		t.Fatalf("updated sync client total = %d, want 50GB (no double scaling)", afterUpdatedCt.Up+afterUpdatedCt.Down)
	}

	// Depletion sweep after node sync disables the exhausted client.
	_, clientsDisabled, err := svc.AddTraffic(nil, nil)
	if err != nil {
		t.Fatalf("AddTraffic depletion sweep: %v", err)
	}
	if !clientsDisabled {
		t.Fatalf("expected clientsDisabled=true after synced usage reaches 50GB")
	}
}

