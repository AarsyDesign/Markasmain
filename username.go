package main

// Username unik Dua Markas saja.
//
// Setiap pemain Dua Markas mendapat username unik khusus game ini,
// bukan identitas platform Markas Main dan bukan untuk game submit orang. Guest yang belum memilih nama
// otomatis mendapat username sementara berbentuk Tamu_XXXXXX. User juga
// bisa mengklaim username pilihannya sendiri (3-16 huruf/angka/_).
//
// Ini BUKAN akun publik: tidak ada kata sandi, tidak ada sesi akun, dan
// akun/guild/rank publik tetap nonaktif menunggu HTTPS. Kepemilikan
// dibuktikan kunci pemilik acak yang disimpan perangkat user sendiri
// (localStorage); server hanya menyimpan hash-nya. Registri sementara
// hidup di memori server staging: klaim diperpanjang tiap dipakai dan
// kedaluwarsa bila lama tidak dipakai, jadi username tidak terkunci
// selamanya oleh guest yang hilang. Klaim permanen menyusul bersama
// akun publik sesudah HTTPS + data persisten siap.

import (
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	usernameGuestTTL   = 30 * 24 * time.Hour
	usernameClaimTTL   = 90 * 24 * time.Hour
	usernameMaxEntries = 10000
)

var (
	ownerKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{24,128}$`)
	// Nama yang tidak boleh diklaim user biasa: peran sistem/merek.
	usernameReserved = map[string]bool{
		"admin": true, "administrator": true, "moderator": true, "mod": true,
		"system": true, "sistem": true, "official": true, "resmi": true,
		"markasmain": true, "markas_main": true, "duamarkas": true,
		"dua_markas": true, "bot": true, "guest": true, "tamu": true,
	}
)

type usernameEntry struct {
	Username  string    `json:"username"`
	OwnerHash string    `json:"ownerHash"`
	Guest     bool      `json:"guest"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type usernameRegistry struct {
	mu      sync.Mutex
	byLower map[string]*usernameEntry
	byOwner map[string]*usernameEntry
	path    string // DM_USERNAME_FILE; kosong = memori saja (uji lokal)
}

// newUsernameRegistry memuat registri persisten bila DM_USERNAME_FILE
// terpasang, supaya username unik bertahan sesudah restart server.
// File rusak tidak mematikan game: registri mulai kosong dan perangkat
// mengklaim ulang nama yang sama dengan kunci pemiliknya.
func newUsernameRegistry() *usernameRegistry {
	r := &usernameRegistry{
		byLower: map[string]*usernameEntry{},
		byOwner: map[string]*usernameEntry{},
		path:    os.Getenv("DM_USERNAME_FILE"),
	}
	if r.path == "" {
		return r
	}
	b, err := os.ReadFile(r.path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Println("username: baca data persisten gagal, mulai kosong:", err)
		}
		return r
	}
	var list []*usernameEntry
	if err := json.Unmarshal(b, &list); err != nil {
		fmt.Println("username: data persisten rusak, mulai kosong:", err)
		return r
	}
	now := time.Now()
	for _, e := range list {
		if e == nil || e.Username == "" || e.OwnerHash == "" || now.After(e.ExpiresAt) {
			continue
		}
		if _, taken := r.byLower[strings.ToLower(e.Username)]; taken {
			continue
		}
		r.byLower[strings.ToLower(e.Username)] = e
		r.byOwner[e.OwnerHash] = e
	}
	return r
}

// saveLocked menulis registri atomik izin 0600. Kegagalan simpan tidak
// menggagalkan klaim; hanya dicatat, klaim tetap hidup di memori.
func (r *usernameRegistry) saveLocked() {
	if r.path == "" {
		return
	}
	list := make([]*usernameEntry, 0, len(r.byLower))
	for _, e := range r.byLower {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Username < list[j].Username })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	dir := filepath.Dir(r.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Println("username: simpan gagal:", err)
		return
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		fmt.Println("username: simpan gagal:", err)
		return
	}
	if err := os.Rename(tmp, r.path); err != nil {
		fmt.Println("username: simpan gagal:", err)
	}
}

var usernames = newUsernameRegistry()

var (
	usernameClaimLimiter = newIPLimiter(30, time.Hour)
	usernameCheckLimiter = newIPLimiter(120, time.Hour)
)

func ownerHashOf(ownerKey string) string {
	sum := sha256.Sum256([]byte(ownerKey))
	return hex.EncodeToString(sum[:])
}

// validateUsername memeriksa format + kata terlarang. Mengembalikan
// pesan kesalahan bahasa polos, kosong bila sah.
func validateUsername(name string) string {
	if !usernameRe.MatchString(name) {
		return "Username 3-16 huruf, angka, atau garis bawah, tanpa spasi."
	}
	if usernameReserved[strings.ToLower(name)] {
		return "Username itu dicadangkan, pilih nama lain."
	}
	if containsKataKasar(normChat(name)) || containsLink(name) {
		return "Username itu tidak boleh dipakai, pilih nama lain."
	}
	return ""
}

