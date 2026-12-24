package main

// Akun, guild, dan rank Dua Markas.
//
// Fitur ini SENGAJA nonaktif secara bawaan. Ia hanya hidup bila operator
// memasang DM_SOCIAL_ENABLED=1 secara eksplisit (staging tertutup / aktivasi
// publik atas kata pemilik). Saat nonaktif: UI tidak ditampilkan, endpoint
// selain status menjawab 404, tidak ada berkas data yang dibuat/dibaca, dan
// gameplay guest berjalan persis seperti sebelumnya.

import (
	"crypto/hmac"
	crand "crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	socialCookieName   = "dm_session"
	socialSessionTTL   = 30 * 24 * time.Hour
	socialGuildMax     = 30
	socialPassIter     = 210000
	socialMinPlaySecs  = 60.0
	socialLatestJoinAt = 420.0 // masuk sesudah menit 7 tidak dapat poin ronde itu
)

var (
	usernameRe  = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)
	guildTagRe  = regexp.MustCompile(`^[A-Za-z0-9]{2,5}$`)
	guildNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{2,23}$`)
)

type socialAccount struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"displayName"`
	PassSalt    string    `json:"passSalt"`
	PassHash    string    `json:"passHash"`
	PassIter    int       `json:"passIter"`
	CreatedAt   time.Time `json:"createdAt"`
	Season      string    `json:"season"`
	Points      int       `json:"points"`
	Wins        int       `json:"wins"`
	Losses      int       `json:"losses"`
	Draws       int       `json:"draws"`
	Matches     int       `json:"matches"`
	GuildID     string    `json:"guildId,omitempty"`
}

type socialGuild struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Tag       string            `json:"tag"`
	CreatedAt time.Time         `json:"createdAt"`
	Members   map[string]string `json:"members"` // accountID -> leader|officer|member
}

