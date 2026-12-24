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

func testSubmitStore(t *testing.T) *submitStore {
	t.Helper()
	return &submitStore{
		enabled: true, allowHTTP: true,
		adminToken:  "token-kurasi-uji-yang-panjang-sekali",
		path:        filepath.Join(t.TempDir(), "submissions.json"),
		items:       map[string]*gameSubmission{},
		submitLimit: newIPLimiter(50, time.Hour),
		adminLimit:  newIPLimiter(50, time.Minute),
	}
}

func submitMux(s *submitStore) *http.ServeMux {
	mux := http.NewServeMux()
	registerSubmitRoutes(mux, s)
	return mux
}

func doJSON(t *testing.T, mux http.Handler, method, path, body string, headers map[string]string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "203.0.113.9:1234"
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s bukan JSON: %s", method, path, rec.Body.String())
	}
	return rec.Code, out
}

const validSubmit = `{"title":"Rakit Sungai","builder":"Studio Kecil","email":"builder@example.com",` +
	`"playUrl":"https://example.com/main","coverUrl":"https://example.com/cover.jpg",` +
	`"genre":"Arcade","description":"Balapan rakit menyusuri sungai, hindari batu dan kumpulkan koin.",` +
	`"platform":"keduanya","embedAllowed":true,"version":"1.0"}`

func TestSubmitPendingLaluKurasiSetujui(t *testing.T) {
	s := testSubmitStore(t)
	mux := submitMux(s)
	code, out := doJSON(t, mux, "POST", "/api/submit", validSubmit, map[string]string{"X-DM-Client": "1"})
	if code != 201 || out["status"] != "pending" || out["token"] == "" {
		t.Fatalf("submit gagal: %d %+v", code, out)
	}
	id := out["id"].(string)
	// Belum tampil publik sebelum disetujui.
	code, out = doJSON(t, mux, "GET", "/api/games", "", nil)
	if code != 200 || len(out["games"].([]any)) != 0 {
		t.Fatalf("pending bocor ke publik: %d %+v", code, out)
	}
	// Kurasi tanpa token ditolak.
	code, _ = doJSON(t, mux, "GET", "/api/admin/submissions", "", nil)
	if code != 401 {
		t.Fatalf("kurasi tanpa token harus 401, dapat %d", code)
	}
	admin := map[string]string{"X-DM-Admin": s.adminToken, "X-DM-Client": "1"}
	code, out = doJSON(t, mux, "POST", "/api/admin/submissions/action",
		`{"id":"`+id+`","action":"approve","note":"Layak tampil."}`, admin)
	if code != 200 {
		t.Fatalf("approve gagal: %d %+v", code, out)
	}
	code, out = doJSON(t, mux, "GET", "/api/games", "", nil)
	games := out["games"].([]any)
	if code != 200 || len(games) != 1 || games[0].(map[string]any)["title"] != "Rakit Sungai" {
		t.Fatalf("game disetujui tidak tampil: %d %+v", code, out)
	}
	if _, leaked := games[0].(map[string]any)["email"]; leaked {
		t.Fatal("email builder bocor ke publik")
	}
}

func TestSubmitNonaktifTanpaHTTPS(t *testing.T) {
	s := testSubmitStore(t)
	s.allowHTTP = false
	mux := submitMux(s)
	code, out := doJSON(t, mux, "GET", "/api/submit/status", "", nil)
	if code != 200 || out["enabled"] != false {
		t.Fatalf("status HTTP harus nonaktif: %d %+v", code, out)
	}
	code, _ = doJSON(t, mux, "POST", "/api/submit", validSubmit, map[string]string{"X-DM-Client": "1"})
	if code != 503 {
		t.Fatalf("submit HTTP harus 503, dapat %d", code)
	}
	// Header HTTPS palsu dari internet langsung harus ditolak.
	code, out = doJSON(t, mux, "GET", "/api/submit/status", "", map[string]string{"X-Forwarded-Proto": "https"})
	if code != 200 || out["enabled"] != false {
		t.Fatalf("header HTTPS palsu dari publik harus nonaktif: %d %+v", code, out)
	}
	// Di belakang tunnel HTTPS (remote privat) boleh.
	req := httptest.NewRequest("GET", "/api/submit/status", nil)
	req.RemoteAddr = "172.17.0.1:1234"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("CF-Connecting-IP", "203.0.113.77")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var out2 map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out2); err != nil || out2["enabled"] != true {
		t.Fatalf("status HTTPS tunnel harus aktif: %d %+v", rec.Code, out2)
	}
	if got := clientIP(req); got != "203.0.113.77" {
		t.Fatalf("clientIP tunnel harus CF-Connecting-IP, dapat %s", got)
	}
}

