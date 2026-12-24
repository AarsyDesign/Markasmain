package main

// Panel submit game builder + kurasi manual Markas Main.
//
// Alur: builder mengirim judul, link main (HTTPS), link screenshot,
// genre, dan izin dibingkai. Kiriman masuk antrean "pending" dan TIDAK
// tampil di etalase sampai kurator menyetujuinya di panel kurasi
// (/kurasi). Game yang disetujui tampil di rak dan dimainkan di dalam
// Markas Main lewat iframe bersandbox, selama builder mengizinkan
// dibingkai. Builder tidak menyetor kode, cukup link.
//
// Gerbang keamanan:
//   - Submit publik hanya menerima bila DM_SUBMIT_ENABLED=1 DAN request
//     HTTPS (TLS langsung atau X-Forwarded-Proto dari tunnel/proxy).
//     Di staging HTTP publik, endpoint menolak: nonaktif sampai HTTPS.
//     DM_SUBMIT_ALLOW_HTTP=1 hanya untuk uji tertutup lokal.
//   - Panel kurasi API hanya hidup bila DM_ADMIN_TOKEN terpasang
//     (minimal 24 karakter). Owner login sekali dengan token itu,
//     sesudahnya perangkat diingat cookie sesi HttpOnly 90 hari
//     (sliding). Token tetap di server, tidak pernah di URL/chat.
//   - Alternatif tanpa membuka VPS: tautan masuk sekali pakai.
//     Server hanya menyimpan hash kode + kedaluwarsa di berkas magic
//     (DM_ADMIN_MAGIC_FILE, bawaan kurasi-magic.json di folder data).
//     Kode asli berada di fragment URL (#...), tidak dikirim ke server
//     saat halaman dibuka, dan baru ditukar lewat tombol konfirmasi
//     POST sehingga pratinjau tautan tidak menghabiskannya. Sekali
//     ditukar, berkas magic dihapus dan cookie sesi dipasang.
//   - Data persisten JSON atomik (DM_SUBMIT_FILE, bawaan
//     data/submissions.json) izin 0600, hanya disentuh bila submit atau
//     kurasi diaktifkan.
//   - Update versi builder lewat token kiriman sendiri; hasilnya kembali
//     ke pending untuk kurasi ulang, tidak pernah tampil otomatis.

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed submit.html
var submitHTML []byte

//go:embed detail-builder.html
var builderDetailHTML []byte

var submitGzip []byte
var submitETag string
var builderDetailGzip []byte
var builderDetailETag string

func init() {
	submitGzip = gzipBytes(submitHTML)
	submitETag = etagFor(submitHTML)
	builderDetailGzip = gzipBytes(builderDetailHTML)
	builderDetailETag = etagFor(builderDetailHTML)
}

const (
	submitMaxEntries = 500
	submitTitleMax   = 60
	submitBuilderMax = 60
	submitDescMax    = 600
	submitNoteMax    = 400
	submitVersionMax = 32
)

var submitGenres = map[string]bool{
	"RTS / Strategi": true, "Aksi": true, "Petualangan": true,
	"Puzzle": true, "Balapan": true, "Simulasi": true, "RPG": true,
	"Platformer": true, "Arcade": true, "Edukasi": true, "Lainnya": true,
}

