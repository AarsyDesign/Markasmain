package main

import (
	"bytes"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Server kosong: bot tidak bertarung/farming sendiri.
func TestBotTidakFarmingSaatServerKosong(t *testing.T) {
	g := newGame()
	g.mu.Lock()
	g.balanceBotsLocked()
	pos := map[string][2]float64{}
	for id, p := range g.players {
		pos[id] = [2]float64{p.X, p.Y}
	}
	g.mu.Unlock()
	for i := 0; i < 200; i++ { // 10 detik simulasi
		g.tick(0.05)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.players) != 10 {
		t.Fatalf("bot = %d, mau 10", len(g.players))
	}
	for id, p := range g.players {
		if !p.Bot || p.Level != 1 || p.XP != 0 || p.Kills != 0 || p.Gold != 0 {
			t.Fatalf("bot %s level=%d xp=%d kills=%d gold=%d, mau semua awal", p.Name, p.Level, p.XP, p.Kills, p.Gold)
		}
		if pos[id] != [2]float64{p.X, p.Y} {
			t.Fatalf("bot %s bergerak saat server kosong", p.Name)
		}
	}
	if g.gold != [2]int{} {
		t.Fatalf("emas tim berubah saat kosong: %v", g.gold)
	}
}

// XP monster hanya untuk pembunuh, kawan dekat tidak ikut.
func TestXPMonsterHanyaPembunuh(t *testing.T) {
	g := newGame()
	killer := &Player{ID: "k", Name: "Pembunuh", F: 0, X: 720, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	ally := &Player{ID: "a", Name: "KawanDekat", F: 0, X: 735, Y: 475, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	botAlly := &Player{ID: "b", Name: "BotKawan", F: 0, Bot: true, X: 705, Y: 465, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[killer.ID], g.players[ally.ID], g.players[botAlly.ID] = killer, ally, botAlly
	m := g.monsters[0]
	g.mu.Lock()
	g.damageMonsterLocked(m, killer, 9999)
	g.mu.Unlock()
	if killer.XP != 35 || killer.Level != 1 {
		t.Fatalf("pembunuh xp=%d level=%d, mau 35/1", killer.XP, killer.Level)
	}
	if ally.XP != 0 || botAlly.XP != 0 {
		t.Fatalf("kawan ikut XP: manusia=%d bot=%d, mau 0/0", ally.XP, botAlly.XP)
	}
}

// XP bunuh musuh hanya untuk pembunuh; tarif bot = manusia.
func TestXPKillHanyaPembunuhTarifSama(t *testing.T) {
	for _, bot := range []bool{false, true} {
		g := newGame()
		attacker := &Player{ID: "k", F: 0, Bot: bot, X: 500, Y: 500, HP: 100, MaxHP: 100, Level: 1, XPNext: 80}
		victim := &Player{ID: "v", F: 1, X: 510, Y: 500, HP: 5, MaxHP: 100, Level: 1, XPNext: 80}
		bystander := &Player{ID: "s", F: 0, Bot: !bot, X: 520, Y: 500, HP: 100, MaxHP: 100, Level: 1, XPNext: 80}
		g.players[attacker.ID], g.players[victim.ID], g.players[bystander.ID] = attacker, victim, bystander
		g.mu.Lock()
		g.damagePlayerLocked(victim, attacker, 999)
		g.mu.Unlock()
		if attacker.XP != 45 || attacker.Kills != 1 {
			t.Fatalf("bot=%v pembunuh xp=%d kills=%d, mau 45/1", bot, attacker.XP, attacker.Kills)
		}
		if bystander.XP != 0 || victim.XP != 0 {
			t.Fatalf("bot=%v XP bocor ke penonton/korban: %d/%d", bot, bystander.XP, victim.XP)
		}
	}
}

// Memukul bangunan tidak memberi XP; pukulan terakhir menara memberi 60.
func TestPukulanBangunanTanpaXP(t *testing.T) {
	g := newGame()
	g.phase = 2 // babak 1 menara dilindungi perisai kayu
	p := &Player{ID: "p", F: 0, Bot: true, HP: 100, MaxHP: 100, Level: 1, XPNext: 80}
	g.players[p.ID] = p
	var tower *Struct
	for _, s := range g.structs {
		if s.Kind == "tower" && s.F == 1 {
			tower = s
			break
		}
	}
	p.X, p.Y = tower.X-50, tower.Y
	g.mu.Lock()
	for i := 0; i < 20; i++ {
		p.atkCD = 0
		g.tryAttackLocked(p)
	}
	hpAfterHits := tower.HP
	xpAfterHits := p.XP
	tower.HP = 5
	p.atkCD = 0
	g.tryAttackLocked(p)
	g.mu.Unlock()
	if hpAfterHits >= tower.Max {
		t.Fatalf("menara tidak terluka: %v/%v", hpAfterHits, tower.Max)
	}
	if xpAfterHits != 0 {
		t.Fatalf("XP dari memukul bangunan = %d, mau 0", xpAfterHits)
	}
	if tower.HP != 0 || p.XP != 60 {
		t.Fatalf("pukulan terakhir: tower HP=%v xp=%d, mau 0/60", tower.HP, p.XP)
	}
}

// Reset ronde: semua kembali level 1 XP 0 kill 0 (manusia dan bot).
func TestResetRondeSemuaLevelSatu(t *testing.T) {
	g := newGame()
	g.players["h"] = &Player{ID: "h", F: 0, HP: 50, MaxHP: 208, Level: 10, XP: 30, XPNext: 710, Kills: 99, Gold: 500}
	g.players["b"] = &Player{ID: "b", F: 1, Bot: true, HP: 50, MaxHP: 208, Level: 10, XP: 30, XPNext: 710, Kills: 99, Gold: 500}
	g.mu.Lock()
	g.resetRoundLocked()
	g.mu.Unlock()
	for _, p := range g.players {
		if p.Level != 1 || p.XP != 0 || p.XPNext != 60 || p.Kills != 0 || p.Gold != 0 || p.MaxHP != 100 {
			t.Fatalf("%s sesudah reset: level=%d xp=%d next=%d kills=%d gold=%d maxhp=%v",
				p.ID, p.Level, p.XP, p.XPNext, p.Kills, p.Gold, p.MaxHP)
		}
	}
}

// Gerak halus: akselerasi bertahap, analog joystick, berhenti meluncur pendek.
func TestGerakHalusAnalog(t *testing.T) {
	g := newGame()
	h := &Player{ID: "h", F: 0, X: 420, Y: 240, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, dx: 0.5, lastSeen: time.Now()}
	g.players[h.ID] = h
	g.tick(1.0 / 30)
	if h.vx <= 0 || h.vx >= 60 {
		t.Fatalf("kecepatan tick pertama %.1f, mau naik bertahap", h.vx)
	}
	for i := 0; i < 60; i++ {
		g.tick(1.0 / 30)
	}
	if h.vx < 95 || h.vx > 110 {
		t.Fatalf("kecepatan analog setengah %.1f, mau sekitar 102", h.vx)
	}
	h.dx = 0
	x0 := h.X
	for i := 0; i < 30; i++ {
		g.tick(1.0 / 30)
	}
	if h.vx != 0 || h.X-x0 <= 0 || h.X-x0 > 45 {
		t.Fatalf("berhenti vx=%.1f luncur=%.1f, mau berhenti halus pendek", h.vx, h.X-x0)
	}
}

// Serangan meleset tetap berayun; klik saat cooldown dibuffer.
func TestBufferSeranganDanAyunan(t *testing.T) {
	g := newGame()
	h := &Player{ID: "h", F: 0, X: 200, Y: 1250, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[h.ID] = h
	g.mu.Lock()
	g.tryAttackLocked(h)
	swings := 0
	for _, e := range g.events {
		if e.Kind == "swing" && e.Actor == "h" {
			swings++
		}
	}
	g.tryAttackLocked(h) // cooldown: harus masuk buffer, bukan hilang
	buf := h.atkBuf
	g.mu.Unlock()
	if swings != 1 || buf <= 0 {
		t.Fatalf("swing=%d buffer=%.2f, mau 1 dan buffer>0", swings, buf)
	}
	h.attack = false
	for i := 0; i < 20; i++ {
		g.tick(1.0 / 30)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	swings = 0
	for _, e := range g.events {
		if e.Kind == "swing" && e.Actor == "h" {
			swings++
		}
	}
	if swings != 2 {
		t.Fatalf("swing sesudah buffer=%d, mau 2", swings)
	}
}

// Skill ditekan sesaat sebelum cooldown habis tetap jalan.
func TestBufferSkill(t *testing.T) {
	g := newGame()
	h := &Player{ID: "h", F: 0, X: 200, Y: 1250, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	h.CD[1] = 0.2
	g.players[h.ID] = h
	g.mu.Lock()
	g.useSkillLocked(h, 2)
	queued := h.queued
	g.mu.Unlock()
	if queued != 2 {
		t.Fatalf("queued=%d, mau 2", queued)
	}
	for i := 0; i < 15; i++ {
		g.tick(1.0 / 30)
	}
	if h.boostT <= 0 || h.CD[1] < 7 {
		t.Fatalf("skill buffer tidak jalan: boost=%.2f cd=%.2f", h.boostT, h.CD[1])
	}
}

func TestRoleFisikStatsDanBotSeimbang(t *testing.T) {
	g := newGame()
	human := &Player{ID: "h", F: 0, Class: 1, Level: 1, XPNext: 80}
	applyClass(human)
	human.HP = human.MaxHP
	g.players[human.ID] = human
	g.balanceBotsLocked()
	seen := map[int]bool{}
	for _, p := range g.players {
		if p.F == 0 {
			if seen[p.Class] {
				t.Fatalf("peran dobel di kubu biru: %d", p.Class)
			}
			seen[p.Class] = true
			if p.Level != 1 || p.XP != 0 {
				t.Fatalf("level adil berubah: %+v", p)
			}
		}
	}
	if len(seen) != 5 {
		t.Fatalf("peran kubu biru tidak lengkap: %v", seen)
	}
	if stat(&Player{Class: 1}).Range <= stat(&Player{Class: 0}).Range {
		t.Fatal("pemanah harus lebih jauh dari pendekar")
	}
	if stat(&Player{Class: 2}).HP <= stat(&Player{Class: 0}).HP {
		t.Fatal("tombak-perisai harus paling tebal")
	}
}

func TestSkillFisikAsapPerisaiPerban(t *testing.T) {
	g := newGame()
	enemy := &Player{ID: "e", F: 1, Class: 0, X: 1000, Y: 1250, Level: 1, XPNext: 80}
	applyClass(enemy)
	enemy.HP = enemy.MaxHP
	g.players[enemy.ID] = enemy

	thrower := &Player{ID: "t", F: 0, Class: 3, X: 850, Y: 1250, Dir: 0, Level: 1, XPNext: 80}
	applyClass(thrower)
	thrower.HP = thrower.MaxHP
	g.players[thrower.ID] = thrower
	g.useSkillLocked(thrower, 1)
	if enemy.slowT <= 0 || enemy.HP >= enemy.MaxHP {
		t.Fatalf("bom asap tidak melambatkan/melukai: hp=%v slow=%v", enemy.HP, enemy.slowT)
	}

	tank := &Player{ID: "k", F: 0, Class: 2, X: 450, Y: 1250, Level: 1, XPNext: 80}
	applyClass(tank)
	tank.HP = tank.MaxHP
	g.players[tank.ID] = tank
	g.useSkillLocked(tank, 3)
	before := tank.HP
	g.damagePlayerLocked(tank, enemy, 20)
	if before-tank.HP != 10 {
		t.Fatalf("dinding perisai harus menahan 50%% damage, kena %v", before-tank.HP)
	}

	medic := &Player{ID: "m", F: 0, Class: 4, X: 470, Y: 1250, Level: 1, XPNext: 80}
	applyClass(medic)
	medic.HP = medic.MaxHP
	g.players[medic.ID] = medic
	g.useSkillLocked(medic, 3)
	if tank.HP <= before-10 {
		t.Fatal("rawat kawan tabib tidak menyembuhkan")
	}
}

// Upgrade dibayar emas pribadi: kurang emas/jauh dari kristal ditolak,
// berhasil memotong emas pembeli saja dan membangun pagar + penjaga.
func TestUpgradeMarkasPakaiEmasPribadi(t *testing.T) {
	g := newGame()
	h := &Player{ID: "h", Name: "Pemain", F: 0, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, Gold: 40, lastSeen: time.Now()}
	ally := &Player{ID: "a", Name: "Kawan", F: 0, Bot: true, X: 330, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, Gold: 500}
	g.players[h.ID], g.players[ally.ID] = h, ally
	g.gold[0] = 540
	g.mu.Lock()
	if msg := g.buyUpgradeLocked(h, "pagar"); msg == "" {
		t.Fatal("upgrade 45 emas dengan emas 40 harus ditolak")
	}
	h.Gold = 200
	h.X = 1300
	if msg := g.buyUpgradeLocked(h, "pagar"); msg == "" {
		t.Fatal("upgrade jauh dari kristal harus ditolak")
	}
	h.X = 300
	if msg := g.buyUpgradeLocked(h, "pagar"); msg != "" {
		t.Fatalf("upgrade pagar gagal: %s", msg)
	}
	if msg := g.buyUpgradeLocked(h, "penjaga"); msg != "" {
		t.Fatalf("upgrade penjaga gagal: %s", msg)
	}
	g.mu.Unlock()
	if h.Gold != 85 { // 200-45-70
		t.Fatalf("emas pembeli=%d mau 85", h.Gold)
	}
	if ally.Gold != 500 {
		t.Fatalf("emas kawan ikut terpotong: %d", ally.Gold)
	}
	fences := 0
	for _, st := range g.structs {
		if st.Kind == "fence" && st.F == 0 {
			fences++
		}
	}
	penjaga := 0
	for _, u := range g.guards {
		if u.Kind == "penjaga" {
			penjaga++
		}
	}
	if fences != 4 || penjaga != 1 || g.upgrades[0] != [4]int{0, 0, 1, 1} {
		t.Fatalf("pagar=%d penjaga=%d upgrades=%v", fences, len(g.guards), g.upgrades[0])
	}
}

// Bot upgrade hanya dari emas hasil aksinya sendiri, tarif sama manusia.
func TestBotUpgradeDariEmasSendiri(t *testing.T) {
	g := newGame()
	bot := &Player{ID: "b", Name: "Bot", F: 1, Bot: true, role: 3, X: 2300, Y: 1130, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, Gold: 30}
	human := &Player{ID: "h", Name: "Manusia", F: 1, X: 2270, Y: 1130, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, Gold: 999, lastSeen: time.Now()}
	g.players[bot.ID], g.players[human.ID] = bot, human
	g.mu.Lock()
	g.botMaybeUpgradeLocked(bot)
	if g.upgrades[1] != [4]int{} {
		t.Fatalf("bot emas 30 tidak boleh upgrade: %v", g.upgrades[1])
	}
	g.buildings[1] = [2]int{1, 1}
	bot.buyCD = 0 // barak/lumbung sudah ada, bot lanjut pagar
	bot.Gold = 45 // hasil aksinya sendiri, cukup pagar Lv1
	g.botMaybeUpgradeLocked(bot)
	g.mu.Unlock()
	if g.upgrades[1][2] != 1 || bot.Gold != 0 || human.Gold != 999 {
		t.Fatalf("bot upgrade pagar: lvl=%d emasBot=%d emasManusia=%d", g.upgrades[1][2], bot.Gold, human.Gold)
	}
}

// Pagar menghalangi musuh, kubu sendiri bebas; penjaga menyerang penyusup.
func TestPagarMenghalangiDanPenjagaMenyerang(t *testing.T) {
	g := newGame()
	owner := &Player{ID: "o", F: 0, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, Gold: 500, lastSeen: time.Now()}
	enemy := &Player{ID: "e", F: 1, X: 790, Y: 516, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, dx: -0.95, dy: -0.313, lastSeen: time.Now()}
	g.players[owner.ID], g.players[enemy.ID] = owner, enemy
	g.mu.Lock()
	if msg := g.buyUpgradeLocked(owner, "pagar"); msg != "" {
		t.Fatal(msg)
	}
	if msg := g.buyUpgradeLocked(owner, "penjaga"); msg != "" {
		t.Fatal(msg)
	}
	g.mu.Unlock()
	// musuh berlari ke markas menembus pagar segmen -110 di (619,460)
	for i := 0; i < 90; i++ {
		g.tick(1.0 / 30)
		enemy.dx, enemy.dy = -0.95, -0.313
	}
	if dist(enemy.X, enemy.Y, 300, 470) < 300 {
		t.Fatalf("musuh menembus pagar: %.0f,%.0f", enemy.X, enemy.Y)
	}
	// penjaga mengejar penyusup di dekat markas
	enemy.X, enemy.Y, enemy.dx, enemy.dy = 430, 520, 0, 0
	enemy.HP, enemy.Dead = 100, false
	hp0 := enemy.HP
	for i := 0; i < 150; i++ {
		g.tick(1.0 / 30)
	}
	if enemy.HP >= hp0 {
		t.Fatalf("penjaga tidak melukai penyusup: hp %.0f -> %.0f", hp0, enemy.HP)
	}
	// reset ronde menghapus upgrade/pagar/penjaga
	g.mu.Lock()
	g.resetRoundLocked()
	g.mu.Unlock()
	workers := 0
	for _, u := range g.guards {
		if u.Kind == "pekerja" {
			workers++
		}
	}
	if g.upgrades != [2][4]int{} || workers != 6 || len(g.guards) != 6 {
		t.Fatalf("reset tidak bersih: %v guards=%d", g.upgrades, len(g.guards))
	}
	for _, st := range g.structs {
		if st.Kind == "fence" {
			t.Fatal("pagar sisa sesudah reset")
		}
	}
}

func TestRondeDelapanMenitFaseSkorTimeout(t *testing.T) {
	g := newGame()
	h := &Player{ID: "h", F: 0, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[h.ID] = h
	g.balanceBotsLocked()
	if g.phase != 1 || g.cart.State != "wait" {
		t.Fatalf("awal phase=%d cart=%s", g.phase, g.cart.State)
	}
	// Kristal/menara babak 1 terlindung.
	var tower *Struct
	for _, st := range g.structs {
		if st.F == 1 && st.Kind == "tower" {
			tower = st
		}
	}
	g.damageStructLocked(tower, h, 999)
	if tower.HP != tower.Max {
		t.Fatal("menara babak 1 harus terlindung")
	}
	g.elapsed = 479.9
	g.phase = 3
	g.stats[0].Carts = 1
	for i := 0; i < 10 && !g.ended; i++ {
		h.lastSeen = time.Now()
		g.tick(1.0 / 30)
	}
	if !g.ended || g.wins[0] != 1 {
		t.Fatalf("timeout ended=%v wins=%v score=%d-%d", g.ended, g.wins, g.scoreLocked(0), g.scoreLocked(1))
	}
}

func TestCaravanCuriBalikArahDanEmasTetap(t *testing.T) {
	g := newGame()
	g.phase = 2
	g.cart = Cart{X: 1300, Y: 800, HP: 320, Max: 320, Owner: 0, State: "escort", CapF: -1}
	// Dua merah di lingkaran, nol biru: caravan dicuri, bukan hancur.
	for i, id := range []string{"r1", "r2"} {
		p := &Player{ID: id, F: 1, X: 1280 + float64(i*30), Y: 800, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
		g.players[id] = p
	}
	h := &Player{ID: "h", F: 0, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[h.ID] = h
	for i := 0; i < 30*8 && g.cart.Owner == 0; i++ {
		h.lastSeen = time.Now()
		g.tick(1.0 / 30)
	}
	if g.cart.Owner != 1 {
		t.Fatalf("caravan tidak dicuri, owner=%d cap=%.0f", g.cart.Owner, g.cart.Cap)
	}
}

func TestAssistDanBuffMonster(t *testing.T) {
	g := newGame()
	killer := &Player{ID: "k", F: 0, Class: 0, X: 500, Y: 500, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, healedBy: map[string]float64{}}
	medic := &Player{ID: "m", F: 0, Class: 4, X: 480, Y: 500, HP: 98, MaxHP: 98, Level: 1, XPNext: 80}
	thrower := &Player{ID: "t", F: 0, Class: 3, X: 450, Y: 500, HP: 92, MaxHP: 92, Level: 1, XPNext: 80}
	victim := &Player{ID: "v", F: 1, X: 510, Y: 500, HP: 20, MaxHP: 100, Level: 1, XPNext: 80, contrib: map[string]float64{"t": 0}}
	killer.healedBy["m"] = 0
	g.players["k"], g.players["m"], g.players["t"], g.players["v"] = killer, medic, thrower, victim
	g.damagePlayerLocked(victim, killer, 999)
	if medic.assists != 1 || thrower.assists != 1 || medic.XP < 18 || thrower.XP < 18 {
		t.Fatalf("assist tabib=%d/%d pelempar=%d/%d", medic.assists, medic.XP, thrower.assists, thrower.XP)
	}
	m := g.monsters[0]
	g.damageMonsterLocked(m, killer, 9999)
	if killer.buffKind != "daging" || killer.buffT <= 0 {
		t.Fatalf("buff monster=%s %.0f", killer.buffKind, killer.buffT)
	}
}

func TestRTSpekerjaPasukanPerintah(t *testing.T) {
	g := newGame()
	h := &Player{ID: "h", F: 0, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[h.ID] = h
	workers := 0
	for _, u := range g.guards {
		if u.Kind == "pekerja" {
			workers++
		}
	}
	if workers != 6 {
		t.Fatalf("pekerja=%d mau 6", workers)
	}
	wood0, food0 := g.wood[0], g.food[0]
	for i := 0; i < 30*45; i++ {
		h.lastSeen = time.Now()
		g.tick(1.0 / 30)
	}
	if g.wood[0]+g.food[0] <= wood0+food0 && g.troopCountLocked(0) == 0 {
		t.Fatalf("sumber daya/pasukan tidak jalan kayu %d->%d makanan %d->%d pasukan %d", wood0, g.wood[0], food0, g.food[0], g.troopCountLocked(0))
	}
	if g.troopCountLocked(0) == 0 {
		t.Fatal("latih otomatis tidak menghasilkan pasukan")
	}
	g.stance[0] = "serang" // babak 1 pasukan tetap kawal (perisai), maju babak 2
	for i := 0; i < 30*55; i++ {
		h.lastSeen = time.Now()
		g.tick(1.0 / 30)
	}
	moved := false
	for _, u := range g.guards {
		if u.F == 0 && u.Kind != "pekerja" && u.Kind != "penjaga" && u.X > 500 {
			moved = true
		}
	}
	if !moved {
		t.Fatal("pasukan perintah serang tidak maju")
	}
}

func TestRondePenuhDelapanMenit(t *testing.T) {
	g := newGame()
	h := &Player{ID: "h", Name: "Pemimpin", F: 0, Class: 0, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[h.ID] = h
	g.balanceBotsLocked()
	for sec := 0; sec < 500 && !g.ended; sec++ {
		if sec == 30 {
			g.stance[0] = "kawal"
		}
		if sec == 150 {
			g.stance[0] = "serang"
		}
		if sec == 330 {
			g.stance[0] = "serang"
		}
		for i := 0; i < 30; i++ {
			h.lastSeen = time.Now()
			if !h.Dead {
				h.HP = h.MaxHP
			}
			g.tick(1.0 / 30)
		}
	}
	if !g.ended {
		t.Fatalf("ronde tidak selesai elapsed=%.0f phase=%d score=%d-%d", g.elapsed, g.phase, g.scoreLocked(0), g.scoreLocked(1))
	}
	t.Logf("ronde penuh selesai elapsed=%.0f skor=%d-%d stats=%+v troops=%d/%d wood=%v food=%v buildings=%v upgrades=%v wins=%v",
		g.elapsed, g.scoreLocked(0), g.scoreLocked(1), g.stats, g.troopCountLocked(0), g.troopCountLocked(1), g.wood, g.food, g.buildings, g.upgrades, g.wins)
}

// Peta besar: dimensi, simetri pohon, jalur/jembatan/zona aman, routing.
func TestPetaOrganikSimetrisDanJejak(t *testing.T) {
	if worldW != 2600 || worldH != 1600 {
		t.Fatalf("dunia %.0fx%.0f mau 2600x1600", worldW, worldH)
	}
	for mapID := 0; mapID < 2; mapID++ {
		g := newGameRoom("UJI", mapID)
		bx, by := g.basePos(0)
		rx, ry := g.basePos(1)
		if bx+rx != worldW || by+ry != worldH {
			t.Fatalf("map %d markas tidak simetri putar biru %.0f,%.0f merah %.0f,%.0f", mapID, bx, by, rx, ry)
		}
		// pos pulih + penyeberangan simetri putar berpasangan
		tw := g.towns()
		if tw[0][0]+tw[1][0] != worldW || tw[0][1]+tw[1][1] != worldH {
			t.Fatalf("map %d pos pulih tidak simetri putar %v", mapID, tw)
		}
		br := g.bridges()
		if br[0][0]+br[2][0] != worldW || br[0][1]+br[2][1] != worldH || br[1][0] != worldW/2 || br[1][1] != worldH/2 {
			t.Fatalf("map %d penyeberangan tidak simetri %v", mapID, br)
		}
		if !g.inTown(tw[0][0], tw[0][1]) || !g.inTown(tw[1][0], tw[1][1]) || g.inTown(worldW/2, worldH/2) {
			t.Fatalf("map %d zona aman pos pulih salah", mapID)
		}
		for _, b := range br {
			if g.inRiverSlow(b[0], b[1]) {
				t.Fatalf("map %d penyeberangan %.0f,%.0f ikut melambat", mapID, b[0], b[1])
			}
		}
		// titik sungai jauh dari penyeberangan harus lambat
		riverPt := mapRivers[mapID][0][3]
		if mapID == 0 {
			riverPt = pt{1330, 650}
		} else {
			riverPt = pt{1150, 620}
		}
		if !g.inRiverSlow(riverPt[0], riverPt[1]) {
			t.Fatalf("map %d sungai di luar penyeberangan harus melambat", mapID)
		}
		// pohon: pasangan simetri putar, tidak menutup jejak/sungai/pos/markas/zona
		tr := g.treesList()
		if len(tr) < 80 || len(tr)%2 != 0 {
			t.Fatalf("map %d pohon=%d mau genap >=80", mapID, len(tr))
		}
		set := map[[2]float64]bool{}
		for _, t0 := range tr {
			set[t0] = true
		}
		for _, t0 := range tr {
			if !set[[2]float64{worldW - t0[0], worldH - t0[1]}] {
				t.Fatalf("map %d pohon %v tidak simetri putar", mapID, t0)
			}
			for _, r := range mapRoads[mapID] {
				if polyDist(t0[0], t0[1], r) < 70 {
					t.Fatalf("map %d pohon %v menutup jejak", mapID, t0)
				}
			}
			if g.riverDist(t0[0], t0[1]) < 90 {
				t.Fatalf("map %d pohon %v di sungai", mapID, t0)
			}
			for _, twn := range tw {
				if dist(t0[0], t0[1], twn[0], twn[1]) < 180 {
					t.Fatalf("map %d pohon %v di pos pulih", mapID, t0)
				}
			}
			if dist(t0[0], t0[1], bx, by) < 250 || dist(t0[0], t0[1], rx, ry) < 250 {
				t.Fatalf("map %d pohon %v di markas", mapID, t0)
			}
		}
		// zona pekerja simetri putar, kaya lebih dekat sungai dari aman sejenis
		for slot := 0; slot < 6; slot++ {
			_, x0, y0, rich0 := g.workerTarget(0, slot)
			_, x1, y1, rich1 := g.workerTarget(1, slot)
			if x0+x1 != worldW || y0+y1 != worldH || rich0 != rich1 {
				t.Fatalf("map %d zona slot %d tidak simetri putar", mapID, slot)
			}
		}
		// bonus jejak: titik simpul rute tengah dapat bonus, jauh jejak tidak
		node := mapCartRoutes[mapID][1][2]
		if g.roadFactor(node[0], node[1]) <= 1 {
			t.Fatalf("map %d jejak organik tanpa bonus", mapID)
		}
		if g.roadFactor(1300, 120) != 1 && mapID == 0 {
			t.Fatal("map 0 titik jauh jejak ikut bonus")
		}
		// routing seberang sungai lewat penyeberangan
		wx, wy := g.routeTarget(bx, by, rx, ry)
		onBridge := false
		for _, b := range br {
			if wx == b[0] && wy == b[1] {
				onBridge = true
			}
		}
		if !onBridge {
			t.Fatalf("map %d routeTarget tidak lewat penyeberangan: %.0f,%.0f", mapID, wx, wy)
		}
		if len(g.monsters) != 7 {
			t.Fatalf("map %d monster=%d mau 6 hutan + 1 bos", mapID, len(g.monsters))
		}
		// monster simetri putar berpasangan + bos sarang selatan
		for i := 0; i < 3; i++ {
			a, b := mapMonsters[mapID][i], mapMonsters[mapID][i+3]
			if a[0]+b[0] != worldW || a[1]+b[1] != worldH {
				t.Fatalf("map %d monster %d tidak simetri putar", mapID, i)
			}
		}
	}
}

func mathAbs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// Pasukan/pekerja di peta besar tidak stuck: pekerja menyetor sumber daya,
// pasukan perintah serang menyeberangi tengah, semua tetap di dalam peta.
func TestPasukanPekerjaTidakStuckPetaBesar(t *testing.T) {
	g := newGame()
	h := &Player{ID: "h", F: 0, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[h.ID] = h
	g.balanceBotsLocked()
	wood0, food0 := g.wood[0], g.food[0]
	g.stance[0] = "serang"
	maxTroopX := 0.0
	for i := 0; i < 30*100; i++ {
		h.lastSeen = time.Now()
		if !h.Dead {
			h.HP = h.MaxHP
		}
		g.tick(1.0 / 30)
		for _, u := range g.guards {
			if u.X < 0 || u.X > worldW || u.Y < 0 || u.Y > worldH {
				t.Fatalf("unit %s keluar peta %.0f,%.0f", u.ID, u.X, u.Y)
			}
			if u.F == 0 && u.Kind != "pekerja" && u.Kind != "penjaga" && !u.Dead && u.X > maxTroopX {
				maxTroopX = u.X
			}
		}
	}
	if g.wood[0]+g.food[0] <= wood0+food0 && g.troopCountLocked(0) == 0 {
		t.Fatalf("pekerja tidak menyetor: kayu %d->%d makanan %d->%d", wood0, g.wood[0], food0, g.food[0])
	}
	if maxTroopX < 1300 {
		t.Fatalf("pasukan serang tidak sampai tengah, maxX=%.0f", maxTroopX)
	}
	t.Logf("100 dtk peta besar: maxTroopX=%.0f kayu=%v makanan=%v pasukan=%d/%d skor=%d-%d",
		maxTroopX, g.wood, g.food, g.troopCountLocked(0), g.troopCountLocked(1), g.scoreLocked(0), g.scoreLocked(1))
}

// Moderasi chat: nama bersih, kata kasar tersaring, tautan diblokir,
// pesan sama berulang ditolak, batas laju, mute bertingkat, laporan.
func TestModerasiChat(t *testing.T) {
	if got := cleanPlayerName("  Pemain!! <b> "); got != "Pemain b" {
		t.Fatalf("nama bersih %q", got)
	}
	if got := cleanPlayerName("anjing123"); got != "Tamu" {
		t.Fatalf("nama kasar %q mau Tamu", got)
	}
	if got := cleanPlayerName("promo.com"); got != "Tamu" {
		t.Fatalf("nama tautan %q mau Tamu", got)
	}
	if got := cleanPlayerName(""); got != "Tamu" {
		t.Fatalf("nama kosong %q", got)
	}
	g := newGame()
	now := time.Now()
	p := &Player{ID: "h1", Name: "Pemain", F: 0, Level: 1, XPNext: 80, lastSeen: now}
	g.players[p.ID] = p
	// Pesan normal lolos.
	ok, _, _ := g.moderateChatLocked(p, "serang caravan sekarang", now)
	if !ok || len(g.chat) != 1 {
		t.Fatal("pesan normal harus lolos")
	}
	// Pesan sama berulang ditolak.
	ok, msg, _ := g.moderateChatLocked(p, "Serang caravan sekarang!!", now.Add(2*time.Second))
	if ok || msg == "" {
		t.Fatal("pesan sama berulang harus ditolak")
	}
	// Kata kasar (termasuk leet/pemisah) tersaring, pesan tetap terkirim.
	ok, _, _ = g.moderateChatLocked(p, "dasar a.n.j.i.n.g kamu", now.Add(4*time.Second))
	if !ok || g.chat[len(g.chat)-1].Text != "dasar *** kamu" {
		t.Fatalf("kata kasar tidak tersaring: %+v", g.chat[len(g.chat)-1])
	}
	// Tautan diblokir (pelanggaran ke-3 -> mute 30 dtk).
	ok, _, mute := g.moderateChatLocked(p, "klik https://promo.example.com ya", now.Add(6*time.Second))
	if ok || mute != 30 {
		t.Fatalf("tautan harus diblokir + mute 30, ok=%v mute=%d", ok, mute)
	}
	// Selama mute semua ditolak.
	ok, _, _ = g.moderateChatLocked(p, "halo", now.Add(10*time.Second))
	if ok {
		t.Fatal("pesan saat mute harus ditolak")
	}
	// Batas laju: pemain baru, 5 pesan/10 dtk lolos, ke-6 ditolak;
	// jeda <1 dtk juga ditolak.
	q := &Player{ID: "h2", Name: "Budi", F: 1, Level: 1, XPNext: 80, lastSeen: now}
	g.players[q.ID] = q
	base := now.Add(time.Minute)
	if ok, _, _ := g.moderateChatLocked(q, "satu", base); !ok {
		t.Fatal("pesan pertama harus lolos")
	}
	if ok, _, _ := g.moderateChatLocked(q, "dua", base.Add(200*time.Millisecond)); ok {
		t.Fatal("jeda <1 dtk harus ditolak")
	}
	for i, txt := range []string{"dua", "tiga", "empat", "lima"} {
		if ok, _, _ := g.moderateChatLocked(q, txt, base.Add(time.Duration(i+2)*1100*time.Millisecond)); !ok {
			t.Fatalf("pesan %s harus lolos", txt)
		}
	}
	if ok, _, _ := g.moderateChatLocked(q, "enam", base.Add(7*time.Second)); ok {
		t.Fatal("pesan ke-6 dalam 10 dtk harus ditolak")
	}
	// Laporan: tidak bisa lapor sendiri, dedupe, 3 pelapor = hapus+mute penulis.
	author := &Player{ID: "h3", Name: "Jahat", F: 1, Level: 1, XPNext: 80, lastSeen: now}
	g.players[author.ID] = author
	g.addChatLocked(author.ID, author.Name, author.F, "pesan jahat")
	chatID := g.chat[len(g.chat)-1].ID
	if ok, _ := g.reportChatLocked(author, chatID, base); ok {
		t.Fatal("lapor pesan sendiri harus ditolak")
	}
	for i := 0; i < 3; i++ {
		rep := &Player{ID: "r" + string(rune('a'+i)), Name: "Pelapor", F: 0, Level: 1, XPNext: 80, lastSeen: now}
		g.players[rep.ID] = rep
		ok, _ := g.reportChatLocked(rep, chatID, base.Add(time.Duration(i)*time.Second))
		if !ok {
			t.Fatalf("laporan %d harus diterima", i)
		}
		if i == 0 {
			if ok, _ := g.reportChatLocked(rep, chatID, base.Add(time.Minute)); ok {
				t.Fatal("laporan dobel harus ditolak")
			}
		}
	}
	for _, m := range g.chat {
		if m.ID == chatID {
			t.Fatal("pesan 3 laporan harus dihapus")
		}
	}
	if !author.muteUntil.After(base) {
		t.Fatal("penulis 3 laporan harus dibisukan")
	}
	if len(g.reports) != 3 {
		t.Fatalf("laporan tercatat %d mau 3", len(g.reports))
	}
}

func TestFixAuditSimetrisAuthNamaBot(t *testing.T) {
	g := newGame()
	if g.wood[0] != g.wood[1] || g.food[0] != g.food[1] {
		t.Fatalf("sumber daya awal tidak simetris kayu=%v makanan=%v", g.wood, g.food)
	}
	h := &Player{ID: "h", Name: "Manusia", F: 0, Level: 1, XPNext: 80, token: "rahasia-guest-1234", lastSeen: time.Now()}
	g.players[h.ID] = h
	if _, ok := g.authPlayerLocked("h", "salah"); ok {
		t.Fatal("token salah diterima")
	}
	if _, ok := g.authPlayerLocked("h", ""); ok {
		t.Fatal("token kosong diterima")
	}
	if p, ok := g.authPlayerLocked("h", "rahasia-guest-1234"); !ok || p != h {
		t.Fatal("token benar ditolak")
	}
	g.balanceBotsLocked()
	seen := map[string]bool{}
	for _, p := range g.players {
		if p.Bot {
			if seen[p.Name] {
				t.Fatalf("nama bot dobel %s", p.Name)
			}
			seen[p.Name] = true
			if _, ok := g.authPlayerLocked(p.ID, "rahasia-guest-1234"); ok {
				t.Fatal("bot bisa diautentikasi sebagai manusia")
			}
		}
	}
	if !joinAllowed("uji-ip", time.Now()) {
		t.Fatal("join pertama ditolak rate limit")
	}
}

// Audit fix: buff monster sisi sendiri simetris, bos di sarang selatan sama jauh dari markas.
func TestAuditBuffSimetrisBosJembatan(t *testing.T) {
	g := newGame()
	blue, red := map[string]int{}, map[string]int{}
	for _, m := range g.monsters {
		if m.Kind != "hutan" {
			continue
		}
		if m.HomeX < worldW/2 {
			blue[m.Buff]++
		} else {
			red[m.Buff]++
		}
	}
	for _, b := range []string{"daging", "kulit", "sepatu"} {
		if blue[b] != 1 || red[b] != 1 {
			t.Fatalf("buff %s biru=%d merah=%d", b, blue[b], red[b])
		}
	}
	for mapID := 0; mapID < 2; mapID++ {
		bos := mapMonsters[mapID][6]
		if dist(bos[0], bos[1], worldW/2, worldH/2) < 300 {
			t.Fatalf("map %d bos masih di tengah: %.0f,%.0f", mapID, bos[0], bos[1])
		}
		d0 := dist(bos[0], bos[1], mapBases[mapID][0][0], mapBases[mapID][0][1])
		d1 := dist(bos[0], bos[1], mapBases[mapID][1][0], mapBases[mapID][1][1])
		if mathAbs(d0-d1) > 2 {
			t.Fatalf("map %d sarang bos tidak sama jauh: %.0f vs %.0f", mapID, d0, d1)
		}
	}
	// Bos belum aktif di awal ronde: tidak masuk snapshot client.
	for _, m := range g.monsters {
		if m.Kind == "bos" && m.active {
			t.Fatal("bos aktif di awal ronde")
		}
	}
	snap, _, _ := g.snapshot(1<<30, -1, false, 0)
	if strings.Contains(string(snap), `"kind":"bos"`) {
		t.Fatal("bos masuk snapshot awal ronde, harusnya belum muncul")
	}
}

// Audit fix: presence caravan dibatasi, pasukan saja tidak merebut sekejap.
func TestAuditPresenceCaravanDibatasi(t *testing.T) {
	g := newGame()
	g.phase = 2
	g.elapsed = 100
	g.cart = Cart{X: 1300, Y: 800, HP: 320, Max: 320, Owner: -1, State: "neutral", CapF: -1, spawnAt: 100}
	h := &Player{ID: "h", F: 1, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[h.ID] = h
	for i := 0; i < 10; i++ {
		g.guards = append(g.guards, &Guard{ID: "u" + string(rune('a'+i)), F: 0, Kind: "pedang", X: 1300, Y: 800, HP: 95, Max: 95})
	}
	for i := 0; i < 30; i++ { // 1 detik: diff dibatasi 2 -> cap ~40, belum rebut
		h.lastSeen = time.Now()
		g.tick(1.0 / 30)
	}
	if g.cart.State == "escort" {
		t.Fatalf("10 pasukan merebut caravan <1 dtk, cap=%.0f", g.cart.Cap)
	}
}

// Audit fix: menara menembak pasukan, bot tidak belanja di kubu pemain.
func TestAuditMenaraTembakPasukanBotTidakBelanja(t *testing.T) {
	g := newGame()
	g.phase = 2
	g.elapsed = 100
	h := &Player{ID: "h", F: 0, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[h.ID] = h
	g.balanceBotsLocked()
	unit := &Guard{ID: "ux", F: 0, Kind: "panah", X: 1883, Y: 677, HP: 70, Max: 70}
	g.guards = append(g.guards, unit)
	for i := 0; i < 30*3; i++ {
		h.lastSeen = time.Now()
		g.tick(1.0 / 30)
	}
	if unit.HP >= 70 && !unit.Dead {
		t.Fatalf("menara tidak menembak pasukan panah di jangkauan snipe, hp=%.0f", unit.HP)
	}
	if g.buildings[0] != [2]int{} {
		t.Fatalf("bot belanja di kubu pemain: buildings=%v", g.buildings[0])
	}
}

// Audit fix: caravan macet ditarik, skor beku sesudah ronde selesai.
func TestAuditCaravanMacetDanBekuAkhir(t *testing.T) {
	g := newGame()
	g.phase = 2
	g.elapsed = 200
	g.cart = Cart{X: 1300, Y: 800, HP: 320, Max: 320, Owner: 0, State: "escort", CapF: -1, spawnAt: 100}
	h := &Player{ID: "h", F: 0, X: 300, Y: 470, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
	g.players[h.ID] = h
	h.lastSeen = time.Now()
	g.tick(1.0 / 30)
	if g.cart.State != "wait" {
		t.Fatalf("caravan macet tidak ditarik: %s", g.cart.State)
	}
}

// Karakter hilang-hilang di HP: jaringan macet 20 detik tidak boleh
// menghapus pemain; baru hilang >45 detik pemain dibuang. Snapshot juga
// membawa hitung mundur respawn untuk notice mati yang kecil.
func TestPemainTidakHilangSaatJaringanMacet(t *testing.T) {
	g := newGame()
	p := &Player{ID: "hp", Name: "HP", F: 0, X: 500, Y: 800, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now().Add(-20 * time.Second)}
	g.players[p.ID] = p
	g.tick(0.05)
	if _, ok := g.players[p.ID]; !ok {
		t.Fatalf("pemain terhapus sesudah 20 detik macet, mau tetap ada")
	}
	p.lastSeen = time.Now().Add(-46 * time.Second)
	g.tick(0.05)
	if _, ok := g.players[p.ID]; ok {
		t.Fatalf("pemain masih ada sesudah 46 detik hilang, mau dibuang")
	}
	p.Dead, p.respawn = true, 3.2
	g.players[p.ID] = p
	b, _, _ := g.snapshot(1<<30, -1, false, 0)
	if !contains(string(b), `"respawn":4`) {
		t.Fatalf("snapshot tanpa hitung mundur respawn: %s", b)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// Lembah Sungai Tiga Jembatan: sungai melengkung simetri putar, zona
// kaya dekat sungai, caravan memilih rute samping bila tengah dijaga,
// dan waypoint rute samping benar-benar sampai markas (tidak stuck).
func TestMapOrganikCaravanJejak(t *testing.T) {
	for mapID := 0; mapID < 2; mapID++ {
		g := newGameRoom("UJI", mapID)
		g.cart = Cart{X: 1300, Y: 800, HP: 320, Max: 320, Owner: 0, State: "escort", CapF: -1, route: 1}
		if r := g.chooseCartRouteLocked(0, 0); r != 1 {
			t.Fatalf("map %d rute bebas=%d mau tengah", mapID, r)
		}
		// Empat musuh menjaga tengah: pilih jejak samping.
		for i := 0; i < 4; i++ {
			id := string(rune('a' + i))
			g.players[id] = &Player{ID: id, F: 1, X: 1300, Y: 800, HP: 100, MaxHP: 100, Level: 1, XPNext: 80, lastSeen: time.Now()}
		}
		if r := g.chooseCartRouteLocked(0, 0); r == 1 {
			t.Fatalf("map %d caravan tetap tengah padahal dijaga 4 musuh", mapID)
		}
		// Semua jejak, dua arah tujuan, sampai markas tanpa stuck.
		for route := 0; route < 3; route++ {
			for destF := 0; destF < 2; destF++ {
				g2 := newGameRoom("UJI", mapID)
				g2.cart = Cart{X: 1300, Y: 800, HP: 320, Max: 320, Owner: destF, State: "escort", CapF: -1, route: route, routeOK: true}
				dx, dy := g2.basePos(destF)
				for i := 0; i < 30*90; i++ {
					wx, wy := g2.cartWaypoint(destF)
					d := dist(g2.cart.X, g2.cart.Y, wx, wy)
					if d < 1 {
						break
					}
					step := 150.0 / 30
					if step > d {
						step = d
					}
					g2.cart.X += (wx - g2.cart.X) / d * step
					g2.cart.Y += (wy - g2.cart.Y) / d * step
					if dist(g2.cart.X, g2.cart.Y, dx, dy) < 155 {
						break
					}
				}
				if dist(g2.cart.X, g2.cart.Y, dx, dy) >= 155 {
					t.Fatalf("map %d jejak %s tujuan %d tidak sampai markas, cart %.0f,%.0f", mapID, g2.cartRouteName(route), destF, g2.cart.X, g2.cart.Y)
				}
			}
		}
		// Panjang jejak samping berpasangan adil (selisih <8%), tengah terpendek.
		lens := [3]float64{}
		for route := 0; route < 3; route++ {
			pts := mapCartRoutes[mapID][route]
			for i := 0; i+1 < len(pts); i++ {
				lens[route] += dist(pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1])
			}
		}
		if lens[1] >= lens[0] || lens[1] >= lens[2] {
			t.Fatalf("map %d jejak tengah bukan terpendek %v", mapID, lens)
		}
		if mathAbs(lens[0]-lens[2])/lens[0] > 0.08 {
			t.Fatalf("map %d jejak samping tidak adil %v", mapID, lens)
		}
		t.Logf("map %d panjang jejak %.0f/%.0f/%.0f", mapID, lens[0], lens[1], lens[2])
	}
}

func TestSnapshotRingkasLebihKecil(t *testing.T) {
	g := newGame()
	g.started = true
	g.resetRoundLocked()
	verbose, _, _ := g.snapshot(1<<30, -1, false, 0)
	compact, _, _ := g.snapshot(1<<30, -1, true, 0)
	if len(compact) >= len(verbose)*2/3 {
		t.Fatalf("snapshot ringkas %d byte, verbose %d byte; mau <2/3", len(compact), len(verbose))
	}
	if !contains(string(compact), `"objective":2`) {
		t.Fatalf("objective ringkas bukan kode babak 1 wait: %s", compact)
	}
}

func TestRuangUndangTemanTerpisah(t *testing.T) {
	if c, ok := normalizeRoomCode(" ab12 "); !ok || c != "AB12" {
		t.Fatalf("normalisasi kode gagal: %q %v", c, ok)
	}
	if _, ok := normalizeRoomCode("ab!"); ok {
		t.Fatal("kode tidak valid diterima")
	}
	if _, ok := normalizeRoomCode("abcdefg"); ok {
		t.Fatal("kode kepanjangan diterima")
	}
	g1 := roomGame("UJI1", true, 0)
	g2 := roomGame("UJI2", true, 0)
	if g1 == nil || g2 == nil || g1 == g2 || g1 == game {
		t.Fatal("ruang tidak terpisah dari publik/satu sama lain")
	}
	if roomGame("UJI1", false, 0) != g1 {
		t.Fatal("kode sama harus masuk ruang sama")
	}
	if roomGame("XXXX", false, 0) != nil {
		t.Fatal("ruang tidak ada tidak boleh dibuat diam-diam saat create=false")
	}
	g1.mu.Lock()
	g1.players["pX"] = &Player{ID: "pX", Name: "Uji", F: 0, Class: 0, Level: 1, XPNext: 80}
	g1.mu.Unlock()
	g2.mu.Lock()
	_, bocor := g2.players["pX"]
	g2.mu.Unlock()
	if bocor {
		t.Fatal("pemain bocor antar-ruang")
	}
	b, _, _ := g1.snapshot(1<<30, -1, false, 0)
	if !strings.Contains(string(b), `"room":"UJI1"`) {
		t.Fatal("snapshot tidak memuat kode ruang")
	}
	roomsMu.Lock()
	delete(rooms, "UJI1")
	delete(rooms, "UJI2")
	roomsMu.Unlock()
}

func TestAFKDigantiBotDanReconnect(t *testing.T) {
	g := newGame()
	p := &Player{ID: "afk1", Name: "Diam", F: 0, Class: 0, Level: 1, XPNext: 80, token: "tok-afk",
		lastSeen: time.Now(), lastActionAt: time.Now().Add(-31 * time.Second)}
	applyClass(p)
	p.HP = p.MaxHP
	g.players[p.ID] = p
	g.balanceBotsLocked()
	g.resetRoundLocked()
	// reset mengembalikan level tapi lastActionAt lama tetap: paksa lagi
	p.lastActionAt = time.Now().Add(-31 * time.Second)
	p.lastSeen = time.Now()
	x0, y0 := p.X, p.Y
	for i := 0; i < 60; i++ {
		p.lastSeen = time.Now() // heartbeat input kosong tetap jalan
		g.tick(0.05)
	}
	if !p.afk {
		t.Fatal("pemain diam 30 dtk belum jadi AFK")
	}
	if p.X == x0 && p.Y == y0 {
		t.Fatal("bot pengganti AFK tidak menggerakkan karakter")
	}
	// Reconnect sesi sama: token benar diterima, token salah ditolak.
	if _, ok := g.authPlayerLocked("afk1", "tok-afk"); !ok {
		t.Fatal("reconnect token benar ditolak")
	}
	if _, ok := g.authPlayerLocked("afk1", "salah"); ok {
		t.Fatal("reconnect token salah diterima")
	}
	b, _, _ := g.snapshot(1<<30, -1, false, 0)
	if !strings.Contains(string(b), `"afk":true`) {
		t.Fatal("snapshot tidak menandai AFK")
	}
}

func TestPingMapDanBotMenanggapi(t *testing.T) {
	g := newGame()
	g.pings = append(g.pings, Ping{ID: 1, F: 0, Kind: "serang", X: 1300, Y: 800, Name: "Uji", Expires: time.Now().Add(7 * time.Second)})
	g.pings = append(g.pings, Ping{ID: 2, F: 1, Kind: "bantu", X: 500, Y: 500, Expires: time.Now().Add(-time.Second)})
	b, _, _ := g.snapshot(1<<30, -1, false, 0)
	if !strings.Contains(string(b), `"kind":"serang"`) || strings.Contains(string(b), `"kind":"bantu"`) {
		t.Fatal("snapshot ping aktif/kedaluwarsa salah")
	}
	if pingCode("caravan") != 2 || pingCode("serang") != 0 {
		t.Fatal("kode ping ringkas salah")
	}
	// Bot kubu biru menanggapi ping: bergerak mendekati titik ping.
	p := &Player{ID: "botping", Name: "BotPing", F: 0, Bot: true, Class: 0, role: 0, Level: 1, XPNext: 80, X: 400, Y: 800}
	applyClass(p)
	p.HP = p.MaxHP
	g.players[p.ID] = p
	g.pingTarget[0].x, g.pingTarget[0].y = 1300, 800
	g.pingTarget[0].until = time.Now().Add(7 * time.Second)
	g.pingTarget[0].kind = "kumpul"
	g.botThinkLocked(p)
	if p.dx <= 0 {
		t.Fatalf("bot tidak bergerak ke ping, dx=%.2f dy=%.2f", p.dx, p.dy)
	}
}

func TestReplayLinimasaDanRiwayat(t *testing.T) {
	g := newGame()
	if len(g.log) == 0 {
		t.Fatal("linimasa ronde kosong sejak awal")
	}
	g.elapsed = 100
	g.logLocked("Kejadian uji")
	g.endRoundLocked(0, "uji selesai")
	if len(g.history) != 1 || g.history[0].Winner != 0 || g.winner != 0 || !g.ended {
		t.Fatal("riwayat hasil ronde tidak tercatat")
	}
	found := false
	for _, e := range g.history[0].Log {
		if strings.Contains(e.Text, "Kejadian uji") || strings.Contains(e.Text, "MENANG") {
			found = true
		}
	}
	if !found {
		t.Fatal("linimasa replay tidak memuat kejadian")
	}
	b, _, _ := g.snapshot(1<<30, -1, false, 0)
	if !strings.Contains(string(b), `"ended":true`) || !strings.Contains(string(b), `"roundId"`) {
		t.Fatal("snapshot tanpa ended/roundId untuk statistik pribadi")
	}
	// Reset ronde berikutnya: linimasa baru, riwayat tetap.
	g.round++
	g.resetRoundLocked()
	if len(g.history) != 1 || g.ended {
		t.Fatal("reset menghapus riwayat atau ended tidak bersih")
	}
}

func TestMapKeduaDeltaMuaraKembar(t *testing.T) {
	g := newGameRoom("UJI2", 1)
	bx, by := g.basePos(0)
	rx, ry := g.basePos(1)
	if bx != 360 || by != 1240 || rx != worldW-360 || ry != worldH-1240 {
		t.Fatalf("markas delta salah: biru %.0f,%.0f merah %.0f,%.0f", bx, by, rx, ry)
	}
	if !g.inTown(620, 300) || !g.inTown(1980, 1300) || g.inTown(1300, 800) {
		t.Fatal("pos pulih delta salah")
	}
	if g.inRiverSlow(1300, 800) {
		t.Fatal("Pulau Titian dianggap sungai lambat")
	}
	if !g.inRiverSlow(1150, 620) || !g.inRiverSlow(1500, 560) {
		t.Fatal("cabang sungai delta tidak lambat di luar penyeberangan")
	}
	if g.roadFactor(980, 1020) <= 1 {
		t.Fatal("jejak delta tanpa bonus")
	}
	wx, wy := g.routeTarget(bx, by, rx, ry)
	onBridge := false
	for _, br := range g.bridges() {
		if wx == br[0] && wy == br[1] {
			onBridge = true
		}
	}
	if !onBridge {
		t.Fatalf("routeTarget delta tidak lewat penyeberangan: %.0f,%.0f", wx, wy)
	}
	// Simulasi ronde delta: bot bergerak, tidak ada yang stuck di luar dunia.
	p := &Player{ID: "h2", Name: "Uji2", F: 0, Class: 0, Level: 1, XPNext: 80, token: "tok", lastSeen: time.Now(), lastActionAt: time.Now()}
	applyClass(p)
	g.players[p.ID] = p
	g.balanceBotsLocked()
	g.resetRoundLocked()
	p.lastSeen, p.lastActionAt = time.Now(), time.Now()
	for i := 0; i < 600; i++ {
		p.lastSeen = time.Now()
		g.tick(0.05)
	}
	for _, pl := range g.players {
		if pl.X < 0 || pl.X > worldW || pl.Y < 0 || pl.Y > worldH {
			t.Fatalf("pemain keluar dunia delta: %s %.0f,%.0f", pl.Name, pl.X, pl.Y)
		}
	}
	b, _, _ := g.snapshot(1<<30, -1, false, 0)
	if !strings.Contains(string(b), `"map":1`) {
		t.Fatal("snapshot delta tidak menandai map")
	}
}

func TestCuacaFisikPerRonde(t *testing.T) {
	g := newGame()
	seen := map[string]bool{}
	for r := 1; r <= 4; r++ {
		g.round = r
		g.resetRoundLocked()
		seen[g.weather] = true
	}
	for _, w := range []string{"cerah", "hujan", "malam", "angin"} {
		if !seen[w] {
			t.Fatalf("cuaca %s tidak pernah muncul", w)
		}
	}
	g.weather = "angin"
	if g.roadFactor(900, 690) != 1.32 {
		t.Fatal("angin tidak menaikkan bonus jalan")
	}
	g.weather = "cerah"
	if g.roadFactor(900, 690) != 1.22 {
		t.Fatal("bonus jalan cerah berubah")
	}
	b, _, _ := g.snapshot(1<<30, -1, false, 0)
	if !strings.Contains(string(b), `"weather"`) {
		t.Fatal("snapshot tanpa cuaca")
	}
	if weatherName("malam") == weatherName("hujan") {
		t.Fatal("nama cuaca tidak beda")
	}
}

// ---- Audit 7 fix ----
func TestAudit7JoinKodeTakDikenalTidakMembuatRuang(t *testing.T) {
	if g := roomGame("ZZ99", false, 0); g != nil {
		t.Fatal("kode tak dikenal harus nil (handler 404), bukan ruang baru")
	}
	roomsMu.Lock()
	_, ada := rooms["ZZ99"]
	roomsMu.Unlock()
	if ada {
		t.Fatal("lookup kode tak dikenal diam-diam membuat ruang")
	}
	if roomGame("", false, 0) != game {
		t.Fatal("kode kosong harus tetap ruang publik")
	}
}

func TestAudit7RoomCreateLimiter(t *testing.T) {
	l := newIPLimiter(5, time.Minute)
	now := time.Now()
	for i := 0; i < 5; i++ {
		if !l.try("1.2.3.4", now) {
			t.Fatalf("buat ruang ke-%d ditolak, mau 5/menit lolos", i+1)
		}
	}
	if l.try("1.2.3.4", now) {
		t.Fatal("buat ruang ke-6 dalam semenit harus ditolak")
	}
	if !l.try("5.6.7.8", now) {
		t.Fatal("IP lain tidak boleh ikut terblokir")
	}
	if !l.try("1.2.3.4", now.Add(61*time.Second)) {
		t.Fatal("sesudah jendela lewat harus boleh lagi")
	}
	// Limiter kegagalan: allowed tidak mengonsumsi, record yang menghitung.
	f := newIPLimiter(2, time.Minute)
	if !f.allowed("9.9.9.9", now) || !f.allowed("9.9.9.9", now) {
		t.Fatal("allowed() tidak boleh mengonsumsi slot")
	}
	f.record("9.9.9.9", now)
	f.record("9.9.9.9", now)
	if f.allowed("9.9.9.9", now) {
		t.Fatal("kegagalan auth/lookup harus ter-rate-limit")
	}
}

func TestAudit7PingMatiMuteDanTidakMasukChat(t *testing.T) {
	g := newGame()
	p := &Player{ID: "pg1", Name: "PingUji", F: 0, Class: 0, Level: 1, XPNext: 80, X: 400, Y: 800}
	applyClass(p)
	p.HP = p.MaxHP
	g.players[p.ID] = p
	now := time.Now()
	chatAwal := len(g.chat)
	p.Dead = true
	if ok, _ := g.applyPingLocked(p, "serang", 500, 800, now); ok {
		t.Fatal("ping saat mati harus ditolak")
	}
	p.Dead = false
	p.muteUntil = now.Add(time.Minute)
	if ok, _ := g.applyPingLocked(p, "serang", 500, 800, now); ok {
		t.Fatal("ping saat mute harus ditolak")
	}
	p.muteUntil = time.Time{}
	ok, _ := g.applyPingLocked(p, "serang", 500, 800, now)
	if !ok || len(g.pings) != 1 {
		t.Fatalf("ping sah gagal ok=%v pings=%d", ok, len(g.pings))
	}
	if len(g.chat) != chatAwal {
		t.Fatal("label ping masuk chat global, harus hanya tanda kubu sendiri")
	}
}

func TestAudit7SnapshotPingPerKubu(t *testing.T) {
	g := newGame()
	g.pings = []Ping{
		{ID: 1, F: 0, Kind: "serang", X: 500, Y: 500, Name: "BiruUji", Expires: time.Now().Add(7 * time.Second)},
		{ID: 2, F: 1, Kind: "bahaya", X: 2000, Y: 500, Name: "MerahUji", Expires: time.Now().Add(7 * time.Second)},
	}
	b0, _, _ := g.snapshot(1<<30, -1, false, 0)
	if !strings.Contains(string(b0), "BiruUji") || strings.Contains(string(b0), "MerahUji") {
		t.Fatal("snapshot kubu biru bocor ping merah / kehilangan ping sendiri")
	}
	b1, _, _ := g.snapshot(1<<30, -1, false, 1)
	if !strings.Contains(string(b1), "MerahUji") || strings.Contains(string(b1), "BiruUji") {
		t.Fatal("snapshot kubu merah bocor ping biru / kehilangan ping sendiri")
	}
	bx, _, _ := g.snapshot(1<<30, -1, true, -1)
	if strings.Contains(string(bx), `"pings"`) {
		t.Fatal("penonton tanpa kubu tidak boleh menerima ping")
	}
}

func TestAudit7CleanupStopBroadcastDanDeleted(t *testing.T) {
	g := roomGame("A7CL", true, 0)
	if g == nil {
		t.Fatal("ruang uji gagal dibuat")
	}
	g.mu.Lock()
	g.lastActive = time.Now().Add(-16 * time.Minute)
	g.mu.Unlock()
	cleanupRooms()
	if !g.deleted {
		t.Fatal("ruang dibersihkan harus ditandai deleted (join race ditolak)")
	}
	select {
	case <-g.done:
	default:
		t.Fatal("cleanup harus menutup done agar broadcastLoop berhenti")
	}
	if roomGame("A7CL", false, 0) != nil {
		t.Fatal("ruang sesudah cleanup harus tidak ditemukan")
	}
	// Kode yang sama boleh dibuat ulang sebagai ruang baru yang hidup.
	g2 := roomGame("A7CL", true, 0)
	if g2 == nil || g2 == g || g2.deleted {
		t.Fatal("buat ulang kode sesudah cleanup harus ruang baru")
	}
	g2.mu.Lock()
	g2.lastActive = time.Now().Add(-16 * time.Minute)
	g2.mu.Unlock()
	cleanupRooms()
}

func TestAudit7AFKTidakUpgradeTripDanTakeoverBersih(t *testing.T) {
	g := newGame()
	h := &Player{ID: "afk7", Name: "AFKUji", F: 0, Class: 2, role: 2, Level: 1, XPNext: 80, X: 1300, Y: 800, Gold: 999, afk: true}
	applyClass(h)
	h.HP = h.MaxHP
	g.players[h.ID] = h
	g.botThinkLocked(h)
	if h.upgradeTrip {
		t.Fatal("manusia AFK tidak boleh upgradeTrip (macet/belanja emas pemain)")
	}
	if h.Gold != 999 {
		t.Fatal("emas manusia AFK berubah oleh bot")
	}
	// Bot asli tetap boleh upgradeTrip.
	b := &Player{ID: "bot7", Name: "BotUji", F: 0, Bot: true, Class: 2, role: 2, Level: 1, XPNext: 80, X: 1300, Y: 800, Gold: 999}
	applyClass(b)
	b.HP = b.MaxHP
	g.players[b.ID] = b
	g.botThinkLocked(b)
	if !b.upgradeTrip {
		t.Fatal("bot asli dengan emas cukup harus tetap upgradeTrip")
	}
	// Takeover membersihkan sisa kendali bot.
	h.dx, h.dy, h.attack, h.skill, h.queued, h.queueT, h.upgradeTrip, h.retreat = 1, -1, true, 2, 3, 1, true, true
	h.takeoverLocked()
	if h.afk || h.dx != 0 || h.dy != 0 || h.attack || h.skill != 0 || h.queued != 0 || h.upgradeTrip || h.retreat {
		t.Fatalf("takeover tidak bersih: %+v", h)
	}
}

func TestAudit7ResetBersihkanPingAFKInput(t *testing.T) {
	g := newGame()
	p := &Player{ID: "rs7", Name: "ResetUji", F: 0, Class: 0, Level: 1, XPNext: 80, afk: true, dx: 1, dy: 1, attack: true, skill: 2}
	applyClass(p)
	g.players[p.ID] = p
	g.pings = []Ping{{ID: 1, F: 0, Kind: "serang", Expires: time.Now().Add(7 * time.Second)}}
	g.pingTarget[0].kind = "serang"
	g.pingTarget[0].until = time.Now().Add(7 * time.Second)
	g.resetRoundLocked()
	if len(g.pings) != 0 || g.pingTarget[0].kind != "" {
		t.Fatal("reset ronde harus membersihkan pings dan pingTarget")
	}
	if p.afk || p.dx != 0 || p.dy != 0 || p.attack || p.skill != 0 {
		t.Fatal("reset ronde harus membersihkan afk/dx/dy/attack/skill pemain")
	}
	if !strings.Contains(g.msg, "Cuaca:") {
		t.Fatalf("pesan awal ronde harus menyebut cuaca: %q", g.msg)
	}
}

func TestAudit7CuacaBosDanPasukan(t *testing.T) {
	// Aggro bos ikut x1.4 malam: pemain 260 dari bos (aggro dasar 205).
	g := newGame()
	g.weather = "malam"
	var bos *Monster
	for _, m := range g.monsters {
		m.active = m.Kind == "bos"
		if m.Kind == "bos" {
			bos = m
		}
	}
	p := &Player{ID: "cw7", Name: "CuacaUji", F: 0, Class: 0, Level: 1, XPNext: 80, X: bos.X, Y: bos.Y + 260}
	applyClass(p)
	p.HP = p.MaxHP
	g.players[p.ID] = p
	g.tickMonstersLocked(0.05)
	if bos.targetID != p.ID {
		t.Fatal("aggro bos malam harus x1.4 (260 < 205*1.4)")
	}
	// Pasukan kena becek hujan 0.88 di luar jalan seperti pemimpin.
	speed := func(weather string) float64 {
		gg := newGame()
		gg.weather = weather
		gg.wood, gg.food = [2]int{}, [2]int{}
		gg.trainT = [2]float64{99, 99}
		gg.stance = [2]string{"serang", "serang"}
		gr := &Guard{ID: "u7", F: 0, Kind: "pedang", slot: 0, X: 420, Y: 240, HP: 100, Max: 100}
		gg.guards = []*Guard{gr}
		gg.tickGuardsLocked(0.3)
		return gr.vx*gr.vx + gr.vy*gr.vy
	}
	if !(speed("hujan") < speed("cerah")*0.85) {
		t.Fatal("pasukan di hujan luar jalan harus kena faktor becek 0.88")
	}
}

func TestAudit7AuthViewerLastActiveHanyaSukses(t *testing.T) {
	g := newGame()
	p := &Player{ID: "av7", Name: "AuthUji", F: 1, Class: 0, Level: 1, XPNext: 80, token: "tok-av7"}
	applyClass(p)
	g.players[p.ID] = p
	old := time.Now().Add(-time.Hour)
	g.mu.Lock()
	g.lastActive = old
	g.mu.Unlock()
	r := httptest.NewRequest(http.MethodGet, "/state?room=&id=av7&token=salah", nil)
	if _, ok := g.authViewer(r); ok {
		t.Fatal("token salah harus ditolak authViewer")
	}
	g.mu.Lock()
	if !g.lastActive.Equal(old) {
		t.Fatal("lastActive berubah padahal auth gagal")
	}
	g.mu.Unlock()
	r = httptest.NewRequest(http.MethodGet, "/state?room=&id=av7&token=tok-av7", nil)
	f, ok := g.authViewer(r)
	if !ok || f != 1 {
		t.Fatalf("authViewer sah gagal f=%d ok=%v", f, ok)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.lastActive.After(old) {
		t.Fatal("lastActive harus diperbarui sesudah auth sukses")
	}
}

// ---- Audit keseimbangan ----
func TestBalanceTabelPeranDanHarga(t *testing.T) {
	want := []classStat{
		{100, 86, 12, 0.42, 1.00},
		{85, 245, 13, 0.60, 1.03},
		{132, 98, 11, 0.48, 0.92},
		{92, 185, 12, 0.62, 1.00},
		{98, 82, 9, 0.48, 1.00},
	}
	for i, w := range want {
		if classStats[i] != w {
			t.Fatalf("classStats[%d]=%+v mau %+v", i, classStats[i], w)
		}
	}
	if upgradeCosts != [4][3]int{{55, 80, 115}, {60, 95, 135}, {45, 70, 105}, {70, 105, 145}} {
		t.Fatalf("upgradeCosts=%v", upgradeCosts)
	}
	if buildingCosts != [3][2]int{{70, 50}, {120, 90}, {180, 140}} {
		t.Fatalf("buildingCosts=%v", buildingCosts)
	}
	g := newGame()
	for _, st := range g.structs {
		if st.Kind == "crystal" && (st.HP != 850 || st.Max != 850) {
			t.Fatalf("kristal dasar %v/%v mau 850", st.HP, st.Max)
		}
	}
	for _, m := range g.monsters {
		if m.Kind == "bos" && (m.XP != 90 || m.Gold != 80) {
			t.Fatalf("bos XP/emas %d/%d mau 90/80", m.XP, m.Gold)
		}
		if m.Kind == "hutan" && (m.XP != 35 || m.Gold != 25) {
			t.Fatalf("monster XP/emas %d/%d mau 35/25", m.XP, m.Gold)
		}
	}
	// Rebuild menara/pagar hancur 35% Max.
	p := &Player{ID: "bal1", Name: "Bal", F: 0, Class: 0, Level: 1, XPNext: 60, Gold: 999, X: 300, Y: 470}
	applyClass(p)
	p.HP = p.MaxHP
	g.players[p.ID] = p
	for _, st := range g.structs {
		if st.F == 0 && st.Kind == "tower" {
			st.HP = 0
		}
	}
	if msg := g.buyUpgradeLocked(p, "menara"); msg != "" {
		t.Fatal(msg)
	}
	for _, st := range g.structs {
		if st.F == 0 && st.Kind == "tower" && st.HP != st.Max*0.35 {
			t.Fatalf("rebuild menara %v dari %v, mau 35%%", st.HP, st.Max)
		}
	}
}

func TestBalanceKurvaXP1800(t *testing.T) {
	g := newGame()
	p := &Player{ID: "xp1", Name: "XP", F: 0, Class: 0, Level: 1, XPNext: 60}
	applyClass(p)
	p.HP = p.MaxHP
	g.players[p.ID] = p
	g.gainXPLocked(p, 1799)
	if p.Level != 9 {
		t.Fatalf("1799 XP level=%d mau 9", p.Level)
	}
	g.gainXPLocked(p, 1)
	if p.Level != 10 {
		t.Fatalf("1800 XP kumulatif level=%d mau 10", p.Level)
	}
	// XPNext per level: 60,95,130,...,340
	p2 := &Player{ID: "xp2", Name: "XP2", F: 0, Class: 0, Level: 1, XPNext: 60}
	applyClass(p2)
	g.players[p2.ID] = p2
	for lvl := 1; lvl < 10; lvl++ {
		if want := 60 + (lvl-1)*35; p2.XPNext != want {
			t.Fatalf("level %d XPNext=%d mau %d", lvl, p2.XPNext, want)
		}
		g.gainXPLocked(p2, p2.XPNext)
	}
}

func TestBalanceBosKawanDanGuardReward(t *testing.T) {
	g := newGame()
	killer := &Player{ID: "bk", Name: "PembunuhBos", F: 0, Class: 0, Level: 1, XPNext: 60, X: 1143, Y: 1276}
	ally := &Player{ID: "ba", Name: "KawanBos", F: 0, Class: 1, Level: 1, XPNext: 60, X: 1243, Y: 1276}
	far := &Player{ID: "bf", Name: "JauhBos", F: 0, Class: 1, Level: 1, XPNext: 60, X: 300, Y: 300}
	for _, p := range []*Player{killer, ally, far} {
		applyClass(p)
		p.HP = p.MaxHP
		g.players[p.ID] = p
	}
	var bos *Monster
	for _, m := range g.monsters {
		if m.Kind == "bos" {
			bos = m
			m.active = true
		}
	}
	g.damageMonsterLocked(bos, killer, 9999)
	if killer.Gold != 80 || ally.Gold != 30 || far.Gold != 0 {
		t.Fatalf("emas bos pembunuh/kawan/jauh %d/%d/%d mau 80/30/0", killer.Gold, ally.Gold, far.Gold)
	}
	if ally.XP != 40 || far.XP != 0 {
		t.Fatalf("XP kawan bos %d jauh %d mau 40/0", ally.XP, far.XP)
	}
	// Bunuh pasukan 20XP/12emas; pekerja/penjaga 15XP/10emas.
	for _, tc := range []struct {
		kind     string
		xp, gold int
	}{{"pedang", 20, 12}, {"pekerja", 15, 10}, {"penjaga", 15, 10}} {
		gg := newGame()
		atk := &Player{ID: "ga", Name: "Atk", F: 0, Class: 0, Level: 1, XPNext: 60, X: 500, Y: 500}
		applyClass(atk)
		atk.HP = atk.MaxHP
		gg.players[atk.ID] = atk
		gr := &Guard{ID: "gg1", F: 1, Kind: tc.kind, X: 520, Y: 500, HP: 10, Max: 10}
		gg.guards = append(gg.guards, gr)
		gg.damageGuardLocked(gr, atk, 999)
		if atk.XP != tc.xp || atk.Gold != tc.gold {
			t.Fatalf("bunuh %s XP/emas %d/%d mau %d/%d", tc.kind, atk.XP, atk.Gold, tc.xp, tc.gold)
		}
	}
	// Monster hutan respawn 35.
	gg := newGame()
	atk := &Player{ID: "ma", Name: "AtkM", F: 0, Class: 0, Level: 1, XPNext: 60, X: 720, Y: 470}
	applyClass(atk)
	atk.HP = atk.MaxHP
	gg.players[atk.ID] = atk
	gg.damageMonsterLocked(gg.monsters[0], atk, 9999)
	if gg.monsters[0].Respawn != 35 {
		t.Fatalf("respawn monster %v mau 35", gg.monsters[0].Respawn)
	}
}

func TestBalanceEkonomiCapDanRotasi(t *testing.T) {
	g := newGame()
	if g.resourceCap(0) != 350 {
		t.Fatalf("cap awal %d mau 350", g.resourceCap(0))
	}
	g.wood[0], g.food[0] = 340, 349
	g.addResourceLocked(0, "kayu", 40)
	g.addResourceLocked(0, "makanan", 40)
	if g.wood[0] != 350 || g.food[0] != 350 {
		t.Fatalf("cap simpan bocor kayu=%d makanan=%d", g.wood[0], g.food[0])
	}
	g.buildings[0][1] = 2
	if g.resourceCap(0) != 650 {
		t.Fatalf("cap Lumbung Lv2 %d mau 650", g.resourceCap(0))
	}
	g.addResourceLocked(0, "kayu", 400)
	if g.wood[0] != 650 {
		t.Fatalf("cap Lv2 bocor %d", g.wood[0])
	}
	// Rotasi auto-train dari counter total: sesudah pasukan mati pun
	// urutan lanjut, bukan mengulang dari troopCount.
	g2 := newGame()
	g2.wood[0], g2.food[0] = 1000, 1000
	g2.buildings[0][1] = 3 // cap cukup
	g2.trainT[0] = 0
	kindsSeen := []string{}
	for i := 0; i < 3; i++ {
		before := len(g2.guards)
		g2.tickTrainLocked(0.1)
		g2.trainT[0] = 0
		if len(g2.guards) != before+1 {
			t.Fatal("auto-train tidak melatih")
		}
		kindsSeen = append(kindsSeen, g2.guards[len(g2.guards)-1].Kind)
		// Bunuh pasukan barusan: troopCount turun, rotasi tetap lanjut.
		g2.guards[len(g2.guards)-1].Dead = true
	}
	if kindsSeen[0] != "pedang" || kindsSeen[1] != "panah" || kindsSeen[2] != "perisai" {
		t.Fatalf("rotasi auto-train %v mau pedang/panah/perisai", kindsSeen)
	}
	if g2.trainCount[0] != 3 {
		t.Fatalf("trainCount=%d mau 3", g2.trainCount[0])
	}
}

func TestBalanceTankXPCap(t *testing.T) {
	g := newGame()
	tank := &Player{ID: "tk", Name: "Tank", F: 0, Class: 2, Level: 1, XPNext: 60, X: 500, Y: 550}
	ally := &Player{ID: "ta", Name: "Kawan", F: 0, Class: 0, Level: 1, XPNext: 60, X: 540, Y: 550}
	enemy := &Player{ID: "te", Name: "Musuh", F: 1, Class: 0, Level: 1, XPNext: 60, X: 620, Y: 550}
	for _, p := range []*Player{tank, ally, enemy} {
		applyClass(p)
		p.HP = p.MaxHP * 10
		p.MaxHP = p.HP
		g.players[p.ID] = p
	}
	for i := 0; i < 20; i++ {
		g.damagePlayerLocked(tank, enemy, 60) // 60/6=10 XP per pukulan, cap 30/menit
	}
	total := tank.XP
	if tank.Level > 1 {
		total += 60
	}
	if total != 30 {
		t.Fatalf("XP tank total %d mau cap 30/menit", total)
	}
}

// Matchmaking: 2 manusia antre -> satu ruang, kubu berlawanan;
// sendirian lewat batas tunggu -> tetap dibentuk (bot mengisi 5v5).
func TestMatchmakingAntrean(t *testing.T) {
	matchMu.Lock()
	defer matchMu.Unlock()
	matchQueue, matchTickets = nil, map[string]*matchEntry{}
	now := time.Now()
	mk := func(name string, ago time.Duration) *matchEntry {
		e := &matchEntry{ticket: name, name: name, joined: now.Add(-ago), seen: now, faction: 2}
		matchQueue = append(matchQueue, e)
		matchTickets[name] = e
		return e
	}
	a := mk("mm-a", 9*time.Second)
	b := mk("mm-b", time.Second)
	if n := tryMatchLocked(now); n != 2 {
		t.Fatalf("match 2 manusia n=%d", n)
	}
	if !a.matched || !b.matched || a.room == "" || a.room != b.room || a.faction == b.faction {
		t.Fatalf("hasil match a=%+v b=%+v", a, b)
	}
	if roomGame(a.room, false, 0) == nil {
		t.Fatal("ruang match tidak dibuat")
	}
	// Sendirian belum 15 dtk: belum mulai. Lewat 15 dtk: mulai.
	c := mk("mm-c", 5*time.Second)
	if n := tryMatchLocked(now); n != 0 || c.matched {
		t.Fatalf("solo terlalu cepat n=%d", n)
	}
	c.joined = now.Add(-16 * time.Second)
	if n := tryMatchLocked(now); n != 1 || !c.matched {
		t.Fatalf("solo lewat tunggu n=%d matched=%v", n, c.matched)
	}
	matchQueue, matchTickets = nil, map[string]*matchEntry{}
}

// Matchmaking pilihan map: Lembah / Delta / acak. Pilihan spesifik
// dihormati, acak mengisi map mana pun.
func TestMatchmakingPilihanMap(t *testing.T) {
	matchMu.Lock()
	defer matchMu.Unlock()
	now := time.Now()
	reset := func() { matchQueue, matchTickets = nil, map[string]*matchEntry{} }
	mk := func(name string, pref int, ago time.Duration) *matchEntry {
		e := &matchEntry{ticket: name, name: name, mapPref: pref, joined: now.Add(-ago), seen: now, faction: 2}
		matchQueue = append(matchQueue, e)
		matchTickets[name] = e
		return e
	}
	// Delta + acak: terbentuk di Delta, bukan Lembah.
	reset()
	d := mk("mm-delta", 1, 9*time.Second)
	acak := mk("mm-acak", -1, time.Second)
	if n := tryMatchLocked(now); n != 2 || !d.matched || !acak.matched {
		t.Fatalf("delta+acak n=%d d=%v acak=%v", n, d.matched, acak.matched)
	}
	if d.mapID != 1 || acak.mapID != 1 || d.room != acak.room {
		t.Fatalf("delta+acak harus map Delta satu ruang: d=%+v acak=%+v", d, acak)
	}
	if g := roomGame(d.room, false, 0); g == nil || g.mapID != 1 {
		t.Fatal("ruang match Delta tidak ber-map Delta")
	}
	// Lembah vs Delta berlawanan: tidak dicampur walau sudah lama.
	// Yang tertua dibentuk solo di mapnya, yang lain tetap antre.
	reset()
	l := mk("mm-lembah", 0, 20*time.Second)
	d2 := mk("mm-delta2", 1, 9*time.Second)
	if n := tryMatchLocked(now); n != 1 || !l.matched || l.mapID != 0 || d2.matched {
		t.Fatalf("lembah vs delta tidak boleh dicampur: n=%d l=%+v d2=%+v", n, l, d2)
	}
	// Delta yang tertinggal lalu solo sesudah 15 dtk di mapnya sendiri.
	d2.joined = now.Add(-16 * time.Second)
	if n := tryMatchLocked(now); n != 1 || !d2.matched || d2.mapID != 1 {
		t.Fatalf("delta solo n=%d d2=%+v", n, d2)
	}
	// Semua acak: terbentuk bersama, satu map yang sama (0 atau 1).
	reset()
	a1 := mk("mm-acak1", -1, 9*time.Second)
	a2 := mk("mm-acak2", -1, time.Second)
	if n := tryMatchLocked(now); n != 2 || a1.mapID != a2.mapID || (a1.mapID != 0 && a1.mapID != 1) {
		t.Fatalf("semua acak n=%d a1=%+v a2=%+v", n, a1, a2)
	}
	// Status membawa pilihan + map hasil.
	st := matchStatusOf(a1, now)
	if st["mapPref"] != -1 || st["map"] != a1.mapID {
		t.Fatalf("status match tanpa map: %+v", st)
	}
	reset()
}

// Bangunan tidak bisa ditembus, zona sembuh tepat di teras Balai,
// dan gerak pemain meluncur halus mencapai kecepatan penuh.
func TestBangunanPadatDanBalaiSembuh(t *testing.T) {
	for _, mapID := range []int{0, 1} {
		g := newGameRoom("", mapID)
		g.mu.Lock()
		// Titik tengah Balai/kastel/menara terdorong keluar tapak.
		for _, c := range g.buildingColliders() {
			x, y, _, _ := g.collideBuildingsSlide(c.x, c.y, 0, 0)
			dx, dy := (x-c.x)/c.rx, (y-c.y)/c.ry
			if dx*dx+dy*dy < 0.999 {
				g.mu.Unlock()
				t.Fatalf("map %d titik masih di dalam bangunan %+v -> %.0f,%.0f", mapID, c, x, y)
			}
		}
		// Teras depan Balai (di luar tapak) masuk zona sembuh; jauh di
		// samping bangunan di luar elips tidak.
		for _, tw := range g.towns() {
			if !g.inTown(tw[0], tw[1]+92) {
				g.mu.Unlock()
				t.Fatalf("map %d teras Balai tidak menyembuhkan", mapID)
			}
			if g.inTown(tw[0]+190, tw[1]+34) {
				g.mu.Unlock()
				t.Fatalf("map %d luar elips Balai ikut menyembuhkan", mapID)
			}
			// Pemain luka di teras Balai HP-nya naik saat tick.
			p := &Player{ID: "uji-balai", F: 0, X: tw[0], Y: tw[1] + 92, HP: 50, MaxHP: 120, Level: 1, lastSeen: time.Now()}
			applyClass(p)
			p.HP, p.MaxHP = 50, 120
			g.players[p.ID] = p
			g.mu.Unlock()
			g.tick(0.5)
			g.mu.Lock()
			if p.HP <= 50 {
				g.mu.Unlock()
				t.Fatalf("map %d HP tidak pulih di teras Balai: %.1f", mapID, p.HP)
			}
			delete(g.players, p.ID)
		}
		g.mu.Unlock()
	}
	// Gerak halus: kecepatan naik bertahap (tidak meloncat), mencapai
	// hampir penuh <1 dtk, berhenti meluncur pendek.
	g := newGameRoom("", 0)
	p := &Player{ID: "uji-gerak", F: 0, X: 1300, Y: 800, HP: 120, MaxHP: 120, Level: 1, dx: 1, lastSeen: time.Now()}
	applyClass(p)
	g.mu.Lock()
	g.players[p.ID] = p
	g.mu.Unlock()
	g.tick(1.0 / 30)
	if v := math.Hypot(p.vx, p.vy); v <= 0 || v > 120 {
		t.Fatalf("kecepatan awal meloncat: %.1f", v)
	}
	for i := 0; i < 30; i++ {
		g.tick(1.0 / 30)
	}
	if v := math.Hypot(p.vx, p.vy); v < 180 {
		t.Fatalf("kecepatan penuh tidak tercapai: %.1f", v)
	}
	p.dx = 0
	x0 := p.X
	for i := 0; i < 30; i++ {
		g.tick(1.0 / 30)
	}
	if p.X-x0 > 40 {
		t.Fatalf("berhenti meluncur terlalu jauh: %.1f", p.X-x0)
	}
}

// Bot tidak mandek di rumpun pohon dekat menara/Balai: steering
// multi-rintangan + anti-mandek sidestep + radius batang ramping.
func TestBotTidakMandekDiHutan(t *testing.T) {
	for _, mapID := range []int{0, 1} {
		g := newGameRoom("", mapID)
		g.resetRoundLocked()
		// Lintasan menembus rumpun pohon kedua map, dua arah.
		routes := [][4]float64{{560, 720, 950, 720}, {950, 720, 560, 720}, {700, 520, 700, 950}, {300, 470, 930, 392}}
		if mapID == 1 {
			routes = [][4]float64{{300, 700, 900, 700}, {900, 700, 300, 700}, {620, 950, 620, 392}, {360, 1240, 620, 392}}
		}
		for _, r := range routes {
			x, y, vx, vy := r[0], r[1], 0.0, 0.0
			var un unstickState
			dt := 1.0 / 30
			reached := false
			for i := 0; i < 30*25; i++ {
				d := dist(x, y, r[2], r[3])
				if d < 34 {
					reached = true
					break
				}
				dx, dy := g.steerAroundTrees(x, y, (r[2]-x)/d, (r[3]-y)/d)
				dx, dy = un.apply(x, y, dx, dy, dt)
				m := math.Hypot(dx, dy)
				blend := 1 - math.Exp(-11*dt)
				vx += (dx/m*192 - vx) * blend
				vy += (dy/m*192 - vy) * blend
				x, y = x+vx*dt, y+vy*dt
				x, y, vx, vy = g.collideWorldSlide(x, y, vx, vy, 22)
			}
			if !reached {
				t.Fatalf("map %d bot mandek %.0f,%.0f -> %.0f,%.0f berhenti di %.0f,%.0f", mapID, r[0], r[1], r[2], r[3], x, y)
			}
		}
	}
	// Anti-mandek: diam diperintah jalan 1,1 dtk -> sidestep menyamping.
	var un unstickState
	dx, dy := 1.0, 0.0
	for i := 0; i < 40; i++ {
		dx, dy = un.apply(500, 500, 1, 0, 1.0/30)
	}
	if math.Abs(dy) < 0.5 {
		t.Fatalf("anti-mandek tidak melangkah menyamping: %.2f,%.2f", dx, dy)
	}
	// Mini-bos belum muncul tidak dipukul bot/pemain.
	g := newGameRoom("", 0)
	g.resetRoundLocked()
	var boss *Monster
	for _, m := range g.monsters {
		if m.Kind == "bos" {
			boss = m
		}
	}
	if boss == nil || boss.active {
		t.Fatal("mini-bos harus ada dan nonaktif di awal")
	}
	p := &Player{ID: "uji-bos", F: 0, Class: 0, Level: 1, X: boss.X + 40, Y: boss.Y, HP: 100, MaxHP: 100}
	applyClass(p)
	g.players[p.ID] = p
	hp0 := boss.HP
	g.tryAttackLocked(p)
	if boss.HP != hp0 {
		t.Fatalf("mini-bos nonaktif ikut terpukul: %.0f -> %.0f", hp0, boss.HP)
	}
}

// Damage tetap bulat tiap karakter, DPS seimbang per peran, nama Medic,
// preview prajurit + leaderboard lokal + tombol MARKAS bawah HP ada.
func TestDamageTetapPreviewLeaderboardMedic(t *testing.T) {
	wantDmg := []float64{12, 13, 11, 12, 9}
	for i, st := range classStats {
		if st.Dmg != wantDmg[i] || st.Dmg != math.Trunc(st.Dmg) {
			t.Fatalf("damage karakter %d tidak tetap bulat: %v", i, st.Dmg)
		}
		dps := st.Dmg / st.AtkCD
		if dps < 17 || dps > 30 {
			t.Fatalf("DPS karakter %d di luar pita seimbang: %.1f", i, dps)
		}
	}
	if classStats[0].Dmg/classStats[0].AtkCD <= classStats[4].Dmg/classStats[4].AtkCD {
		t.Fatal("Pendekar melee harus DPS di atas Medic")
	}
	html := string(indexHTML)
	for _, want := range []string{"Medic", "rolePreview", "Kekuatan", "Agility", "Defense", "Leaderboard Dua Markas (perangkat ini)", "Best rank", "Total main", "bottom:calc(170px"} {
		if !strings.Contains(html, want) {
			t.Fatalf("client tanpa %q", want)
		}
	}
	if strings.Contains(html, "Tabib") || strings.Contains(string(basecampHTML), "Tabib") {
		t.Fatal("nama Tabib masih ada, harus Medic")
	}
}

// Leaderboard banyak segmen jujur lokal: rank tertinggi, jam bermain,
// total main, best rank, nomor 1 tiap game; publik nonaktif menunggu HTTPS.
func TestLeaderboardSegmenJujurLokal(t *testing.T) {
	for _, want := range []string{
		"Rank tertinggi", "Jam bermain", "Total main", "Best rank",
		"No. 1 tiap game", "lbGame", "🎮 '+game+'", "playSeconds", "games['dua-markas']",
		"Leaderboard publik antar pemain belum aktif, menunggu akun publik diaktifkan",
		"tanpa nama karangan",
	} {
		if !strings.Contains(string(indexHTML), want) {
			t.Fatalf("panel leaderboard game tanpa %q", want)
		}
	}
	// Leaderboard memakai username unik Dua Markas, bukan "Kamu", dan
	// username itu khusus game ini, bukan identitas platform.
	for _, want := range []string{
		"Username unik Dua Markas", "claimUsername", "/username/claim",
		"/username/guest", "dm-identity", "ico('iMedal')",
		"Khusus game ini saja; akun publik permanen belum diaktifkan",
	} {
		if !strings.Contains(string(indexHTML), want) {
			t.Fatalf("username unik game tanpa %q", want)
		}
	}
	if strings.Contains(string(indexHTML), "🥇 1. Kamu") || strings.Contains(string(basecampHTML), "🥇 1. Kamu") {
		t.Fatal("leaderboard masih memakai Kamu, harus username")
	}
	for _, want := range []string{
		`id="leaderboard"`, "Rank tertinggi", "Jam bermain", "Total main",
		"Best rank", "No. 1 tiap game", "lb-game", "dm-stats",
		"leaderboard publik antar pemain belum aktif, menunggu akun publik diaktifkan",
		"belum ada nomor 1", "Username unik hanya untuk Dua Markas saja, bukan identitas platform",
	} {
		if !strings.Contains(string(basecampHTML), want) {
			t.Fatalf("leaderboard etalase tanpa %q", want)
		}
	}
}

func TestPreviewMapLobby(t *testing.T) {
	for _, want := range []string{
		`id="mapPreview"`, `id="mapPreviewImg"`, `id="matchMapPreview"`, `id="matchPreviewImgs"`,
		"/preview-lembah.jpg", "/preview-delta.jpg", "MAP_PREVIEW", "selRoomMap",
		"Preview map Lembah Dua Gerbang", "Preview map Delta Muara Kembar",
	} {
		if !strings.Contains(string(indexHTML), want) {
			t.Fatalf("lobby tanpa preview map %q", want)
		}
	}
	for name, data := range map[string][]byte{"lembah": previewLembahJPG, "delta": previewDeltaJPG} {
		if len(data) < 10000 || len(data) > 120000 || !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
			t.Fatalf("preview %s bukan JPEG ringan, ukuran %d", name, len(data))
		}
	}
}

// Audit: zona aman desa berlaku untuk skill juga — skill yang dipakai dari
// teras Balai tidak mengenai sasaran di luar elips, dan tetap normal di luar.
func TestAuditSkillDariZonaAmanTidakKeluarDesa(t *testing.T) {
	g := newGame()
	thrower := &Player{ID: "tz", F: 0, Class: 3, X: 930, Y: 392, Dir: 0, Level: 1, XPNext: 60}
	applyClass(thrower)
	thrower.HP = thrower.MaxHP
	g.players[thrower.ID] = thrower
	enemy := &Player{ID: "ez", F: 1, Class: 0, X: 930, Y: 470, Level: 1, XPNext: 60}
	applyClass(enemy)
	enemy.HP = enemy.MaxHP
	g.players[enemy.ID] = enemy
	if !g.inTown(thrower.X, thrower.Y) || g.inTown(enemy.X, enemy.Y) {
		t.Fatal("posisi uji zona aman salah")
	}
	g.mu.Lock()
	g.useSkillLocked(thrower, 1)
	g.mu.Unlock()
	if enemy.HP != enemy.MaxHP || enemy.slowT != 0 || thrower.CD[0] != 0 {
		t.Fatalf("skill dari zona aman keluar desa: hp %.0f/%.0f slow %.1f cd %.1f", enemy.HP, enemy.MaxHP, enemy.slowT, thrower.CD[0])
	}
	thrower.X, thrower.Y = 1300, 900
	enemy.X, enemy.Y = 1400, 900
	if g.inTown(thrower.X, thrower.Y) || g.inTown(enemy.X, enemy.Y) {
		t.Fatal("posisi uji luar desa masih di dalam elips")
	}
	g.mu.Lock()
	g.useSkillLocked(thrower, 1)
	g.mu.Unlock()
	if enemy.HP >= enemy.MaxHP || enemy.slowT <= 0 || thrower.CD[0] <= 0 {
		t.Fatalf("skill di luar desa tidak jalan: hp %.0f/%.0f slow %.1f cd %.1f", enemy.HP, enemy.MaxHP, enemy.slowT, thrower.CD[0])
	}
}

// Audit: guest yang main di ruang teman/solo juga bisa meng-upgrade akun,
// bukan hanya guest di ruang publik.
func TestAuditUpgradeGuestDariRuangTeman(t *testing.T) {
	_, _, h := testSocial(t)
	g := roomGame("GSOS1", true, 0)
	if g == nil {
		t.Fatal("ruang uji gagal dibuat")
	}
	defer func() {
		g.stopBroadcast()
		roomsMu.Lock()
		delete(rooms, "GSOS1")
		roomsMu.Unlock()
	}()
	g.mu.Lock()
	guest := &Player{ID: "p77", Name: "PejuangRuang", F: 1, Class: 0, Level: 1, XPNext: 60, token: "token-guest-ruang", lastSeen: time.Now()}
	applyClass(guest)
	guest.HP = guest.MaxHP
	g.players[guest.ID] = guest
	g.mu.Unlock()
	w, j := socReq(t, h, "POST", "/social/register", `{"username":"pejuangruang","displayName":"PejuangRuang","password":"sandi-panjang-9","guestId":"p77","guestToken":"token-guest-ruang"}`, nil)
	if w.Code != http.StatusOK || j["account"] == nil {
		t.Fatalf("upgrade guest ruang teman gagal: %d %v", w.Code, j)
	}
	g.mu.Lock()
	linked := guest.accountID
	g.mu.Unlock()
	if linked == "" {
		t.Fatal("guest ruang teman tidak terikat akun")
	}
	w, _ = socReq(t, h, "POST", "/social/register", `{"username":"lainlagi","password":"sandi-panjang-8","guestId":"p77","guestToken":"salah"}`, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("token guest salah harus 403, dapat %d", w.Code)
	}
}

// Audit: pembaruan peta pulau (fix canvas hitam), kotak saran ringkas, dan
// perbaikan klien ikut terjaga di repo ini; aset atlas ikut terbawa.
func TestAuditPetaPulauDanPerbaikanKlien(t *testing.T) {
	html := string(indexHTML)
	for _, want := range []string{"cliffFace", "const ISLE=", "try{paintBg();}catch(e){}", "nearBuild", "toast((j.ok", "evs==='Jembatan Rusak'"} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html tanpa %q", want)
		}
	}
	if strings.Contains(html, "if(k==='q')tutDone('serang');") {
		t.Fatal("tombol Q masih menandai langkah tutorial serang")
	}
	if !strings.Contains(string(basecampHTML), "saran-compact") || !strings.Contains(string(detailHTML), "Map pulau bertingkat gaya Tiny Swords") {
		t.Fatal("pembaruan peta pulau/kotak saran belum ikut di repo")
	}
	if len(atlasPNG) < 50000 {
		t.Fatalf("atlas.png terlalu kecil/placeholder: %d byte", len(atlasPNG))
	}
}

// segCross: titik persilangan dua segmen (termasuk ujung), false bila sejajar.
func segCross(a, b, c, d pt) (float64, float64, bool) {
	rx, ry := b[0]-a[0], b[1]-a[1]
	sx, sy := d[0]-c[0], d[1]-c[1]
	den := rx*sy - ry*sx
	if math.Abs(den) < 1e-9 {
		return 0, 0, false
	}
	t := ((c[0]-a[0])*sy - (c[1]-a[1])*sx) / den
	u := ((c[0]-a[0])*ry - (c[1]-a[1])*rx) / den
	if t < -1e-9 || t > 1+1e-9 || u < -1e-9 || u > 1+1e-9 {
		return 0, 0, false
	}
	return a[0] + t*rx, a[1] + t*ry, true
}

// Audit peta: kedua map sinkron — semua penyeberangan simetri putar dan
// setiap persilangan jalan x sungai punya penyeberangan (onBridge), sehingga
// pemain/bot tidak melambat di sungai di tengah jalan.
func TestAuditPetaJalanSungaiSinkron(t *testing.T) {
	for mapID := 0; mapID < 2; mapID++ {
		g := newGameRoom("UJI", mapID)
		br := g.bridges()
		for _, p := range br {
			mirror := false
			for _, q := range br {
				if math.Abs(p[0]+q[0]-worldW) < 0.5 && math.Abs(p[1]+q[1]-worldH) < 0.5 {
					mirror = true
				}
			}
			if !mirror {
				t.Fatalf("map %d penyeberangan %.0f,%.0f tanpa pasangan simetri putar", mapID, p[0], p[1])
			}
		}
		for ri, road := range mapRoads[mapID] {
			for _, river := range mapRivers[mapID] {
				for i := 0; i+1 < len(road); i++ {
					for j := 0; j+1 < len(river); j++ {
						x, y, ok := segCross(road[i], road[i+1], river[j], river[j+1])
						if ok && !g.onBridge(x, y) {
							t.Fatalf("map %d jalan %d memotong sungai di %.0f,%.0f tanpa penyeberangan", mapID, ri, x, y)
						}
					}
				}
			}
		}
	}
	// Delta: 3 penyeberangan lama + 2 pasang arungan tambahan.
	if n := len(mapCrossings[1]); n != 7 {
		t.Fatalf("Delta penyeberangan=%d mau 7", n)
	}
	// Klien sinkron: jalan lebar (server 52 px), arungan tambahan, pagar ikut arah markas.
	html := string(indexHTML)
	for _, want := range []string{"strokeLine(r,108", "strokeLine(r,100", "drawFord", "i===1||i>=3", "Math.atan2(800-bp[1],1300-bp[0])"} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html tanpa sinkronisasi peta %q", want)
		}
	}
	if strings.Contains(html, "strokeLine(r,30,'rgba(122,84,44,.32)')") || strings.Contains(html, "strokeLine(r,13,'rgba(222,192,132,.8)')") {
		t.Fatal("jalan lama yang sempit masih digambar")
	}
}