func TestSubmitValidasiDanDuplikat(t *testing.T) {
	s := testSubmitStore(t)
	mux := submitMux(s)
	bad := strings.Replace(validSubmit, "https://example.com/main", "http://127.0.0.1/main", 1)
	code, _ := doJSON(t, mux, "POST", "/api/submit", bad, map[string]string{"X-DM-Client": "1"})
	if code != 400 {
		t.Fatalf("link lokal/http harus 400, dapat %d", code)
	}
	noEmbed := strings.Replace(validSubmit, `"embedAllowed":true`, `"embedAllowed":false`, 1)
	code, _ = doJSON(t, mux, "POST", "/api/submit", noEmbed, map[string]string{"X-DM-Client": "1"})
	if code != 400 {
		t.Fatalf("tanpa izin bingkai harus 400, dapat %d", code)
	}
	code, _ = doJSON(t, mux, "POST", "/api/submit", validSubmit, map[string]string{"X-DM-Client": "1"})
	if code != 201 {
		t.Fatalf("submit sah harus 201, dapat %d", code)
	}
	code, _ = doJSON(t, mux, "POST", "/api/submit", validSubmit, map[string]string{"X-DM-Client": "1"})
	if code != 409 {
		t.Fatalf("duplikat link harus 409, dapat %d", code)
	}
}

func TestKurasiEditTolakDanUpdateBuilder(t *testing.T) {
	s := testSubmitStore(t)
	mux := submitMux(s)
	_, out := doJSON(t, mux, "POST", "/api/submit", validSubmit, map[string]string{"X-DM-Client": "1"})
	id, token := out["id"].(string), out["token"].(string)
	admin := map[string]string{"X-DM-Admin": s.adminToken, "X-DM-Client": "1"}
	edit := `{"id":"` + id + `","action":"edit","fields":{` +
		`"title":"Rakit Sungai DX","builder":"Studio Kecil","email":"builder@example.com",` +
		`"playUrl":"https://example.com/main","coverUrl":"https://example.com/cover.jpg",` +
		`"genre":"Balapan","description":"Balapan rakit menyusuri sungai, hindari batu dan kumpulkan koin.",` +
		`"platform":"hp","embedAllowed":true,"version":"1.1"}}`
	code, out := doJSON(t, mux, "POST", "/api/admin/submissions/action", edit, admin)
	if code != 200 || out["item"].(map[string]any)["title"] != "Rakit Sungai DX" {
		t.Fatalf("edit kurasi gagal: %d %+v", code, out)
	}
	code, _ = doJSON(t, mux, "POST", "/api/admin/submissions/action",
		`{"id":"`+id+`","action":"approve"}`, admin)
	if code != 200 {
		t.Fatalf("approve gagal %d", code)
	}
	// Update versi builder mengembalikan ke pending.
	code, out = doJSON(t, mux, "POST", "/api/submit/update",
		`{"id":"`+id+`","token":"`+token+`","version":"2.0","changelog":"Map baru"}`, nil)
	if code != 200 || out["status"] != "pending" {
		t.Fatalf("update builder gagal: %d %+v", code, out)
	}
	_, out = doJSON(t, mux, "GET", "/api/games", "", nil)
	if len(out["games"].([]any)) != 0 {
		t.Fatal("versi baru tampil otomatis tanpa kurasi ulang")
	}
	code, _ = doJSON(t, mux, "POST", "/api/admin/submissions/action",
		`{"id":"`+id+`","action":"reject","note":"Bingkai ditolak situs."}`, admin)
	if code != 200 {
		t.Fatalf("reject gagal %d", code)
	}
	code, out = doJSON(t, mux, "POST", "/api/submit/check",
		`{"id":"`+id+`","token":"`+token+`"}`, nil)
	if code != 200 || out["status"] != "rejected" || out["curatorNote"] != "Bingkai ditolak situs." {
		t.Fatalf("cek status builder salah: %d %+v", code, out)
	}
}

