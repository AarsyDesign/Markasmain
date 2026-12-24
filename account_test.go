package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testSocial(t *testing.T) (*socialStore, *Game, http.Handler) {
	t.Helper()
	s := &socialStore{enabled: true, path: filepath.Join(t.TempDir(), "data", "social.json"), season: "Musim Uji", data: emptySocialData(), hits: map[string][]time.Time{}}
	g := newGame()
	g.social = s
	mux := http.NewServeMux()
	registerSocialRoutes(mux, s, g)
	return s, g, mux
}

func socReq(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("X-DM-Client", "1")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var j map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &j)
	return w, j
}

func sessionCookie(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == socialCookieName {
			if !c.HttpOnly {
				t.Fatal("cookie sesi harus HttpOnly")
			}
			return c
		}
	}
	t.Fatal("cookie sesi tidak ada")
	return nil
}

func TestSocialNonaktifSecaraBawaan(t *testing.T) {
	t.Setenv("DM_SOCIAL_ENABLED", "")
	s, err := newSocialStoreFromEnv()
	if err != nil || s.enabled {
		t.Fatalf("bawaan harus nonaktif: %+v %v", s, err)
	}
	mux := http.NewServeMux()
	registerSocialRoutes(mux, s, newGame())
	w, j := socReq(t, mux, "GET", "/social/status", "", nil)
	if w.Code != 200 || j["enabled"] != false {
		t.Fatalf("status nonaktif salah: %d %v", w.Code, j)
	}
	w, _ = socReq(t, mux, "POST", "/social/register", `{"username":"abc","password":"0123456789"}`, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("register saat nonaktif harus 404, dapat %d", w.Code)
	}
	if got := s.creditMatch("m1", 0, 480, []matchParticipant{{AccountID: "a1", JoinedElapsed: 0}}); got != 0 {
		t.Fatalf("kredit saat nonaktif harus 0, dapat %d", got)
	}
}

