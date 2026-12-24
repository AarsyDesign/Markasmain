package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestBasecampEtalaseJujur(t *testing.T) {
	html := string(basecampHTML)
	for _, want := range []string{
		"Markas Main",
		"Dua Markas",
		`href="/main"`,
		"Game Berikutnya",
		"Belum ada",
		"Rank &amp; guild: sudah disiapkan, belum diaktifkan.",
		"Main sebagai Guest",
		"Username unik hanya untuk Dua Markas saja",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("etalase basecamp tidak memuat %q", want)
		}
	}
	for _, forbidden := range []string{"rating 4", "pemain online", "kali diunduh"} {
		if strings.Contains(strings.ToLower(html), forbidden) {
			t.Fatalf("etalase basecamp memuat klaim palsu %q", forbidden)
		}
	}
}

func TestCoverBasecampJPEG(t *testing.T) {
	for name, data := range map[string][]byte{
		"dua-markas":  coverDuaMarkasJPG,
		"delta-muara": coverDeltaMuaraJPG,
		"mini-bos":    coverMiniBosJPG,
	} {
		if len(data) < 10000 || !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
			t.Fatalf("cover %s bukan JPEG valid, ukuran %d", name, len(data))
		}
	}
}

func TestHalamanDetailSubmitTerpisah(t *testing.T) {
	landing := string(basecampHTML)
	for _, want := range []string{`href="/game/dua-markas"`, `href="/submit"`, "Submit Game", "btn-submit", "nav-submit", "builder-band", "rank-strip", "Submit Game Developer"} {
		if !strings.Contains(landing, want) {
			t.Fatalf("landing tanpa tombol/tautan %q", want)
		}
	}
	if strings.Contains(landing, `id="submitForm"`) || strings.Contains(landing, `id="detail-dua-markas"`) {
		t.Fatal("landing masih memuat form submit/detail, harus halaman tersendiri")
	}
	if !strings.Contains(string(detailHTML), "Lembah Dua Gerbang") || !strings.Contains(string(detailHTML), "Medic") {
		t.Fatal("halaman detail Dua Markas tidak lengkap")
	}
	// Detail Dua Markas: preview lengkap, fakta, changelog.
	for _, want := range []string{`id="preview"`, `id="detail-fakta"`, `id="changelog"`, "Changelog", "preview-viewer", "preview-thumbs", "/preview-lembah.jpg", "/preview-delta.jpg", "fact-grid", "Solo • Matchmaking • Custom", "24 Des 2026", "23 Des 2026", "jumpnav"} {
		if !strings.Contains(string(detailHTML), want) {
			t.Fatalf("detail Dua Markas tanpa %q", want)
		}
	}
	if !strings.Contains(string(submitPageHTML), `id="submitForm"`) {
		t.Fatal("halaman submit khusus tanpa form")
	}
	// Leaderboard bentuk tabel premium compact di landing dan panel game,
	// ikon trofi/medali GTORAVERSE (itch.io, kredit wajib).
	for _, want := range []string{"lb-table", "lb-ico", "/lb-icons.png", "GTORAVERSE", "<th>", "lb-game", "🎮 '+game+'", "Segmen • Game"} {
		if !strings.Contains(landing, want) {
			t.Fatalf("leaderboard tabel landing tanpa %q", want)
		}
	}
	for _, want := range []string{"lbTable", "lbIco", "/lb-icons.png", "GTORAVERSE", "lbGame", "Segmen • Game"} {
		if !strings.Contains(string(indexHTML), want) {
			t.Fatalf("leaderboard tabel panel game tanpa %q", want)
		}
	}
	if len(lbIconsPNG) == 0 {
		t.Fatal("lb-icons.png kosong")
	}
}

func TestModeMainDanPillOnline(t *testing.T) {
	game := string(indexHTML)
	for _, want := range []string{"Main Solo", "Matchmaking", "Custom", "MAIN SOLO", "MASUK CUSTOM", "panelSolo", "panelMatch", "panelCustom", "joinGame(code,'solo')", "joinGame(room,'match')", "backLanding", `href="/" aria-label="Kembali ke landing page Markas Main"`, "← Kembali ke Markas Main"} {
		if !strings.Contains(game, want) {
			t.Fatalf("lobby tanpa mode %q", want)
		}
	}
	for name, html := range map[string]string{
		"landing": string(basecampHTML), "detail": string(detailHTML), "detail-builder": string(builderDetailHTML),
	} {
		if !strings.Contains(html, "online-pill") && !strings.Contains(html, "chip online") {
			t.Fatalf("%s tanpa pill online", name)
		}
	}
	if strings.Contains(string(basecampHTML), "online-badge") || strings.Contains(string(builderDetailHTML), "gOnlineBig") {
		t.Fatal("online dobel/tag lama masih ada")
	}
}