type gameSubmission struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Builder      string    `json:"builder"`
	Email        string    `json:"email"`
	PlayURL      string    `json:"playUrl"`
	CoverURL     string    `json:"coverUrl"`
	Genre        string    `json:"genre"`
	Description  string    `json:"description"`
	Platform     string    `json:"platform"` // hp, desktop, keduanya
	EmbedAllowed bool      `json:"embedAllowed"`
	Version      string    `json:"version"`
	WebhookURL   string    `json:"webhookUrl,omitempty"`
	Status       string    `json:"status"` // pending, approved, rejected
	CuratorNote  string    `json:"curatorNote,omitempty"`
	TokenHash    string    `json:"tokenHash"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	ReviewedAt   time.Time `json:"reviewedAt,omitempty"`
}

type submitStore struct {
	mu          sync.Mutex
	enabled     bool // DM_SUBMIT_ENABLED=1
	allowHTTP   bool // uji tertutup saja
	adminToken  string
	path        string
	magicPath   string
	items       map[string]*gameSubmission
	presence    map[string]presenceEntry // sesi yang sedang membuka game builder
	loaded      bool
	submitLimit *ipLimiter
	adminLimit  *ipLimiter
}

func adminTokenFromEnv() string {
	// Token dari berkas rahasia (izin 0600) lebih aman daripada env
	// container: env terlihat di docker inspect, berkas tidak.
	if f := os.Getenv("DM_ADMIN_TOKEN_FILE"); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return os.Getenv("DM_ADMIN_TOKEN")
}

func newSubmitStoreFromEnv() (*submitStore, error) {
	s := &submitStore{
		enabled:     os.Getenv("DM_SUBMIT_ENABLED") == "1",
		allowHTTP:   os.Getenv("DM_SUBMIT_ALLOW_HTTP") == "1",
		adminToken:  adminTokenFromEnv(),
		path:        os.Getenv("DM_SUBMIT_FILE"),
		magicPath:   os.Getenv("DM_ADMIN_MAGIC_FILE"),
		items:       map[string]*gameSubmission{},
		submitLimit: newIPLimiter(5, time.Hour),
		adminLimit:  newIPLimiter(30, time.Minute),
	}
	if s.path == "" {
		s.path = filepath.Join("data", "submissions.json")
	}
	if s.magicPath == "" {
		s.magicPath = filepath.Join(filepath.Dir(s.path), "kurasi-magic.json")
	}
	if !s.enabled && !s.adminConfigured() {
		return s, nil // mati total, tidak menyentuh disk
	}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.loaded = true
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("baca data submit: %w", err)
	}
	var list []*gameSubmission
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("data submit rusak, panel tidak diaktifkan: %w", err)
	}
	for _, it := range list {
		if it != nil && it.ID != "" {
			s.items[it.ID] = it
		}
	}
	s.loaded = true
	return s, nil
}

func (s *submitStore) adminConfigured() bool { return len(s.adminToken) >= 24 }

// Kehadiran online game builder: sesi browser yang sedang membuka game
// di dalam Markas Main mengirim heartbeat tiap 15 detik. Angka online
// dihitung dari sesi yang heartbeat-nya masih segar (45 detik), bukan
// karangan. Sesi disimpan di memori saja, hilang saat restart memang
// benar karena tidak ada yang sedang membuka saat itu.
const presenceFresh = 45 * time.Second
const presenceMax = 5000

type presenceEntry struct {
	gameID string
	seen   time.Time
}

func (s *submitStore) presenceLocked(now time.Time) map[string]int {
	counts := map[string]int{}
	for sess, e := range s.presence {
		if now.Sub(e.seen) > presenceFresh {
			delete(s.presence, sess)
			continue
		}
		counts[e.gameID]++
	}
	return counts
}

func validPresenceSession(v string) bool {
	if len(v) < 16 || len(v) > 64 {
		return false
	}
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// duaMarkasOnline menghitung manusia asli (bukan bot) yang sedang di
// dalam ronde Dua Markas, semua ruang. Pemain yang pergi dikeluarkan
// server sesudah 45 detik tanpa masukan, jadi ini angka nyata.
func duaMarkasOnline() int {
	seen := map[string]bool{}
	n := 0
	for _, g := range allRoomGames() {
		g.mu.Lock()
		for _, pl := range g.players {
			if pl.Bot {
				continue
			}
			key := strings.ToLower(pl.Name)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			n++
		}
		g.mu.Unlock()
	}
	return n
}

// publicOpen: submit publik hanya di HTTPS. X-Forwarded-Proto dipercaya
// hanya dari tunnel/proxy pemilik sendiri (remote privat); header yang
// sama dari internet langsung dianggap palsu dan ditolak.
func (s *submitStore) publicOpen(r *http.Request) bool {
	if !s.enabled {
		return false
	}
	if s.allowHTTP {
		return true
	}
	if r.TLS != nil {
		return true
	}
	// X-Forwarded-Proto hanya dipercaya dari tunnel/proxy sendiri.
	// Request langsung ke port publik dengan header palsu ditolak.
	if !remoteIsPrivate(r) {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https")
}

func (s *submitStore) saveLocked() error {
	list := make([]*gameSubmission, 0, len(s.items))
	for _, it := range s.items {
		list = append(list, it)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.Before(list[j].CreatedAt) })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func submitTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func validPublicHTTPS(raw string) bool {
	if len(raw) > 500 {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	// Domain sendiri ditolak: game builder yang menunjuk Markas Main
	// bisa lolos sandbox iframe (allow-scripts + allow-same-origin).
	if host == "localhost" || host == "markasmain.web.id" || strings.HasSuffix(host, ".markasmain.web.id") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return false
		}
	}
	return true
}

type submitInput struct {
	Title        string `json:"title"`
	Builder      string `json:"builder"`
	Email        string `json:"email"`
	PlayURL      string `json:"playUrl"`
	CoverURL     string `json:"coverUrl"`
	Genre        string `json:"genre"`
	Description  string `json:"description"`
	Platform     string `json:"platform"`
	EmbedAllowed bool   `json:"embedAllowed"`
	Version      string `json:"version"`
	WebhookURL   string `json:"webhookUrl"`
	Website      string `json:"website"` // honeypot, manusia tidak mengisi
}

func validateSubmitInput(in *submitInput) string {
	in.Title = strings.TrimSpace(in.Title)
	in.Builder = strings.TrimSpace(in.Builder)
	in.Email = strings.TrimSpace(in.Email)
	in.PlayURL = strings.TrimSpace(in.PlayURL)
	in.CoverURL = strings.TrimSpace(in.CoverURL)
	in.Genre = strings.TrimSpace(in.Genre)
	in.Description = strings.TrimSpace(in.Description)
	in.Platform = strings.TrimSpace(in.Platform)
	in.Version = strings.TrimSpace(in.Version)
	in.WebhookURL = strings.TrimSpace(in.WebhookURL)
	switch {
	case len([]rune(in.Title)) < 2 || len([]rune(in.Title)) > submitTitleMax:
		return "Judul game wajib 2-60 karakter."
	case len([]rune(in.Builder)) < 2 || len([]rune(in.Builder)) > submitBuilderMax:
		return "Nama builder/studio wajib 2-60 karakter."
	case len(in.Email) > 120:
		return "Email terlalu panjang."
	case !validPublicHTTPS(in.PlayURL):
		return "Link main wajib alamat HTTPS publik, tanpa kata sandi di URL."
	case !validPublicHTTPS(in.CoverURL):
		return "Link screenshot wajib alamat HTTPS publik."
	case !submitGenres[in.Genre]:
		return "Pilih genre dari daftar."
	case len([]rune(in.Description)) < 20 || len([]rune(in.Description)) > submitDescMax:
		return "Deskripsi wajib 20-600 karakter."
	case in.Platform != "hp" && in.Platform != "desktop" && in.Platform != "keduanya":
		return "Pilih platform: HP, desktop, atau keduanya."
	case !in.EmbedAllowed:
		return "Centang izin dibingkai: game dimainkan di dalam Markas Main."
	case len([]rune(in.Version)) > submitVersionMax:
		return "Versi maksimal 32 karakter."
	case in.WebhookURL != "" && !validPublicHTTPS(in.WebhookURL):
		return "Webhook versi bila diisi wajib HTTPS publik."
	}
	if _, err := mail.ParseAddress(in.Email); err != nil {
		return "Email kontak tidak terbaca."
	}
	if containsKataKasar(normChat(in.Title)) || containsKataKasar(normChat(in.Builder)) {
		return "Judul atau nama builder mengandung kata kasar."
	}
	return ""
}

func (it *gameSubmission) publicOut() map[string]any {
	out := map[string]any{
		"id": it.ID, "title": it.Title, "builder": it.Builder,
		// Info uploader publik: nama builder/studio pengirim dan tanggal
		// unggah. Email kontak TIDAK pernah ikut ke publik.
		"uploader": it.Builder, "uploadedAt": it.CreatedAt,
		"detailUrl": "/game/" + it.ID,
		"playUrl":   it.PlayURL, "coverUrl": it.CoverURL, "genre": it.Genre,
		"description": it.Description, "platform": it.Platform,
		"embedAllowed": it.EmbedAllowed, "version": it.Version,
		"updatedAt": it.UpdatedAt,
	}
	if !it.ReviewedAt.IsZero() {
		out["publishedAt"] = it.ReviewedAt
	}
	return out
}

func (it *gameSubmission) adminOut() map[string]any {
	out := it.publicOut()
	out["email"] = it.Email
	out["webhookUrl"] = it.WebhookURL
	out["status"] = it.Status
	out["curatorNote"] = it.CuratorNote
	out["createdAt"] = it.CreatedAt
	out["reviewedAt"] = it.ReviewedAt
	return out
}

// Sesi owner kurasi: login sekali dengan token server, sesudah itu
// perangkat diingat lewat cookie HttpOnly bertanda tangan HMAC kunci
// token server. Cookie BUKAN tokennya dan tidak bisa dibaca JavaScript;
// mengganti DM_ADMIN_TOKEN di server membatalkan semua sesi lama.
// Umur 90 hari dan diperpanjang tiap panel dibuka (sliding), jadi owner
// tidak perlu mengisi token berulang kali di perangkat yang sama.
const (
	adminSessionCookie = "mm_kurasi_sesi"
	adminSessionMaxAge = 90 * 24 * time.Hour
)

func (s *submitStore) httpsRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if !remoteIsPrivate(r) {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https")
}

func (s *submitStore) adminSessionValue(exp int64) string {
	mac := hmac.New(sha256.New, []byte(s.adminToken))
	fmt.Fprintf(mac, "mm-kurasi-sesi-v1.%d", exp)
	return strconv.FormatInt(exp, 10) + "." + hex.EncodeToString(mac.Sum(nil))
}

func (s *submitStore) validAdminSession(r *http.Request) bool {
	c, err := r.Cookie(adminSessionCookie)
	if err != nil || !s.adminConfigured() {
		return false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	now := time.Now().Unix()
	if err != nil || exp <= now || exp > now+int64(adminSessionMaxAge/time.Second)+3600 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.adminSessionValue(exp))) == 1
}

func (s *submitStore) setAdminSessionCookie(w http.ResponseWriter, r *http.Request) {
	exp := time.Now().Add(adminSessionMaxAge)
	http.SetCookie(w, &http.Cookie{
		Name: adminSessionCookie, Value: s.adminSessionValue(exp.Unix()),
		Path: "/", Expires: exp, MaxAge: int(adminSessionMaxAge / time.Second),
		HttpOnly: true, Secure: s.httpsRequest(r), SameSite: http.SameSiteStrictMode,
	})
}

func clearAdminSessionCookie(w http.ResponseWriter, r *http.Request, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name: adminSessionCookie, Value: "", Path: "/",
		Expires: time.Unix(0, 0), MaxAge: -1,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	})
}

func (s *submitStore) adminOK(w http.ResponseWriter, r *http.Request) bool {
	if !s.adminConfigured() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "enabled": false,
			"msg": "Panel kurasi belum diaktifkan. Pasang DM_ADMIN_TOKEN di server."})
		return false
	}
	if !s.adminLimit.allowed(clientIP(r), time.Now()) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu banyak percobaan, tunggu sebentar."})
		return false
	}
	token := r.Header.Get("X-DM-Admin")
	if token == "" {
		token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	headerOK := token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.adminToken)) == 1
	cookieOK := !headerOK && s.validAdminSession(r)
	if !headerOK && !cookieOK {
		s.adminLimit.record(clientIP(r), time.Now())
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "Belum masuk kurasi di perangkat ini."})
		return false
	}
	if r.Method == http.MethodPost && r.Header.Get("X-DM-Client") != "1" {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "msg": "Permintaan tidak sah."})
		return false
	}
	if cookieOK {
		s.setAdminSessionCookie(w, r) // perpanjang ingatan perangkat
	}
	return true
}

// Halaman konfirmasi tautan sekali pakai. Kode dibaca dari fragment
// URL oleh JavaScript, fragment langsung dibersihkan dari bilah alamat,
// dan penukaran hanya terjadi sesudah tombol diketuk owner.
const magicLoginPage = `<!doctype html><html lang="id"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex,nofollow"><title>Masuk Kurasi — Markas Main</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#101408;color:#f5ead2;font-family:system-ui,sans-serif;padding:20px;box-sizing:border-box}
main{max-width:420px;width:100%;background:#1d2410;border:1px solid #4a5426;border-radius:20px;padding:28px;text-align:center}
h1{font-size:24px;margin:0 0 10px}p{line-height:1.55;color:#d8cba6}
button{width:100%;padding:16px;border:0;border-radius:14px;background:#f2c14e;color:#241a02;font-size:17px;font-weight:800;cursor:pointer}
button:disabled{opacity:.55}#msg{min-height:24px}</style></head><body><main>
<h1>Masuk Panel Kurasi</h1>
<p>Tautan ini sekali pakai. Ketuk tombol di bawah untuk masuk; perangkat ini sesudahnya diingat 90 hari.</p>
<button id="masuk" type="button">Masuk Panel Kurasi</button><p id="msg"></p></main>
<script>
const code=location.hash.slice(1);
history.replaceState(null,'',location.pathname);
const btn=document.getElementById('masuk'),msg=document.getElementById('msg');
if(!code){btn.disabled=true;msg.textContent='Tautan tidak lengkap. Minta tautan baru.';}
btn.onclick=async()=>{btn.disabled=true;msg.textContent='Memeriksa…';
try{const r=await fetch('/api/admin/magic',{method:'POST',headers:{'Content-Type':'application/json','X-DM-Client':'1'},body:JSON.stringify({code})});
const d=await r.json();if(r.ok&&d.ok){msg.textContent=d.msg;location.replace('/kurasi');}
else{msg.textContent=d.msg||'Tautan tidak berlaku.';}}
catch(e){msg.textContent='Jaringan bermasalah, coba lagi.';btn.disabled=false;}};
</script></body></html>`

func registerSubmitRoutes(mux *http.ServeMux, s *submitStore) {
	registerSaranRoutes(mux, s)
	mux.HandleFunc("/kurasi", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		serveHTMLPage(w, r, submitHTML, submitGzip, submitETag)
	})
	// Tautan masuk sekali pakai: halaman konfirmasi saja saat dibuka
	// (kode di fragment #, tidak sampai ke server/log), penukaran
	// terjadi saat owner mengetuk tombol. Berhasil = berkas magic
	// dihapus (tidak bisa dipakai lagi) + cookie sesi 90 hari.
	mux.HandleFunc("/kurasi/masuk", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, magicLoginPage)
	})
	mux.HandleFunc("/api/admin/magic", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost || r.Header.Get("X-DM-Client") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "msg": "Permintaan tidak sah."})
			return
		}
		if !s.adminConfigured() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "enabled": false,
				"msg": "Panel kurasi belum diaktifkan di server."})
			return
		}
		if !s.allowHTTP && !s.httpsRequest(r) {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false,
				"msg": "Masuk kurasi hanya lewat HTTPS. Buka tautan dari domain resmi."})
			return
		}
		if !s.adminLimit.allowed(clientIP(r), time.Now()) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu banyak percobaan, tunggu sebentar."})
			return
		}
		var in struct {
			Code string `json:"code"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		b, err := os.ReadFile(s.magicPath)
		if err != nil {
			s.adminLimit.record(clientIP(r), time.Now())
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false,
				"msg": "Tautan masuk sudah dipakai atau tidak berlaku. Minta tautan baru."})
			return
		}
		var magic struct {
			Hash string `json:"hash"`
			Exp  int64  `json:"exp"`
		}
		if json.Unmarshal(b, &magic) != nil || magic.Exp <= time.Now().Unix() {
			_ = os.Remove(s.magicPath)
			s.adminLimit.record(clientIP(r), time.Now())
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false,
				"msg": "Tautan masuk sudah kedaluwarsa. Minta tautan baru."})
			return
		}
		if subtle.ConstantTimeCompare([]byte(submitTokenHash(strings.TrimSpace(in.Code))), []byte(magic.Hash)) != 1 {
			s.adminLimit.record(clientIP(r), time.Now())
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "Tautan masuk tidak cocok."})
			return
		}
		// Sekali pakai: hapus dulu sebelum memasang sesi.
		if err := os.Remove(s.magicPath); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Gagal menukar tautan, coba lagi."})
			return
		}
		s.setAdminSessionCookie(w, r)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true,
			"msg": "Masuk. Perangkat ini diingat 90 hari, tautan tadi sudah tidak berlaku."})
	})
	// Login owner sekali: token ditempel sekali di perangkat, server
	// membalas cookie sesi HttpOnly 90 hari (diperpanjang tiap dibuka).
	// Token tidak disimpan browser dan tidak pernah lewat chat.
	mux.HandleFunc("/api/admin/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-DM-Client") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "msg": "Permintaan tidak sah."})
			return
		}
		if !s.adminConfigured() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "enabled": false,
				"msg": "Panel kurasi belum diaktifkan di server."})
			return
		}
		if !s.allowHTTP && !s.httpsRequest(r) {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false,
				"msg": "Masuk kurasi hanya lewat HTTPS. Buka panel dari domain resmi."})
			return
		}
		if !s.adminLimit.allowed(clientIP(r), time.Now()) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu banyak percobaan, tunggu sebentar."})
			return
		}
		var in struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return
		}
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(in.Token)), []byte(s.adminToken)) != 1 {
			s.adminLimit.record(clientIP(r), time.Now())
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "Token kurasi salah."})
			return
		}
		s.setAdminSessionCookie(w, r)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true,
			"msg": "Masuk. Perangkat ini diingat 90 hari dan diperpanjang tiap panel dibuka, tidak perlu isi token lagi."})
	})
	mux.HandleFunc("/api/admin/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-DM-Client") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "msg": "Permintaan tidak sah."})
			return
		}
		clearAdminSessionCookie(w, r, s.httpsRequest(r))
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "msg": "Keluar. Perangkat ini tidak diingat lagi."})
	})
	mux.HandleFunc("/api/submit/status", func(w http.ResponseWriter, r *http.Request) {
		open := s.publicOpen(r)
		reason := ""
		if !open {
			if !s.enabled {
				reason = "Submit builder belum dibuka publik. Menunggu domain HTTPS dan gerbang dibuka kurator."
			} else {
				reason = "Submit builder hanya menerima lewat HTTPS. Halaman ini belum HTTPS, jadi kiriman ditahan."
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": open, "reason": reason,
			"genres": submitGenreList()})
	})
	mux.HandleFunc("/api/games", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		counts := s.presenceLocked(time.Now())
		games := []map[string]any{}
		builderOnline := 0
		for _, it := range s.items {
			if it.Status == "approved" {
				out := it.publicOut()
				out["online"] = counts[it.ID]
				builderOnline += counts[it.ID]
				games = append(games, out)
			}
		}
		s.mu.Unlock()
		sort.Slice(games, func(i, j int) bool {
			return games[i]["title"].(string) < games[j]["title"].(string)
		})
		dm := duaMarkasOnline()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "games": games,
			"duaMarkasOnline": dm, "builderOnline": builderOnline,
			"totalOnline": dm + builderOnline})
	})
	// Detail satu game ter-submit yang sudah disetujui. Pending/ditolak
	// tidak bocor: 404 sama seperti tidak ada.
	mux.HandleFunc("/api/games/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/games/")
		s.mu.Lock()
		it := s.items[id]
		if it == nil || it.Status != "approved" {
			s.mu.Unlock()
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "msg": "Game tidak ditemukan."})
			return
		}
		out := it.publicOut()
		out["online"] = s.presenceLocked(time.Now())[it.ID]
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "game": out})
	})
	// Halaman detail tersendiri tiap game ter-submit: /game/<id>.
	// /game/dua-markas adalah rute persis di main.go dan menang atas ini.
	mux.HandleFunc("/game/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/game/")
		if id == "" || strings.Contains(id, "/") {
			http.NotFound(w, r)
			return
		}
		serveHTMLPage(w, r, builderDetailHTML, builderDetailGzip, builderDetailETag)
	})
	// Heartbeat kehadiran: browser yang sedang membuka game builder di
	// dalam Markas Main. leave=true saat ditutup supaya angka langsung turun.
	mux.HandleFunc("/api/presence", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-DM-Client") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "msg": "Permintaan tidak sah."})
			return
		}
		var in struct {
			GameID  string `json:"gameId"`
			Session string `json:"session"`
			Leave   bool   `json:"leave"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return
		}
		if !validPresenceSession(in.Session) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Sesi tidak sah."})
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.presence == nil {
			s.presence = map[string]presenceEntry{}
		}
		if in.Leave {
			delete(s.presence, in.Session)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
		it := s.items[in.GameID]
		if it == nil || it.Status != "approved" {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "msg": "Game tidak ditemukan."})
			return
		}
		now := time.Now()
		s.presenceLocked(now) // bersihkan basi sekalian
		if _, ada := s.presence[in.Session]; !ada && len(s.presence) >= presenceMax {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Kehadiran penuh."})
			return
		}
		s.presence[in.Session] = presenceEntry{gameID: in.GameID, seen: now}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true,
			"online": s.presenceLocked(now)[in.GameID]})
	})
	mux.HandleFunc("/api/submit", func(w http.ResponseWriter, r *http.Request) {
		if !s.publicOpen(r) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "enabled": false,
				"msg": "Submit builder belum dibuka publik, menunggu HTTPS."})
			return
		}
		if r.Header.Get("X-DM-Client") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "msg": "Permintaan tidak sah."})
			return
		}
		if !s.submitLimit.try(clientIP(r), time.Now()) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu banyak kiriman dari alamat ini, coba lagi nanti."})
			return
		}
		var in submitInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return
		}
		if strings.TrimSpace(in.Website) != "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Kiriman ditolak."})
			return
		}
		if msg := validateSubmitInput(&in); msg != "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": msg})
			return
		}
		token := randomHex(24)
		now := time.Now()
		it := &gameSubmission{
			ID: randomHex(8), Title: in.Title, Builder: in.Builder, Email: in.Email,
			PlayURL: in.PlayURL, CoverURL: in.CoverURL, Genre: in.Genre,
			Description: in.Description, Platform: in.Platform,
			EmbedAllowed: in.EmbedAllowed, Version: in.Version, WebhookURL: in.WebhookURL,
			Status: "pending", TokenHash: submitTokenHash(token),
			CreatedAt: now, UpdatedAt: now,
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.items) >= submitMaxEntries {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "msg": "Antrean kurasi penuh, coba lagi nanti."})
			return
		}
		for _, old := range s.items {
			if strings.EqualFold(old.PlayURL, it.PlayURL) && old.Status != "rejected" {
				writeJSON(w, http.StatusConflict, map[string]any{"ok": false,
					"msg": "Link main itu sudah pernah dikirim. Pakai token kiriman untuk update versi."})
				return
			}
		}
		s.items[it.ID] = it
		if err := s.saveLocked(); err != nil {
			delete(s.items, it.ID)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Kiriman gagal disimpan, coba lagi."})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": it.ID, "token": token,
			"status": "pending",
			"msg":    "Terkirim. Game masuk antrean kurasi manual dan belum tampil sebelum disetujui. Simpan token ini untuk cek status dan update versi."})
	})
	// Update versi oleh builder sendiri (webhook manual): kembali pending.
	mux.HandleFunc("/api/submit/update", func(w http.ResponseWriter, r *http.Request) {
		if !s.publicOpen(r) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "enabled": false,
				"msg": "Submit builder belum dibuka publik, menunggu HTTPS."})
			return
		}
		var in struct {
			ID        string `json:"id"`
			Token     string `json:"token"`
			Version   string `json:"version"`
			PlayURL   string `json:"playUrl"`
			CoverURL  string `json:"coverUrl"`
			Changelog string `json:"changelog"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		it := s.items[strings.TrimSpace(in.ID)]
		if it == nil || subtle.ConstantTimeCompare([]byte(submitTokenHash(in.Token)), []byte(it.TokenHash)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "ID atau token kiriman salah."})
			return
		}
		if v := strings.TrimSpace(in.Version); v != "" {
			if len([]rune(v)) > submitVersionMax {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Versi maksimal 32 karakter."})
				return
			}
			it.Version = v
		}
		if u := strings.TrimSpace(in.PlayURL); u != "" {
			if !validPublicHTTPS(u) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Link main wajib HTTPS publik."})
				return
			}
			it.PlayURL = u
		}
		if u := strings.TrimSpace(in.CoverURL); u != "" {
			if !validPublicHTTPS(u) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Link screenshot wajib HTTPS publik."})
				return
			}
			it.CoverURL = u
		}
		if c := strings.TrimSpace(in.Changelog); c != "" {
			if len([]rune(c)) > submitNoteMax {
				c = string([]rune(c)[:submitNoteMax])
			}
			it.CuratorNote = "Update builder: " + c
		}
		it.Status = "pending"
		it.ReviewedAt = time.Time{}
		it.UpdatedAt = time.Now()
		if err := s.saveLocked(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Update gagal disimpan."})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "pending",
			"msg": "Update diterima dan masuk kurasi ulang. Versi baru tidak tampil otomatis."})
	})
	mux.HandleFunc("/api/submit/check", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID    string `json:"id"`
			Token string `json:"token"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		it := s.items[strings.TrimSpace(in.ID)]
		if it == nil || subtle.ConstantTimeCompare([]byte(submitTokenHash(in.Token)), []byte(it.TokenHash)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "ID atau token kiriman salah."})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": it.Status,
			"title": it.Title, "version": it.Version, "curatorNote": it.CuratorNote})
	})

	// Panel kurasi.
	mux.HandleFunc("/api/admin/submissions", func(w http.ResponseWriter, r *http.Request) {
		if !s.adminOK(w, r) {
			return
		}
		want := r.URL.Query().Get("status")
		s.mu.Lock()
		defer s.mu.Unlock()
		items := []map[string]any{}
		counts := map[string]int{"pending": 0, "approved": 0, "rejected": 0}
		for _, it := range s.items {
			counts[it.Status]++
			if want == "" || want == "all" || it.Status == want {
				items = append(items, it.adminOut())
			}
		}
		sort.Slice(items, func(i, j int) bool {
			return items[i]["createdAt"].(time.Time).After(items[j]["createdAt"].(time.Time))
		})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items, "counts": counts,
			"submitOpen": s.enabled})
	})
	mux.HandleFunc("/api/admin/submissions/action", func(w http.ResponseWriter, r *http.Request) {
		if !s.adminOK(w, r) {
			return
		}
		var in struct {
			ID     string       `json:"id"`
			Action string       `json:"action"` // approve, reject, pending, edit, delete
			Note   string       `json:"note"`
			Fields *submitInput `json:"fields"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		it := s.items[strings.TrimSpace(in.ID)]
		if it == nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "msg": "Kiriman tidak ditemukan."})
			return
		}
		now := time.Now()
		switch in.Action {
		case "approve":
			it.Status = "approved"
			it.ReviewedAt = now
		case "reject":
			it.Status = "rejected"
			it.ReviewedAt = now
		case "pending":
			it.Status = "pending"
			it.ReviewedAt = time.Time{}
		case "edit":
			if in.Fields == nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Isian edit kosong."})
				return
			}
			f := *in.Fields
			if msg := validateSubmitInput(&f); msg != "" {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": msg})
				return
			}
			it.Title, it.Builder, it.Email = f.Title, f.Builder, f.Email
			it.PlayURL, it.CoverURL, it.Genre = f.PlayURL, f.CoverURL, f.Genre
			it.Description, it.Platform = f.Description, f.Platform
			it.EmbedAllowed, it.Version, it.WebhookURL = f.EmbedAllowed, f.Version, f.WebhookURL
		case "delete":
			delete(s.items, it.ID)
			if err := s.saveLocked(); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Gagal menyimpan."})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "msg": "Kiriman dihapus."})
			return
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Aksi tidak dikenal."})
			return
		}
		if note := strings.TrimSpace(in.Note); note != "" || in.Action != "edit" {
			if len([]rune(note)) > submitNoteMax {
				note = string([]rune(note)[:submitNoteMax])
			}
			it.CuratorNote = note
		}
		it.UpdatedAt = now
		if err := s.saveLocked(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Gagal menyimpan."})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "item": it.adminOut(),
			"msg": "Tersimpan: " + it.Title + " sekarang " + it.Status + "."})
	})
}

func submitGenreList() []string {
	out := make([]string, 0, len(submitGenres))
	for g := range submitGenres {
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}