func TestAkunGuildRankAlurPenuh(t *testing.T) {
	s, g, h := testSocial(t)
	// Guest aktif untuk upgrade.
	g.mu.Lock()
	guest := &Player{ID: "p99", Name: "Pejuang", F: 0, Class: 0, Level: 1, XPNext: 80, token: "token-guest-uji", lastSeen: time.Now()}
	applyClass(guest)
	guest.HP = guest.MaxHP
	g.players[guest.ID] = guest
	g.mu.Unlock()

	// Upgrade dengan token guest salah ditolak.
	w, _ := socReq(t, h, "POST", "/social/register", `{"username":"pejuang","displayName":"Pejuang","password":"sandi-panjang-1","guestId":"p99","guestToken":"salah"}`, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("upgrade token salah harus 403, dapat %d", w.Code)
	}
	w, j := socReq(t, h, "POST", "/social/register", `{"username":"pejuang","displayName":"Pejuang","password":"sandi-panjang-1","guestId":"p99","guestToken":"token-guest-uji"}`, nil)
	if w.Code != 200 || j["account"] == nil {
		t.Fatalf("register gagal: %d %v", w.Code, j)
	}
	cookie1 := sessionCookie(t, w)
	g.mu.Lock()
	linked := guest.accountID
	g.mu.Unlock()
	if linked == "" {
		t.Fatal("guest tidak terikat akun sesudah upgrade")
	}
	// Kata sandi tidak tersimpan polos; token sesi mentah tidak di berkas.
	raw, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sandi-panjang-1") || strings.Contains(string(raw), cookie1.Value) {
		t.Fatal("rahasia polos bocor ke berkas data")
	}
	if info, _ := os.Stat(s.path); info.Mode().Perm() != 0o600 {
		t.Fatalf("izin berkas data harus 0600, dapat %v", info.Mode().Perm())
	}
	// Username dobel + login salah + login benar.
	w, _ = socReq(t, h, "POST", "/social/register", `{"username":"PEJUANG","password":"sandi-panjang-2"}`, nil)
	if w.Code != http.StatusConflict {
		t.Fatalf("username dobel harus 409, dapat %d", w.Code)
	}
	w, _ = socReq(t, h, "POST", "/social/login", `{"username":"pejuang","password":"sandi-salah-123"}`, nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("login salah harus 401, dapat %d", w.Code)
	}
	w, _ = socReq(t, h, "POST", "/social/login", `{"username":"pejuang","password":"sandi-panjang-1"}`, nil)
	if w.Code != 200 {
		t.Fatalf("login benar gagal %d", w.Code)
	}
	cookie1 = sessionCookie(t, w)

	// Akun kedua + guild: buat, gabung, peran, hak perwira.
	w, _ = socReq(t, h, "POST", "/social/register", `{"username":"kawan","displayName":"Kawan","password":"sandi-panjang-3"}`, nil)
	cookie2 := sessionCookie(t, w)
	w, j = socReq(t, h, "POST", "/social/guild/create", `{"name":"Penjaga Markas","tag":"jaga"}`, cookie1)
	if w.Code != 200 || j["guild"] == nil {
		t.Fatalf("buat guild gagal: %d %v", w.Code, j)
	}
	w, j = socReq(t, h, "POST", "/social/guild/join", `{"tag":"JAGA"}`, cookie2)
	if w.Code != 200 || j["guild"] == nil {
		t.Fatalf("gabung guild gagal: %d %v", w.Code, j)
	}
	s.mu.Lock()
	var id1, id2 string
	for id, a := range s.data.Accounts {
		if a.Username == "pejuang" {
			id1 = id
		}
		if a.Username == "kawan" {
			id2 = id
		}
	}
	s.mu.Unlock()
	// Anggota biasa tidak bisa mengeluarkan pemimpin.
	w, _ = socReq(t, h, "POST", "/social/guild/member", `{"accountId":"`+id1+`","action":"kick"}`, cookie2)
	if w.Code != http.StatusForbidden {
		t.Fatalf("anggota kick pemimpin harus 403, dapat %d", w.Code)
	}
	// Pemimpin jadikan perwira, lalu serahkan kepemimpinan.
	w, _ = socReq(t, h, "POST", "/social/guild/member", `{"accountId":"`+id2+`","action":"promote"}`, cookie1)
	if w.Code != 200 {
		t.Fatalf("promote gagal %d", w.Code)
	}
	w, j = socReq(t, h, "POST", "/social/guild/member", `{"accountId":"`+id2+`","action":"transfer"}`, cookie1)
	if w.Code != 200 {
		t.Fatalf("transfer gagal %d %v", w.Code, j)
	}
	if got := s.guildTagOf(id1); got != "JAGA" {
		t.Fatalf("tag guild salah %q", got)
	}

	// Rank: menang +25 sekali saja, syarat ikut 60 detik & masuk < menit 7.
	parts := []matchParticipant{{AccountID: id1, Faction: 0, JoinedElapsed: 0}, {AccountID: id2, Faction: 1, JoinedElapsed: 430}}
	if got := s.creditMatch("uji-1", 0, 480, parts); got != 1 {
		t.Fatalf("kredit harus 1 (yang masuk telat tidak dapat), dapat %d", got)
	}
	if got := s.creditMatch("uji-1", 0, 480, parts); got != 0 {
		t.Fatalf("kredit dobel harus 0, dapat %d", got)
	}
	s.mu.Lock()
	pts := s.data.Accounts[id1].Points
	s.mu.Unlock()
	if pts != 25 {
		t.Fatalf("poin menang harus 25, dapat %d", pts)
	}
	// Kalah mengurangi tapi tidak di bawah 0.
	s.creditMatch("uji-2", 1, 480, []matchParticipant{{AccountID: id1, Faction: 0, JoinedElapsed: 0}})
	s.creditMatch("uji-3", 1, 480, []matchParticipant{{AccountID: id1, Faction: 0, JoinedElapsed: 0}})
	s.creditMatch("uji-4", 1, 480, []matchParticipant{{AccountID: id1, Faction: 0, JoinedElapsed: 0}})
	s.mu.Lock()
	pts = s.data.Accounts[id1].Points
	s.mu.Unlock()
	if pts != 0 {
		t.Fatalf("poin lantai harus 0, dapat %d", pts)
	}

	// Persistensi: muat ulang dari berkas, sesi + guild tetap ada.
	t.Setenv("DM_SOCIAL_ENABLED", "1")
	t.Setenv("DM_DATA_FILE", s.path)
	s2, err := newSocialStoreFromEnv()
	if err != nil || !s2.enabled || len(s2.data.Accounts) != 2 || len(s2.data.Guilds) != 1 {
		t.Fatalf("muat ulang gagal: %+v %v", s2, err)
	}
	r := httptest.NewRequest("GET", "/social/me", nil)
	r.AddCookie(cookie1)
	if a := s2.accountFromRequest(r); a == nil || a.Username != "pejuang" {
		t.Fatalf("sesi tidak bertahan sesudah muat ulang: %+v", a)
	}
	// Logout mencabut sesi.
	w, _ = socReq(t, h, "POST", "/social/logout", `{}`, cookie1)
	if w.Code != 200 {
		t.Fatalf("logout gagal %d", w.Code)
	}
	r = httptest.NewRequest("GET", "/social/me", nil)
	r.AddCookie(cookie1)
	if a := s.accountFromRequest(r); a != nil {
		t.Fatal("sesi harus tercabut sesudah logout")
	}
}