type socialSession struct {
	AccountID string    `json:"accountId"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type socialData struct {
	Version  int                       `json:"version"`
	Accounts map[string]*socialAccount `json:"accounts"`
	ByName   map[string]string         `json:"byName"` // username kecil -> accountID
	Guilds   map[string]*socialGuild   `json:"guilds"`
	ByTag    map[string]string         `json:"byTag"`    // tag besar -> guildID
	Sessions map[string]socialSession  `json:"sessions"` // hash token -> sesi
	Credited map[string]bool           `json:"credited"` // matchID|accountID
}

func emptySocialData() *socialData {
	return &socialData{
		Version: 1, Accounts: map[string]*socialAccount{}, ByName: map[string]string{},
		Guilds: map[string]*socialGuild{}, ByTag: map[string]string{},
		Sessions: map[string]socialSession{}, Credited: map[string]bool{},
	}
}

type socialStore struct {
	mu      sync.Mutex
	enabled bool
	path    string
	season  string
	secure  bool
	data    *socialData
	hits    map[string][]time.Time
}

// newSocialStoreFromEnv membaca gerbang aktivasi. Tanpa
// DM_SOCIAL_ENABLED=1 fitur mati total dan tidak menyentuh disk.
func newSocialStoreFromEnv() (*socialStore, error) {
	s := &socialStore{hits: map[string][]time.Time{}, season: os.Getenv("DM_SEASON")}
	if s.season == "" {
		s.season = "Musim 1"
	}
	if os.Getenv("DM_SOCIAL_ENABLED") != "1" {
		return s, nil
	}
	s.enabled = true
	s.secure = os.Getenv("DM_COOKIE_SECURE") == "1"
	s.path = os.Getenv("DM_DATA_FILE")
	if s.path == "" {
		s.path = filepath.Join("data", "social.json")
	}
	s.data = emptySocialData()
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("baca data akun: %w", err)
	}
	if err := json.Unmarshal(b, s.data); err != nil {
		return nil, fmt.Errorf("data akun rusak, fitur tidak diaktifkan: %w", err)
	}
	// Peta yang hilang di berkas lama dilengkapi, bukan dianggap rusak.
	if s.data.Accounts == nil {
		s.data.Accounts = map[string]*socialAccount{}
	}
	if s.data.ByName == nil {
		s.data.ByName = map[string]string{}
	}
	if s.data.Guilds == nil {
		s.data.Guilds = map[string]*socialGuild{}
	}
	if s.data.ByTag == nil {
		s.data.ByTag = map[string]string{}
	}
	if s.data.Sessions == nil {
		s.data.Sessions = map[string]socialSession{}
	}
	if s.data.Credited == nil {
		s.data.Credited = map[string]bool{}
	}
	return s, nil
}

// saveLocked menulis atomik (tmp + rename) dengan izin 0600. Pemanggil
// memegang s.mu. Data akun tidak pernah ditulis saat fitur nonaktif.
func (s *socialStore) saveLocked() error {
	if !s.enabled {
		return nil
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.data, "", " ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// pbkdf2SHA256: PBKDF2-HMAC-SHA256 dari stdlib saja (tanpa dependensi baru).
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	var dk []byte
	for block := 1; len(dk) < keyLen; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write([]byte{byte(block >> 24), byte(block >> 16), byte(block >> 8), byte(block)})
		u := mac.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < iter; i++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func hashPassword(password string) (saltHex, hashHex string) {
	salt := make([]byte, 16)
	_, _ = crand.Read(salt)
	return hex.EncodeToString(salt), hex.EncodeToString(pbkdf2SHA256([]byte(password), salt, socialPassIter, 32))
}

func checkPassword(a *socialAccount, password string) bool {
	salt, err1 := hex.DecodeString(a.PassSalt)
	want, err2 := hex.DecodeString(a.PassHash)
	if err1 != nil || err2 != nil || a.PassIter <= 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, a.PassIter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func rankTier(points int) string {
	switch {
	case points >= 1200:
		return "Legenda Markas"
	case points >= 800:
		return "Berlian"
	case points >= 550:
		return "Platina"
	case points >= 350:
		return "Emas"
	case points >= 200:
		return "Perak"
	case points >= 100:
		return "Perunggu"
	default:
		return "Pemula"
	}
}

// ensureSeasonLocked mereset poin musim bila musim berganti. Riwayat
// menang/kalah ikut direset agar papan musim bersih.
func (s *socialStore) ensureSeasonLocked(a *socialAccount) {
	if a.Season != s.season {
		a.Season, a.Points, a.Wins, a.Losses, a.Draws, a.Matches = s.season, 0, 0, 0, 0, 0
	}
}

type matchParticipant struct {
	AccountID     string
	Faction       int
	JoinedElapsed float64
}

// creditMatch memberi poin rank dari hasil ronde server (otoritatif).
// Anti-curang dasar: satu kredit per akun per ronde, wajib ikut minimal
// 60 detik dan masuk sebelum menit 7, bot/guest tidak dihitung, poin
// tidak dari kill (tidak bisa farming), lantai poin 0.
func (s *socialStore) creditMatch(matchID string, winner int, elapsed float64, parts []matchParticipant) int {
	if s == nil || !s.enabled {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	credited := 0
	seen := map[string]bool{}
	for _, p := range parts {
		if p.AccountID == "" || seen[p.AccountID] {
			continue
		}
		seen[p.AccountID] = true
		if p.JoinedElapsed > socialLatestJoinAt || elapsed-p.JoinedElapsed < socialMinPlaySecs {
			continue
		}
		key := matchID + "|" + p.AccountID
		if s.data.Credited[key] {
			continue
		}
		a := s.data.Accounts[p.AccountID]
		if a == nil {
			continue
		}
		s.ensureSeasonLocked(a)
		a.Matches++
		switch {
		case winner < 0:
			a.Draws++
			a.Points += 8
		case p.Faction == winner:
			a.Wins++
			a.Points += 25
		default:
			a.Losses++
			a.Points -= 12
			if a.Points < 0 {
				a.Points = 0
			}
		}
		s.data.Credited[key] = true
		credited++
	}
	if credited > 0 {
		_ = s.saveLocked()
	}
	return credited
}

func (s *socialStore) guildTagOf(accountID string) string {
	if s == nil || !s.enabled || accountID == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if a := s.data.Accounts[accountID]; a != nil && a.GuildID != "" {
		if g := s.data.Guilds[a.GuildID]; g != nil {
			return g.Tag
		}
	}
	return ""
}

// accountFromRequest memvalidasi cookie sesi. Token mentah tidak pernah
// disimpan; yang disimpan hanya hash-nya.
func (s *socialStore) accountFromRequest(r *http.Request) *socialAccount {
	if s == nil || !s.enabled {
		return nil
	}
	c, err := r.Cookie(socialCookieName)
	if err != nil || c.Value == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.data.Sessions[tokenHash(c.Value)]
	if !ok || time.Now().After(sess.ExpiresAt) {
		return nil
	}
	a := s.data.Accounts[sess.AccountID]
	if a == nil {
		return nil
	}
	s.ensureSeasonLocked(a)
	cp := *a
	return &cp
}

func (s *socialStore) allow(key string, max int, window time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	cut := now.Add(-window)
	hits := s.hits[key][:0]
	for _, t := range s.hits[key] {
		if t.After(cut) {
			hits = append(hits, t)
		}
	}
	if len(hits) >= max {
		s.hits[key] = hits
		return false
	}
	s.hits[key] = append(hits, now)
	return true
}

// remoteIsPrivate: request datang dari tunnel/proxy sendiri (jaringan
// Docker/loopback), bukan langsung dari internet. Header forwarded hanya
// dipercaya dari sini; port publik langsung tidak bisa memalsukannya.
func remoteIsPrivate(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

func clientIP(r *http.Request) string {
	// Di belakang Cloudflare Tunnel semua pengunjung terlihat dari gateway
	// yang sama; CF-Connecting-IP membedakan mereka untuk rate limit.
	// Header itu hanya dipercaya bila request memang dari tunnel sendiri.
	if remoteIsPrivate(r) {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" && net.ParseIP(cf) != nil {
			return cf
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *socialStore) setSessionCookie(w http.ResponseWriter, r *http.Request, accountID string) error {
	token := randomHex(32)
	s.mu.Lock()
	s.data.Sessions[tokenHash(token)] = socialSession{AccountID: accountID, ExpiresAt: time.Now().Add(socialSessionTTL)}
	err := s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: socialCookieName, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: int(socialSessionTTL.Seconds()),
		Secure: s.secure || r.TLS != nil,
	})
	return nil
}

type guildMemberOut struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Points      int    `json:"points"`
	Tier        string `json:"tier"`
}

type guildOut struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Tag     string           `json:"tag"`
	Points  int              `json:"points"`
	Members []guildMemberOut `json:"members,omitempty"`
	Count   int              `json:"count"`
	MyRole  string           `json:"myRole,omitempty"`
}

func (s *socialStore) guildOutLocked(g *socialGuild, meID string, withMembers bool) guildOut {
	out := guildOut{ID: g.ID, Name: g.Name, Tag: g.Tag, Count: len(g.Members), MyRole: g.Members[meID]}
	for id, role := range g.Members {
		a := s.data.Accounts[id]
		if a == nil {
			continue
		}
		s.ensureSeasonLocked(a)
		out.Points += a.Points
		if withMembers {
			out.Members = append(out.Members, guildMemberOut{ID: a.ID, Username: a.Username, DisplayName: a.DisplayName, Role: role, Points: a.Points, Tier: rankTier(a.Points)})
		}
	}
	roleRank := map[string]int{"leader": 0, "officer": 1, "member": 2}
	sort.Slice(out.Members, func(i, j int) bool {
		if roleRank[out.Members[i].Role] != roleRank[out.Members[j].Role] {
			return roleRank[out.Members[i].Role] < roleRank[out.Members[j].Role]
		}
		if out.Members[i].Points != out.Members[j].Points {
			return out.Members[i].Points > out.Members[j].Points
		}
		return out.Members[i].Username < out.Members[j].Username
	})
	return out
}

// profileLocked: profil akun + guild sendiri + papan rank + papan guild.
func (s *socialStore) profileLocked(me *socialAccount) map[string]any {
	type row struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		GuildTag    string `json:"guildTag,omitempty"`
		Points      int    `json:"points"`
		Tier        string `json:"tier"`
		Wins        int    `json:"wins"`
		Losses      int    `json:"losses"`
		Draws       int    `json:"draws"`
		Matches     int    `json:"matches"`
	}
	rows := []row{}
	for _, a := range s.data.Accounts {
		s.ensureSeasonLocked(a)
		tag := ""
		if g := s.data.Guilds[a.GuildID]; g != nil {
			tag = g.Tag
		}
		rows = append(rows, row{a.Username, a.DisplayName, tag, a.Points, rankTier(a.Points), a.Wins, a.Losses, a.Draws, a.Matches})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Points != rows[j].Points {
			return rows[i].Points > rows[j].Points
		}
		if rows[i].Wins != rows[j].Wins {
			return rows[i].Wins > rows[j].Wins
		}
		return rows[i].Username < rows[j].Username
	})
	if len(rows) > 50 {
		rows = rows[:50]
	}
	guilds := []guildOut{}
	for _, g := range s.data.Guilds {
		guilds = append(guilds, s.guildOutLocked(g, "", false))
	}
	sort.Slice(guilds, func(i, j int) bool {
		if guilds[i].Points != guilds[j].Points {
			return guilds[i].Points > guilds[j].Points
		}
		return guilds[i].Tag < guilds[j].Tag
	})
	if len(guilds) > 50 {
		guilds = guilds[:50]
	}
	out := map[string]any{
		"ok": true, "enabled": true, "season": s.season,
		"leaderboard": rows, "guilds": guilds, "account": nil, "guild": nil,
	}
	if me != nil {
		if a := s.data.Accounts[me.ID]; a != nil {
			s.ensureSeasonLocked(a)
			out["account"] = map[string]any{
				"id": a.ID, "username": a.Username, "displayName": a.DisplayName,
				"points": a.Points, "tier": rankTier(a.Points), "wins": a.Wins,
				"losses": a.Losses, "draws": a.Draws, "matches": a.Matches,
			}
			if g := s.data.Guilds[a.GuildID]; g != nil {
				out["guild"] = s.guildOutLocked(g, a.ID, true)
			}
		}
	}
	return out
}

func (s *socialStore) profile(me *socialAccount) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profileLocked(me)
}

// findGuestPlayer mencari pemain guest (ID + token) di ruang mana pun:
// pemain yang sedang main di ruang solo, teman, atau matchmaking juga bisa
// meng-upgrade akunnya, bukan hanya yang ada di ruang publik.
func findGuestPlayer(primary *Game, id, token string) (*Game, *Player) {
	if id == "" || token == "" {
		return nil, nil
	}
	check := func(g *Game) *Player {
		if g == nil {
			return nil
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		if p, ok := g.authPlayerLocked(id, token); ok {
			return p
		}
		return nil
	}
	if p := check(primary); p != nil {
		return primary, p
	}
	for _, g := range allRoomGames() {
		if g == primary {
			continue
		}
		if p := check(g); p != nil {
			return g, p
		}
	}
	return nil, nil
}

// registerSocialRoutes memasang endpoint /social/*. Saat nonaktif hanya
// status yang menjawab (enabled:false); sisanya 404 agar tidak ada permukaan
// akun yang bisa dipakai sebelum aktivasi.
func registerSocialRoutes(mux *http.ServeMux, s *socialStore, game *Game) {
	guard := func(w http.ResponseWriter, r *http.Request) bool {
		if !s.enabled {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "enabled": false, "msg": "Fitur akun belum diaktifkan."})
			return false
		}
		if r.Method == http.MethodPost && r.Header.Get("X-DM-Client") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "msg": "Permintaan tidak sah."})
			return false
		}
		return true
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(v); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return false
		}
		return true
	}

	mux.HandleFunc("/social/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": s.enabled, "season": s.season})
	})
	mux.HandleFunc("/social/me", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, s.profile(s.accountFromRequest(r)))
	})
	// Daftar akun baru / upgrade guest yang sedang main. Upgrade wajib
	// membuktikan token guest aktif, jadi akun terikat ke pemain itu.
	mux.HandleFunc("/social/register", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		var in struct {
			Username    string `json:"username"`
			DisplayName string `json:"displayName"`
			Password    string `json:"password"`
			GuestID     string `json:"guestId"`
			GuestToken  string `json:"guestToken"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !s.allow("register|"+clientIP(r), 5, time.Hour) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu banyak pendaftaran, coba lagi nanti."})
			return
		}
		username := strings.TrimSpace(in.Username)
		if !usernameRe.MatchString(username) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Username 3-16 huruf/angka/garis bawah."})
			return
		}
		if len(in.Password) < 10 || len(in.Password) > 72 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Kata sandi minimal 10 karakter."})
			return
		}
		display := cleanPlayerName(in.DisplayName)
		if display == "Tamu" {
			display = cleanPlayerName(username)
		}
		var guest *Player
		var guestGame *Game
		if in.GuestID != "" || in.GuestToken != "" {
			guestGame, guest = findGuestPlayer(game, in.GuestID, in.GuestToken)
			if guest == nil {
				writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "msg": "Sesi guest tidak sah, masuk main dulu lalu upgrade."})
				return
			}
		}
		salt, hash := hashPassword(in.Password)
		s.mu.Lock()
		if _, taken := s.data.ByName[strings.ToLower(username)]; taken {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "msg": "Username sudah dipakai."})
			return
		}
		a := &socialAccount{
			ID: "a" + randomHex(8), Username: username, DisplayName: display,
			PassSalt: salt, PassHash: hash, PassIter: socialPassIter,
			CreatedAt: time.Now(), Season: s.season,
		}
		s.data.Accounts[a.ID] = a
		s.data.ByName[strings.ToLower(username)] = a.ID
		err := s.saveLocked()
		s.mu.Unlock()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Gagal menyimpan akun."})
			return
		}
		if guest != nil && guestGame != nil {
			guestGame.mu.Lock()
			guest.accountID = a.ID
			guest.guildTag = ""
			guestGame.mu.Unlock()
		}
		if err := s.setSessionCookie(w, r, a.ID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Akun dibuat, sesi gagal. Silakan masuk."})
			return
		}
		writeJSON(w, http.StatusOK, s.profile(a))
	})
	mux.HandleFunc("/social/login", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		var in struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !s.allow("login|"+clientIP(r)+"|"+strings.ToLower(strings.TrimSpace(in.Username)), 10, 10*time.Minute) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu banyak percobaan masuk, tunggu sebentar."})
			return
		}
		s.mu.Lock()
		var a *socialAccount
		if id := s.data.ByName[strings.ToLower(strings.TrimSpace(in.Username))]; id != "" {
			a = s.data.Accounts[id]
		}
		s.mu.Unlock()
		// Pesan sama untuk username salah / sandi salah (tidak membocorkan akun).
		if a == nil || !checkPassword(a, in.Password) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "Username atau kata sandi salah."})
			return
		}
		if err := s.setSessionCookie(w, r, a.ID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Sesi gagal dibuat."})
			return
		}
		writeJSON(w, http.StatusOK, s.profile(a))
	})
	mux.HandleFunc("/social/logout", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		if c, err := r.Cookie(socialCookieName); err == nil {
			s.mu.Lock()
			delete(s.data.Sessions, tokenHash(c.Value))
			_ = s.saveLocked()
			s.mu.Unlock()
		}
		http.SetCookie(w, &http.Cookie{Name: socialCookieName, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1, Secure: s.secure || r.TLS != nil})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "msg": "Sudah keluar."})
	})
	mux.HandleFunc("/social/guild/create", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		me := s.accountFromRequest(r)
		if me == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "Masuk akun dulu."})
			return
		}
		var in struct {
			Name string `json:"name"`
			Tag  string `json:"tag"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !s.allow("guildcreate|"+me.ID, 3, 24*time.Hour) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu sering membuat guild."})
			return
		}
		name := strings.Join(strings.Fields(in.Name), " ")
		tag := strings.ToUpper(strings.TrimSpace(in.Tag))
		if !guildNameRe.MatchString(name) || containsLink(name) || containsKataKasar(normChat(name)) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Nama guild 3-24 karakter sopan."})
			return
		}
		if !guildTagRe.MatchString(tag) || containsKataKasar(normChat(tag)) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Tag guild 2-5 huruf/angka."})
			return
		}
		s.mu.Lock()
		a := s.data.Accounts[me.ID]
		if a == nil || a.GuildID != "" {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "msg": "Kamu sudah punya guild, keluar dulu."})
			return
		}
		if _, taken := s.data.ByTag[tag]; taken {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "msg": "Tag guild sudah dipakai."})
			return
		}
		g := &socialGuild{ID: "g" + randomHex(8), Name: name, Tag: tag, CreatedAt: time.Now(), Members: map[string]string{a.ID: "leader"}}
		s.data.Guilds[g.ID] = g
		s.data.ByTag[tag] = g.ID
		a.GuildID = g.ID
		err := s.saveLocked()
		s.mu.Unlock()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Gagal menyimpan guild."})
			return
		}
		writeJSON(w, http.StatusOK, s.profile(me))
	})
	mux.HandleFunc("/social/guild/join", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		me := s.accountFromRequest(r)
		if me == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "Masuk akun dulu."})
			return
		}
		var in struct {
			Tag string `json:"tag"`
		}
		if !decode(w, r, &in) {
			return
		}
		tag := strings.ToUpper(strings.TrimSpace(in.Tag))
		s.mu.Lock()
		a := s.data.Accounts[me.ID]
		g := s.data.Guilds[s.data.ByTag[tag]]
		switch {
		case a == nil:
			s.mu.Unlock()
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "Akun tidak ditemukan."})
			return
		case a.GuildID != "":
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "msg": "Kamu sudah punya guild, keluar dulu."})
			return
		case g == nil:
			s.mu.Unlock()
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "msg": "Guild dengan tag itu tidak ada."})
			return
		case len(g.Members) >= socialGuildMax:
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "msg": "Guild sudah penuh (30 anggota)."})
			return
		}
		g.Members[a.ID] = "member"
		a.GuildID = g.ID
		err := s.saveLocked()
		s.mu.Unlock()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Gagal menyimpan."})
			return
		}
		writeJSON(w, http.StatusOK, s.profile(me))
	})
	mux.HandleFunc("/social/guild/leave", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		me := s.accountFromRequest(r)
		if me == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "Masuk akun dulu."})
			return
		}
		s.mu.Lock()
		a := s.data.Accounts[me.ID]
		g := (*socialGuild)(nil)
		if a != nil {
			g = s.data.Guilds[a.GuildID]
		}
		if a == nil || g == nil {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "msg": "Kamu belum punya guild."})
			return
		}
		if g.Members[a.ID] == "leader" && len(g.Members) > 1 {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "msg": "Pemimpin harus menyerahkan kepemimpinan dulu."})
			return
		}
		delete(g.Members, a.ID)
		a.GuildID = ""
		if len(g.Members) == 0 {
			delete(s.data.Guilds, g.ID)
			delete(s.data.ByTag, g.Tag)
		}
		err := s.saveLocked()
		s.mu.Unlock()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Gagal menyimpan."})
			return
		}
		writeJSON(w, http.StatusOK, s.profile(me))
	})
	// Aksi anggota: kick | promote | demote | transfer | disband.
	// Pemimpin: semua. Perwira: hanya mengeluarkan anggota biasa.
	mux.HandleFunc("/social/guild/member", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		me := s.accountFromRequest(r)
		if me == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "msg": "Masuk akun dulu."})
			return
		}
		var in struct {
			AccountID string `json:"accountId"`
			Action    string `json:"action"`
		}
		if !decode(w, r, &in) {
			return
		}
		s.mu.Lock()
		a := s.data.Accounts[me.ID]
		g := (*socialGuild)(nil)
		if a != nil {
			g = s.data.Guilds[a.GuildID]
		}
		if a == nil || g == nil {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "msg": "Kamu belum punya guild."})
			return
		}
		myRole, targetRole := g.Members[a.ID], g.Members[in.AccountID]
		fail := func(status int, msg string) {
			s.mu.Unlock()
			writeJSON(w, status, map[string]any{"ok": false, "msg": msg})
		}
		switch in.Action {
		case "disband":
			if myRole != "leader" {
				fail(http.StatusForbidden, "Hanya pemimpin yang bisa membubarkan guild.")
				return
			}
			for id := range g.Members {
				if m := s.data.Accounts[id]; m != nil {
					m.GuildID = ""
				}
			}
			delete(s.data.Guilds, g.ID)
			delete(s.data.ByTag, g.Tag)
		case "kick":
			if targetRole == "" || in.AccountID == a.ID {
				fail(http.StatusBadRequest, "Anggota tidak ditemukan.")
				return
			}
			if !(myRole == "leader" || (myRole == "officer" && targetRole == "member")) {
				fail(http.StatusForbidden, "Kamu tidak berhak mengeluarkan anggota itu.")
				return
			}
			delete(g.Members, in.AccountID)
			if m := s.data.Accounts[in.AccountID]; m != nil {
				m.GuildID = ""
			}
		case "promote", "demote", "transfer":
			if myRole != "leader" || targetRole == "" || in.AccountID == a.ID {
				fail(http.StatusForbidden, "Hanya pemimpin yang bisa mengatur peran.")
				return
			}
			switch in.Action {
			case "promote":
				if targetRole != "member" {
					fail(http.StatusConflict, "Anggota itu bukan anggota biasa.")
					return
				}
				g.Members[in.AccountID] = "officer"
			case "demote":
				if targetRole != "officer" {
					fail(http.StatusConflict, "Anggota itu bukan perwira.")
					return
				}
				g.Members[in.AccountID] = "member"
			case "transfer":
				g.Members[a.ID] = "officer"
				g.Members[in.AccountID] = "leader"
			}
		default:
			fail(http.StatusBadRequest, "Aksi tidak dikenal.")
			return
		}
		err := s.saveLocked()
		s.mu.Unlock()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Gagal menyimpan."})
			return
		}
		writeJSON(w, http.StatusOK, s.profile(me))
	})
}