func TestLoginKurasiIngatPerangkat(t *testing.T) {
	s := testSubmitStore(t)
	mux := submitMux(s)
	// Token salah: 401, tanpa cookie sesi.
	req := httptest.NewRequest("POST", "/api/admin/login", strings.NewReader(`{"token":"salah"}`))
	req.RemoteAddr = "203.0.113.9:1234"
	req.Header.Set("X-DM-Client", "1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 401 || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("login salah harus 401 tanpa cookie, dapat %d", rec.Code)
	}
	// Token benar sekali: cookie HttpOnly 90 hari, bukan tokennya.
	req = httptest.NewRequest("POST", "/api/admin/login", strings.NewReader(`{"token":"`+s.adminToken+`"}`))
	req.RemoteAddr = "203.0.113.9:1234"
	req.Header.Set("X-DM-Client", "1")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("login benar harus 200, dapat %d %s", rec.Code, rec.Body.String())
	}
	var sesi *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == adminSessionCookie {
			sesi = c
		}
	}
	if sesi == nil || !sesi.HttpOnly || sesi.MaxAge < 89*24*3600 {
		t.Fatalf("cookie sesi tidak ada/tidak HttpOnly/terlalu pendek: %+v", sesi)
	}
	if strings.Contains(sesi.Value, s.adminToken) {
		t.Fatal("cookie sesi mengandung token server")
	}
	// Kunjungan berikutnya: cookie saja cukup, tanpa token.
	req = httptest.NewRequest("GET", "/api/admin/submissions", nil)
	req.RemoteAddr = "203.0.113.9:1234"
	req.AddCookie(sesi)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("kurasi dengan cookie sesi harus 200, dapat %d", rec.Code)
	}
	// Cookie palsu ditolak.
	palsu := *sesi
	palsu.Value = sesi.Value[:len(sesi.Value)-1] + "0"
	if palsu.Value == sesi.Value {
		palsu.Value = sesi.Value[:len(sesi.Value)-1] + "1"
	}
	req = httptest.NewRequest("GET", "/api/admin/submissions", nil)
	req.RemoteAddr = "203.0.113.9:1234"
	req.AddCookie(&palsu)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("cookie palsu harus 401, dapat %d", rec.Code)
	}
	// Logout menghapus cookie.
	req = httptest.NewRequest("POST", "/api/admin/logout", strings.NewReader(`{}`))
	req.RemoteAddr = "203.0.113.9:1234"
	req.Header.Set("X-DM-Client", "1")
	req.AddCookie(sesi)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	terhapus := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == adminSessionCookie && c.MaxAge < 0 {
			terhapus = true
		}
	}
	if rec.Code != 200 || !terhapus {
		t.Fatalf("logout harus 200 dan menghapus cookie, dapat %d", rec.Code)
	}
	// Panel tidak lagi menyimpan token di browser.
	if strings.Contains(string(submitHTML), "sessionStorage") || strings.Contains(string(submitHTML), "localStorage") {
		t.Fatal("panel kurasi masih menyimpan token di browser")
	}
	if !strings.Contains(string(submitHTML), "Ingat Perangkat Ini") {
		t.Fatal("panel kurasi tanpa login ingat perangkat")
	}
}

func TestPanelSubmitDanKurasiAdaDiHTML(t *testing.T) {
	for _, want := range []string{"Submit game kamu", "Link main HTTPS", "Link screenshot",
		"Kurasi manual", "Main di dalam", "sfEmbed"} {
		if !strings.Contains(string(submitPageHTML), want) {
			t.Fatalf("halaman submit tidak memuat %q", want)
		}
	}
	for _, want := range []string{"data-lang=\"en\"", "From Indonesia, for players everywhere",
		"Submit your game", "mm-lang"} {
		if !strings.Contains(string(basecampHTML), want) {
			t.Fatalf("landing dwibahasa tidak memuat %q", want)
		}
	}
	if !strings.Contains(string(basecampHTML), `rel="canonical" href="https://markasmain.web.id/"`) {
		t.Fatal("landing tanpa canonical domain markasmain.web.id")
	}
	for _, want := range []string{"Panel Kurasi Markas Main", "Setujui", "Tolak", "Edit Isian", "Tes Main di Bingkai"} {
		if !strings.Contains(string(submitHTML), want) {
			t.Fatalf("panel kurasi tidak memuat %q", want)
		}
	}
}

func TestTautanKurasiSekaliPakai(t *testing.T) {
	s := testSubmitStore(t)
	s.magicPath = filepath.Join(filepath.Dir(s.path), "kurasi-magic.json")
	mux := submitMux(s)
	code := "kode-sekali-pakai-uji-yang-panjang"
	writeMagic := func(exp int64) {
		b, _ := json.Marshal(map[string]any{"hash": submitTokenHash(code), "exp": exp})
		if err := os.WriteFile(s.magicPath, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Halaman konfirmasi tidak menghabiskan tautan.
	writeMagic(time.Now().Add(time.Hour).Unix())
	req := httptest.NewRequest("GET", "/kurasi/masuk", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Masuk Panel Kurasi") {
		t.Fatalf("halaman konfirmasi gagal: %d", rec.Code)
	}
	// Kode salah ditolak dan tautan asli tidak hangus.
	c, _ := doJSON(t, mux, "POST", "/api/admin/magic", `{"code":"salah"}`, map[string]string{"X-DM-Client": "1"})
	if c != 401 {
		t.Fatalf("kode salah harus 401, dapat %d", c)
	}
	// Kode benar: cookie sesi terpasang.
	req = httptest.NewRequest("POST", "/api/admin/magic", strings.NewReader(`{"code":"`+code+`"}`))
	req.RemoteAddr = "203.0.113.9:1234"
	req.Header.Set("X-DM-Client", "1")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("tautan benar harus 200, dapat %d %s", rec.Code, rec.Body.String())
	}
	adaCookie := false
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == adminSessionCookie && ck.HttpOnly {
			adaCookie = true
		}
	}
	if !adaCookie {
		t.Fatal("tautan sekali pakai tanpa cookie sesi HttpOnly")
	}
	// Pemakaian kedua ditolak: sekali pakai.
	c, _ = doJSON(t, mux, "POST", "/api/admin/magic", `{"code":"`+code+`"}`, map[string]string{"X-DM-Client": "1"})
	if c != 401 {
		t.Fatalf("pemakaian kedua harus 401, dapat %d", c)
	}
	// Kedaluwarsa ditolak.
	writeMagic(time.Now().Add(-time.Minute).Unix())
	c, _ = doJSON(t, mux, "POST", "/api/admin/magic", `{"code":"`+code+`"}`, map[string]string{"X-DM-Client": "1"})
	if c != 401 {
		t.Fatalf("tautan kedaluwarsa harus 401, dapat %d", c)
	}
}