func (r *usernameRegistry) purgeLocked(now time.Time) {
	for lower, e := range r.byLower {
		if now.After(e.ExpiresAt) {
			delete(r.byLower, lower)
			if r.byOwner[e.OwnerHash] == e {
				delete(r.byOwner, e.OwnerHash)
			}
		}
	}
}

func (r *usernameRegistry) removeLocked(e *usernameEntry) {
	delete(r.byLower, strings.ToLower(e.Username))
	if r.byOwner[e.OwnerHash] == e {
		delete(r.byOwner, e.OwnerHash)
	}
}

func (r *usernameRegistry) putLocked(e *usernameEntry) {
	r.byLower[strings.ToLower(e.Username)] = e
	r.byOwner[e.OwnerHash] = e
	r.saveLocked()
}

// suggestionLocked mencari varian bebas dari nama yang sudah dipakai.
func (r *usernameRegistry) suggestionLocked(base string) string {
	base = strings.TrimRight(base, "_")
	if len(base) > 12 {
		base = base[:12]
	}
	for i := 0; i < 40; i++ {
		cand := fmt.Sprintf("%s_%s", base, randomDigits(3))
		if _, taken := r.byLower[strings.ToLower(cand)]; !taken && validateUsername(cand) == "" {
			return cand
		}
	}
	return ""
}

func randomDigits(n int) string {
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		return fmt.Sprintf("%0*d", n, time.Now().UnixNano()%1000)
	}
	out := make([]byte, n)
	for i, v := range b {
		out[i] = '0' + v%10
	}
	return string(out)
}

const guestAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789" // tanpa I/L/O/0/1 yang mirip

func randomGuestSuffix(n int) string {
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		return randomDigits(n)
	}
	out := make([]byte, n)
	for i, v := range b {
		out[i] = guestAlphabet[int(v)%len(guestAlphabet)]
	}
	return string(out)
}

// claim mengklaim username pilihan untuk pemilik kunci ini. Pemilik yang
// sama boleh memperpanjang klaimnya atau ganti nama (nama lama bebas
// lagi). Nama milik orang lain ditolak dengan saran varian bebas.
func (r *usernameRegistry) claim(ownerKey, desired string, now time.Time) (entry *usernameEntry, suggestion, msg string) {
	if !ownerKeyRe.MatchString(ownerKey) {
		return nil, "", "Kunci pemilik tidak sah, muat ulang halaman."
	}
	desired = strings.TrimSpace(desired)
	if bad := validateUsername(desired); bad != "" {
		return nil, "", bad
	}
	hash := ownerHashOf(ownerKey)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.purgeLocked(now)
	if cur := r.byOwner[hash]; cur != nil && strings.EqualFold(cur.Username, desired) {
		cur.Username = desired
		cur.Guest = false
		cur.ExpiresAt = now.Add(usernameClaimTTL)
		r.saveLocked()
		return cur, "", ""
	}
	if taken := r.byLower[strings.ToLower(desired)]; taken != nil && taken.OwnerHash != hash {
		return nil, r.suggestionLocked(desired), "Username @" + desired + " sudah dipakai user lain."
	}
	if cur := r.byOwner[hash]; cur != nil {
		r.removeLocked(cur) // ganti nama: nama lama bebas lagi
	} else if len(r.byLower) >= usernameMaxEntries {
		return nil, "", "Registri username penuh, coba lagi nanti."
	}
	e := &usernameEntry{Username: desired, OwnerHash: hash, Guest: false, ExpiresAt: now.Add(usernameClaimTTL)}
	r.putLocked(e)
	return e, "", ""
}

// guest memberi username sementara unik. Pemilik yang sama selalu
// mendapat username yang sama lagi (diperpanjang), jadi leaderboard
// perangkat itu konsisten antar kunjungan.
func (r *usernameRegistry) guest(ownerKey string, now time.Time) (entry *usernameEntry, msg string) {
	if !ownerKeyRe.MatchString(ownerKey) {
		return nil, "Kunci pemilik tidak sah, muat ulang halaman."
	}
	hash := ownerHashOf(ownerKey)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.purgeLocked(now)
	if cur := r.byOwner[hash]; cur != nil {
		if cur.Guest {
			cur.ExpiresAt = now.Add(usernameGuestTTL)
		} else {
			cur.ExpiresAt = now.Add(usernameClaimTTL)
		}
		r.saveLocked()
		return cur, ""
	}
	if len(r.byLower) >= usernameMaxEntries {
		return nil, "Registri username penuh, coba lagi nanti."
	}
	for i := 0; i < 60; i++ {
		name := "Tamu_" + randomGuestSuffix(6)
		if _, taken := r.byLower[strings.ToLower(name)]; taken {
			continue
		}
		e := &usernameEntry{Username: name, OwnerHash: hash, Guest: true, ExpiresAt: now.Add(usernameGuestTTL)}
		r.putLocked(e)
		return e, ""
	}
	return nil, "Gagal membuat username sementara, coba lagi."
}

// verify membuktikan username ini milik kunci pemilik ini, sekaligus
// memperpanjang masa klaimnya. Dipakai saat masuk main/antrean.
func (r *usernameRegistry) verify(ownerKey, username string, now time.Time) bool {
	if !ownerKeyRe.MatchString(ownerKey) || !usernameRe.MatchString(username) {
		return false
	}
	hash := ownerHashOf(ownerKey)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.purgeLocked(now)
	e := r.byLower[strings.ToLower(username)]
	if e == nil || e.OwnerHash != hash {
		return false
	}
	if e.Guest {
		e.ExpiresAt = now.Add(usernameGuestTTL)
	} else {
		e.ExpiresAt = now.Add(usernameClaimTTL)
	}
	r.saveLocked()
	return true
}

// available: bebas, atau sudah milik pemilik ini sendiri (mine).
func (r *usernameRegistry) available(ownerKey, username string, now time.Time) (ok, mine bool, suggestion string) {
	if bad := validateUsername(username); bad != "" {
		return false, false, ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.purgeLocked(now)
	e := r.byLower[strings.ToLower(username)]
	if e == nil {
		return true, false, ""
	}
	if ownerKeyRe.MatchString(ownerKey) && e.OwnerHash == ownerHashOf(ownerKey) {
		return true, true, ""
	}
	return false, false, r.suggestionLocked(username)
}

func (r *usernameRegistry) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.purgeLocked(time.Now())
	return len(r.byLower)
}

// resolveJoinName menentukan nama tampil pemain yang masuk: username
// terverifikasi miliknya, atau username sementara unik baru untuk
// client lama tanpa kunci pemilik. Nama bebas duplikat tidak lagi
// diterima sebagai identitas.
func resolveJoinName(username, ownerKey string) (name string, ok bool) {
	username = strings.TrimSpace(username)
	if username != "" || ownerKey != "" {
		if usernames.verify(ownerKey, username, time.Now()) {
			return username, true
		}
		return "", false
	}
	// Client lama: beri username sementara unik sekali pakai.
	e, msg := usernames.guest(randomHex(24), time.Now())
	if msg != "" || e == nil {
		return "", false
	}
	return e.Username, true
}

func usernameResponse(e *usernameEntry) map[string]any {
	return map[string]any{
		"ok": true, "username": e.Username, "guest": e.Guest,
		"temporary": true, "accountPublic": false,
		"expiresAt": e.ExpiresAt.Format(time.RFC3339),
	}
}

func registerUsernameRoutes(mux *http.ServeMux) {
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(v); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Permintaan tidak terbaca, coba lagi."})
			return false
		}
		return true
	}
	mux.HandleFunc("/username/claim", func(w http.ResponseWriter, r *http.Request) {
		if !usernameClaimLimiter.try(clientIP(r), time.Now()) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu banyak klaim username, tunggu sebentar."})
			return
		}
		var in struct {
			Username string `json:"username"`
			OwnerKey string `json:"ownerKey"`
		}
		if !decode(w, r, &in) {
			return
		}
		e, suggestion, msg := usernames.claim(in.OwnerKey, in.Username, time.Now())
		if msg != "" {
			status := http.StatusBadRequest
			if suggestion != "" || strings.Contains(msg, "sudah dipakai") {
				status = http.StatusConflict
			}
			writeJSON(w, status, map[string]any{"ok": false, "msg": msg, "suggestion": suggestion})
			return
		}
		writeJSON(w, http.StatusOK, usernameResponse(e))
	})
	mux.HandleFunc("/username/guest", func(w http.ResponseWriter, r *http.Request) {
		if !usernameClaimLimiter.try(clientIP(r), time.Now()) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu banyak permintaan username, tunggu sebentar."})
			return
		}
		var in struct {
			OwnerKey string `json:"ownerKey"`
		}
		if !decode(w, r, &in) {
			return
		}
		e, msg := usernames.guest(in.OwnerKey, time.Now())
		if msg != "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": msg})
			return
		}
		writeJSON(w, http.StatusOK, usernameResponse(e))
	})
	mux.HandleFunc("/username/check", func(w http.ResponseWriter, r *http.Request) {
		if !usernameCheckLimiter.try(clientIP(r), time.Now()) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "msg": "Terlalu banyak cek username, tunggu sebentar."})
			return
		}
		var in struct {
			Username string `json:"username"`
			OwnerKey string `json:"ownerKey"`
		}
		if !decode(w, r, &in) {
			return
		}
		username := strings.TrimSpace(in.Username)
		if bad := validateUsername(username); bad != "" {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": false, "msg": bad})
			return
		}
		ok, mine, suggestion := usernames.available(in.OwnerKey, username, time.Now())
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": ok, "mine": mine, "suggestion": suggestion})
	})
}