func TestUploaderOnlineDanDetailGame(t *testing.T) {
	s := testSubmitStore(t)
	mux := submitMux(s)
	code, out := doJSON(t, mux, "POST", "/api/submit", validSubmit, map[string]string{"X-DM-Client": "1"})
	if code != 201 {
		t.Fatalf("submit gagal: %d %+v", code, out)
	}
	id := out["id"].(string)
	// Detail pending tidak bocor, presence pending ditolak.
	if code, _ := doJSON(t, mux, "GET", "/api/games/"+id, "", nil); code != 404 {
		t.Fatalf("detail pending harus 404, dapat %d", code)
	}
	hdr := map[string]string{"X-DM-Client": "1"}
	if code, _ := doJSON(t, mux, "POST", "/api/presence",
		`{"gameId":"`+id+`","session":"sesi-uji-1234567890"}`, hdr); code != 404 {
		t.Fatalf("presence pending harus 404, dapat %d", code)
	}
	admin := map[string]string{"X-DM-Admin": s.adminToken, "X-DM-Client": "1"}
	if code, _ := doJSON(t, mux, "POST", "/api/admin/submissions/action",
		`{"id":"`+id+`","action":"approve"}`, admin); code != 200 {
		t.Fatalf("approve gagal %d", code)
	}
	// Dua sesi membuka game yang sama = 2 online; sesi sama diulang tetap 2.
	for _, sess := range []string{"sesi-uji-1234567890", "sesi-uji-abcdefghij", "sesi-uji-1234567890"} {
		code, out = doJSON(t, mux, "POST", "/api/presence",
			`{"gameId":"`+id+`","session":"`+sess+`"}`, hdr)
		if code != 200 {
			t.Fatalf("presence gagal: %d %+v", code, out)
		}
	}
	if out["online"] != float64(2) {
		t.Fatalf("online harus 2, dapat %+v", out)
	}
	code, out = doJSON(t, mux, "GET", "/api/games/"+id, "", nil)
	g, _ := out["game"].(map[string]any)
	if code != 200 || g["uploader"] != "Studio Kecil" || g["online"] != float64(2) ||
		g["detailUrl"] != "/game/"+id || g["uploadedAt"] == nil || g["publishedAt"] == nil {
		t.Fatalf("detail game tidak lengkap: %d %+v", code, out)
	}
	if _, leaked := g["email"]; leaked {
		t.Fatal("email uploader bocor di detail")
	}
	code, out = doJSON(t, mux, "GET", "/api/games", "", nil)
	if code != 200 || out["builderOnline"] != float64(2) || out["totalOnline"] == nil ||
		out["duaMarkasOnline"] == nil {
		t.Fatalf("total online tidak ada: %d %+v", code, out)
	}
	// Leave menurunkan angka; heartbeat basi tidak dihitung.
	doJSON(t, mux, "POST", "/api/presence",
		`{"gameId":"`+id+`","session":"sesi-uji-abcdefghij","leave":true}`, hdr)
	s.mu.Lock()
	for sess, e := range s.presence {
		e.seen = time.Now().Add(-time.Minute)
		s.presence[sess] = e
	}
	s.mu.Unlock()
	code, out = doJSON(t, mux, "GET", "/api/games/"+id, "", nil)
	if g := out["game"].(map[string]any); g["online"] != float64(0) {
		t.Fatalf("online basi harus 0, dapat %+v", g)
	}
	// Halaman detail tersendiri tersaji.
	req := httptest.NewRequest("GET", "/game/"+id, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Uploader") ||
		!strings.Contains(rec.Body.String(), "Online sekarang") {
		t.Fatalf("halaman detail builder gagal: %d", rec.Code)
	}
}
