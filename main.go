// Game Dua Markas — prototipe MMORPG browser kecil.
// Dua kubu, markas masing-masing, serang kristal lawan, rebut caravan tengah.
// Server otoritatif, SSE untuk state, POST untuk input. Tanpa dependensi.
package main

import (
	"bytes"
	"compress/gzip"
	crand "crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var indexHTML []byte

//go:embed basecamp.html
var basecampHTML []byte

//go:embed detail.html
var detailHTML []byte

//go:embed submit-page.html
var submitPageHTML []byte

//go:embed cover-dua-markas.jpg
var coverDuaMarkasJPG []byte

//go:embed cover-delta-muara.jpg
var coverDeltaMuaraJPG []byte

//go:embed cover-mini-bos.jpg
var coverMiniBosJPG []byte

//go:embed preview-lembah.jpg
var previewLembahJPG []byte

//go:embed preview-delta.jpg
var previewDeltaJPG []byte

//go:embed atlas.png
var atlasPNG []byte

//go:embed skill-icons.webp
var skillIconsWEBP []byte

//go:embed lb-icons.png
var lbIconsPNG []byte

//go:embed mode-solo.webp
var modeSoloWEBP []byte

//go:embed mode-matchmaking.webp
var modeMatchmakingWEBP []byte

//go:embed mode-custom.webp
var modeCustomWEBP []byte

//go:embed logo-markas-main.png
var logoMarkasMainPNG []byte

//go:embed logo-markas-main-192.png
var logoMarkasMain192PNG []byte

//go:embed og-preview.jpg
var ogPreviewJPG []byte

//go:embed favicon.ico
var faviconICO []byte

//go:embed manifest.webmanifest
var manifestWebmanifest []byte

//go:embed sw.js
var serviceWorkerJS []byte

var indexGzip []byte
var indexETag string
var basecampGzip []byte
var basecampETag string
var detailGzip []byte
var detailETag string
var submitPageGzip []byte
var submitPageETag string
var atlasETag string
var coverETags = map[string]string{}

func gzipBytes(data []byte) []byte {
	var b bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	zw.Write(data)
	zw.Close()
	return b.Bytes()
}

func etagFor(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

func init() {
	indexGzip = gzipBytes(indexHTML)
	indexETag = etagFor(indexHTML)
	basecampGzip = gzipBytes(basecampHTML)
	basecampETag = etagFor(basecampHTML)
	detailGzip = gzipBytes(detailHTML)
	detailETag = etagFor(detailHTML)
	submitPageGzip = gzipBytes(submitPageHTML)
	submitPageETag = etagFor(submitPageHTML)
	atlasETag = etagFor(atlasPNG)
	coverETags["/cover-dua-markas.jpg"] = etagFor(coverDuaMarkasJPG)
	coverETags["/cover-delta-muara.jpg"] = etagFor(coverDeltaMuaraJPG)
	coverETags["/cover-mini-bos.jpg"] = etagFor(coverMiniBosJPG)
	coverETags["/preview-lembah.jpg"] = etagFor(previewLembahJPG)
	coverETags["/preview-delta.jpg"] = etagFor(previewDeltaJPG)
	coverETags["/skill-icons.webp"] = etagFor(skillIconsWEBP)
	coverETags["/lb-icons.png"] = etagFor(lbIconsPNG)
	coverETags["/mode-solo.webp"] = etagFor(modeSoloWEBP)
	coverETags["/mode-matchmaking.webp"] = etagFor(modeMatchmakingWEBP)
	coverETags["/mode-custom.webp"] = etagFor(modeCustomWEBP)
	coverETags["/logo-markas-main.png"] = etagFor(logoMarkasMainPNG)
	coverETags["/logo-markas-main-192.png"] = etagFor(logoMarkasMain192PNG)
	coverETags["/og-preview.jpg"] = etagFor(ogPreviewJPG)
	coverETags["/favicon.ico"] = etagFor(faviconICO)
}

func serveBrandAsset(w http.ResponseWriter, r *http.Request, data []byte, contentType string) {
	etag := coverETags[r.URL.Path]
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Write(data)
}

func serveHTMLPage(w http.ResponseWriter, r *http.Request, html, gz []byte, etag string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)
	w.Header().Set("Vary", "Accept-Encoding")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if wantsGzip(r) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(gz)
		return
	}
	w.Write(html)
}

func serveCoverJPG(w http.ResponseWriter, r *http.Request, data []byte) {
	etag := coverETags[r.URL.Path]
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Write(data)
}

func wantsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

const (
	// Dua map organik 2600x1600, BUKAN tiga lane: jejak melengkung antar
	// landmark, sungai berliku/bercabang, penyeberangan jembatan+arungan.
	// Semua geometri simetri putar 180 derajat agar adil dua kubu.
	// Map 0 "Lembah Dua Gerbang": markas barat-utara vs timur-selatan,
	// sungai S, Pasar Rempah + Desa Domba, Arungan Emas di tengah.
	// Map 1 "Delta Muara Kembar": markas barat-daya vs timur-laut,
	// sungai bercabang delta, Kampung Nelayan + Pasar Muara, Pulau Titian.
	worldW, worldH = 2600.0, 1600.0
	teamSize       = 5 // total per kubu termasuk bot
	playerSpeed    = 205.0
	botSpeed       = 192.0
	attackRange    = 86.0
	structRange    = 105.0
	riverHalf      = 48.0
)

// Pohon hutan penghalang: rumpun organik, menjauhi jejak/sungai/pos/zona,
// pasangan simetri putar 180 derajat (koordinat sama dengan client via /mapdata).
var trees = [][2]float64{{413, 187}, {2187, 1413}, {747, 1422}, {1853, 178}, {618, 1357}, {1982, 243}, {767, 1170}, {1833, 430}, {649, 700}, {1951, 900}, {884, 1418}, {1716, 182}, {1083, 1354}, {1517, 246}, {687, 1394}, {1913, 206}, {525, 161}, {2075, 1439}, {428, 1341}, {2172, 259}, {885, 932}, {1715, 668}, {849, 778}, {1751, 822}, {200, 922}, {2400, 678}, {302, 971}, {2298, 629}, {301, 1052}, {2299, 548}, {362, 1062}, {2238, 538}, {963, 1374}, {1637, 226}, {508, 247}, {2092, 1353}, {654, 799}, {1946, 801}, {814, 1409}, {1786, 191}, {708, 735}, {1892, 865}, {1068, 155}, {1532, 1445}, {252, 1196}, {2348, 404}, {355, 1322}, {2245, 278}, {1052, 1442}, {1548, 158}, {1158, 984}, {1442, 616}, {274, 885}, {2326, 715}, {480, 1314}, {2120, 286}, {167, 1193}, {2433, 407}, {1097, 853}, {1503, 747}, {225, 828}, {2375, 772}, {769, 743}, {1831, 857}, {895, 871}, {1705, 729}, {528, 1378}, {2072, 222}, {1126, 1415}, {1474, 185}, {341, 1172}, {2259, 428}, {1183, 1107}, {1417, 493}, {938, 1447}, {1662, 153}, {1130, 1144}, {1470, 456}, {545, 1291}, {2055, 309}, {252, 1440}, {2348, 160}, {862, 993}, {1738, 607}, {238, 1361}, {2362, 239}, {235, 1136}, {2365, 464}, {425, 1215}, {2175, 385}, {477, 195}, {2123, 1405}, {956, 881}, {1644, 719}, {336, 1231}, {2264, 369}, {1190, 1362}, {1410, 238}, {245, 1071}, {2355, 529}, {333, 170}, {2267, 1430}, {242, 994}, {2358, 606}}
var trees2 = [][2]float64{{403, 647}, {2197, 953}, {375, 535}, {2225, 1065}, {504, 656}, {2096, 944}, {398, 479}, {2202, 1121}, {753, 551}, {1847, 1049}, {501, 498}, {2099, 1102}, {896, 785}, {1704, 815}, {943, 745}, {1657, 855}, {421, 586}, {2179, 1014}, {268, 255}, {2332, 1345}, {992, 828}, {1608, 772}, {519, 583}, {2081, 1017}, {975, 632}, {1625, 968}, {421, 347}, {2179, 1253}, {488, 740}, {2112, 860}, {717, 616}, {1883, 984}, {359, 605}, {2241, 995}, {1192, 446}, {1408, 1154}, {355, 695}, {2245, 905}, {646, 1359}, {1954, 241}, {324, 502}, {2276, 1098}, {1052, 1448}, {1548, 152}, {1038, 187}, {1562, 1413}, {377, 926}, {2223, 674}, {444, 690}, {2156, 910}, {1161, 161}, {1439, 1439}, {363, 796}, {2237, 804}, {1001, 741}, {1599, 859}, {389, 404}, {2211, 1196}, {341, 879}, {2259, 721}, {399, 745}, {2201, 855}, {465, 432}, {2135, 1168}, {926, 841}, {1674, 759}, {1254, 188}, {1346, 1412}, {446, 815}, {2154, 785}, {945, 685}, {1655, 915}, {280, 694}, {2320, 906}, {254, 469}, {2346, 1131}, {430, 220}, {2170, 1380}, {342, 255}, {2258, 1345}, {873, 396}, {1727, 1204}, {472, 549}, {2128, 1051}, {949, 1437}, {1651, 163}, {268, 401}, {2332, 1199}}

type pt [2]float64

var mapBases = [2][2]pt{{{300, 470}, {2300, 1130}}, {{360, 1240}, {2240, 360}}}
var mapTowns = [2][][3]float64{{{930, 300, 145}, {1670, 1300, 145}}, {{620, 300, 145}, {1980, 1300, 145}}}
var mapRivers = [2][][]pt{{{{1120, -60}, {1240, 180}, {1160, 430}, {1330, 650}, {1270, 950}, {1440, 1170}, {1360, 1420}, {1480, 1660}}}, {{{700, -60}, {950, 300}, {1150, 620}, {1300, 800}, {1450, 980}, {1650, 1300}, {1900, 1660}}, {{2050, -60}, {1750, 260}, {1500, 560}, {1300, 800}, {1100, 1040}, {850, 1340}, {550, 1660}}}}
// Penyeberangan sungai (indeks 1 = arungan/pulau tengah, selalu di tengah map).
// Setiap persilangan jalan x sungai punya penyeberangan agar jalur darat tidak
// tiba-tiba melambat di sungai; Delta mendapat dua pasang arungan tambahan
// yang simetri putar 180 derajat: (950,300)/(1650,1300) dan (1706,313)/(894,1287).
var mapCrossings = [2][]pt{{{1202, 300}, {1300, 800}, {1398, 1300}}, {{1020, 430}, {1300, 800}, {1580, 1170}, {950, 300}, {1650, 1300}, {1706, 313}, {894, 1287}}}
var mapCartRoutes = [2][3][]pt{{{{300, 470}, {560, 390}, {800, 330}, {930, 300}, {1202, 300}, {1500, 360}, {1810, 300}, {2080, 430}, {2240, 760}, {2300, 1130}}, {{300, 470}, {610, 560}, {900, 690}, {1120, 760}, {1300, 800}, {1480, 840}, {1700, 910}, {1990, 1040}, {2300, 1130}}, {{300, 470}, {360, 840}, {520, 1170}, {790, 1300}, {1100, 1240}, {1398, 1300}, {1670, 1300}, {1800, 1270}, {2040, 1210}, {2300, 1130}}}, {{{360, 1240}, {620, 1080}, {760, 820}, {900, 560}, {1020, 430}, {1240, 300}, {1560, 300}, {1900, 330}, {2240, 360}}, {{360, 1240}, {700, 1180}, {980, 1020}, {1180, 900}, {1300, 800}, {1420, 700}, {1620, 580}, {1900, 460}, {2240, 360}}, {{360, 1240}, {700, 1270}, {1040, 1300}, {1360, 1300}, {1580, 1170}, {1700, 1040}, {1840, 780}, {1980, 520}, {2240, 360}}}}
var mapRoads = [2][][]pt{{{{300, 470}, {560, 390}, {800, 330}, {930, 300}, {1202, 300}, {1500, 360}, {1810, 300}, {2080, 430}, {2240, 760}, {2300, 1130}}, {{300, 470}, {610, 560}, {900, 690}, {1120, 760}, {1300, 800}, {1480, 840}, {1700, 910}, {1990, 1040}, {2300, 1130}}, {{300, 470}, {360, 840}, {520, 1170}, {790, 1300}, {1100, 1240}, {1398, 1300}, {1670, 1300}, {1800, 1270}, {2040, 1210}, {2300, 1130}}, {{300, 470}, {430, 760}, {650, 980}, {900, 1120}, {1100, 1240}}, {{2300, 1130}, {2170, 840}, {1950, 620}, {1700, 480}, {1500, 360}}, {{930, 300}, {1010, 560}, {1120, 760}}, {{1670, 1300}, {1590, 1040}, {1480, 840}}, {{800, 330}, {760, 620}, {900, 690}}, {{1800, 1270}, {1840, 980}, {1700, 910}}}, {{{360, 1240}, {620, 1080}, {760, 820}, {900, 560}, {1020, 430}, {1240, 300}, {1560, 300}, {1900, 330}, {2240, 360}}, {{360, 1240}, {700, 1180}, {980, 1020}, {1180, 900}, {1300, 800}, {1420, 700}, {1620, 580}, {1900, 460}, {2240, 360}}, {{360, 1240}, {700, 1270}, {1040, 1300}, {1360, 1300}, {1580, 1170}, {1700, 1040}, {1840, 780}, {1980, 520}, {2240, 360}}, {{360, 1240}, {520, 980}, {620, 700}, {620, 300}, {900, 300}, {1240, 300}}, {{2240, 360}, {2080, 620}, {1980, 900}, {1980, 1300}, {1700, 1300}, {1360, 1300}}, {{620, 300}, {900, 560}}, {{1980, 1300}, {1700, 1040}}, {{760, 820}, {980, 1020}}, {{1840, 780}, {1620, 580}}}}
var mapWorkerZones = [2][6]pt{{{650, 250}, {520, 760}, {1020, 1020}, {980, 560}, {760, 880}, {700, 180}}, {{650, 1080}, {520, 1420}, {1050, 950}, {900, 1240}, {820, 1420}, {560, 900}}}
var mapMonsters = [2][7]pt{{{760, 520}, {620, 1080}, {1020, 700}, {1840, 1080}, {1980, 520}, {1580, 900}, {1143, 1276}}, {{700, 900}, {980, 1320}, {1120, 700}, {1900, 700}, {1620, 280}, {1480, 900}, {1491, 1208}}}

func (g *Game) treesList() [][2]float64 {
	if g.mapID == 1 {
		return trees2
	}
	return trees
}
func (g *Game) towns() [][3]float64 { return mapTowns[g.mapID] }
func (g *Game) bridges() [][2]float64 {
	out := make([][2]float64, len(mapCrossings[g.mapID]))
	for i, p := range mapCrossings[g.mapID] {
		out[i] = p
	}
	return out
}
func segDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return dist(px, py, ax+t*dx, ay+t*dy)
}
func polyDist(x, y float64, line []pt) float64 {
	best := 1e18
	for i := 0; i+1 < len(line); i++ {
		if d := segDist(x, y, line[i][0], line[i][1], line[i+1][0], line[i+1][1]); d < best {
			best = d
		}
	}
	return best
}
func (g *Game) riverDist(x, y float64) float64 {
	best := 1e18
	for _, r := range mapRivers[g.mapID] {
		if d := polyDist(x, y, r); d < best {
			best = d
		}
	}
	return best
}

// riverSide: tanda sisi sungai utama (cabang pertama) dari titik terdekat.
func (g *Game) riverSide(x, y float64) int {
	line := mapRivers[g.mapID][0]
	best, sign := 1e18, 0
	for i := 0; i+1 < len(line); i++ {
		a, b := line[i], line[i+1]
		dx, dy := b[0]-a[0], b[1]-a[1]
		t := ((x-a[0])*dx + (y-a[1])*dy) / (dx*dx + dy*dy)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		nx, ny := a[0]+t*dx, a[1]+t*dy
		if d := dist(x, y, nx, ny); d < best {
			best = d
			if dx*(y-ny)-dy*(x-nx) > 0 {
				sign = 1
			} else {
				sign = -1
			}
		}
	}
	return sign
}
func (g *Game) ownSide(x, y float64) int {
	b0 := mapBases[g.mapID][0]
	if g.riverSide(x, y) == g.riverSide(b0[0], b0[1]) {
		return 0
	}
	return 1
}
func (g *Game) baseDir(f int) (float64, float64) {
	bx, by := g.basePos(f)
	dx, dy := worldW/2-bx, worldH/2-by
	d := math.Hypot(dx, dy)
	return dx / d, dy / d
}

// inTown: zona aman+penyembuhan Balai. Elips berpusat di kaki bangunan
// Balai (t[1]+34), sama persis dengan elips emas yang digambar client,
// jadi berdiri di teras/samping Balai benar-benar pulih.
func (g *Game) inTown(x, y float64) bool {
	for _, t := range g.towns() {
		dx, dy := (x-t[0])/162, (y-(t[1]+34))/114
		if dx*dx+dy*dy < 1 {
			return true
		}
	}
	return false
}
func inTown(x, y float64) bool { return (&Game{}).inTown(x, y) }
func (g *Game) onBridge(x, y float64) bool {
	for _, b := range mapCrossings[g.mapID] {
		if dist(x, y, b[0], b[1]) < 125 {
			return true
		}
	}
	return false
}
func (g *Game) inRiverSlow(x, y float64) bool {
	return g.riverDist(x, y) < riverHalf && !g.onBridge(x, y)
}
func inRiverSlow(x, y float64) bool { return (&Game{}).inRiverSlow(x, y) }
func (g *Game) roadBonus() float64 {
	if g.weather == "angin" {
		return 1.32
	}
	return 1.22
}

// roadFactor: di jejak tanah organik (jaringan antar-landmark) +22%.
func (g *Game) roadFactor(x, y float64) float64 {
	for _, r := range mapRoads[g.mapID] {
		if polyDist(x, y, r) <= 52 {
			return g.roadBonus()
		}
	}
	return 1
}
func roadFactor(x, y float64) float64 { return (&Game{}).roadFactor(x, y) }

// routeTarget: tujuan seberang sungai diarahkan ke penyeberangan
// (jembatan/arungan) termurah, supaya bot/pasukan/pekerja tidak
// berenang lambat atau macet. Sudah dekat penyeberangan: langsung.
func (g *Game) routeTarget(x, y, tx, ty float64) (float64, float64) {
	if g.riverDist(x, y) < riverHalf || g.riverDist(tx, ty) < riverHalf {
		return tx, ty
	}
	if g.riverSide(x, y) == g.riverSide(tx, ty) {
		return tx, ty
	}
	bestX, bestY, bestCost := worldW/2, worldH/2, 1e18
	for _, b := range mapCrossings[g.mapID] {
		if c := dist(x, y, b[0], b[1]) + dist(b[0], b[1], tx, ty); c < bestCost {
			bestX, bestY, bestCost = b[0], b[1], c
		}
	}
	if dist(x, y, bestX, bestY) > 70 {
		return bestX, bestY
	}
	return tx, ty
}
func routeTarget(x, y, tx, ty float64) (float64, float64) { return (&Game{}).routeTarget(x, y, tx, ty) }

// steerAroundTrees membelokkan arah gerak menjauhi SEMUA batang pohon dan
// bangunan di depan (bukan hanya yang terdekat): di rumpun hutan rapat,
// menghindar satu pohon saja membuat bot berosilasi di antara dua batang
// dan terlihat mandek. Repulsi dijumlahkan berbobot jarak + komponen
// tangensial searah sisi yang konsisten, jadi bot meluncur mengelilingi
// rumpun, bukan bolak-balik.
func (g *Game) steerAroundTrees(x, y, dx, dy float64) (float64, float64) {
	ax, ay := 0.0, 0.0
	add := func(ox, oy, radius float64) {
		vx, vy := x-ox, y-oy
		d := math.Hypot(vx, vy)
		if d < 1 || d > radius {
			return
		}
		ux, uy := -vx/d, -vy/d // arah ke rintangan
		ahead := dx*ux + dy*uy
		if ahead < 0.25 {
			return // rintangan di samping/belakang tidak perlu dihindari
		}
		w := (1 - d/radius) * ahead
		// Tangensial: belok ke sisi yang menjauhi pusat rintangan.
		px, py := -dy, dx
		if px*ux+py*uy > 0 {
			px, py = -px, -py
		}
		ax += (px*1.15 - ux*0.35) * w
		ay += (py*1.15 - uy*0.35) * w
	}
	for _, t := range g.treesList() {
		if t[0]-x > 118 || x-t[0] > 118 || t[1]-y > 118 || y-t[1] > 118 {
			continue
		}
		add(t[0], t[1], 118)
	}
	for _, c := range g.buildingColliders() {
		rr := math.Max(c.rx, c.ry) + 64
		if c.x-x > rr || x-c.x > rr || c.y-y > rr || y-c.y > rr {
			continue
		}
		add(c.x, c.y, rr)
	}
	if ax == 0 && ay == 0 {
		return dx, dy
	}
	// Batasi belokan agar bot tetap maju ke objektif, tidak berputar.
	if m := math.Hypot(ax, ay); m > 1.25 {
		ax, ay = ax/m*1.25, ay/m*1.25
	}
	return dx + ax, dy + ay
}

// unstickState: deteksi unit yang diperintah jalan tetapi nyaris tidak
// berpindah (nyangkut di rumpun pohon/dinding/kerumunan). Bila terdeteksi,
// unit melangkah menyamping tegak lurus arah tujuan sebentar, sisi
// bergantian tiap kali mandek, lalu lanjut ke objektif.
type unstickState struct {
	anchorX, anchorY float64
	t                float64
	sidestepT        float64
	side             float64
}

func (u *unstickState) apply(x, y, dx, dy, dt float64) (float64, float64) {
	if u.side == 0 {
		u.side = 1
	}
	if u.sidestepT > 0 {
		u.sidestepT -= dt
		// Campuran menyamping + sedikit maju agar keluar dari rumpun.
		return dx*0.35 - dy*u.side, dy*0.35 + dx*u.side
	}
	if math.Hypot(dx, dy) < 0.1 {
		u.t, u.anchorX, u.anchorY = 0, x, y
		return dx, dy
	}
	if u.t == 0 {
		u.anchorX, u.anchorY = x, y
	}
	u.t += dt
	if u.t >= 1.1 {
		if dist(x, y, u.anchorX, u.anchorY) < 30 {
			u.sidestepT = 0.55
			u.side = -u.side
		}
		u.t, u.anchorX, u.anchorY = 0, x, y
	}
	return dx, dy
}

// collideTrees mendorong titik keluar dari batang pohon (radius r).
func (g *Game) collideTrees(x, y, r float64) (float64, float64) {
	for _, t := range g.treesList() {
		if t[0]-x > r || x-t[0] > r || t[1]-y > r || y-t[1] > r {
			continue
		}
		d := dist(x, y, t[0], t[1])
		if d < r {
			if d < 0.01 {
				x = t[0] + r
				continue
			}
			x = t[0] + (x-t[0])/d*r
			y = t[1] + (y-t[1])/d*r
		}
	}
	return x, y
}

// collideTreesSlide mendorong keluar batang dan membuang komponen kecepatan
// yang menabrak batang, sehingga pemain meluncur menyusuri pohon, bukan nyangkut.
func (g *Game) collideTreesSlide(x, y, vx, vy, r float64) (float64, float64, float64, float64) {
	for _, t := range g.treesList() {
		dx, dy := x-t[0], y-t[1]
		if dx > r || dx < -r || dy > r || dy < -r {
			continue
		}
		d := math.Hypot(dx, dy)
		if d < r {
			if d < 0.01 {
				dx, dy, d = r, 0, r
			}
			nx, ny := dx/d, dy/d
			x, y = t[0]+nx*r, t[1]+ny*r
			if dot := vx*nx + vy*ny; dot < 0 {
				vx -= dot * nx
				vy -= dot * ny
			}
		}
	}
	return x, y, vx, vy
}

// collider: tapak bangunan berbentuk elips (pusat di kaki bangunan).
// rx/ry sudah termasuk radius unit, jadi titik unit tidak boleh masuk.
type collider struct{ x, y, rx, ry float64 }

// buildingPosLocked: posisi Barak/Lumbung, sama dengan buildingPos client.
func (g *Game) buildingPosLocked(f int, kind string) (float64, float64) {
	bx, by := g.basePos(f)
	dx, dy := g.baseDir(f)
	side := 1.0
	if kind == "barak" {
		side = -1
	}
	return bx + dx*155 - dy*155*side, by + dy*155 + dx*155*side
}

// buildingColliders: semua bangunan yang terlihat tidak bisa ditembus —
// kastel/kristal, menara, Barak, Lumbung, Balai Penyembuhan, rumah dan
// lapak pos netral, balai panah markas, Balai Muara tengah (map 1).
func (g *Game) buildingColliders() []collider {
	out := make([]collider, 0, 24)
	for _, st := range g.structs {
		if st.HP <= 0 {
			continue
		}
		switch st.Kind {
		case "crystal":
			out = append(out, collider{st.X, st.Y + 18, 92, 42})
		case "tower":
			out = append(out, collider{st.X, st.Y + 22, 46, 30})
		}
	}
	for f := 0; f < 2; f++ {
		for i, kind := range []string{"barak", "lumbung"} {
			if g.buildings[f][i] > 0 {
				x, y := g.buildingPosLocked(f, kind)
				out = append(out, collider{x, y + 18, 62, 36})
			}
		}
		bx, by := g.basePos(f)
		ax := bx + 150
		if f == 1 {
			ax = bx - 150
		}
		out = append(out, collider{ax, by - 46, 44, 28}) // balai panah
	}
	for i, t := range g.towns() {
		cx, cy := t[0], t[1]
		out = append(out, collider{cx, cy + 28, 58, 34}) // Balai Penyembuhan
		if g.mapID == 0 && i == 0 {                      // Pasar Rempah
			out = append(out, collider{cx - 92, cy + 2, 44, 28})
			for _, sx := range []float64{-6, 62, 118} {
				out = append(out, collider{cx + sx, cy + 58, 36, 22})
			}
		} else if g.mapID == 0 { // Desa Domba
			out = append(out, collider{cx - 96, cy + 4, 44, 28}, collider{cx + 104, cy - 2, 42, 27})
		} else if i == 0 { // Kampung Nelayan
			out = append(out, collider{cx - 92, cy + 2, 44, 28})
		} else { // Pasar Muara
			out = append(out, collider{cx + 92, cy + 2, 44, 28})
			for _, sx := range []float64{-118, -58, 2} {
				out = append(out, collider{cx + sx, cy + 58, 36, 22})
			}
		}
	}
	if g.mapID == 1 {
		out = append(out, collider{1300, 782, 50, 30}) // Balai Muara
	}
	return out
}

// collideBuildingsSlide mendorong titik keluar tapak bangunan dan membuang
// komponen kecepatan yang menabrak, jadi unit meluncur menyusuri dinding.
func (g *Game) collideBuildingsSlide(x, y, vx, vy float64) (float64, float64, float64, float64) {
	for _, c := range g.buildingColliders() {
		dx, dy := x-c.x, y-c.y
		if dx > c.rx || dx < -c.rx || dy > c.ry || dy < -c.ry {
			continue
		}
		q := (dx/c.rx)*(dx/c.rx) + (dy/c.ry)*(dy/c.ry)
		if q >= 1 {
			continue
		}
		if q < 0.0001 {
			y = c.y + c.ry
			if vy < 0 {
				vy = 0
			}
			continue
		}
		k := 1 / math.Sqrt(q)
		x, y = c.x+dx*k, c.y+dy*k
		nx, ny := dx/(c.rx*c.rx), dy/(c.ry*c.ry)
		nl := math.Hypot(nx, ny)
		nx, ny = nx/nl, ny/nl
		if dot := vx*nx + vy*ny; dot < 0 {
			vx -= dot * nx
			vy -= dot * ny
		}
	}
	return x, y, vx, vy
}

// collideWorldSlide: pohon + bangunan sekaligus.
func (g *Game) collideWorldSlide(x, y, vx, vy, r float64) (float64, float64, float64, float64) {
	x, y, vx, vy = g.collideTreesSlide(x, y, vx, vy, r)
	return g.collideBuildingsSlide(x, y, vx, vy)
}

func approach(cur, target, maxDelta float64) float64 {
	if cur < target {
		return math.Min(cur+maxDelta, target)
	}
	return math.Max(cur-maxDelta, target)
}

func angleLerp(cur, target, k float64) float64 {
	d := math.Mod(target-cur+math.Pi, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return cur + (d-math.Pi)*k
}

type Player struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	F             int        `json:"f"` // 0 biru, 1 merah
	X             float64    `json:"x"`
	Y             float64    `json:"y"`
	HP            float64    `json:"hp"`
	MaxHP         float64    `json:"max"`
	Bot           bool       `json:"bot"`
	Dead          bool       `json:"dead"`
	Gold          int        `json:"gold"`
	Kills         int        `json:"kills"`
	Dir           float64    `json:"dir"`
	Level         int        `json:"level"`
	XP            int        `json:"xp"`
	XPNext        int        `json:"xpNext"`
	CD            [3]float64 `json:"cd"`
	Boost         bool       `json:"boost"`
	Class         int        `json:"class"` // 0 pendekar 1 pemanah 2 tombak-perisai 3 pelempar alat 4 medic
	dx, dy        float64
	unstick       unstickState
	prevX, prevY  float64
	vx, vy        float64 // kecepatan halus (akselerasi/deselerasi)
	kx, ky        float64 // knockback yang meluruh
	attack        bool
	skill         int
	queued        int     // skill yang ditekan sedikit sebelum cooldown selesai
	queueT        float64 // sisa waktu buffer skill
	atkBuf        float64 // buffer serangan agar klik tidak hilang
	boostT        float64
	shieldT       float64 // perisai fisik menahan sebagian damage
	slowT         float64 // asap/paku memperlambat gerak
	atkCD         float64
	thinkT        float64 // bot berpikir berkala, bukan tiap tick
	inputSeq      int64
	token         string // rahasia guest, tidak pernah masuk snapshot
	accountID     string // akun terdaftar (fitur sosial nonaktif = selalu kosong)
	guildTag      string
	joinedElapsed float64 // detik ronde saat masuk, untuk syarat poin rank
	lastInputAt   time.Time
	lastActionAt  time.Time
	lastPingAt    time.Time // aksi bermakna terakhir (gerak/serang/skill/perintah/chat)
	afk           bool      // diam >30 dtk: digerakkan bot sampai pemain beraksi lagi
	respawn       float64
	lastSeen      time.Time
	role          int
	upgradeTrip   bool // bot pulang ke kristal untuk upgrade dari emasnya sendiri
	buyCD         float64
	cmdCD         float64
	retreat       bool // bot mundur menyembuhkan diri sampai cukup pulih
	phase         float64
	buffKind      string
	buffT         float64
	contrib       map[string]float64 // id penyerang/penolong -> waktu ronde terakhir berkontribusi
	healedBy      map[string]float64
	healXPAcc     float64
	healXPWindow  float64
	tankXPAcc     float64
	tankXPWindow  float64
	assists       int
	chatTimes     []time.Time // moderasi: waktu pesan diterima (batas laju)
	lastChatNorm  string      // moderasi: pesan terakhir ternormalisasi (anti ulang)
	lastChatAt    time.Time
	violations    int       // pelanggaran chat beruntun (mute bertingkat)
	muteUntil     time.Time // mute sementara sampai waktu ini
	reportAt      time.Time // laporan terakhir (anti spam laporan)
}

// Monster netral: penjaga hutan dan mini-bos di sarang selatan (bukan tengah,
// sama jauh dari kedua markas), baru aktif menit 2:30.
type Monster struct {
	ID       string
	Kind     string // hutan | bos
	Name     string
	X, Y     float64
	HomeX    float64
	HomeY    float64
	HP, Max  float64
	Dmg      float64
	Speed    float64
	XP, Gold int
	Heal     float64 // pulih untuk pembunuh
	Buff     string  // daging | kulit | sepatu | palu
	active   bool
	Respawn  float64 // detik sampai muncul lagi (0 = hidup)
	atkCD    float64
	vx, vy   float64
	kx, ky   float64
	phase    float64
	targetID string
}

type Struct struct {
	counted bool    // skor menara hanya dihitung sekali, siapa pun penyerangnya
	F       int     `json:"f"`
	Kind    string  `json:"kind"` // crystal | tower | fence
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	HP      float64 `json:"hp"`
	Max     float64 `json:"max"`
	cd      float64
}

// Penjaga markas fisik: prajurit NPC hasil upgrade, berpatroli di kristal
// dan menyerang musuh yang mendekat. Tidak dapat XP/emas (bukan farming).
type Guard struct {
	ID        string
	F         int
	X, Y      float64
	HP, Max   float64
	Dir       float64
	Dead      bool
	respawn   float64
	atkCD     float64
	vx, vy    float64
	kx, ky    float64
	slot      int
	Kind      string // penjaga | pekerja | pedang | panah | perisai
	Carry     int
	carryKind string
	rich      bool // sedang kumpul di sumber daya kaya dekat sungai
	gatherT   float64
	unstick   unstickState
	phase     float64
}

type Cart struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	HP      float64 `json:"hp"`
	Max     float64 `json:"max"`
	Owner   int     `json:"owner"` // -1 netral
	State   string  `json:"state"` // neutral | escort | wait
	Cap     float64 `json:"cap"`
	CapF    int     `json:"capF"`
	wait    float64
	Ram     bool
	spawnAt float64
	route   int  // 0 utara pasar | 1 tengah plaza | 2 selatan desa flank
	routeOK bool // rute sudah dipilih untuk pemilik sekarang
	step    int  // langkah waypoint rute samping
}

type FxEvent struct {
	Seq    int     `json:"seq"`
	Kind   string  `json:"kind"` // hit|spin|dash|heal|level|death|struct
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	F      int     `json:"f"`
	Amt    float64 `json:"amt"`
	Actor  string  `json:"actor"`
	Target string  `json:"target"`
	FromX  float64 `json:"-"`
	FromY  float64 `json:"-"`
}

type ChatMsg struct {
	ID      int             `json:"id"`
	Name    string          `json:"name"`
	F       int             `json:"f"`
	Text    string          `json:"text"`
	author  string          `json:"-"`
	reports map[string]bool `json:"-"`
}

// ChatReport laporan sederhana pemain atas satu pesan chat.
// Ping perintah cepat di map: tanda sesaat untuk kubu sendiri.
type Ping struct {
	ID      int
	F       int
	Kind    string // serang|bahaya|caravan|bantu|kumpul
	X, Y    float64
	Name    string
	Expires time.Time
}

// Replay ringkas: linimasa kejadian penting satu ronde + riwayat hasil.
type roundLogEntry struct {
	T     int    `json:"t"`
	Text  string `json:"text"`
	Score [2]int `json:"score"`
}
type roundRecord struct {
	Round  int             `json:"round"`
	Winner int             `json:"winner"` // -1 seri
	Reason string          `json:"reason"`
	Score  [2]int          `json:"score"`
	Stats  [2][4]int       `json:"stats"`
	Log    []roundLogEntry `json:"log"`
}

type ChatReport struct {
	ChatID   int
	Reporter string
	Author   string
	Text     string
	At       time.Time
}

type Game struct {
	mu             sync.Mutex
	players        map[string]*Player
	structs        []*Struct
	monsters       []*Monster
	guards         []*Guard
	upgrades       [2][4]int // menara, kristal, pagar, penjaga (0..3)
	cart           Cart
	wins           [2]int
	gold           [2]int
	msg            string
	msgTill        time.Time
	chat           []ChatMsg
	chatSeq        int
	reports        []ChatReport
	events         []FxEvent
	evSeq          int
	round          int
	resetIn        float64
	elapsed        float64
	phase          int
	eventKind      string
	weather        string // cerah|hujan|malam|angin (fisik, bukan sihir)
	stats          [2]struct{ Towers, Carts, Bosses, Kills int }
	wood           [2]int
	food           [2]int
	buildings      [2][2]int // barak, lumbung
	stance         [2]string // serang | bertahan | kawal
	autoTrain      [2]bool
	trainT         [2]float64
	trainCount     [2]int // total latihan per kubu, rotasi jenis pasukan
	unitSeq        int
	bossSpawned    bool
	finalAnnounced bool
	pingT          float64
	ended          bool
	started        bool // ronde pernah dimainkan manusia; manusia pertama berikutnya mulai ronde baru
	seq            int
	social         *socialStore // nil/nonaktif = akun guild rank mati
	bootID         string       // membedakan ronde antar-restart untuk kredit rank
	code           string       // kode ruang undang teman ("" = publik)
	mapID          int          // 0 Lembah Dua Gerbang | 1 Delta Muara Kembar
	hub            *sseHub
	hubStarted     bool
	deleted        bool // ruang sudah dibersihkan: join race ditolak, broadcast berhenti
	done           chan struct{}
	doneOnce       sync.Once
	snapMu         sync.Mutex
	snapCache      map[[3]int]snapEntry
	lastActive     time.Time
	pings          []Ping
	pingSeq        int
	log            []roundLogEntry
	history        []roundRecord
	lastLogAt      float64
	winner         int
	pingTarget     [2]struct {
		x, y  float64
		until time.Time
		kind  string
	}
}

// ---- Moderasi chat & anti-spam (server otoritatif) ----
// Batas laju, anti pesan sama berulang, saring kata kasar Indonesia,
// blokir tautan, nama dibersihkan, mute sementara bertingkat, laporan.
var kataKasar = []string{
	"anjing", "bangsat", "bajingan", "brengsek", "kampret", "keparat",
	"kontol", "memek", "ngentot", "jancok", "jancuk", "taik",
	"goblok", "tolol", "idiot", "bego", "sialan", "bedebah", "sundal",
	"pelacur", "lonte", "pukimak", "kimak", "pepek", "jembut",
	"ngaceng", "bokep", "porno",
}

// normalisasi untuk deteksi: kecil, leet sederhana, buang pemisah,
// huruf berulang diringkas (anjiiing -> anjing, a.n.j.i.n.g -> anjing).
func normChat(s string) string {
	s = strings.ToLower(s)
	leet := strings.NewReplacer("0", "o", "1", "i", "3", "e", "4", "a", "5", "s", "7", "t", "8", "b", "@", "a", "$", "s")
	s = leet.Replace(s)
	var b strings.Builder
	var prev rune
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			continue
		}
		if r == prev {
			continue
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

func containsKataKasar(norm string) bool {
	for _, k := range kataKasar {
		if strings.Contains(norm, normChat(k)) {
			return true
		}
	}
	return false
}

// saringKataKasar mengganti kata kasar per kata dengan *** (pesan tetap terkirim).
func saringKataKasar(text string) (string, bool) {
	words := strings.Fields(text)
	hit := false
	for i, w := range words {
		if containsKataKasar(normChat(w)) {
			words[i] = "***"
			hit = true
		}
	}
	if !hit && containsKataKasar(normChat(text)) {
		return "***", true // kata kasar dipisah spasi: an jing / a n j i n g
	}
	return strings.Join(words, " "), hit
}

var linkRe = regexp.MustCompile(`(?i)(https?://|hxxps?://|www\.|t\.me/|wa\.me/|bit\.ly|discord\.gg|tinyurl|\b[a-z0-9-]+\s*(\.|\(dot\)|\[dot\]| dot )\s*(com|net|org|id|xyz|site|online|info|io|gg|me|link|top|click|live|store|shop|biz|co|my|web)\b)`)

func containsLink(text string) bool {
	if linkRe.MatchString(text) {
		return true
	}
	n := normChat(text)
	return strings.Contains(n, "http") || strings.Contains(n, "www") && strings.Contains(text, ".")
}

// cleanPlayerName membersihkan nama: hanya huruf/angka/spasi/-/_/.,
// tautan & kata kasar diganti Tamu, maks 16 karakter.
func cleanPlayerName(raw string) string {
	name := strings.Join(strings.Fields(raw), " ")
	if containsLink(name) || containsKataKasar(normChat(name)) {
		return "Tamu"
	}
	var b strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == ' ' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
	}
	name = strings.Join(strings.Fields(b.String()), " ")
	if len([]rune(name)) > 16 {
		name = strings.TrimSpace(string([]rune(name)[:16]))
	}
	if name == "" {
		return "Tamu"
	}
	return name
}

// cleanChatText merapikan pesan: buang kontrol, rapikan spasi, maks 120.
func cleanChatText(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r < 32 || r == 127 {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(r)
	}
	text := strings.Join(strings.Fields(b.String()), " ")
	if len([]rune(text)) > 120 {
		text = strings.TrimSpace(string([]rune(text)[:120]))
	}
	return text
}

// punishLocked mencatat pelanggaran dan memberi mute bertingkat:
// pelanggaran ke-3 mute 30 dtk, ke-4 2 menit, ke-5+ 5 menit.
func (p *Player) punishLocked(now time.Time) time.Duration {
	p.violations++
	switch {
	case p.violations >= 5:
		p.muteUntil = now.Add(5 * time.Minute)
		return 5 * time.Minute
	case p.violations == 4:
		p.muteUntil = now.Add(2 * time.Minute)
		return 2 * time.Minute
	case p.violations == 3:
		p.muteUntil = now.Add(30 * time.Second)
		return 30 * time.Second
	}
	return 0
}

// addChatLocked menambah pesan ke daftar (maks 8 tampil) dengan ID urut.
func (g *Game) addChatLocked(author, name string, f int, text string) ChatMsg {
	g.chatSeq++
	m := ChatMsg{ID: g.chatSeq, Name: name, F: f, Text: text, author: author, reports: map[string]bool{}}
	g.chat = append(g.chat, m)
	if len(g.chat) > 8 {
		g.chat = g.chat[len(g.chat)-8:]
	}
	return m
}

// moderateChatLocked memeriksa satu pesan manusia. Mengembalikan
// (ok, pesanBalasan, muteDetik). Pesan kata kasar tetap terkirim tersaring.
func (g *Game) moderateChatLocked(p *Player, raw string, now time.Time) (bool, string, int) {
	if now.Before(p.muteUntil) {
		detik := int(time.Until(p.muteUntil).Seconds()) + 1
		return false, fmt.Sprintf("Kamu dibisukan sementara, coba lagi %d detik.", detik), detik
	}
	text := cleanChatText(raw)
	if text == "" {
		return false, "Pesan kosong.", 0
	}
	if containsLink(text) {
		mute := p.punishLocked(now)
		msg := "Tautan tidak boleh dikirim di chat."
		if mute > 0 {
			msg += fmt.Sprintf(" Kamu dibisukan %d detik.", int(mute.Seconds()))
		}
		return false, msg, int(mute.Seconds())
	}
	norm := normChat(text)
	if norm == p.lastChatNorm && now.Sub(p.lastChatAt) < 30*time.Second {
		mute := p.punishLocked(now)
		msg := "Pesan yang sama jangan diulang-ulang."
		if mute > 0 {
			msg += fmt.Sprintf(" Kamu dibisukan %d detik.", int(mute.Seconds()))
		}
		return false, msg, int(mute.Seconds())
	}
	// Batas laju: maks 5 pesan / 10 detik, jeda antar pesan 1 detik.
	cut := now.Add(-10 * time.Second)
	kept := p.chatTimes[:0]
	for _, t := range p.chatTimes {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	p.chatTimes = kept
	if len(p.chatTimes) > 0 && now.Sub(p.chatTimes[len(p.chatTimes)-1]) < time.Second || len(p.chatTimes) >= 5 {
		mute := p.punishLocked(now)
		msg := "Terlalu cepat, pelan-pelan ya."
		if mute > 0 {
			msg += fmt.Sprintf(" Kamu dibisukan %d detik.", int(mute.Seconds()))
		}
		return false, msg, int(mute.Seconds())
	}
	filtered, kasar := saringKataKasar(text)
	if kasar {
		punish := p.punishLocked(now)
		g.addChatLocked(p.ID, p.Name, p.F, filtered)
		p.chatTimes = append(p.chatTimes, now)
		p.lastChatNorm, p.lastChatAt = norm, now
		msg := "Kata kasar disaring. Jaga bahasa ya."
		if punish > 0 {
			msg += fmt.Sprintf(" Kamu dibisukan %d detik.", int(punish.Seconds()))
		}
		return true, msg, int(punish.Seconds())
	}
	g.addChatLocked(p.ID, p.Name, p.F, text)
	p.chatTimes = append(p.chatTimes, now)
	p.lastChatNorm, p.lastChatAt = norm, now
	if p.violations > 0 {
		p.violations--
	}
	return true, "", 0
}

// reportChatLocked laporan sederhana: 1 laporan / 30 detik per pelapor,
// tidak bisa lapor pesan sendiri/bot, dedupe per pesan. Tiga pelapor
// berbeda pada pesan yang sama: pesan dihapus + penulis dibisukan 2 menit.
func (g *Game) reportChatLocked(reporter *Player, chatID int, now time.Time) (bool, string) {
	if now.Sub(reporter.reportAt) < 30*time.Second {
		return false, "Tunggu sebentar sebelum melapor lagi."
	}
	for i := range g.chat {
		m := &g.chat[i]
		if m.ID != chatID {
			continue
		}
		if m.author == "" || m.author == reporter.ID {
			return false, "Pesan itu tidak bisa dilaporkan."
		}
		if m.reports[reporter.ID] {
			return false, "Kamu sudah melaporkan pesan itu."
		}
		m.reports[reporter.ID] = true
		reporter.reportAt = now
		g.reports = append(g.reports, ChatReport{ChatID: m.ID, Reporter: reporter.ID, Author: m.author, Text: m.Text, At: now})
		if len(g.reports) > 100 {
			g.reports = g.reports[len(g.reports)-100:]
		}
		if len(m.reports) >= 3 {
			if author, ok := g.players[m.author]; ok && !author.Bot {
				author.muteUntil = now.Add(2 * time.Minute)
				author.violations += 2
			}
			g.chat = append(g.chat[:i], g.chat[i+1:]...)
			g.chatSeq++
			return true, "Terima kasih, pesan dihapus dan penulis dibisukan sementara."
		}
		return true, "Terima kasih, laporan tercatat."
	}
	return false, "Pesan tidak ditemukan (mungkin sudah lewat)."
}

var botNames = []string{"Bima", "Sari", "Raka", "Dewi", "Agus", "Rina", "Joko", "Maya", "Dedi", "Lilis", "Budi", "Nina"}

func (g *Game) basePos(f int) (float64, float64) {
	b := mapBases[g.mapID][f]
	return b[0], b[1]
}
func basePos(f int) (float64, float64) { return (&Game{}).basePos(f) }

func newGame() *Game { return newGameRoom("", 0) }

func newGameRoom(code string, mapID int) *Game {
	g := &Game{players: map[string]*Player{}, round: 1, bootID: randomHex(6), code: code, mapID: mapID,
		hub: &sseHub{subs: map[chan []byte]int{}}, snapCache: map[[3]int]snapEntry{}, lastActive: time.Now(), done: make(chan struct{})}
	g.resetRoundLocked()
	return g
}

// ---- Ruang undang teman: tiap kode = satu Game terpisah (5v5 sendiri).
// Kode kosong = ruang publik bawaan. Ruang kosong lama dibersihkan agar
// memori VPS tidak penuh ruang yatim.
var (
	roomsMu sync.Mutex
	rooms   = map[string]*Game{}
)

func normalizeRoomCode(raw string) (string, bool) {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	if raw == "" {
		return "", true
	}
	if len(raw) < 4 || len(raw) > 6 {
		return "", false
	}
	for _, r := range raw {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return "", false
		}
	}
	return raw, true
}

func roomGame(code string, create bool, mapID int) *Game {
	if code == "" {
		return game
	}
	roomsMu.Lock()
	defer roomsMu.Unlock()
	if g, ok := rooms[code]; ok && !g.deleted {
		return g
	}
	if !create {
		return nil
	}
	if len(rooms) >= 40 { // batas ruang bersamaan, jaga memori
		return nil
	}
	g := newGameRoom(code, mapID)
	g.social = game.social
	rooms[code] = g
	g.hubStarted = true
	go g.hub.broadcastLoop(g)
	return g
}

func mustRoom(raw string) string {
	code, ok := normalizeRoomCode(raw)
	if !ok {
		return "\x00invalid"
	}
	return code
}

func randomRoomCode() string {
	const ab = "ABCDEFGHJKMNPQRSTUVWXYZ23456789" // tanpa huruf mudah tertukar
	b := make([]byte, 5)
	if _, err := crand.Read(b); err != nil {
		return fmt.Sprintf("R%d", time.Now().Unix()%10000)
	}
	for i := range b {
		b[i] = ab[int(b[i])%len(ab)]
	}
	return string(b)
}

// ---- Matchmaking antrean manusia (tanpa rank/MMR).
// Pemain antre dengan pilihan map: 0 Lembah Dua Gerbang, 1 Delta Muara
// Kembar, atau -1 acak (boleh map mana saja). Pertandingan dibentuk bila
// 10 orang cocok, atau >=2 orang cocok sesudah jendela kumpul 8 detik,
// atau 1 orang sesudah 15 detik. Pilihan map spesifik dihormati: pemain
// Delta tidak pernah dimasukkan ke Lembah, begitu pula sebaliknya;
// pemain acak mengisi map mana pun yang terbentuk, dan bila grupnya
// semua acak mapnya dipilih acak. Sisa slot 5v5 diisi bot oleh
// balanceBotsLocked saat pemain masuk ruang. Antrean di memori satu VPS:
// cukup untuk skala sekarang, bukan multi-server.
type matchEntry struct {
	ticket  string
	name    string
	class   int
	mapPref int // -1 acak, 0 Lembah Dua Gerbang, 1 Delta Muara Kembar
	mapID   int // map hasil pertandingan (sesudah matched)
	joined  time.Time
	seen    time.Time
	room    string
	faction int
	matched bool
}

var (
	matchMu      sync.Mutex
	matchQueue   []*matchEntry
	matchTickets = map[string]*matchEntry{}
)

const (
	matchCollectWindow = 8 * time.Second
	matchSoloWait      = 15 * time.Second
	matchSeenTTL       = 20 * time.Second
	matchTicketTTL     = 90 * time.Second
)

// matchGroupReady: syarat grup cocok-map yang sama seperti sebelumnya.
func matchGroupReady(group []*matchEntry, now time.Time) bool {
	if len(group) == 0 {
		return false
	}
	oldest := now.Sub(group[0].joined)
	return len(group) >= 10 ||
		(len(group) >= 2 && oldest >= matchCollectWindow) ||
		(len(group) == 1 && oldest >= matchSoloWait)
}

func randomMapID() int {
	b := make([]byte, 1)
	if _, err := crand.Read(b); err != nil {
		return int(time.Now().UnixNano() & 1)
	}
	return int(b[0] & 1)
}

// tryMatchLocked membentuk pertandingan dari antrean bila syarat terpenuhi.
// Mengembalikan jumlah manusia dalam pertandingan yang dibentuk (0 = belum).
func tryMatchLocked(now time.Time) int {
	// Buang tiket basi: menunggu tanpa poll, atau hasil match lama.
	kept := matchQueue[:0]
	for _, e := range matchQueue {
		ttl := matchSeenTTL
		if e.matched {
			ttl = matchTicketTTL
		}
		if now.Sub(e.seen) > ttl {
			delete(matchTickets, e.ticket)
			continue
		}
		kept = append(kept, e)
	}
	matchQueue = kept
	var waiting []*matchEntry
	for _, e := range matchQueue {
		if !e.matched {
			waiting = append(waiting, e)
		}
	}
	if len(waiting) == 0 {
		return 0
	}
	// Grup cocok per map: pilihan spesifik hanya masuk mapnya, acak
	// masuk keduanya. Map yang grupnya siap dan penunggu tertuanya
	// paling lama menunggu dibentuk duluan. Bila kedua map siap dengan
	// penunggu tertua yang sama (grup semua acak), map dipilih acak.
	var bestGroup []*matchEntry
	bestMap := -1
	var bestOldest time.Duration
	for _, mapID := range []int{0, 1} {
		var group []*matchEntry
		for _, e := range waiting {
			if e.mapPref == -1 || e.mapPref == mapID {
				group = append(group, e)
			}
		}
		if !matchGroupReady(group, now) {
			continue
		}
		oldest := now.Sub(group[0].joined)
		if bestGroup == nil || oldest > bestOldest {
			bestGroup, bestMap, bestOldest = group, mapID, oldest
		} else if oldest == bestOldest && randomMapID() == 1 {
			bestGroup, bestMap = group, mapID
		}
	}
	if bestGroup == nil {
		return 0
	}
	group := bestGroup
	if len(group) > 10 {
		group = group[:10]
	}
	code := randomRoomCode()
	for roomGame(code, false, 0) != nil {
		code = randomRoomCode()
	}
	if roomGame(code, true, bestMap) == nil {
		return 0 // ruang penuh (40): tetap antre, coba lagi poll berikut
	}
	for i, e := range group {
		e.matched = true
		e.room = code
		e.mapID = bestMap
		e.faction = i % 2 // seimbang bergantian Biru/Merah
		e.seen = now
	}
	return len(group)
}

func matchStatusOf(e *matchEntry, now time.Time) map[string]any {
	waiting, waitingCocok := 0, 0
	for _, q := range matchQueue {
		if !q.matched {
			waiting++
			if e.mapPref == -1 || q.mapPref == -1 || q.mapPref == e.mapPref {
				waitingCocok++
			}
		}
	}
	out := map[string]any{"ok": true, "matched": e.matched, "waiting": waiting,
		"waitingCocok": waitingCocok, "mapPref": e.mapPref,
		"waited": int(now.Sub(e.joined).Seconds())}
	if e.matched {
		out["room"] = e.room
		out["faction"] = e.faction
		out["map"] = e.mapID
	}
	return out
}

func allRoomGames() []*Game {
	roomsMu.Lock()
	defer roomsMu.Unlock()
	out := []*Game{game}
	for _, g := range rooms {
		out = append(out, g)
	}
	return out
}

func cleanupRooms() {
	roomsMu.Lock()
	defer roomsMu.Unlock()
	for code, g := range rooms {
		g.mu.Lock()
		humans := g.countLocked(0, false) + g.countLocked(1, false)
		idle := time.Since(g.lastActive)
		if humans == 0 && idle > 15*time.Minute {
			// Tandai deleted di bawah g.mu+roomsMu: join yang sudah memegang
			// pointer ruang ini akan melihat deleted dan ditolak, bukan
			// masuk ruang yatim. Broadcast loop dihentikan via done.
			g.deleted = true
			delete(rooms, code)
			g.mu.Unlock()
			g.stopBroadcast()
			continue
		}
		g.mu.Unlock()
	}
}

// stopBroadcast menghentikan broadcastLoop ruang ini (sekali saja).
func (g *Game) stopBroadcast() {
	g.doneOnce.Do(func() {
		if g.done != nil {
			close(g.done)
		}
	})
}

// takeoverLocked: manusia AFK beraksi/rejoin mengambil alih dari bot.
// Sisa kendali bot dibersihkan agar karakter tidak jalan/serang/upgrade
// sendiri sesudah manusia kembali.
func (p *Player) takeoverLocked() {
	if !p.afk {
		return
	}
	p.afk = false
	p.dx, p.dy = 0, 0
	p.attack = false
	p.skill = 0
	p.queued, p.queueT = 0, 0
	p.upgradeTrip = false
	p.retreat = false
}

func (g *Game) resetRoundLocked() {
	g.structs = nil
	g.guards = nil
	g.upgrades = [2][4]int{}
	for f := 0; f < 2; f++ {
		bx, by := g.basePos(f)
		g.structs = append(g.structs, &Struct{F: f, Kind: "crystal", X: bx, Y: by, HP: 850, Max: 850})
		dx, dy := g.baseDir(f)
		px, py := -dy, dx
		g.structs = append(g.structs,
			&Struct{F: f, Kind: "tower", X: bx + dx*300 - px*300, Y: by + dy*300 - py*300, HP: 320, Max: 320},
			&Struct{F: f, Kind: "tower", X: bx + dx*300 + px*300, Y: by + dy*300 + py*300, HP: 320, Max: 320})
	}
	g.elapsed, g.phase, g.ended, g.bossSpawned, g.finalAnnounced = 0, 1, false, false, false
	g.pings = nil
	g.pingTarget = [2]struct {
		x, y  float64
		until time.Time
		kind  string
	}{}
	g.stats = [2]struct{ Towers, Carts, Bosses, Kills int }{}
	g.wood, g.food = [2]int{90, 90}, [2]int{90, 90} // simetris, tidak ada kubu unggul awal
	g.buildings = [2][2]int{}
	g.stance = [2]string{"kawal", "kawal"}
	g.autoTrain = [2]bool{true, true}
	g.trainT = [2]float64{3, 3}
	g.trainCount = [2]int{}
	events := []string{"kabut", "jembatan", "pasar", "monster", "caravan-cepat"}
	g.eventKind = events[(g.round-1)%len(events)]
	weathers := []string{"cerah", "hujan", "malam", "angin"}
	g.weather = weathers[(g.round-1)%len(weathers)]
	g.cart = Cart{X: worldW / 2, Y: worldH / 2, HP: 320, Max: 320, Owner: -1, State: "wait", CapF: -1, route: 1, wait: 12, spawnAt: 12}
	g.monsters = nil
	buffs := []string{"daging", "kulit", "sepatu", "daging", "kulit", "sepatu", "palu"}
	bossName := "Raksasa Arungan"
	if g.mapID == 1 {
		bossName = "Raksasa Delta"
	}
	for i, pos := range mapMonsters[g.mapID] {
		m := &Monster{ID: fmt.Sprintf("m%d", i+1), Kind: "hutan", Name: "Monster Hutan", X: pos[0], Y: pos[1], HomeX: pos[0], HomeY: pos[1], HP: 95, Max: 95, Dmg: 8, Speed: 108, XP: 35, Gold: 25, Heal: 20, phase: float64(i), Buff: buffs[i], active: true}
		if i == 6 {
			m.ID, m.Kind, m.Name, m.HP, m.Max, m.Dmg, m.Speed, m.XP, m.Gold, m.Heal, m.active = "bos", "bos", bossName, 340, 340, 13, 90, 90, 80, 55, false
		}
		g.monsters = append(g.monsters, m)
	}
	for _, p := range g.players {
		p.retreat = false
		p.afk = false
		p.dx, p.dy = 0, 0
		p.attack = false
		p.skill = 0
		p.Level, p.XP, p.XPNext, p.Kills = 1, 0, 60, 0
		applyClass(p)
		p.CD = [3]float64{}
		p.shieldT, p.slowT = 0, 0
		p.boostT = 0
		p.vx, p.vy, p.kx, p.ky = 0, 0, 0, 0
		p.queued, p.queueT, p.atkBuf, p.atkCD = 0, 0, 0, 0
		p.upgradeTrip, p.buyCD = false, 0
		p.buffKind, p.buffT, p.assists = "", 0, 0
		p.joinedElapsed = 0
		p.contrib, p.healedBy = map[string]float64{}, map[string]float64{}
		p.healXPAcc, p.healXPWindow, p.tankXPAcc, p.tankXPWindow = 0, 0, 0, 0
		g.spawnLocked(p)
		p.Gold = 0
	}
	g.resetIn = 0
	g.gold = [2]int{}
	// Pekerja RTS: otomatis mengumpulkan kayu/makanan untuk markas.
	for f := 0; f < 2; f++ {
		bx, by := g.basePos(f)
		for i := 0; i < 3; i++ {
			g.unitSeq++
			dx, dy := g.baseDir(f)
			g.guards = append(g.guards, &Guard{ID: fmt.Sprintf("w%d", g.unitSeq), F: f, Kind: "pekerja", slot: i, X: bx - dy*float64(i-1)*70, Y: by + dx*float64(i-1)*70, HP: 70, Max: 70, phase: float64(i) * 2.1})
		}
	}
	g.winner = -1
	g.log = nil
	g.lastLogAt = 0
	g.logLocked(fmt.Sprintf("Ronde %d dimulai — Babak 1 Rebut Bekal, event %s, cuaca %s", g.round, eventName(g.eventKind), weatherName(g.weather)))
	g.msg = fmt.Sprintf("Ronde %d — Babak 1 Rebut Bekal! Event: %s • Cuaca: %s", g.round, eventName(g.eventKind), weatherName(g.weather))
	g.msgTill = time.Now().Add(5 * time.Second)
}

func (g *Game) logLocked(text string) {
	g.log = append(g.log, roundLogEntry{T: int(g.elapsed), Text: text, Score: [2]int{g.scoreLocked(0), g.scoreLocked(1)}})
	if len(g.log) > 60 {
		g.log = g.log[len(g.log)-60:]
	}
}

func (g *Game) spawnLocked(p *Player) {
	bx, by := g.basePos(p.F)
	dx, dy := g.baseDir(p.F)
	fwd := 85 + rand.Float64()*50
	jit := (rand.Float64() - 0.5) * 180
	p.X = bx + dx*fwd - dy*jit
	p.Y = by + dy*fwd + dx*jit
	p.HP = p.MaxHP
	p.Dead = false
	p.respawn = 0
	p.vx, p.vy, p.kx, p.ky = 0, 0, 0, 0
}

func (g *Game) countLocked(f int, bots bool) int {
	n := 0
	for _, p := range g.players {
		if p.F == f && p.Bot == bots {
			n++
		}
	}
	return n
}

// Bot mengisi kubu kosong sampai teamSize per kubu.
func (g *Game) balanceBotsLocked() {
	for f := 0; f < 2; f++ {
		humans := g.countLocked(f, false)
		want := teamSize - humans
		if want < 0 {
			want = 0
		}
		bots := g.countLocked(f, true)
		for bots < want {
			g.seq++
			// Bot mengisi peran fisik yang belum ada di kubu, termasuk peran manusia.
			used := map[int]bool{}
			for _, q := range g.players {
				if q.F == f {
					used[q.Class] = true
				}
			}
			cls := 0
			for c := 0; c < 5; c++ {
				if !used[c] {
					cls = c
					break
				}
			}
			usedNames := map[string]bool{}
			for _, q := range g.players {
				usedNames[q.Name] = true
			}
			botName := botNames[rand.Intn(len(botNames))]
			for i := 0; i < len(botNames) && usedNames[botName+" (bot)"]; i++ {
				botName = botNames[(rand.Intn(len(botNames))+i+1)%len(botNames)]
			}
			p := &Player{
				ID: fmt.Sprintf("b%d", g.seq), F: f, Bot: true, Class: cls,
				Name: botName + " (bot)", Level: 1, XPNext: 60,
				role: cls, thinkT: float64(g.seq%5) * 0.02, lastSeen: time.Now(), phase: rand.Float64() * 6.28,
			}
			applyClass(p)
			p.HP = p.MaxHP
			g.players[p.ID] = p
			g.spawnLocked(p)
			bots++
		}
		for bots > want {
			// Buang bot yang perannya dobel di kubu (mis. manusia masuk
			// sebagai pemanah menggantikan bot pemanah), supaya komposisi
			// 5 peran fisik tetap lengkap.
			counts := map[int]int{}
			for _, q := range g.players {
				if q.F == f {
					counts[q.Class]++
				}
			}
			removed := false
			for id, p := range g.players {
				if p.Bot && p.F == f && counts[p.Class] > 1 {
					delete(g.players, id)
					removed = true
					break
				}
			}
			if !removed {
				for id, p := range g.players {
					if p.Bot && p.F == f {
						delete(g.players, id)
						break
					}
				}
			}
			bots--
		}
	}
}

func dist(x1, y1, x2, y2 float64) float64 { return math.Hypot(x2-x1, y2-y1) }

func (g *Game) crystalLocked(f int) *Struct {
	for _, s := range g.structs {
		if s.Kind == "crystal" && s.F == f {
			return s
		}
	}
	return nil
}

func weatherName(k string) string {
	switch k {
	case "hujan":
		return "🌧️ Hujan (tanah becek, caravan lambat)"
	case "malam":
		return "🌙 Malam (musuh tersembunyi di minimap, monster galak)"
	case "angin":
		return "💨 Angin kencang (jalan & caravan lebih cepat)"
	}
	return "☀️ Cerah"
}
func eventName(k string) string {
	switch k {
	case "kabut":
		return "Kabut Sungai"
	case "jembatan":
		return "Jembatan Rusak"
	case "pasar":
		return "Pasar Desa (upgrade -20%)"
	case "monster":
		return "Monster Mengamuk"
	case "caravan-cepat":
		return "Caravan Cepat"
	}
	return k
}
func (g *Game) scoreLocked(f int) int {
	s := g.stats[f].Towers*2 + g.stats[f].Carts*2 + g.stats[f].Bosses
	if c := g.crystalLocked(1 - f); c != nil && c.HP > 0 && c.HP < c.Max*0.5 {
		s += 2
	}
	return s
}
func (g *Game) objectiveLocked() string {
	if g.ended {
		return "Ronde selesai"
	}
	if g.elapsed >= 420 {
		return "SERANGAN TERAKHIR — kepung kristal lawan!"
	}
	switch g.phase {
	case 1:
		if g.cart.State == "wait" {
			return "Babak 1: ambil bekal hutan, caravan muncul sebentar lagi"
		}
		return "Babak 1: rebut caravan pertama / ambil buff monster"
	case 2:
		if g.cart.State == "escort" {
			return "Babak 2: kawal atau curi caravan, jatuhkan menara"
		}
		if g.cart.State == "neutral" {
			return "Babak 2: rebut caravan, bangun pasukan"
		}
		return "Babak 2: serang menara, ambil mini-bos, upgrade markas"
	default:
		if g.cart.Ram && g.cart.State != "wait" {
			return "Babak 3: antar gerobak pendobrak ke markas lawan!"
		}
		return "Babak 3: kepung markas lawan"
	}
}

// creditRankLocked memberi poin rank musim ke akun manusia yang ikut
// ronde ini. No-op total saat fitur sosial nonaktif.
func (g *Game) creditRankLocked(winner int) {
	if g.social == nil || !g.social.enabled {
		return
	}
	parts := []matchParticipant{}
	for _, p := range g.players {
		if !p.Bot && p.accountID != "" {
			parts = append(parts, matchParticipant{AccountID: p.accountID, Faction: p.F, JoinedElapsed: p.joinedElapsed})
		}
	}
	g.social.creditMatch(g.bootID+"-"+fmt.Sprint(g.round), winner, g.elapsed, parts)
}

func (g *Game) endRoundLocked(winner int, reason string) {
	if g.ended {
		return
	}
	g.ended = true
	g.winner = winner
	if winner < 0 {
		g.logLocked("Ronde selesai SERI (" + reason + ")")
	} else {
		g.logLocked("Kubu " + []string{"Biru", "Merah"}[winner] + " MENANG (" + reason + ")")
	}
	g.history = append(g.history, roundRecord{Round: g.round, Winner: winner, Reason: reason,
		Score: [2]int{g.scoreLocked(0), g.scoreLocked(1)},
		Stats: [2][4]int{{g.stats[0].Towers, g.stats[0].Carts, g.stats[0].Bosses, g.stats[0].Kills}, {g.stats[1].Towers, g.stats[1].Carts, g.stats[1].Bosses, g.stats[1].Kills}},
		Log:   append([]roundLogEntry{}, g.log...)})
	if len(g.history) > 5 {
		g.history = g.history[len(g.history)-5:]
	}
	g.creditRankLocked(winner)
	if winner < 0 {
		g.msg = fmt.Sprintf("SERI %s! Skor perang %d–%d. Ronde baru sebentar lagi…", reason, g.scoreLocked(0), g.scoreLocked(1))
		g.msgTill = time.Now().Add(9 * time.Second)
		g.resetIn = 9
		return
	}
	g.wins[winner]++
	names := []string{"BIRU", "MERAH"}
	g.msg = fmt.Sprintf("Kubu %s MENANG %s! Skor perang %d–%d. Ronde baru sebentar lagi…", names[winner], reason, g.scoreLocked(0), g.scoreLocked(1))
	g.msgTill = time.Now().Add(9 * time.Second)
	g.resetIn = 9
}
func (g *Game) addEventLocked(kind string, x, y float64, f int, amt float64, actor, target string) {
	g.addEventFromLocked(kind, x, y, x, y, f, amt, actor, target)
}

func (g *Game) addEventFromLocked(kind string, x, y, fromX, fromY float64, f int, amt float64, actor, target string) {
	g.evSeq++
	g.events = append(g.events, FxEvent{Seq: g.evSeq, Kind: kind, X: x, Y: y, FromX: fromX, FromY: fromY, F: f, Amt: amt, Actor: actor, Target: target})
	if len(g.events) > 100 {
		g.events = g.events[len(g.events)-100:]
	}
}

// XP hanya dari aksi sendiri: bunuh musuh/monster atau pukulan terakhir
// menara/kristal. Tidak ada XP pasif per waktu dan tidak ada XP berbagi
// untuk kawan dekat — bot dan manusia memakai tarif yang sama persis.
func (g *Game) gainXPLocked(p *Player, xp int) {
	if p.Level >= 10 {
		return
	}
	p.XP += xp
	for p.Level < 10 && p.XP >= p.XPNext {
		p.XP -= p.XPNext
		p.Level++
		p.XPNext = 60 + (p.Level-1)*35 // kumulatif ke L10 = 1800 XP
		p.MaxHP = stat(p).HP + float64(p.Level-1)*12
		p.HP = math.Min(p.MaxHP, p.HP+35)
		g.addEventLocked("level", p.X, p.Y, p.F, float64(p.Level), p.ID, p.ID)
	}
}

func dmgScale(p *Player) float64 { return 1 + float64(p.Level-1)*0.09 }

// Peran fisik non-sihir. Semua kemampuan berasal dari senjata, alat,
// perban, perisai, asap, dan gerak tubuh.
type classStat struct{ HP, Range, Dmg, AtkCD, Speed float64 }

// Damage tetap (fixed) bulat per pukulan, tanpa acak: yang tampil di
// preview pemilihan karakter sama persis dengan damage server.
// DPS: Pendekar 28,6 (melee, risiko dekat) • Pemanah 21,7 (jarak 245) •
// Tombak 22,9 (HP tebal, lambat) • Pelempar 19,4 (jarak 185 + slow) •
// Medic 18,8 (melee + heal kawan).
var classStats = []classStat{
	{100, 86, 12, 0.42, 1.00}, // Pendekar
	{85, 245, 13, 0.60, 1.03}, // Pemanah
	{132, 98, 11, 0.48, 0.92}, // Tombak & Perisai
	{92, 185, 12, 0.62, 1.00}, // Pelempar Alat
	{98, 82, 9, 0.48, 1.00},   // Medic
}

func stat(p *Player) classStat {
	if p.Class < 0 || p.Class >= len(classStats) {
		return classStats[0]
	}
	return classStats[p.Class]
}
func applyClass(p *Player) {
	frac := 1.0
	if p.MaxHP > 0 {
		frac = p.HP / p.MaxHP
	}
	p.MaxHP = stat(p).HP + float64(p.Level-1)*12
	p.HP = p.MaxHP * frac
}

func (g *Game) useSkillLocked(p *Player, n int) {
	if p.Dead || n < 1 || n > 3 {
		return
	}
	// Zona aman desa: tidak ada serangan masuk maupun keluar, sama seperti
	// tryAttackLocked. Skill yang dipakai sambil berdiri di teras Balai tidak
	// boleh mengenai sasaran di luar elips.
	if g.inTown(p.X, p.Y) {
		return
	}
	if p.CD[n-1] > 0 {
		if p.CD[n-1] <= 0.4 {
			p.queued, p.queueT = n, 0.5
		}
		return
	}
	p.queued, p.queueT = 0, 0
	// Titik sasaran fisik di depan untuk panah/alat/paku.
	tx, ty := p.X+math.Cos(p.Dir)*190, p.Y+math.Sin(p.Dir)*190
	bestD := 330.0
	for _, q := range g.players {
		if q.F != p.F && !q.Dead && !g.inTown(q.X, q.Y) {
			if d := dist(p.X, p.Y, q.X, q.Y); d < bestD {
				bestD, tx, ty = d, q.X, q.Y
			}
		}
	}
	for _, m := range g.monsters {
		if m.HP > 0 && m.active {
			if d := dist(p.X, p.Y, m.X, m.Y); d < bestD {
				bestD, tx, ty = d, m.X, m.Y
			}
		}
	}
	area := func(x, y, r, dmg float64, slow float64) {
		for _, q := range g.players {
			if q.F != p.F && !q.Dead && dist(x, y, q.X, q.Y) <= r {
				if slow > 0 {
					q.slowT = math.Max(q.slowT, slow)
					if q.contrib == nil {
						q.contrib = map[string]float64{}
					}
					q.contrib[p.ID] = g.elapsed
				}
				g.damagePlayerLocked(q, p, dmg)
			}
		}
		for _, m := range g.monsters {
			if m.HP > 0 && m.active && dist(x, y, m.X, m.Y) <= r+10 {
				g.damageMonsterLocked(m, p, dmg)
			}
		}
		for _, gr := range g.guards {
			if gr.F != p.F && !gr.Dead && dist(x, y, gr.X, gr.Y) <= r {
				g.damageGuardLocked(gr, p, dmg)
			}
		}
		for _, st := range g.structs {
			if st.F != p.F && st.HP > 0 && dist(x, y, st.X, st.Y) <= r+18 {
				g.damageStructLocked(st, p, dmg*0.65)
			}
		}
	}
	healAllies := func(r, heal float64) {
		g.addEventLocked("heal", p.X, p.Y, p.F, heal, p.ID, p.ID)
		for _, q := range g.players {
			if q.F == p.F && !q.Dead && dist(p.X, p.Y, q.X, q.Y) <= r {
				actual := math.Min(heal, q.MaxHP-q.HP)
				q.HP += actual
				if actual > 0 && q.ID != p.ID {
					if q.healedBy == nil {
						q.healedBy = map[string]float64{}
					}
					q.healedBy[p.ID] = g.elapsed
					if p.Class == 4 {
						// Medic XP dari heal nyata, dibatasi ±30 XP/menit anti farming.
						p.healXPAcc += actual / 8
						if p.healXPWindow < 30 && p.healXPAcc >= 1 {
							give := int(p.healXPAcc)
							if give > 30-int(p.healXPWindow) {
								give = 30 - int(p.healXPWindow)
							}
							p.healXPAcc -= float64(give)
							p.healXPWindow += float64(give)
							g.gainXPLocked(p, give)
						}
					}
				}
			}
		}
	}
	switch n {
	case 1:
		p.CD[0] = 6
		switch p.Class {
		case 1: // Hujan Panah: beberapa anak panah fisik ke area sasaran
			g.addEventFromLocked("arrows", tx, ty, p.X, p.Y, p.F, 20*dmgScale(p), p.ID, "")
			area(tx, ty, 105, 20*dmgScale(p), 0)
		case 2: // Sapuan Tombak di depan + dorongan
			g.addEventLocked("spin", p.X, p.Y, p.F, 22*dmgScale(p), p.ID, "")
			area(p.X+math.Cos(p.Dir)*55, p.Y+math.Sin(p.Dir)*55, 105, 22*dmgScale(p), 0)
		case 3: // Bom Asap: damage kecil + musuh melambat karena pandangan tertutup
			g.addEventFromLocked("smoke", tx, ty, p.X, p.Y, p.F, 15*dmgScale(p), p.ID, "")
			area(tx, ty, 120, 15*dmgScale(p), 2.4)
		case 4: // Balut Cepat: perban untuk diri dan kawan sangat dekat
			healAllies(115, 28+float64(p.Level)*2)
		default: // Tebasan Putar pedang
			g.addEventLocked("spin", p.X, p.Y, p.F, 20*dmgScale(p), p.ID, "")
			area(p.X, p.Y, 118, 20*dmgScale(p), 0)
		}
	case 2:
		p.CD[1] = 8
		p.boostT = 2.6
		if p.Class == 1 { // Lompat Mundur pemanah
			p.kx -= math.Cos(p.Dir) * 330
			p.ky -= math.Sin(p.Dir) * 330
		}
		if p.Class == 2 { // Maju Perisai: lari sambil berlindung
			p.shieldT = math.Max(p.shieldT, 2.0)
			p.kx += math.Cos(p.Dir) * 180
			p.ky += math.Sin(p.Dir) * 180
		}
		g.addEventLocked("dash", p.X, p.Y, p.F, 0, p.ID, p.ID)
	case 3:
		p.CD[2] = 14
		switch p.Class {
		case 1: // Panah Berat satu sasaran
			g.addEventFromLocked("arrows", tx, ty, p.X, p.Y, p.F, 38*dmgScale(p), p.ID, "")
			area(tx, ty, 42, 38*dmgScale(p), 0)
		case 2: // Dinding Perisai
			p.shieldT = 4
			g.addEventLocked("shield", p.X, p.Y, p.F, 4, p.ID, p.ID)
		case 3: // Paku Tabur di tanah
			g.addEventFromLocked("spikes", tx, ty, p.X, p.Y, p.F, 22*dmgScale(p), p.ID, "")
			area(tx, ty, 110, 22*dmgScale(p), 3)
		case 4: // Rawat Kawan: perban dan obat lapangan
			healAllies(175, 48+float64(p.Level)*4)
		default: // Perban Lapangan pendekar
			healAllies(140, 22+float64(p.Level)*2)
		}
	}
}

// Upgrade markas pakai emas pribadi hasil aksi sendiri (kill, monster,
// menara, caravan yang dikawal). Bot memakai emasnya sendiri dengan tarif
// sama; tidak ada emas gratis dan tidak bisa memakai emas kawan.
var upgradeKinds = []string{"menara", "kristal", "pagar", "penjaga"}
var upgradeNames = []string{"Menara", "Kristal", "Pagar", "Prajurit Penjaga"}
var upgradeCosts = [4][3]int{{55, 80, 115}, {60, 95, 135}, {45, 70, 105}, {70, 105, 145}}

// buildingCosts: Barak/Lumbung per level {kayu, makanan}.
var buildingCosts = [3][2]int{{70, 50}, {120, 90}, {180, 140}}

// resourceCap: cap simpan tiap sumber daya, naik per level Lumbung.
func (g *Game) resourceCap(f int) int { return 350 + 150*g.buildings[f][1] }

func (g *Game) addResourceLocked(f int, kind string, amt int) {
	capRes := g.resourceCap(f)
	if kind == "kayu" {
		g.wood[f] = min(g.wood[f]+amt, capRes)
	} else {
		g.food[f] = min(g.food[f]+amt, capRes)
	}
}

func upgradeIndex(kind string) int {
	for i, k := range upgradeKinds {
		if k == kind {
			return i
		}
	}
	return -1
}

// buyUpgradeLocked: hanya di dekat kristal sendiri, emas pribadi cukup,
// maks Lv3. Mengembalikan pesan gagal (kosong = berhasil).
func (g *Game) buyUpgradeLocked(p *Player, kind string) string {
	if g.ended {
		return "Ronde selesai."
	}
	if p.Dead {
		return "Kamu sedang menunggu hidup lagi."
	}
	if kind == "barak" || kind == "lumbung" {
		bi := 0
		if kind == "lumbung" {
			bi = 1
		}
		lvl := g.buildings[p.F][bi]
		if lvl >= 3 {
			return kind + " sudah Lv3."
		}
		c := g.crystalLocked(p.F)
		if c == nil || dist(p.X, p.Y, c.X, c.Y) > 300 {
			return "Bangun hanya di dekat kristal sendiri."
		}
		woodCost, foodCost := buildingCosts[lvl][0], buildingCosts[lvl][1]
		if g.wood[p.F] < woodCost || g.food[p.F] < foodCost {
			return fmt.Sprintf("Butuh 🪵%d 🍖%d (punya 🪵%d 🍖%d). Pekerja mengumpulkan otomatis.", woodCost, foodCost, g.wood[p.F], g.food[p.F])
		}
		g.wood[p.F] -= woodCost
		g.food[p.F] -= foodCost
		g.buildings[p.F][bi]++
		if kind == "lumbung" { // pekerja tambahan
			bx, by := g.basePos(p.F)
			g.unitSeq++
			g.guards = append(g.guards, &Guard{ID: fmt.Sprintf("w%d", g.unitSeq), F: p.F, Kind: "pekerja", slot: 2 + g.buildings[p.F][bi], X: bx, Y: by, HP: 70, Max: 70})
		}
		g.msg = fmt.Sprintf("🏗️ Kubu %s membangun %s Lv%d", []string{"Biru", "Merah"}[p.F], kind, lvl+1)
		g.msgTill = time.Now().Add(4 * time.Second)
		g.addEventLocked("upgrade", c.X, c.Y, p.F, float64(lvl+1), p.ID, kind)
		return ""
	}
	idx := upgradeIndex(kind)
	if idx < 0 || p.Dead {
		return "Upgrade tidak dikenal."
	}
	lvl := g.upgrades[p.F][idx]
	if lvl >= 3 {
		return upgradeNames[idx] + " sudah Lv3 (maks)."
	}
	c := g.crystalLocked(p.F)
	if c == nil || c.HP <= 0 {
		return "Kristal sudah hancur."
	}
	if dist(p.X, p.Y, c.X, c.Y) > 270 {
		return "Upgrade hanya di dekat kristal sendiri."
	}
	cost := upgradeCosts[idx][lvl]
	if g.eventKind == "pasar" {
		cost = cost * 80 / 100
	}
	if p.Gold < cost {
		return fmt.Sprintf("Emasmu %d, butuh %d. Bunuh monster/musuh atau kawal caravan.", p.Gold, cost)
	}
	p.Gold -= cost
	g.gold[p.F] -= cost
	if g.gold[p.F] < 0 {
		g.gold[p.F] = 0
	}
	g.upgrades[p.F][idx]++
	nl := lvl + 1
	switch idx {
	case 0: // Menara: lebih tebal, pulih, yang hancur dibangun lagi separuh
		for _, st := range g.structs {
			if st.F == p.F && st.Kind == "tower" {
				st.Max += 120
				if st.HP <= 0 {
					st.HP = st.Max * 0.35
				} else {
					st.HP = math.Min(st.Max, st.HP+120)
				}
			}
		}
	case 1: // Kristal berlapis baja: HP naik + aura pulih lebih kuat
		c.Max += 180
		c.HP = math.Min(c.Max, c.HP+180)
	case 2: // Pagar kayu: Lv1 dibangun, Lv2/3 ditebalkan + dibangun lagi
		if nl == 1 {
			bx, by := g.basePos(p.F)
			dx, dy := g.baseDir(p.F)
			for _, off := range []float64{-230, -110, 110, 230} {
				g.structs = append(g.structs, &Struct{F: p.F, Kind: "fence", X: bx + dx*300 - dy*off, Y: by + dy*300 + dx*off, HP: 200, Max: 200})
			}
		} else {
			add := 150.0
			if nl == 3 {
				add = 200
			}
			for _, st := range g.structs {
				if st.F == p.F && st.Kind == "fence" {
					st.Max += add
					if st.HP <= 0 {
						st.HP = st.Max * 0.35
					} else {
						st.HP = math.Min(st.Max, st.HP+add)
					}
				}
			}
		}
	case 3: // Prajurit penjaga fisik baru berpatroli di kristal
		bx, by := g.basePos(p.F)
		dx, dy := g.baseDir(p.F)
		slot := nl - 1
		g.guards = append(g.guards, &Guard{
			ID: fmt.Sprintf("g%d-%d", p.F, slot), F: p.F, slot: slot, Kind: "penjaga",
			X: bx + dx*120 - dy*float64(slot-1)*110, Y: by + dy*120 + dx*float64(slot-1)*110,
			HP: 150, Max: 150,
		})
	}
	names := []string{"Biru", "Merah"}
	g.msg = fmt.Sprintf("🏰 Kubu %s upgrade %s Lv%d oleh %s!", names[p.F], upgradeNames[idx], nl, p.Name)
	g.msgTill = time.Now().Add(4 * time.Second)
	g.addEventLocked("upgrade", c.X, c.Y, p.F, float64(nl), p.ID, kind)
	return ""
}

// botMaybeUpgradeLocked: bot membeli dari emas hasil aksinya sendiri saat
// berada di dekat kristal (spawn/mundur pulih/pulang khusus upgrade).
func (g *Game) botMaybeUpgradeLocked(p *Player) {
	if !p.Bot || p.Dead || p.buyCD > 0 {
		return
	}
	// Bot pemimpin membangun barak/lumbung dari sumber daya tim yang sama.
	if g.countLocked(p.F, false) == 0 && g.buildings[p.F][0] < 3 && g.wood[p.F] >= buildingCosts[g.buildings[p.F][0]][0] && g.food[p.F] >= buildingCosts[g.buildings[p.F][0]][1] {
		if g.buyUpgradeLocked(p, "barak") == "" {
			p.buyCD = 8
			return
		}
	} else if g.countLocked(p.F, false) == 0 && g.buildings[p.F][1] < 3 && g.wood[p.F] >= buildingCosts[g.buildings[p.F][1]][0] && g.food[p.F] >= buildingCosts[g.buildings[p.F][1]][1] {
		if g.buyUpgradeLocked(p, "lumbung") == "" {
			p.buyCD = 8
			return
		}
	}
	c := g.crystalLocked(p.F)
	if c == nil || dist(p.X, p.Y, c.X, c.Y) > 270 {
		return
	}
	// Pilih jalur level terendah yang terjangkau; pagar didahulukan saat seri
	// karena paling murah dan langsung terasa.
	best, bestLvl, bestCost := -1, 99, 1<<30
	for idx := 0; idx < 4; idx++ {
		lvl := g.upgrades[p.F][idx]
		if lvl >= 3 {
			continue
		}
		cost := upgradeCosts[idx][lvl]
		if p.Gold >= cost && (lvl < bestLvl || (lvl == bestLvl && cost < bestCost)) {
			best, bestLvl, bestCost = idx, lvl, cost
		}
	}
	if best >= 0 {
		if g.buyUpgradeLocked(p, upgradeKinds[best]) == "" {
			p.buyCD = 25
			p.upgradeTrip = false
		}
	}
}

// botWantsUpgradeTrip: bot non-penyerang dengan emas cukup pulang upgrade,
// supaya emas hasil aksinya benar-benar dipakai, bukan menumpuk. Penyerang
// (role 0/1) tetap menekan markas lawan.
func (g *Game) botWantsUpgradeTrip(p *Player) bool {
	if !p.Bot || p.role == 0 || p.role == 1 || p.retreat || p.buyCD > 0 {
		return false
	}
	for idx := 0; idx < 4; idx++ {
		lvl := g.upgrades[p.F][idx]
		if lvl < 3 && p.Gold >= upgradeCosts[idx][lvl]+20 {
			return true
		}
	}
	return false
}

func (g *Game) damageStructLocked(st *Struct, p *Player, dmg float64) {
	if st.HP <= 0 || g.ended {
		return
	}
	if g.phase == 1 && (st.Kind == "tower" || st.Kind == "crystal") {
		g.addEventLocked("shield", st.X, st.Y, st.F, 0, "", "")
		return // perisai kayu babak 1
	}
	if st.Kind == "crystal" {
		towerDown := false
		for _, s := range g.structs {
			if s.F == st.F && s.Kind == "tower" && s.HP <= 0 {
				towerDown = true
			}
		}
		if !towerDown && g.phase < 3 {
			return
		} // kristal terkunci sampai menara jatuh
	}
	if p != nil && p.buffKind == "palu" && p.buffT > 0 {
		dmg *= 1.35
	}
	if g.elapsed >= 420 {
		dmg *= 1.35
	}
	st.HP = math.Max(0, st.HP-dmg)
	actor := ""
	if p != nil {
		actor = p.ID
	}
	g.addEventLocked("struct", st.X, st.Y, st.F, dmg, actor, "")
	if st.HP == 0 && st.Kind == "tower" && !st.counted {
		st.counted = true
		g.stats[1-st.F].Towers++
		g.logLocked("Menara kubu " + []string{"Biru", "Merah"}[st.F] + " hancur")
		g.msg = "Menara hancur!"
		g.msgTill = time.Now().Add(3 * time.Second)
	}
	if p != nil {
		g.checkStructDownLocked(st, p)
	} else if st.HP == 0 && st.Kind == "crystal" {
		g.endRoundLocked(1-st.F, "kristal hancur")
	}
}
func (g *Game) checkStructDownLocked(bs *Struct, p *Player) {
	if bs.Kind == "tower" && bs.HP == 0 {
		p.Gold += 50
		g.gold[p.F] += 50
		g.gainXPLocked(p, 60)
	}
	if bs.Kind == "fence" && bs.HP == 0 {
		g.msg = "Pagar jebol!"
		g.msgTill = time.Now().Add(3 * time.Second)
		p.Gold += 15
		g.gold[p.F] += 15
		g.gainXPLocked(p, 20)
	}
	if bs.Kind == "crystal" && bs.HP == 0 {
		g.gainXPLocked(p, 100)
		g.endRoundLocked(1-bs.F, "kristal hancur")
	}
}

// damageMonsterLocked: monster mati memberi XP + emas + pulih ke pembunuh.
func (g *Game) damageMonsterLocked(m *Monster, attacker *Player, dmg float64) {
	if m.HP <= 0 || attacker == nil || !m.active || g.ended {
		return
	}
	m.HP -= dmg
	if d := dist(attacker.X, attacker.Y, m.X, m.Y); d > 0.01 {
		kb := 95.0
		if m.Kind == "bos" {
			kb = 38
		}
		m.kx += (m.X - attacker.X) / d * kb
		m.ky += (m.Y - attacker.Y) / d * kb
	}
	m.targetID = attacker.ID // monster membalas penyerangnya
	g.addEventLocked("hit", m.X, m.Y, 2, dmg, attacker.ID, m.ID)
	if m.HP > 0 {
		return
	}
	m.HP = 0
	if m.Kind == "bos" {
		g.stats[attacker.F].Bosses++
		g.logLocked("Mini-bos tumbang oleh " + attacker.Name + " (kubu " + []string{"Biru", "Merah"}[attacker.F] + ")")
		m.Respawn = 9999
		m.active = false
		if g.elapsed < 300 {
			m.Respawn = 300 - g.elapsed
		} // muncul lagi babak 3
		g.msg = "👑 Mini-bos " + m.Name + " tumbang oleh " + attacker.Name + "! +" + fmt.Sprint(m.Gold) + " emas"
		g.msgTill = time.Now().Add(5 * time.Second)
	} else {
		m.Respawn = 35
	}
	attacker.Gold += m.Gold
	g.gold[attacker.F] += m.Gold
	attacker.HP = math.Min(attacker.MaxHP, attacker.HP+m.Heal)
	// Buff fisik monster; mini-bos memberi Palu Kepung ke pembunuh + kawan dekat.
	dur := 35.0
	if m.Buff == "kulit" {
		dur = 45
	}
	if m.Buff == "palu" {
		dur = 60
	}
	if g.eventKind == "monster" {
		dur *= 1.5
	}
	attacker.buffKind, attacker.buffT = m.Buff, dur
	if m.Kind == "bos" {
		for _, q := range g.players {
			if q.F == attacker.F && !q.Dead && dist(q.X, q.Y, attacker.X, attacker.Y) < 260 {
				q.buffKind, q.buffT = "palu", dur
			}
		}
	}
	g.addEventLocked("buff", attacker.X, attacker.Y, attacker.F, dur, attacker.ID, m.Buff)
	if m.Kind == "bos" {
		// Kawan dalam radius 260 dari bos ikut dapat hadiah tim.
		for _, q := range g.players {
			if q.F == attacker.F && q.ID != attacker.ID && !q.Dead && dist(q.X, q.Y, m.X, m.Y) <= 260 {
				q.Gold += 30
				g.gold[q.F] += 30
				g.gainXPLocked(q, 40)
				g.addEventLocked("loot", q.X, q.Y, q.F, 30, q.ID, m.ID)
			}
		}
	}
	g.gainXPLocked(attacker, m.XP) // pembunuh; monster hutan tetap hanya pembunuh
	g.addEventLocked("loot", m.X, m.Y, attacker.F, float64(m.Gold), attacker.ID, m.ID)
	g.addEventLocked("death", m.X, m.Y, 2, 0, attacker.ID, m.ID)
}

func (g *Game) damageGuardLocked(gr *Guard, attacker *Player, dmg float64) {
	if gr.Dead || g.ended {
		return
	}
	gr.HP -= dmg
	if attacker != nil {
		if d := dist(attacker.X, attacker.Y, gr.X, gr.Y); d > 0.01 {
			gr.kx += (gr.X - attacker.X) / d * 80
			gr.ky += (gr.Y - attacker.Y) / d * 80
		}
	}
	actor := ""
	if attacker != nil {
		actor = attacker.ID
	}
	g.addEventLocked("hit", gr.X, gr.Y, gr.F, dmg, actor, gr.ID)
	if gr.HP <= 0 {
		gr.HP, gr.Dead = 0, true
		gr.respawn = 20
		if gr.Kind == "pekerja" {
			gr.respawn = 12
		}
		if gr.Kind != "pekerja" && gr.Kind != "penjaga" {
			gr.respawn = 9999
		} // pasukan latih tidak hidup sendiri
		g.addEventLocked("death", gr.X, gr.Y, gr.F, 0, actor, gr.ID)
		if attacker != nil {
			goldGain, xpGain := 12, 20
			if gr.Kind == "pekerja" || gr.Kind == "penjaga" {
				goldGain, xpGain = 10, 15
			}
			attacker.Gold += goldGain
			g.gold[attacker.F] += goldGain
			g.gainXPLocked(attacker, xpGain)
		}
	}
}

func (g *Game) damagePlayerLocked(victim, attacker *Player, dmg float64) {
	if victim.Dead || g.ended {
		return
	}
	// Pos pulih netral zona aman: tidak ada serangan masuk/keluar desa.
	if g.inTown(victim.X, victim.Y) || (attacker != nil && g.inTown(attacker.X, attacker.Y)) {
		return
	}
	if victim.shieldT > 0 {
		dmg *= 0.50
	}
	if victim.buffKind == "kulit" && victim.buffT > 0 {
		dmg *= 0.8
	}
	if attacker != nil {
		if victim.contrib == nil {
			victim.contrib = map[string]float64{}
		}
		victim.contrib[attacker.ID] = g.elapsed
	}
	if victim.Class == 2 && attacker != nil {
		nearAlly := false
		for _, q := range g.players {
			if q.F == victim.F && q.ID != victim.ID && !q.Dead && dist(q.X, q.Y, victim.X, victim.Y) < 220 {
				nearAlly = true
			}
		}
		if nearAlly {
			// XP tank dari damage ditahan, dibatasi 30 XP/menit.
			victim.tankXPAcc += dmg / 6
			if victim.tankXPWindow < 30 && victim.tankXPAcc >= 1 {
				give := int(victim.tankXPAcc)
				if give > 30-int(victim.tankXPWindow) {
					give = 30 - int(victim.tankXPWindow)
				}
				victim.tankXPAcc -= float64(give)
				victim.tankXPWindow += float64(give)
				g.gainXPLocked(victim, give)
			}
		}
	}
	victim.HP -= dmg
	if attacker != nil {
		if d := dist(attacker.X, attacker.Y, victim.X, victim.Y); d > 0.01 {
			victim.kx += (victim.X - attacker.X) / d * 120
			victim.ky += (victim.Y - attacker.Y) / d * 120
		}
	}
	actor := ""
	if attacker != nil {
		actor = attacker.ID
	}
	g.addEventLocked("hit", victim.X, victim.Y, victim.F, dmg, actor, victim.ID)
	if victim.HP <= 0 {
		victim.HP = 0
		victim.Dead = true
		victim.respawn = 4
		if g.phase == 3 {
			victim.respawn = 4 + math.Min(3, (g.elapsed-300)/60)
		}
		if c := g.crystalLocked(victim.F); c != nil && c.HP < c.Max*0.35 {
			victim.respawn = math.Max(3, victim.respawn-1)
		} // comeback markas sekarat
		g.addEventLocked("death", victim.X, victim.Y, victim.F, 0, actor, victim.ID)
		if attacker != nil {
			attacker.Kills++
			g.stats[attacker.F].Kills++
			goldGain, xpGain := 25, 45
			// Bounty pemimpin terkuat kubu lawan (comeback).
			strongest := true
			for _, q := range g.players {
				if q.F == victim.F && q.ID != victim.ID && (q.Level > victim.Level || (q.Level == victim.Level && q.Kills > victim.Kills)) {
					strongest = false
				}
			}
			if strongest && (victim.Level >= 3 || victim.Kills >= 3) {
				goldGain += 35
				xpGain += 25
			}
			attacker.Gold += goldGain
			g.gold[attacker.F] += goldGain
			g.gainXPLocked(attacker, xpGain)
			// Assist kontribusi nyata 6 detik: damage/slow ke korban + heal ke pembunuh.
			seen := map[string]bool{attacker.ID: true}
			assist := func(id string) {
				if seen[id] {
					return
				}
				seen[id] = true
				if q, ok := g.players[id]; ok && q.F == attacker.F && !q.Dead {
					q.assists++
					q.Gold += 10
					g.gold[q.F] += 10
					g.gainXPLocked(q, 18)
					g.addEventLocked("assist", q.X, q.Y, q.F, 18, q.ID, victim.ID)
				}
			}
			for id, t := range victim.contrib {
				if g.elapsed-t <= 6 {
					assist(id)
				}
			}
			for id, t := range attacker.healedBy {
				if g.elapsed-t <= 6 {
					assist(id)
				}
			}
		}
	}
}

func (g *Game) tryAttackLocked(p *Player) {
	if p.Dead || g.ended || g.inTown(p.X, p.Y) {
		return // zona aman: tidak menyerang keluar juga
	}
	if p.atkCD > 0 {
		p.atkBuf = 0.2 // klik sesaat sebelum siap tidak hilang
		return
	}
	p.atkBuf = 0
	p.atkCD = stat(p).AtkCD
	// Bidik dulu ke sasaran terdekat dalam jangkauan sebelum event animasi
	// dikirim, supaya busur/tombak/pedang menghadap sasaran sejak frame
	// pertama (bukan arah jalan lama lalu berputar menyusul).
	{
		bestD := stat(p).Range + 18
		var tx, ty float64
		found := false
		for _, q := range g.players {
			if q.F != p.F && !q.Dead && !g.inTown(q.X, q.Y) {
				if d := dist(p.X, p.Y, q.X, q.Y); d < bestD {
					bestD, tx, ty, found = d, q.X, q.Y, true
				}
			}
		}
		for _, m := range g.monsters {
			if m.HP > 0 && m.active {
				if d := dist(p.X, p.Y, m.X, m.Y); d < bestD {
					bestD, tx, ty, found = d, m.X, m.Y, true
				}
			}
		}
		for _, gr := range g.guards {
			if gr.F != p.F && !gr.Dead {
				if d := dist(p.X, p.Y, gr.X, gr.Y); d < bestD {
					bestD, tx, ty, found = d, gr.X, gr.Y, true
				}
			}
		}
		for _, st := range g.structs {
			if st.F != p.F && st.HP > 0 {
				if d := dist(p.X, p.Y, st.X, st.Y); d < bestD {
					bestD, tx, ty, found = d, st.X, st.Y, true
				}
			}
		}
		if found {
			p.Dir = math.Atan2(ty-p.Y, tx-p.X)
		}
	}
	// Animasi serangan selalu terlihat, termasuk saat meleset, supaya
	// serangan terasa responsif. Klien menggambarnya per peran: pedang
	// berayun, busur tarik-lepas diam membidik, tombak menusuk, bom
	// dilempar, perban terulur.
	g.addEventLocked("swing", p.X, p.Y, p.F, p.Dir, p.ID, "")
	// target pemain musuh terdekat
	var best *Player
	bestD := stat(p).Range
	for _, q := range g.players {
		if q.F == p.F || q.Dead || g.inTown(q.X, q.Y) {
			continue // musuh di zona aman tidak bisa diserang; jangan buang pukulan
		}
		if d := dist(p.X, p.Y, q.X, q.Y); d < bestD {
			best, bestD = q, d
		}
	}
	if best != nil {
		p.Dir = math.Atan2(best.Y-p.Y, best.X-p.X)
		if stat(p).Range > 110 {
			g.addEventFromLocked("shot", best.X, best.Y, p.X, p.Y-24, p.F, stat(p).Dmg, p.ID, best.ID)
		}
		g.damagePlayerLocked(best, p, stat(p).Dmg*dmgScale(p))
		return
	}
	// monster netral terdekat
	var mon *Monster
	md := stat(p).Range
	for _, m := range g.monsters {
		r := stat(p).Range
		if m.Kind == "bos" {
			r = stat(p).Range + 16
		}
		if m.HP > 0 && m.active {
			if d := dist(p.X, p.Y, m.X, m.Y); d < r && d < md+16 {
				mon, md = m, d
			}
		}
	}
	if mon != nil {
		p.Dir = math.Atan2(mon.Y-p.Y, mon.X-p.X)
		if stat(p).Range > 110 {
			g.addEventFromLocked("shot", mon.X, mon.Y, p.X, p.Y-24, p.F, stat(p).Dmg, p.ID, mon.ID)
		}
		g.damageMonsterLocked(mon, p, stat(p).Dmg*dmgScale(p))
		return
	}
	// prajurit penjaga musuh
	var grd *Guard
	gd := stat(p).Range
	for _, gr := range g.guards {
		if gr.F != p.F && !gr.Dead {
			if d := dist(p.X, p.Y, gr.X, gr.Y); d < gd {
				grd, gd = gr, d
			}
		}
	}
	if grd != nil {
		p.Dir = math.Atan2(grd.Y-p.Y, grd.X-p.X)
		if stat(p).Range > 110 {
			g.addEventFromLocked("shot", grd.X, grd.Y, p.X, p.Y-24, p.F, stat(p).Dmg, p.ID, grd.ID)
		}
		g.damageGuardLocked(grd, p, stat(p).Dmg*dmgScale(p))
		return
	}
	// Caravan tidak dihancurkan: rebut/curi dengan berdiri di lingkaran.
	if g.cart.State != "wait" && dist(p.X, p.Y, g.cart.X, g.cart.Y) < stat(p).Range+18 {
		g.addEventLocked("swing", g.cart.X, g.cart.Y, p.F, 0, p.ID, "")
		return
	}
	var bs *Struct
	bd := stat(p).Range + 18
	for _, st := range g.structs {
		if st.F == p.F || st.HP <= 0 {
			continue
		}
		if d := dist(p.X, p.Y, st.X, st.Y); d < bd {
			bs, bd = st, d
		}
	}
	if bs != nil {
		p.Dir = math.Atan2(bs.Y-p.Y, bs.X-p.X)
		g.damageStructLocked(bs, p, stat(p).Dmg*0.85*dmgScale(p))
	}
}

// AI bot sederhana per peran.
func (g *Game) botThinkLocked(p *Player) {
	p.dx, p.dy, p.attack = 0, 0, false
	if p.Dead {
		return
	}
	bx, by := g.basePos(p.F)
	ebx, eby := g.basePos(1 - p.F)
	var tx, ty float64
	engage := 280.0
	if p.role == 0 || p.role == 1 {
		engage = 165 // penyerang fokus dorong markas, tidak terpancing perang tengah
	}
	// Bot pengarah objektif fase + perintah kubu, bukan tugas tetap.
	// role dipakai sebagai slot 0..4 di kubu.
	stance := g.stance[p.F]
	if g.countLocked(p.F, false) == 0 {
		// Kubu bot murni memilih perintah sendiri mengikuti fase/skor.
		if g.phase == 1 {
			stance = "kawal"
		} else if g.phase == 3 {
			stance = "serang"
		} else if g.scoreLocked(p.F) < g.scoreLocked(1-p.F) {
			stance = "kawal"
		} else {
			stance = "serang"
		}
	}
	cartTarget := func() (float64, float64) {
		if g.cart.State == "escort" && g.cart.Owner == p.F {
			destX, destY := bx, by
			if g.cart.Ram {
				destX, destY = ebx, eby
			}
			if dist(p.X, p.Y, g.cart.X, g.cart.Y) > 120 {
				return g.cart.X, g.cart.Y
			}
			dd := dist(g.cart.X, g.cart.Y, destX, destY)
			if dd > 1 {
				return g.cart.X + (destX-g.cart.X)/dd*75, g.cart.Y + (destY-g.cart.Y)/dd*75
			}
			return g.cart.X, g.cart.Y
		}
		return g.cart.X, g.cart.Y
	}
	monsterTarget := func() (float64, float64) {
		bestD := 1e9
		tx2, ty2 := worldW/2, worldH/2
		for _, m := range g.monsters {
			if m.HP > 0 && m.active {
				if g.phase == 1 && g.ownSide(m.X, m.Y) != p.F {
					continue // babak 1 farming sisi sendiri, tidak menyeberang
				}
				d := dist(p.X, p.Y, m.X, m.Y)
				if d < bestD {
					bestD, tx2, ty2 = d, m.X, m.Y
				}
			}
		}
		return tx2, ty2
	}
	towerTarget := func() (float64, float64) {
		// Menara lawan terdekat yang hidup, lalu kristal.
		bestD := 1e9
		tx2, ty2 := ebx, eby
		for _, st := range g.structs {
			if st.F != p.F && st.Kind == "tower" && st.HP > 0 {
				d := dist(p.X, p.Y, st.X, st.Y)
				if d < bestD {
					bestD, tx2, ty2 = d, st.X, st.Y
				}
			}
		}
		return tx2, ty2
	}
	switch {
	case g.phase == 1:
		if p.role <= 1 {
			tx, ty = cartTarget()
		} else if p.role <= 3 {
			tx, ty = monsterTarget()
		} else {
			tx, ty = worldW/2, worldH/2
		}
	case stance == "bertahan":
		if false {
			tx, ty = cartTarget()
		} else {
			ang := float64(time.Now().UnixMilli())/1000*0.22 + p.phase
			tx, ty = bx+math.Cos(ang)*150, by+math.Sin(ang)*190
		}
		engage = 430
	case stance == "kawal":
		if p.role <= 2 {
			tx, ty = cartTarget()
		} else if p.role == 3 {
			tx, ty = monsterTarget()
		} else {
			tx, ty = cartTarget()
		}
	default: // serang
		if p.role <= 2 {
			tx, ty = towerTarget()
		} else if p.role == 3 {
			tx, ty = cartTarget()
		} else {
			tx, ty = monsterTarget()
		}
		if g.phase == 3 && p.role >= 3 {
			tx, ty = towerTarget()
		} // babak akhir tidak farming sendiri
	}
	if pt := g.pingTarget[p.F]; pt.kind != "" && time.Now().Before(pt.until) && p.role <= 2 && !p.retreat {
		tx, ty = pt.x, pt.y // bot kawan menanggapi ping pemain
	}
	if g.phase == 3 {
		engage = 240
	}
	_ = ebx
	_ = eby
	// musuh dekat? lawan
	var enemy *Player
	ed := engage
	if g.inTown(p.X, p.Y) {
		ed = 0 // di dalam desa tidak menyerang; jalan keluar ke objektif dulu
	}
	for _, q := range g.players {
		if q.F == p.F || q.Dead || g.inTown(q.X, q.Y) {
			continue // musuh di pos pulih tidak bisa diserang, jangan dikejar
		}
		if d := dist(p.X, p.Y, q.X, q.Y); d < ed {
			enemy, ed = q, d
		}
	}
	// bot pakai skill dasar
	nearEnemies := 0
	for _, q := range g.players {
		if q.F != p.F && !q.Dead && !g.inTown(q.X, q.Y) && dist(p.X, p.Y, q.X, q.Y) <= 118 {
			nearEnemies++
		}
	}
	// monster terdekat + apakah mini-bos sedang mengejar bot ini
	var mon *Monster
	md := 1e9
	bossChasing := false
	for _, m := range g.monsters {
		if m.HP <= 0 || !m.active {
			continue // mini-bos belum muncul tidak dilawan (tidak terlihat)
		}
		if d := dist(p.X, p.Y, m.X, m.Y); d < md {
			mon, md = m, d
		}
		if m.Kind == "bos" && m.targetID == p.ID {
			bossChasing = true
		}
		if dist(p.X, p.Y, m.X, m.Y) <= 118 {
			nearEnemies++
		}
	}
	allyHurt := false
	for _, q := range g.players {
		if q.F == p.F && !q.Dead && q.HP < q.MaxHP*0.55 && dist(p.X, p.Y, q.X, q.Y) < 175 {
			allyHurt = true
		}
	}
	if p.Class == 4 && allyHurt && p.CD[2] <= 0 {
		p.skill = 3
	} else if p.Class == 2 && nearEnemies >= 1 && p.HP < p.MaxHP*0.65 && p.CD[2] <= 0 {
		p.skill = 3
	} else if p.HP < p.MaxHP*0.45 && p.CD[2] <= 0 && p.Class != 1 && p.Class != 3 {
		p.skill = 3
	} else if nearEnemies >= 2 && p.CD[0] <= 0 {
		p.skill = 1
	} else if p.HP < 28 && p.CD[1] <= 0 {
		p.skill = 2
	}
	// Mundur menyembuhkan diri (latch sampai 85%): ke pos pulih terdekat
	// (pos pulih netral) bila lebih dekat daripada markas.
	if p.role != 3 && (p.HP < 32 || (bossChasing && p.HP < p.MaxHP*0.5)) {
		p.retreat = true
	}
	if p.retreat {
		if p.HP > p.MaxHP*0.85 {
			p.retreat = false
		} else {
			enemy = nil
			tx, ty = bx, by
			bestSafe := dist(p.X, p.Y, bx, by)
			for _, sz := range g.towns() {
				if d := dist(p.X, p.Y, sz[0], sz[1]+92); d < bestSafe {
					bestSafe, tx, ty = d, sz[0], sz[1]+92 // teras Balai, di dalam zona sembuh
				}
			}
			if dist(p.X, p.Y, tx, ty) < 46 {
				return // diam di sumur/kristal sampai pulih
			}
		}
	}
	// Manusia AFK digerakkan bot untuk objektif, tetapi TIDAK pulang
	// upgrade / membelanjakan emas pemain: upgradeTrip hanya bot asli.
	if !p.Bot {
		p.upgradeTrip = false
	}
	if p.Bot && !p.retreat && g.botWantsUpgradeTrip(p) {
		p.upgradeTrip = true
	}
	if p.Bot && p.upgradeTrip && !p.retreat {
		enemy = nil
		tx, ty = bx, by
		if dist(p.X, p.Y, bx, by) < 120 {
			p.upgradeTrip = false
			return // diam di kristal; pembelian terjadi di tick
		}
	}
	if p.Class == 4 && enemy == nil {
		// Medic mengikuti kawan terluka terdekat.
		var ally *Player
		ad := 1e9
		for _, q := range g.players {
			if q.F == p.F && q.ID != p.ID && !q.Dead && q.HP < q.MaxHP*0.75 {
				if d := dist(p.X, p.Y, q.X, q.Y); d < ad {
					ally, ad = q, d
				}
			}
		}
		if ally != nil && ad > 95 {
			tx, ty = ally.X, ally.Y
		}
	}
	if enemy != nil {
		if stat(p).Range > 110 && ed < 105 && !p.retreat {
			// Pemanah/pelempar menjaga jarak fisik dari musuh.
			tx, ty = p.X+(p.X-enemy.X), p.Y+(p.Y-enemy.Y)
		} else if ed > stat(p).Range-12 {
			tx, ty = enemy.X, enemy.Y
		} else {
			p.attack = true
			return
		}
	} else if !p.retreat && mon != nil && func() bool {
		// Bot melawan monster hanya yang dekat jalurnya (tidak farming jauh
		// mengabaikan markas). Mini-bos hanya dilawan bareng kawan + HP cukup.
		if mon.Kind == "bos" {
			if md > 200 || p.HP < p.MaxHP*0.65 {
				return false
			}
			for _, q := range g.players {
				if q.F == p.F && q.ID != p.ID && !q.Dead && dist(p.X, p.Y, q.X, q.Y) < 240 {
					return true
				}
			}
			return false
		}
		return md < 150 && (p.role == 2 || p.role == 4 || md < 92 || mon.targetID == p.ID)
	}() {
		if md > stat(p).Range-10 {
			tx, ty = mon.X, mon.Y
		} else {
			p.attack = true
			return
		}
	} else {
		// serang bangunan/caravan musuh kalau dalam jangkauan
		// caravan dicuri dengan kehadiran, bukan dipukul
		for _, s := range g.structs {
			if !p.retreat && s.F != p.F && s.HP > 0 && dist(p.X, p.Y, s.X, s.Y) < stat(p).Range {
				p.attack = true
				return
			}
		}
		// penyerang berhenti di dekat kristal lawan untuk memukul
		if !p.retreat && (p.role == 0 || p.role == 1) && dist(p.X, p.Y, ebx, eby) < stat(p).Range {
			p.attack = true
			return
		}
	}
	tx, ty = g.routeTarget(p.X, p.Y, tx, ty)
	d := dist(p.X, p.Y, tx, ty)
	if d > 24 {
		p.dx, p.dy = g.steerAroundTrees(p.X, p.Y, (tx-p.X)/d, (ty-p.Y)/d)
	}
}

// tickMonsters: monster mengejar pemain terdekat di areanya, menyerang dari
// dekat, pulang+pulih bila ditarik terlalu jauh dari rumahnya (leash), dan
// muncul lagi berkala sesudah mati. Monster tidak masuk pos pulih.
func (g *Game) tickMonstersLocked(dt float64) {
	for _, m := range g.monsters {
		if m.HP <= 0 {
			m.Respawn -= dt
			if m.Respawn <= 0 {
				m.HP, m.X, m.Y, m.targetID = m.Max, m.HomeX, m.HomeY, ""
				m.active = true
				m.vx, m.vy, m.kx, m.ky = 0, 0, 0, 0
				if m.Kind == "bos" {
					g.msg = "👑 Mini-bos muncul di Sarang Selatan! Kalahkan untuk Palu Kepung"
					g.msgTill = time.Now().Add(5 * time.Second)
				}
			}
			continue
		}
		if !m.active {
			continue
		}
		if m.atkCD > 0 {
			m.atkCD -= dt
		}
		aggro := 215.0
		leash := 360.0
		if m.Kind == "bos" {
			aggro, leash = 205, 400
		}
		if g.weather == "malam" {
			aggro *= 1.4 // monster DAN mini-bos lebih galak di malam hari
		}
		homeD := dist(m.X, m.Y, m.HomeX, m.HomeY)
		// target: penyerang terakhir bila masih dekat, selain itu terdekat
		var target *Player
		td := aggro
		for _, p := range g.players {
			if p.Dead || g.inTown(p.X, p.Y) {
				continue
			}
			d := dist(m.X, m.Y, p.X, p.Y)
			if p.ID == m.targetID && d < aggro+130 {
				target, td = p, d
				break
			}
			if d < td {
				target, td = p, d
			}
		}
		var tx, ty, sp float64
		switch {
		case homeD > leash:
			// ditarik terlalu jauh: pulang dan pulih, abaikan target
			m.targetID = ""
			tx, ty, sp = m.HomeX, m.HomeY, m.Speed*1.25
			m.HP = math.Min(m.Max, m.HP+22*dt)
		case target != nil:
			m.targetID = target.ID
			reach := 56.0
			if m.Kind == "bos" {
				reach = 72
			}
			if td <= reach {
				if m.atkCD <= 0 {
					m.atkCD = 0.9
					g.addEventFromLocked("claw", target.X, target.Y, m.X, m.Y, 2, m.Dmg, m.ID, target.ID)
					g.damagePlayerLocked(target, nil, m.Dmg)
				}
				continue
			}
			tx, ty, sp = target.X, target.Y, m.Speed
		default:
			m.targetID = ""
			// berkeliaran pelan di sekitar rumah; pulih perlahan bila luka
			m.phase += dt * 0.35
			tx = m.HomeX + math.Cos(m.phase)*55
			ty = m.HomeY + math.Sin(m.phase*1.3)*40
			sp = 34
			if homeD < 130 {
				m.HP = math.Min(m.Max, m.HP+6*dt)
			}
		}
		d := dist(m.X, m.Y, tx, ty)
		var dvx, dvy float64
		if d > 8 {
			s := sp
			if g.inRiverSlow(m.X, m.Y) {
				s *= 0.45
			}
			// melambat halus saat mendekati target, tidak berhenti mendadak
			s *= math.Min(1, d/70)
			dvx, dvy = (tx-m.X)/d*s, (ty-m.Y)/d*s
		}
		m.vx = approach(m.vx, dvx, 620*dt)
		m.vy = approach(m.vy, dvy, 620*dt)
		m.X += (m.vx + m.kx) * dt
		m.Y += (m.vy + m.ky) * dt
		decay := math.Exp(-9 * dt)
		m.kx, m.ky = m.kx*decay, m.ky*decay
		m.X = math.Max(24, math.Min(worldW-24, m.X))
		m.Y = math.Max(24, math.Min(worldH-24, m.Y))
		m.X, m.Y, m.vx, m.vy = g.collideWorldSlide(m.X, m.Y, m.vx, m.vy, 24)
		for _, sz := range g.towns() {
			dx, dy := (m.X-sz[0])/176, (m.Y-(sz[1]+34))/128
			if q := dx*dx + dy*dy; q < 1 && q > 0.0001 {
				k := 1 / math.Sqrt(q)
				m.X = sz[0] + (m.X-sz[0])*k
				m.Y = sz[1] + 34 + (m.Y-(sz[1]+34))*k
			}
		}
	}
}

// Pasukan RTS santai: pekerja kumpul sumber daya otomatis, pasukan latih
// mengikuti perintah kubu (serang/bertahan/kawal). Pemain pemimpin tetap
// bisa ikut bertarung manual; pasukan tidak dapat XP/level.
func (g *Game) troopCountLocked(f int) int {
	n := 0
	for _, u := range g.guards {
		if u.F == f && !u.Dead && u.Kind != "pekerja" && u.Kind != "penjaga" {
			n++
		}
	}
	return n
}
func (g *Game) trainUnitLocked(f int, kind string) string {
	if g.ended {
		return "Ronde selesai."
	}
	if kind != "pedang" && kind != "panah" && kind != "perisai" {
		return "Pasukan tidak dikenal."
	}
	capTroops := 6 + g.buildings[f][0]*3
	if g.troopCountLocked(f) >= capTroops {
		return fmt.Sprintf("Pasukan penuh (%d). Bangun/naikkan Barak.", capTroops)
	}
	woodCost, foodCost := 40, 35
	if kind == "panah" {
		woodCost, foodCost = 50, 25
	}
	if kind == "perisai" {
		woodCost, foodCost = 45, 55
	}
	if g.wood[f] < woodCost || g.food[f] < foodCost {
		return fmt.Sprintf("Butuh 🪵%d 🍖%d untuk latih %s.", woodCost, foodCost, kind)
	}
	g.wood[f] -= woodCost
	g.food[f] -= foodCost
	bx, by := g.basePos(f)
	dx, dy := g.baseDir(f)
	hp := 95.0
	if kind == "panah" {
		hp = 70
	}
	if kind == "perisai" {
		hp = 150
	}
	g.unitSeq++
	g.guards = append(g.guards, &Guard{ID: fmt.Sprintf("u%d", g.unitSeq), F: f, Kind: kind, slot: g.unitSeq % 7, X: bx + dx*90 - dy*float64(g.unitSeq%5-2)*45, Y: by + dy*90 + dx*float64(g.unitSeq%5-2)*45, HP: hp, Max: hp, phase: float64(g.unitSeq)})
	g.addEventLocked("train", bx, by, f, 1, "", kind)
	return ""
}
func (g *Game) tickTrainLocked(dt float64) {
	for f := 0; f < 2; f++ {
		if !g.autoTrain[f] || g.ended {
			continue
		}
		g.trainT[f] -= dt
		if g.trainT[f] > 0 {
			continue
		}
		kinds := []string{"pedang", "panah", "perisai"}
		start := g.trainCount[f] % 3
		g.trainT[f] = 3 // gagal: coba lagi 3 dtk, bukan buang siklus 14 dtk
		for i := 0; i < 3; i++ {
			if g.trainUnitLocked(f, kinds[(start+i)%3]) == "" {
				g.trainCount[f]++
				g.trainT[f] = 12 - float64(g.buildings[f][0])*2
				if g.trainT[f] < 6 {
					g.trainT[f] = 6
				}
				break
			}
		}
	}
}

// workerTarget: zona kumpul pekerja per map. Slot 0/1/4/5 aman dekat
// markas, slot 2/3 kaya dekat sungai (hasil besar, mudah di-raid).
// Zona kubu Merah = cermin putar 180 derajat zona Biru.
func (g *Game) workerTarget(f, slot int) (kind string, x, y float64, rich bool) {
	kinds := []string{"kayu", "makanan", "kayu", "makanan", "kayu", "makanan"}
	z := mapWorkerZones[g.mapID][slot%6]
	if f == 1 {
		return kinds[slot%6], worldW - z[0], worldH - z[1], slot%6 == 2 || slot%6 == 3
	}
	return kinds[slot%6], z[0], z[1], slot%6 == 2 || slot%6 == 3
}
func workerTarget(f, slot int) (string, float64, float64, bool) {
	return (&Game{}).workerTarget(f, slot)
}

// fencePush: pagar segmen tegak lurus arah markas (vertikal di map 1,
// diagonal di map 2). Musuh didorong kembali ke sisi asalnya.
func (g *Game) fencePush(st *Struct, x, y, prevX, prevY, r float64) (float64, float64, bool) {
	dx, dy := g.baseDir(st.F)
	px, py := -dy, dx
	ax, ay := st.X-px*50, st.Y-py*50
	bx, by := st.X+px*50, st.Y+py*50
	t := ((x-ax)*(bx-ax) + (y-ay)*(by-ay)) / 10000
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	cx, cy := ax+t*(bx-ax), ay+t*(by-ay)
	if dist(x, y, cx, cy) >= r {
		return x, y, false
	}
	side := 1.0
	if (prevX-st.X)*dx+(prevY-st.Y)*dy < 0 {
		side = -1
	}
	return cx + dx*side*r, cy + dy*side*r, true
}

func (g *Game) tickGuardsLocked(dt float64) {
	g.tickTrainLocked(dt)
	for _, gr := range g.guards {
		bx, by := g.basePos(gr.F)
		dx, dy := g.baseDir(gr.F)
		ebx, eby := g.basePos(1 - gr.F)
		homeX, homeY := bx+dx*130-dy*float64(gr.slot-1)*115, by+dy*130+dx*float64(gr.slot-1)*115
		if gr.Kind == "pekerja" {
			homeX, homeY = bx-dy*float64(gr.slot-1)*60, by+dx*float64(gr.slot-1)*60
		}
		if gr.Dead {
			gr.respawn -= dt
			if gr.respawn <= 0 && gr.respawn > -9000 {
				gr.Dead, gr.HP, gr.X, gr.Y = false, gr.Max, homeX, homeY
				gr.vx, gr.vy, gr.kx, gr.ky, gr.Carry = 0, 0, 0, 0, 0
			}
			continue
		}
		if gr.atkCD > 0 {
			gr.atkCD -= dt
		}
		var tx, ty, sp float64
		attackRange, dmg := 58.0, 12.0
		if gr.Kind == "panah" {
			attackRange, dmg = 210, 9
		}
		if gr.Kind == "perisai" {
			attackRange, dmg = 62, 8
		}
		if gr.Kind == "pedang" {
			dmg = 13
		}
		if gr.Kind == "pekerja" {
			// Kumpul otomatis: hutan kayu di sisi sendiri / ladang makanan dekat desa,
			// pulang setor ke kristal. Kabur bila musuh dekat.
			enemyNear := false
			for _, pl := range g.players {
				if pl.F != gr.F && !pl.Dead && dist(pl.X, pl.Y, gr.X, gr.Y) < 150 {
					enemyNear = true
				}
			}
			for _, u := range g.guards {
				if u.F != gr.F && !u.Dead && u.Kind != "pekerja" && dist(u.X, u.Y, gr.X, gr.Y) < 150 {
					enemyNear = true
				}
			}
			if enemyNear || gr.Carry > 0 {
				tx, ty, sp = bx+dx*118, by+dy*118, 168
				if dist(gr.X, gr.Y, bx, by) < 128 && gr.Carry > 0 {
					g.addResourceLocked(gr.F, gr.carryKind, gr.Carry)
					gr.Carry = 0
					gr.gatherT = 0
				}
			} else {
				gr.carryKind, tx, ty, gr.rich = g.workerTarget(gr.F, gr.slot)
				sp = 150
				if dist(gr.X, gr.Y, tx, ty) < 55 {
					gr.gatherT += dt
					tx, ty, sp = gr.X, gr.Y, 0
					need := 2.4
					if gr.rich {
						need = 3.0 // zona kaya: kumpul sedikit lebih lama
					}
					if gr.gatherT >= need {
						gr.Carry = 24 + g.buildings[gr.F][1]*5
						if gr.carryKind == "makanan" {
							gr.Carry = 34 + g.buildings[gr.F][1]*5 // ladang lebih jauh, bawaan lebih besar
						}
						if gr.rich {
							gr.Carry += 14 // hasil kaya, bayaran risiko dekat sungai
						}
						gr.gatherT = 0
					}
				}
			}
		} else {
			// Sasaran pasukan mengikuti perintah kubu.
			stance := g.stance[gr.F]
			if g.countLocked(gr.F, false) == 0 {
				if g.phase == 1 {
					stance = "kawal"
				} else if g.phase == 3 {
					stance = "serang"
				} else if g.scoreLocked(gr.F) < g.scoreLocked(1-gr.F) {
					stance = "kawal"
				} else {
					stance = "serang"
				}
			}
			if gr.Kind == "penjaga" {
				stance = "bertahan"
			}
			if g.phase == 1 && stance == "serang" {
				stance = "kawal"
			}
			switch stance {
			case "bertahan":
				tx, ty = homeX, homeY+math.Sin(float64(time.Now().UnixMilli())/1000*0.5+float64(gr.slot)*2.1)*42
			case "kawal":
				if g.cart.State != "wait" {
					tx, ty = g.cart.X+math.Cos(gr.phase)*70, g.cart.Y+math.Sin(gr.phase)*70
				} else {
					// Caravan belum muncul: jaga markas, jangan bunuh diri di tengah.
					tx, ty = homeX, homeY
				}
			default: // serang menara lalu kristal
				tx, ty = ebx, eby
				bestD := 1e9
				for _, st := range g.structs {
					if st.F != gr.F && st.Kind == "tower" && st.HP > 0 {
						d := dist(gr.X, gr.Y, st.X, st.Y)
						if d < bestD {
							bestD, tx, ty = d, st.X, st.Y
						}
					}
				}
			}
			sp = 168
			if gr.Kind == "perisai" {
				sp = 150
			}
			// Lawan terdekat di sekitar jalur/objektif.
			var target *Player
			td := 300.0
			if stance == "bertahan" {
				td = 360
			}
			for _, pl := range g.players {
				if pl.F != gr.F && !pl.Dead && !g.inTown(pl.X, pl.Y) {
					d := dist(gr.X, gr.Y, pl.X, pl.Y)
					if d < td {
						target, td = pl, d
					}
				}
			}
			var targetUnit *Guard
			ud := 260.0
			for _, u := range g.guards {
				if u.F != gr.F && !u.Dead {
					d := dist(gr.X, gr.Y, u.X, u.Y)
					if d < ud {
						targetUnit, ud = u, d
					}
				}
			}
			if target != nil && (targetUnit == nil || td <= ud+30) {
				tx, ty = target.X, target.Y
				if td <= attackRange {
					tx, ty, sp = gr.X, gr.Y, 0
					if gr.atkCD <= 0 {
						gr.atkCD = 0.85
						g.addEventFromLocked("claw", target.X, target.Y, gr.X, gr.Y, gr.F, dmg, gr.ID, target.ID)
						g.damagePlayerLocked(target, nil, dmg)
					}
				}
			} else if targetUnit != nil {
				tx, ty = targetUnit.X, targetUnit.Y
				if ud <= attackRange {
					tx, ty, sp = gr.X, gr.Y, 0
					if gr.atkCD <= 0 {
						gr.atkCD = 0.85
						g.damageGuardLocked(targetUnit, nil, dmg)
					}
				}
			} else if stance == "serang" {
				// Pukul bangunan objektif.
				for _, st := range g.structs {
					if st.F != gr.F && st.HP > 0 && dist(gr.X, gr.Y, st.X, st.Y) < attackRange+54 {
						tx, ty, sp = gr.X, gr.Y, 0
						if gr.atkCD <= 0 {
							gr.atkCD = 0.9
							g.damageStructLocked(st, nil, dmg*0.8)
						}
						break
					}
				}
			}
			if c := g.crystalLocked(gr.F); c != nil && c.HP > 0 && dist(gr.X, gr.Y, c.X, c.Y) < 210 {
				gr.HP = math.Min(gr.Max, gr.HP+8*dt)
			}
		}
		if sp > 0 && dist(gr.X, gr.Y, tx, ty) > 180 {
			tx, ty = g.routeTarget(gr.X, gr.Y, tx, ty)
		}
		d := dist(gr.X, gr.Y, tx, ty)
		var dvx, dvy float64
		if d > 10 && sp > 0 {
			rf := g.roadFactor(gr.X, gr.Y)
			s := sp * math.Min(1, d/65) * rf
			if g.weather == "hujan" && rf == 1 {
				s *= 0.88 // tanah becek di luar jalan, sama seperti pemimpin
			}
			if g.inRiverSlow(gr.X, gr.Y) {
				s *= 0.55
				if g.weather == "hujan" {
					s *= 0.85 // arus sungai lebih deras saat hujan, sama pemimpin
				}
			}
			sx, sy := g.steerAroundTrees(gr.X, gr.Y, (tx-gr.X)/d, (ty-gr.Y)/d)
			sx, sy = gr.unstick.apply(gr.X, gr.Y, sx, sy, dt)
			if m := math.Hypot(sx, sy); m > 0.01 {
				sx, sy = sx/m, sy/m
			}
			dvx, dvy = sx*s, sy*s
			gr.Dir = angleLerp(gr.Dir, math.Atan2(ty-gr.Y, tx-gr.X), 1-math.Exp(-12*dt))
		}
		gr.vx = approach(gr.vx, dvx, 900*dt)
		gr.vy = approach(gr.vy, dvy, 900*dt)
		gr.X += (gr.vx + gr.kx) * dt
		gr.Y += (gr.vy + gr.ky) * dt
		decay := math.Exp(-10 * dt)
		gr.kx, gr.ky = gr.kx*decay, gr.ky*decay
		gr.X = math.Max(24, math.Min(worldW-24, gr.X))
		gr.Y = math.Max(24, math.Min(worldH-24, gr.Y))
		gr.X, gr.Y, gr.vx, gr.vy = g.collideWorldSlide(gr.X, gr.Y, gr.vx, gr.vy, 20)
	}
	// Pagar musuh juga menghalangi pasukan/pekerja, bukan hanya pemain.
	for _, gr := range g.guards {
		if gr.Dead {
			continue
		}
		for _, st := range g.structs {
			if st.Kind != "fence" || st.HP <= 0 || st.F == gr.F {
				continue
			}
			if nx, ny, hit := g.fencePush(st, gr.X, gr.Y, gr.X, gr.Y, 28); hit {
				gr.X, gr.Y = nx, ny
				gr.vx, gr.vy = 0, 0
			}
		}
	}
	// Pisahkan pasukan/pekerja yang bertumpuk halus agar barisan tidak macet
	// saling menembus di gerbang hutan/jembatan.
	for i := 0; i < len(g.guards); i++ {
		for j := i + 1; j < len(g.guards); j++ {
			a, b := g.guards[i], g.guards[j]
			if a.Dead || b.Dead {
				continue
			}
			dx, dy := b.X-a.X, b.Y-a.Y
			d := math.Hypot(dx, dy)
			if d < 30 {
				if d < 0.01 {
					dx, dy, d = 1, 0, 1
				}
				push := (30 - d) / 2 * math.Min(1, dt*12)
				nx, ny := dx/d, dy/d
				a.X -= nx * push
				a.Y -= ny * push
				b.X += nx * push
				b.Y += ny * push
			}
		}
	}
	for _, gr := range g.guards {
		if !gr.Dead {
			gr.X, gr.Y, gr.vx, gr.vy = g.collideWorldSlide(gr.X, gr.Y, gr.vx, gr.vy, 20)
		}
	}
}

var cartRouteNames = [2][3]string{
	{"Jejak Pasar Rempah", "Arungan Emas", "Jejak Desa Domba"},
	{"Jejak Muara Barat", "Pulau Titian", "Jejak Muara Timur"},
}

func (g *Game) cartRouteName(route int) string { return cartRouteNames[g.mapID][route] }

// cartRoutePoints: poliline rute caravan dalam arah tujuan.
// Rute tersimpan markas Biru -> Merah; tujuan Biru = dibalik.
func (g *Game) cartRoutePoints(route, destF int) []pt {
	src := mapCartRoutes[g.mapID][route]
	if destF == 1 {
		return src
	}
	out := make([]pt, len(src))
	for i, p := range src {
		out[len(src)-1-i] = p
	}
	return out
}

// routeRemaining: jarak tempuh caravan mengikuti poliline rute ke tujuan,
// dari proyeksi posisi sekarang (bukan garis lurus menembus sungai).
func (g *Game) routeRemaining(route, destF int) (float64, []pt) {
	pts := g.cartRoutePoints(route, destF)
	bestD, bestSeg, bestT := 1e18, 0, 0.0
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		dx, dy := b[0]-a[0], b[1]-a[1]
		t := ((g.cart.X-a[0])*dx + (g.cart.Y-a[1])*dy) / (dx*dx + dy*dy)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		if d := dist(g.cart.X, g.cart.Y, a[0]+t*dx, a[1]+t*dy); d < bestD {
			bestD, bestSeg, bestT = d, i, t
		}
	}
	remain := bestD
	a, b := pts[bestSeg], pts[bestSeg+1]
	remain += dist(a[0]+bestT*(b[0]-a[0]), a[1]+bestT*(b[1]-a[1]), b[0], b[1])
	for i := bestSeg + 1; i+1 < len(pts); i++ {
		remain += dist(pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1])
	}
	return remain, pts[bestSeg+1:]
}

// chooseCartRouteLocked memilih jejak caravan paling masuk akal saat
// direbut/dicuri: jarak mengikuti jejak + bahaya musuh di titik jejak
// tersisa - kawalan kawan. Pemain tidak mengatur manual (RTS santai).
func (g *Game) chooseCartRouteLocked(owner, destF int) int {
	best, bestScore := 1, 1e18
	for route := 0; route < 3; route++ {
		travel, points := g.routeRemaining(route, destF)
		if route != 1 {
			travel /= 1.18 // jejak samping lebih lancar (kecepatan caravan +18%)
		}
		danger, cover := 0.0, 0.0
		for _, pl := range g.players {
			if pl.Dead {
				continue
			}
			for _, pt := range points {
				d := dist(pl.X, pl.Y, pt[0], pt[1])
				if d >= 300 {
					continue
				}
				if pl.F == owner {
					cover += 110 * (1 - d/300)
				} else {
					danger += 420 * (1 - d/300)
				}
			}
		}
		for _, u := range g.guards {
			if u.Dead || u.Kind == "pekerja" {
				continue
			}
			for _, pt := range points {
				d := dist(u.X, u.Y, pt[0], pt[1])
				if d >= 300 {
					continue
				}
				if u.F == owner {
					cover += 60 * (1 - d/300)
				} else {
					danger += 220 * (1 - d/300)
				}
			}
		}
		if score := travel + danger - cover; score < bestScore {
			best, bestScore = route, score
		}
	}
	return best
}

// cartWaypoint: titik jejak berikutnya dalam arah tujuan. step=0 berarti
// belum terinisialisasi: mulai dari titik jejak terdekat yang masih di depan.
func (g *Game) cartWaypoint(destF int) (float64, float64) {
	pts := g.cartRoutePoints(g.cart.route, destF)
	if g.cart.step <= 0 || g.cart.step >= len(pts) {
		_, rest := g.routeRemaining(g.cart.route, destF)
		g.cart.step = len(pts) - len(rest)
		if g.cart.step < 1 {
			g.cart.step = 1
		}
	}
	for g.cart.step < len(pts)-1 && dist(g.cart.X, g.cart.Y, pts[g.cart.step][0], pts[g.cart.step][1]) < 78 {
		g.cart.step++
	}
	return pts[g.cart.step][0], pts[g.cart.step][1]
}

func (g *Game) tick(dt float64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	// Buang pemain manusia yang hilang >45 detik. 15 detik terlalu pendek
	// untuk jaringan HP yang macet / pindah aplikasi sebentar: pemain
	// terhapus di tengah ronde dan karakternya hilang dari layar.
	for id, p := range g.players {
		if !p.Bot && now.Sub(p.lastSeen) > 45*time.Second {
			delete(g.players, id)
		}
	}
	g.balanceBotsLocked()
	// Server kosong: dunia dibekukan. Bot tidak bertarung, tidak farming
	// kill/XP/level sendiri selagi tidak ada manusia — dulu bot mencapai
	// level 10 dengan 100+ kill sebelum pemain pertama masuk.
	if g.countLocked(0, false)+g.countLocked(1, false) == 0 {
		return
	}
	if g.resetIn > 0 {
		g.resetIn -= dt
		if g.resetIn <= 0 {
			g.round++
			g.resetRoundLocked()
		}
	} else if !g.ended {
		g.elapsed += dt
		oldPhase := g.phase
		if g.elapsed >= 300 {
			g.phase = 3
		} else if g.elapsed >= 90 {
			g.phase = 2
		} else {
			g.phase = 1
		}
		if g.phase != oldPhase {
			if g.phase == 2 {
				g.msg = "⚔️ Babak 2 Kawal dan Bangun! Perisai markas turun, menara bisa diserang"
			}
			if g.phase == 3 {
				g.msg = "🏰 Babak 3 Kepung Markas! Caravan pendobrak datang"
				for f := 0; f < 2; f++ {
					if g.stance[f] == "kawal" && g.countLocked(f, false) == 0 {
						g.stance[f] = "serang"
					}
				}
			}
			g.msgTill = time.Now().Add(6 * time.Second)
			g.logLocked(g.msg)
			g.addEventLocked("phase", worldW/2, worldH/2, 2, float64(g.phase), "", "")
		}
		if g.elapsed-g.lastLogAt >= 30 {
			g.lastLogAt = g.elapsed
			g.logLocked(fmt.Sprintf("Babak %d — skor perang %d–%d", g.phase, g.scoreLocked(0), g.scoreLocked(1)))
		}
		if g.elapsed >= 150 && !g.bossSpawned {
			g.bossSpawned = true
			for _, m := range g.monsters {
				if m.Kind == "bos" && m.HP > 0 {
					m.active = true
					g.logLocked("Mini-bos muncul di Sarang Selatan")
					g.msg = "👑 Mini-bos muncul di Sarang Selatan! Kalahkan untuk Palu Kepung"
					g.msgTill = time.Now().Add(5 * time.Second)
				}
			}
		}
		if g.elapsed >= 420 && !g.finalAnnounced {
			g.finalAnnounced = true
			g.logLocked("Serangan terakhir dimulai")
			g.msg = "🔥 SERANGAN TERAKHIR! Damage bangunan naik, kristal tidak pulih dari caravan"
			g.msgTill = time.Now().Add(6 * time.Second)
		}
		if g.elapsed >= 480 {
			s0, s1 := g.scoreLocked(0), g.scoreLocked(1)
			winner := -1 // seri total = seri, bukan kemenangan Biru
			if s0 > s1 || (s1 == s0 && g.stats[0].Kills > g.stats[1].Kills) {
				winner = 0
			} else if s1 > s0 || (s1 == s0 && g.stats[1].Kills > g.stats[0].Kills) {
				winner = 1
			}
			g.endRoundLocked(winner, "waktu habis")
		}
		// Ping bot objektif berkala (chat sederhana, tidak spam).
		g.pingT -= dt
		if g.pingT <= 0 {
			g.pingT = 28
			for _, pl := range g.players {
				if pl.Bot {
					txt := "Caravan!"
					if g.phase == 3 {
						txt = "Kepung markas!"
					} else if g.phase == 2 {
						txt = "Bantu menara!"
					}
					g.addChatLocked("", pl.Name, pl.F, txt)
					break
				}
			}
		}
	}
	for _, p := range g.players {
		if p.atkCD > 0 {
			p.atkCD = math.Max(0, p.atkCD-dt)
		}
		if p.atkBuf > 0 {
			p.atkBuf = math.Max(0, p.atkBuf-dt)
		}
		for i := range p.CD {
			if p.CD[i] > 0 {
				p.CD[i] = math.Max(0, p.CD[i]-dt)
			}
		}
		if p.queueT > 0 {
			p.queueT -= dt
			if p.queueT <= 0 {
				p.queued = 0
			}
		}
		if p.boostT > 0 {
			p.boostT -= dt
		}
		if p.shieldT > 0 {
			p.shieldT -= dt
		}
		if p.slowT > 0 {
			p.slowT -= dt
		}
		if p.buyCD > 0 {
			p.buyCD -= dt
		}
		if p.cmdCD > 0 {
			p.cmdCD -= dt
		}
		if p.buffT > 0 {
			p.buffT -= dt
			if p.buffKind == "daging" && !p.Dead {
				p.HP = math.Min(p.MaxHP, p.HP+2.2*dt)
			}
			if p.buffT <= 0 {
				p.buffKind = ""
			}
		}
		p.healXPWindow = math.Max(0, p.healXPWindow-dt*0.5)
		p.tankXPWindow = math.Max(0, p.tankXPWindow-dt*0.5)
		p.Boost = p.boostT > 0
		if p.Dead {
			p.vx, p.vy, p.kx, p.ky = 0, 0, 0, 0
			p.respawn -= dt
			if p.respawn <= 0 {
				g.spawnLocked(p)
			}
			continue
		}
		if !p.Bot && !p.afk && !p.lastActionAt.IsZero() && now.Sub(p.lastActionAt) > 30*time.Second {
			p.afk = true
			p.role = p.Class
			g.addChatLocked("", "Sistem", p.F, p.Name+" diam, sementara digerakkan bot. Bergerak untuk mengambil alih.")
		}
		if p.Bot || p.afk {
			p.thinkT -= dt
			if p.thinkT <= 0 {
				p.thinkT += 0.1 // += menjaga 10Hz persis, bukan 7,5Hz
				g.botThinkLocked(p)
			}
		}
		if p.Bot || p.afk {
			p.dx, p.dy = p.unstick.apply(p.X, p.Y, p.dx, p.dy, dt)
		}
		p.prevX, p.prevY = p.X, p.Y
		// Gerak otoritatif halus: analog joystick dipertahankan, akselerasi dan
		// berhenti tidak mendadak, arah hadap berputar halus.
		mag := math.Hypot(p.dx, p.dy)
		var dvx, dvy float64
		if mag > 0.08 {
			sp := playerSpeed
			if p.Bot || p.afk {
				sp = botSpeed
			}
			rf := g.roadFactor(p.X, p.Y)
			sp *= stat(p).Speed * rf
			if g.weather == "hujan" && rf == 1 {
				sp *= 0.88 // tanah becek di luar jalan
			}
			if p.boostT > 0 {
				sp *= 1.72
			}
			if p.slowT > 0 {
				sp *= 0.52
			}
			if g.inRiverSlow(p.X, p.Y) && !(p.buffKind == "sepatu" && p.buffT > 0) {
				sp *= 0.45
				if g.weather == "hujan" {
					sp *= 0.85 // arus sungai lebih deras saat hujan
				}
			}
			if p.buffKind == "sepatu" && p.buffT > 0 {
				sp *= 1.12
			}
			if g.eventKind == "jembatan" && g.onBridge(p.X, p.Y) && dist(p.X, p.Y, worldW/2, worldH/2) < 220 {
				sp *= 0.62
			}
			// Magnitude >=0.78 = kecepatan penuh (client lama/joystick).
			effMag := mag
			if effMag > 0.78 {
				effMag = 1
			}
			scale := sp * effMag / mag
			dvx, dvy = p.dx*scale, p.dy*scale
			p.Dir = angleLerp(p.Dir, math.Atan2(p.dy, p.dx), 1-math.Exp(-18*dt))
		}
		// Akselerasi eksponensial searah vektor: mulai, belok, dan berhenti
		// meluncur halus tanpa tersendat per sumbu.
		accelK := 11.0
		if mag <= 0.08 {
			accelK = 13
		}
		blend := 1 - math.Exp(-accelK*dt)
		p.vx += (dvx - p.vx) * blend
		p.vy += (dvy - p.vy) * blend
		if mag <= 0.08 && math.Hypot(p.vx, p.vy) < 4 {
			p.vx, p.vy = 0, 0 // berhenti tuntas, tidak merayap
		}
		p.X += (p.vx + p.kx) * dt
		p.Y += (p.vy + p.ky) * dt
		decay := math.Exp(-10 * dt)
		p.kx, p.ky = p.kx*decay, p.ky*decay
		p.X = math.Max(24, math.Min(worldW-24, p.X))
		p.Y = math.Max(24, math.Min(worldH-24, p.Y))
		p.X, p.Y, p.vx, p.vy = g.collideWorldSlide(p.X, p.Y, p.vx, p.vy, 22)
		if c := g.crystalLocked(p.F); c != nil && c.HP > 0 && dist(p.X, p.Y, c.X, c.Y) < 190 {
			heal := 14 + float64(g.upgrades[p.F][1])*4 // kristal Lv1-3: 18/22/26 per dtk
			p.HP = math.Min(p.MaxHP, p.HP+heal*dt)
		}
		if p.Bot {
			g.botMaybeUpgradeLocked(p)
		}
		if g.inTown(p.X, p.Y) {
			p.HP = math.Min(p.MaxHP, p.HP+18*dt)
		}
		if p.skill != 0 {
			g.useSkillLocked(p, p.skill)
			p.skill = 0
		}
		if p.queued != 0 && p.CD[p.queued-1] <= 0 {
			g.useSkillLocked(p, p.queued)
		}
		autoAtk := false
		if !p.Dead && p.atkCD <= 0 { // auto-attack sama untuk manusia dan bot
			for _, q := range g.players {
				if q.F != p.F && !q.Dead && !g.inTown(q.X, q.Y) && dist(p.X, p.Y, q.X, q.Y) < stat(p).Range {
					autoAtk = true
				}
			}
			for _, m := range g.monsters {
				if m.HP > 0 && m.active && dist(p.X, p.Y, m.X, m.Y) < stat(p).Range {
					autoAtk = true
				}
			}
		}
		if p.attack || p.atkBuf > 0 || autoAtk {
			g.tryAttackLocked(p)
		}
	}
	// Pisahkan pemain yang bertumpuk secara halus agar tidak saling menembus.
	{
		list := make([]*Player, 0, len(g.players))
		for _, p := range g.players {
			if !p.Dead {
				list = append(list, p)
			}
		}
		for i := 0; i < len(list); i++ {
			for j := i + 1; j < len(list); j++ {
				a, b := list[i], list[j]
				dx, dy := b.X-a.X, b.Y-a.Y
				d := math.Hypot(dx, dy)
				if d < 34 {
					if d < 0.01 {
						dx, dy, d = 1, 0, 1
					}
					push := (34 - d) / 2 * math.Min(1, dt*14)
					nx, ny := dx/d, dy/d
					a.X -= nx * push
					a.Y -= ny * push
					b.X += nx * push
					b.Y += ny * push
				}
			}
		}
		for _, p := range list {
			p.X, p.Y, p.vx, p.vy = g.collideWorldSlide(p.X, p.Y, p.vx, p.vy, 22)
		}
	}
	// Pagar fisik menghalangi musuh (kubu sendiri bebas lewat gerbang/pagar).
	for _, p := range g.players {
		if p.Dead {
			continue
		}
		for _, st := range g.structs {
			if st.Kind != "fence" || st.HP <= 0 || st.F == p.F {
				continue
			}
			if nx, ny, hit := g.fencePush(st, p.X, p.Y, p.prevX, p.prevY, 30); hit {
				p.X, p.Y = nx, ny
				p.vx, p.vy = 0, 0
				if g.upgrades[st.F][2] >= 3 {
					// pagar Lv3 berpaku: menyentuh pagar melukai pelan
					p.HP -= 5 * dt
					if p.HP <= 0 {
						p.HP, p.Dead, p.respawn = 0, true, 4
						g.addEventLocked("death", p.X, p.Y, p.F, 0, "", p.ID)
					}
				}
			}
		}
	}
	g.tickGuardsLocked(dt)
	g.tickMonstersLocked(dt)
	// menara menembak pemain DAN pasukan/pekerja; jangkauan 275 > panah
	// pasukan (238) & pemanah (263) agar tidak di-snipe gratis.
	for _, s := range g.structs {
		if s.Kind != "tower" || s.HP <= 0 || g.phase == 1 {
			continue
		}
		s.cd -= dt
		if s.cd > 0 {
			continue
		}
		var target *Player
		var targetUnit *Guard
		td := 275 + float64(g.upgrades[s.F][0])*20
		for _, p := range g.players {
			if p.F != s.F && !p.Dead {
				if d := dist(s.X, s.Y, p.X, p.Y); d < td {
					target, targetUnit, td = p, nil, d
				}
			}
		}
		for _, u := range g.guards {
			if u.F != s.F && !u.Dead {
				if d := dist(s.X, s.Y, u.X, u.Y); d < td {
					target, targetUnit, td = nil, u, d
				}
			}
		}
		if target != nil || targetUnit != nil {
			lvl := g.upgrades[s.F][0]
			s.cd = 0.85 - float64(lvl)*0.07
			dmg := 10 + float64(lvl)*3
			if target != nil {
				g.addEventFromLocked("shot", target.X, target.Y, s.X, s.Y-80, s.F, dmg, "", target.ID)
				g.damagePlayerLocked(target, nil, dmg)
			} else {
				g.addEventFromLocked("shot", targetUnit.X, targetUnit.Y, s.X, s.Y-80, s.F, dmg, "", targetUnit.ID)
				g.damageGuardLocked(targetUnit, nil, dmg)
			}
		}
	}
	// Caravan jantung ronde: capture tarik-menarik, dicuri/dibalik arah,
	// tidak dihancurkan. Babak 3 jadi gerobak pendobrak ke markas lawan.
	{
		near := [2][]*Player{}
		for _, pl := range g.players {
			if !pl.Dead && dist(pl.X, pl.Y, g.cart.X, g.cart.Y) < 115 {
				near[pl.F] = append(near[pl.F], pl)
			}
		}
		// Pasukan kawal ikut menghitung kehadiran caravan.
		unitNear := [2]int{}
		for _, u := range g.guards {
			if !u.Dead && u.Kind != "pekerja" && dist(u.X, u.Y, g.cart.X, g.cart.Y) < 115 {
				unitNear[u.F]++
			}
		}
		presence := [2]int{len(near[0]) + min(unitNear[0], 3), len(near[1]) + min(unitNear[1], 3)}
		if !g.ended && g.cart.State != "wait" && g.elapsed-g.cart.spawnAt > 90 {
			g.cart = Cart{X: worldW / 2, Y: worldH / 2, HP: 320, Max: 320, Owner: -1, State: "wait", CapF: -1, route: 1, wait: 25}
			g.msg = "🛒 Caravan ditarik, muncul lagi di tengah"
			g.msgTill = time.Now().Add(4 * time.Second)
		}
		if !g.ended {
			switch g.cart.State {
			case "wait":
				g.cart.wait -= dt
				if g.cart.wait <= 0 && !g.ended && g.elapsed < 450 {
					g.cart.State = "neutral"
					g.cart.Owner = -1
					g.cart.Cap = 0
					g.cart.CapF = -1
					g.cart.X, g.cart.Y = worldW/2, worldH/2
					g.cart.HP = g.cart.Max
					g.cart.Ram = g.elapsed >= 300
					g.cart.spawnAt = g.elapsed
					if g.cart.Ram {
						g.msg = "🛒 Gerobak pendobrak muncul di tengah! Antar ke markas lawan"
						g.msgTill = time.Now().Add(5 * time.Second)
					} else {
						g.msg = "🛒 Caravan muncul di tengah! Rebut dan kawal"
						g.msgTill = time.Now().Add(4 * time.Second)
					}
				}
			case "neutral":
				diff := presence[0] - presence[1]
				if diff > 2 {
					diff = 2
				}
				if diff < -2 {
					diff = -2
				}
				if diff != 0 {
					f := 0
					if diff < 0 {
						f = 1
						diff = -diff
					}
					if g.cart.CapF != f {
						g.cart.CapF = f
						g.cart.Cap = 0
					}
					rate := 20.0
					if g.eventKind == "caravan-cepat" {
						rate = 26
					}
					g.cart.Cap += dt * rate * float64(diff)
					if g.cart.Cap >= 100 {
						g.cart.Owner = f
						g.cart.State = "escort"
						g.cart.Cap = 0
						g.cart.CapF = -1
						destF := f
						if g.cart.Ram {
							destF = 1 - f
						}
						g.cart.route = g.chooseCartRouteLocked(f, destF)
						g.cart.routeOK, g.cart.step = true, 0
						g.msg = "Kubu " + []string{"Biru", "Merah"}[f] + " merebut caravan! Rute " + g.cartRouteName(g.cart.route)
						g.msgTill = time.Now().Add(4 * time.Second)
						g.addEventLocked("cart", g.cart.X, g.cart.Y, f, 1, "", "")
					}
				} else {
					g.cart.Cap = math.Max(0, g.cart.Cap-dt*8)
				}
			case "escort":
				owner := g.cart.Owner
				enemy := 1 - owner
				diff := presence[enemy] - presence[owner]
				if diff > 2 {
					diff = 2
				}
				if diff > 0 {
					if g.cart.CapF != enemy {
						g.cart.CapF = enemy
						g.cart.Cap = 0
					}
					g.cart.Cap += dt * 18 * float64(diff)
					if g.cart.Cap >= 100 {
						g.cart.Owner = enemy
						g.cart.Cap = 0
						g.cart.CapF = -1
						destF := enemy
						if g.cart.Ram {
							destF = owner
						}
						g.cart.route = g.chooseCartRouteLocked(enemy, destF)
						g.cart.routeOK, g.cart.step = true, 0
						g.msg = "🛒 Caravan DICURI kubu " + []string{"Biru", "Merah"}[enemy] + "! Rute " + g.cartRouteName(g.cart.route)
						g.msgTill = time.Now().Add(5 * time.Second)
						g.addEventLocked("cart", g.cart.X, g.cart.Y, enemy, 2, "", "")
					}
				} else {
					g.cart.Cap = math.Max(0, g.cart.Cap-dt*14)
					if g.cart.Cap == 0 {
						g.cart.CapF = -1
					}
					escorts := presence[owner]
					if escorts > 0 {
						destF := owner
						if g.cart.Ram {
							destF = enemy
						}
						bx, by := g.basePos(destF)
						d := dist(g.cart.X, g.cart.Y, bx, by)
						if d < 155 {
							// Sampai tujuan.
							g.stats[owner].Carts++
							g.logLocked("Caravan sampai markas kubu " + []string{"Biru", "Merah"}[owner])
							trailing := g.scoreLocked(owner) < g.scoreLocked(enemy)
							per := 45
							if trailing {
								per = 65
							} // comeback caravan tertinggal lebih bernilai
							escortPlayers := append([]*Player{}, near[owner]...)
							sort.Slice(escortPlayers, func(i, j int) bool {
								return dist(escortPlayers[i].X, escortPlayers[i].Y, g.cart.X, g.cart.Y) < dist(escortPlayers[j].X, escortPlayers[j].Y, g.cart.X, g.cart.Y)
							})
							if len(escortPlayers) > 3 {
								escortPlayers = escortPlayers[:3]
							}
							for _, pl := range escortPlayers {
								pl.Gold += per
								g.gold[owner] += per
								g.gainXPLocked(pl, 25)
							}
							g.addResourceLocked(owner, "kayu", 40)
							g.addResourceLocked(owner, "makanan", 40)
							if g.cart.Ram {
								// Pendobrak merusak pagar/menara/kristal lawan.
								for _, st := range g.structs {
									if st.F == enemy && st.HP > 0 && (st.Kind == "fence" || st.Kind == "tower") {
										g.damageStructLocked(st, nil, 140)
										break
									}
								}
								if c := g.crystalLocked(enemy); c != nil {
									g.damageStructLocked(c, nil, 120)
								}
								g.msg = "💥 Gerobak pendobrak menghantam markas " + []string{"Biru", "Merah"}[enemy] + "!"
							} else {
								if c := g.crystalLocked(owner); c != nil && c.HP > 0 && g.elapsed < 420 {
									c.HP = math.Min(c.Max, c.HP+120)
								}
								g.msg = "Caravan sampai! Kubu " + []string{"Biru", "Merah"}[owner] + " dapat emas+sumber daya, kristal pulih"
							}
							g.msgTill = time.Now().Add(5 * time.Second)
							wait := 38.0
							if g.elapsed >= 300 {
								wait = 28
							}
							g.cart = Cart{X: worldW / 2, Y: worldH / 2, HP: 320, Max: 320, Owner: -1, State: "wait", CapF: -1, route: 1, wait: wait}
						} else {
							if !g.cart.routeOK {
								g.cart.route = g.chooseCartRouteLocked(owner, destF)
								g.cart.routeOK, g.cart.step = true, 0
							}
							speed := 62.0 + float64(min(escorts, 3))*18
							if g.cart.route != 1 {
								speed *= 1.18 // rute samping lebih panjang, jalan pasar/flank lancar
							}
							if g.eventKind == "caravan-cepat" {
								speed *= 1.3
							}
							if g.weather == "hujan" {
								speed *= 0.85
							}
							if g.weather == "angin" {
								speed *= 1.15
							}
							wx, wy := g.cartWaypoint(destF)
							wd := dist(g.cart.X, g.cart.Y, wx, wy)
							if wd > 1 {
								g.cart.X += (wx - g.cart.X) / wd * speed * dt
								g.cart.Y += (wy - g.cart.Y) / wd * speed * dt
							}
						}
					}
				}
			}
		}
	}
}

type playerOut struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Guild   string     `json:"guild,omitempty"`
	F       int        `json:"f"`
	X       float64    `json:"x"`
	Y       float64    `json:"y"`
	HP      int        `json:"hp"`
	MaxHP   int        `json:"max"`
	Bot     bool       `json:"bot,omitempty"`
	Afk     bool       `json:"afk,omitempty"`
	Dead    bool       `json:"dead,omitempty"`
	Respawn int        `json:"respawn,omitempty"` // detik sampai hidup lagi
	Gold    int        `json:"gold"`
	Kills   int        `json:"kills"`
	Dir     float64    `json:"dir"`
	Level   int        `json:"level"`
	XP      int        `json:"xp"`
	XPNext  int        `json:"xpNext"`
	CD      [3]float64 `json:"cd"`
	Boost   bool       `json:"boost,omitempty"`
	Buff    string     `json:"buff,omitempty"`
	Assists int        `json:"assists"`
	Shield  bool       `json:"shield,omitempty"`
	Slow    bool       `json:"slow,omitempty"`
	Class   int        `json:"class"`
	VX      float64    `json:"vx"`
	VY      float64    `json:"vy"`
}
type structOut struct {
	F    int    `json:"f"`
	Kind string `json:"kind"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	HP   int    `json:"hp"`
	Max  int    `json:"max"`
}
type cartOut struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	HP    int     `json:"hp"`
	Max   int     `json:"max"`
	Owner int     `json:"owner"`
	State string  `json:"state"`
	Cap   int     `json:"cap"`
	CapF  int     `json:"capF"`
	Ram   bool    `json:"ram,omitempty"`
	Route int     `json:"route"`
	Wait  int     `json:"wait,omitempty"`
}
type eventOut struct {
	Seq    int     `json:"seq"`
	Kind   string  `json:"kind"`
	X      int     `json:"x"`
	Y      int     `json:"y"`
	F      int     `json:"f"`
	Amt    float64 `json:"amt"`
	Actor  string  `json:"actor,omitempty"`
	Target string  `json:"target,omitempty"`
	FX     int     `json:"fx,omitempty"`
	FY     int     `json:"fy,omitempty"`
}
type monsterOut struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	HP   int     `json:"hp"`
	Max  int     `json:"max"`
	VX   float64 `json:"vx"`
	VY   float64 `json:"vy"`
}
type guardOut struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"`
	Carry int     `json:"carry,omitempty"`
	F     int     `json:"f"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	HP    int     `json:"hp"`
	Max   int     `json:"max"`
	Dir   float64 `json:"dir"`
	VX    float64 `json:"vx"`
	VY    float64 `json:"vy"`
}
type stateOut struct {
	Time      int64      `json:"t"`
	Room      string     `json:"room,omitempty"`
	Map       int        `json:"map"`
	Players   []any      `json:"players"`
	Structs   []any      `json:"structs"`
	Monsters  []any      `json:"monsters"`
	Guards    []any      `json:"guards,omitempty"`
	Upgrades  [2][4]int  `json:"upgrades"`
	Cart      any        `json:"cart"`
	Wins      [2]int     `json:"wins"`
	Gold      [2]int     `json:"gold"`
	Msg       string     `json:"msg,omitempty"`
	Chat      []ChatMsg  `json:"chat,omitempty"`
	Events    []eventOut `json:"events,omitempty"`
	Online    int        `json:"online"`
	Round     int        `json:"round"`
	Elapsed   int        `json:"elapsed"`
	Phase     int        `json:"phase"`
	Score     [2]int     `json:"score"`
	Objective any        `json:"objective"`
	Event     any        `json:"event"`
	Wood      [2]int     `json:"wood"`
	Food      [2]int     `json:"food"`
	Buildings [2][2]int  `json:"buildings"`
	Stance    any        `json:"stance"`
	AutoTrain [2]bool    `json:"autoTrain"`
	Troops    [2]int     `json:"troops"`
	Stats     [2][4]int  `json:"stats"`
	Pings     []any      `json:"pings,omitempty"`
	Ended     bool       `json:"ended,omitempty"`
	Winner    int        `json:"winner"`
	RoundID   string     `json:"roundId"`
	Weather   string     `json:"weather"`
}

func respawnOut(p *Player) int {
	if !p.Dead || p.respawn <= 0 {
		return 0
	}
	return int(math.Ceil(p.respawn))
}

func r1(v float64) float64 { return math.Round(v*10) / 10 }
func r2(v float64) float64 { return math.Round(v*100) / 100 }

func buffCode(b string) int {
	switch b {
	case "daging":
		return 1
	case "kulit":
		return 2
	case "sepatu":
		return 3
	case "palu":
		return 4
	}
	return 0
}
func kindCode(k string) int {
	switch k {
	case "tower", "bos", "penjaga":
		return 1
	case "fence", "pedang":
		return 2
	case "panah":
		return 3
	case "perisai":
		return 4
	}
	return 0 // crystal | hutan | pekerja
}
func objectiveCode(g *Game) int {
	if g.ended {
		return 0
	}
	if g.elapsed >= 420 {
		return 1
	}
	switch g.phase {
	case 1:
		if g.cart.State == "wait" {
			return 2
		}
		return 3
	case 2:
		if g.cart.State == "escort" {
			return 4
		}
		if g.cart.State == "neutral" {
			return 5
		}
		return 6
	default:
		if g.cart.Ram && g.cart.State != "wait" {
			return 7
		}
		return 8
	}
}
func eventCode(k string) int {
	switch k {
	case "kabut":
		return 1
	case "jembatan":
		return 2
	case "pasar":
		return 3
	case "monster":
		return 4
	case "caravan-cepat":
		return 5
	}
	return 0
}
func pingCode(k string) int {
	switch k {
	case "bahaya":
		return 1
	case "caravan":
		return 2
	case "bantu":
		return 3
	case "kumpul":
		return 4
	}
	return 0 // serang
}
func stanceCode(k string) int {
	switch k {
	case "serang":
		return 1
	case "bertahan":
		return 2
	}
	return 0 // kawal
}

// snapshot ringkas: koordinat dibulatkan, event lama dan chat yang tidak
// berubah tidak dikirim ulang. sinceEvent=-1 berarti tanpa event lama.
// compact=true (SSE 20Hz): entitas sebagai array + kode angka, client
// meng-unpack ke bentuk objek yang sama. /state tetap verbose untuk uji.
// snapshot untuk penonton kubu viewerF (0/1): ping hanya kubu sendiri.
// viewerF di luar 0/1 = tanpa ping sama sekali.
func (g *Game) snapshot(sinceEvent, sinceChat int, compact bool, viewerF int) ([]byte, int, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := stateOut{
		Time: time.Now().UnixMilli(), Room: g.code, Map: g.mapID, Ended: g.ended, Winner: g.winner, RoundID: g.bootID + "-" + fmt.Sprint(g.round), Weather: g.weather,
		Wins: g.wins, Gold: g.gold, Round: g.round, Upgrades: g.upgrades, Elapsed: int(g.elapsed), Phase: g.phase, Score: [2]int{g.scoreLocked(0), g.scoreLocked(1)}, Wood: g.wood, Food: g.food, Buildings: g.buildings, AutoTrain: g.autoTrain, Troops: [2]int{g.troopCountLocked(0), g.troopCountLocked(1)}, Stats: [2][4]int{{g.stats[0].Towers, g.stats[0].Carts, g.stats[0].Bosses, g.stats[0].Kills}, {g.stats[1].Towers, g.stats[1].Carts, g.stats[1].Bosses, g.stats[1].Kills}},
	}
	if compact {
		cartState := 0 // neutral
		if g.cart.State == "escort" {
			cartState = 1
		} else if g.cart.State == "wait" {
			cartState = 2
		}
		ram := 0
		if g.cart.Ram {
			ram = 1
		}
		out.Cart = []any{r1(g.cart.X), r1(g.cart.Y), int(math.Round(g.cart.HP)), int(g.cart.Max), g.cart.Owner, cartState, int(math.Round(g.cart.Cap)), g.cart.CapF, ram, g.cart.route, int(math.Ceil(g.cart.wait))}
		out.Objective = objectiveCode(g)
		out.Event = eventCode(g.eventKind)
		out.Stance = [2]int{stanceCode(g.stance[0]), stanceCode(g.stance[1])}
	} else {
		out.Cart = cartOut{X: r1(g.cart.X), Y: r1(g.cart.Y), HP: int(math.Round(g.cart.HP)), Max: int(g.cart.Max), Owner: g.cart.Owner, State: g.cart.State, Cap: int(math.Round(g.cart.Cap)), CapF: g.cart.CapF, Ram: g.cart.Ram, Route: g.cart.route, Wait: int(math.Ceil(g.cart.wait))}
		out.Objective = g.objectiveLocked()
		out.Event = eventName(g.eventKind)
		out.Stance = g.stance
	}
	for _, pg := range g.pings {
		if pg.F != viewerF || time.Now().After(pg.Expires) {
			continue // ping perintah kubu lawan tidak bocor ke penonton ini
		}
		if compact {
			out.Pings = append(out.Pings, []any{pingCode(pg.Kind), int(pg.X), int(pg.Y), pg.F})
		} else {
			out.Pings = append(out.Pings, map[string]any{"kind": pg.Kind, "x": int(pg.X), "y": int(pg.Y), "f": pg.F, "name": pg.Name})
		}
	}
	if time.Now().Before(g.msgTill) {
		out.Msg = g.msg
	}
	if sinceChat != g.chatSeq {
		out.Chat = g.chat
	}
	for _, e := range g.events {
		if e.Seq > sinceEvent {
			out.Events = append(out.Events, eventOut{Seq: e.Seq, Kind: e.Kind, X: int(math.Round(e.X)), Y: int(math.Round(e.Y)), F: e.F, Amt: r2(e.Amt), Actor: e.Actor, Target: e.Target, FX: int(math.Round(e.FromX)), FY: int(math.Round(e.FromY))})
		}
	}
	plist := make([]*Player, 0, len(g.players))
	for _, p := range g.players {
		plist = append(plist, p)
		if !p.Bot {
			out.Online++
		}
	}
	sort.Slice(plist, func(i, j int) bool { return plist[i].ID < plist[j].ID })
	for _, p := range plist {
		if compact {
			flags := 0
			if p.Bot {
				flags |= 1
			}
			if p.Dead {
				flags |= 2
			}
			if p.Boost {
				flags |= 4
			}
			if p.shieldT > 0 {
				flags |= 8
			}
			if p.slowT > 0 {
				flags |= 16
			}
			if p.afk {
				flags |= 32
			}
			out.Players = append(out.Players, []any{p.ID, p.Name, p.guildTag, p.F, r1(p.X), r1(p.Y), int(math.Round(p.HP)), int(math.Round(p.MaxHP)), flags, respawnOut(p), p.Gold, p.Kills, r2(p.Dir), p.Level, p.XP, p.XPNext, [3]int{int(math.Round(p.CD[0] * 10)), int(math.Round(p.CD[1] * 10)), int(math.Round(p.CD[2] * 10))}, buffCode(p.buffKind), p.assists, p.Class, r1(p.vx + p.kx), r1(p.vy + p.ky)})
		} else {
			out.Players = append(out.Players, playerOut{
				ID: p.ID, Name: p.Name, Guild: p.guildTag, F: p.F, X: r1(p.X), Y: r1(p.Y),
				HP: int(math.Round(p.HP)), MaxHP: int(math.Round(p.MaxHP)), Bot: p.Bot, Afk: p.afk, Dead: p.Dead, Respawn: respawnOut(p),
				Gold: p.Gold, Kills: p.Kills, Dir: r2(p.Dir), Level: p.Level, XP: p.XP, XPNext: p.XPNext,
				CD: [3]float64{r1(p.CD[0]), r1(p.CD[1]), r1(p.CD[2])}, Boost: p.Boost, Buff: p.buffKind, Assists: p.assists, Shield: p.shieldT > 0, Slow: p.slowT > 0, Class: p.Class, VX: r1(p.vx + p.kx), VY: r1(p.vy + p.ky),
			})
		}
	}
	for _, st := range g.structs {
		if compact {
			out.Structs = append(out.Structs, []any{st.F, kindCode(st.Kind), int(st.X), int(st.Y), int(math.Round(st.HP)), int(st.Max)})
		} else {
			out.Structs = append(out.Structs, structOut{F: st.F, Kind: st.Kind, X: int(st.X), Y: int(st.Y), HP: int(math.Round(st.HP)), Max: int(st.Max)})
		}
	}
	for _, m := range g.monsters {
		if m.HP > 0 && m.active { // bos belum muncul (sebelum 2:30) tidak dikirim ke client
			if compact {
				out.Monsters = append(out.Monsters, []any{m.ID, kindCode(m.Kind), r1(m.X), r1(m.Y), int(math.Round(m.HP)), int(m.Max), r1(m.vx + m.kx), r1(m.vy + m.ky)})
			} else {
				out.Monsters = append(out.Monsters, monsterOut{ID: m.ID, Kind: m.Kind, Name: m.Name, X: r1(m.X), Y: r1(m.Y), HP: int(math.Round(m.HP)), Max: int(m.Max), VX: r1(m.vx + m.kx), VY: r1(m.vy + m.ky)})
			}
		}
	}
	for _, gr := range g.guards {
		if !gr.Dead {
			if compact {
				out.Guards = append(out.Guards, []any{gr.ID, kindCode(gr.Kind), gr.Carry, gr.F, r1(gr.X), r1(gr.Y), int(math.Round(gr.HP)), int(gr.Max), r2(gr.Dir), r1(gr.vx + gr.kx), r1(gr.vy + gr.ky)})
			} else {
				out.Guards = append(out.Guards, guardOut{ID: gr.ID, Kind: gr.Kind, Carry: gr.Carry, F: gr.F, X: r1(gr.X), Y: r1(gr.Y), HP: int(math.Round(gr.HP)), Max: int(gr.Max), Dir: r2(gr.Dir), VX: r1(gr.vx + gr.kx), VY: r1(gr.vy + gr.ky)})
			}
		}
	}
	b, _ := json.Marshal(out)
	return b, g.evSeq, g.chatSeq
}

var game = newGame()

type snapEntry struct {
	b    []byte
	ev   int
	chat int
	at   time.Time
}

// Broadcast hub SSE: snapshot dimarshal sekali per 50ms untuk semua
// penonton, bukan per klien. Event/chat hanya dikirim saat berubah;
// client mendupe event dari seq dan chat dari signature.
type sseHub struct {
	mu   sync.Mutex
	subs map[chan []byte]int // channel -> kubu penonton (ping per kubu)
}

func (h *sseHub) subscribe(viewerF int) (chan []byte, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs) >= 60 {
		return nil, false
	}
	ch := make(chan []byte, 2)
	h.subs[ch] = viewerF
	return ch, true
}
func (h *sseHub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}
func (h *sseHub) broadcastLoop(g *Game) {
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	sinceEvent, sinceChat := 0, -1
	for {
		select {
		case <-g.done: // ruang dibersihkan: loop berhenti, tidak yatim
			return
		case <-t.C:
		}
		h.mu.Lock()
		n := len(h.subs)
		h.mu.Unlock()
		if n == 0 {
			// Tidak ada penonton: lewati event/chat lama, jangan putar ulang.
			g.mu.Lock()
			sinceEvent, sinceChat = g.evSeq, g.chatSeq
			g.mu.Unlock()
			continue
		}
		// Snapshot per kubu penonton: ping kubu lawan tidak ikut terkirim.
		h.mu.Lock()
		byF := map[int][]chan []byte{}
		for ch, f := range h.subs {
			byF[f] = append(byF[f], ch)
		}
		h.mu.Unlock()
		nextEvent, nextChat := sinceEvent, sinceChat
		for f, chans := range byF {
			var b []byte
			b, nextEvent, nextChat = g.snapshotCached(sinceEvent, sinceChat, f)
			for _, ch := range chans {
				select {
				case ch <- b:
				default:
					// Klien lambat: buang frame basi, kirim yang terbaru.
					select {
					case <-ch:
					default:
					}
					select {
					case ch <- b:
					default:
					}
				}
			}
		}
		sinceEvent, sinceChat = nextEvent, nextChat
	}
}

// snapshotCached membagi satu hasil marshal ke banyak klien SSE dalam
// jendela 40ms (state dikirim 20Hz), jadi beban tidak naik linear
// dengan jumlah penonton.
func (g *Game) snapshotCached(sinceEvent, sinceChat, viewerF int) ([]byte, int, int) {
	key := [3]int{sinceEvent, sinceChat, viewerF}
	g.snapMu.Lock()
	if e, ok := g.snapCache[key]; ok && time.Since(e.at) < 40*time.Millisecond {
		g.snapMu.Unlock()
		return e.b, e.ev, e.chat
	}
	g.snapMu.Unlock()
	b, ev, chat := g.snapshot(sinceEvent, sinceChat, true, viewerF)
	g.snapMu.Lock()
	if len(g.snapCache) > 64 {
		g.snapCache = map[[3]int]snapEntry{}
	}
	g.snapCache[key] = snapEntry{b, ev, chat, time.Now()}
	g.snapMu.Unlock()
	return b, ev, chat
}

type gzipResponseWriter struct {
	http.ResponseWriter
	zw *gzip.Writer
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) { return g.zw.Write(b) }

func newGuestToken() string {
	b := make([]byte, 16)
	if _, err := crand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// authPlayerLocked: ID pemain tampil di snapshot publik, jadi ID saja
// bukan bukti kepemilikan. Aksi manusia wajib membawa token guest acak
// yang hanya diberikan sekali saat /join.
func (g *Game) authPlayerLocked(id, token string) (*Player, bool) {
	p, ok := g.players[id]
	if !ok || p.Bot || p.token == "" || len(token) != len(p.token) {
		return nil, false
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(p.token)) != 1 {
		return nil, false
	}
	return p, true
}

// ipLimiter: batas laju per IP dalam jendela geser.
type ipLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	limit  int
	window time.Duration
}

func newIPLimiter(limit int, window time.Duration) *ipLimiter {
	return &ipLimiter{hits: map[string][]time.Time{}, limit: limit, window: window}
}

func (l *ipLimiter) pruneLocked(ip string, now time.Time) []time.Time {
	cut := now.Add(-l.window)
	hits := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if t.After(cut) {
			hits = append(hits, t)
		}
	}
	l.hits[ip] = hits
	if len(l.hits) > 4096 { // cegah map tumbuh tanpa batas
		for k, v := range l.hits {
			if len(v) == 0 || v[len(v)-1].Before(cut) {
				delete(l.hits, k)
			}
		}
	}
	return hits
}

// try mengonsumsi satu slot; false bila sudah mencapai batas.
func (l *ipLimiter) try(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.pruneLocked(ip, now)) >= l.limit {
		return false
	}
	l.hits[ip] = append(l.hits[ip], now)
	return true
}

// allowed hanya memeriksa tanpa mengonsumsi (untuk limiter kegagalan).
func (l *ipLimiter) allowed(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.pruneLocked(ip, now)) < l.limit
}

// record mencatat satu kejadian (mis. kegagalan auth/lookup).
func (l *ipLimiter) record(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneLocked(ip, now)
	l.hits[ip] = append(l.hits[ip], now)
}

var (
	joinLimiter       = newIPLimiter(20, time.Minute)
	roomCreateLimiter = newIPLimiter(5, time.Minute)  // buat ruang: ketat
	matchJoinLimiter  = newIPLimiter(12, time.Minute) // antre/batal antrean wajar
	authFailLimiter   = newIPLimiter(30, time.Minute) // kegagalan lookup/auth
)

func joinAllowed(ip string, now time.Time) bool { return joinLimiter.try(ip, now) }

// authViewer: /state, /events, /replay wajib id+token peserta (query)
// untuk semua ruang termasuk publik. Mengembalikan kubu penonton.
// lastActive hanya diperbarui sesudah auth sukses, di bawah g.mu.
func (g *Game) authViewer(r *http.Request) (int, bool) {
	id, token := r.URL.Query().Get("id"), r.URL.Query().Get("token")
	g.mu.Lock()
	defer g.mu.Unlock()
	p, ok := g.authPlayerLocked(id, token)
	if !ok {
		return -1, false
	}
	g.lastActive = time.Now()
	return p.F, true
}

var pingLabels = map[string]string{"serang": "⚔️ Serang sini!", "bahaya": "⚠️ Bahaya, mundur!", "caravan": "🛒 Ke caravan!", "bantu": "🆘 Bantu di sini!", "kumpul": "📍 Kumpul di sini!"}

// applyPingLocked: ping perintah cepat kubu sendiri. Ditolak saat mati
// dan saat mute; label ping TIDAK masuk chat global (hanya tanda map
// kubu sendiri + toast ke pengirim).
func (g *Game) applyPingLocked(p *Player, kind string, x, y float64, now time.Time) (bool, string) {
	if _, valid := pingLabels[kind]; !valid {
		return false, "Jenis ping tidak dikenal."
	}
	if p.Dead {
		return false, "Kamu sedang menunggu hidup lagi, belum bisa ping."
	}
	if now.Before(p.muteUntil) {
		return false, "Kamu sedang dibisukan sementara, ping ditahan."
	}
	if now.Sub(p.lastPingAt) < 3*time.Second {
		return false, "Ping terlalu cepat, tunggu sebentar."
	}
	p.lastPingAt = now
	p.lastSeen = now
	p.lastActionAt = now
	p.takeoverLocked()
	if kind == "caravan" {
		x, y = g.cart.X, g.cart.Y
	} else if x == 0 && y == 0 {
		x, y = p.X, p.Y
	}
	x = math.Max(24, math.Min(worldW-24, x))
	y = math.Max(24, math.Min(worldH-24, y))
	g.pingSeq++
	g.pings = append(g.pings, Ping{ID: g.pingSeq, F: p.F, Kind: kind, X: x, Y: y, Name: p.Name, Expires: now.Add(7 * time.Second)})
	if len(g.pings) > 12 {
		g.pings = g.pings[len(g.pings)-12:]
	}
	if kind == "bahaya" {
		bx, by := g.basePos(p.F)
		g.pingTarget[p.F].x, g.pingTarget[p.F].y = bx, by
	} else {
		g.pingTarget[p.F].x, g.pingTarget[p.F].y = x, y
	}
	g.pingTarget[p.F].until = now.Add(7 * time.Second)
	g.pingTarget[p.F].kind = kind
	return true, pingLabels[kind]
}

// registerPWARoutes menyajikan manifest + service worker PWA Markas Main.
// Service worker tidak boleh di-cache lama supaya update shell cepat sampai.
func registerPWARoutes(mux *http.ServeMux) {
	mux.HandleFunc("/manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Write(manifestWebmanifest)
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Service-Worker-Allowed", "/")
		w.Write(serviceWorkerJS)
	})
}

func main() {
	social, err := newSocialStoreFromEnv()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	game.social = social
	submits, err := newSubmitStoreFromEnv()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if submits.enabled {
		fmt.Println("Submit builder AKTIF (tetap wajib HTTPS), data:", submits.path)
	}
	if submits.adminConfigured() {
		fmt.Println("Panel kurasi submit AKTIF di /kurasi")
	}
	if social.enabled {
		fmt.Println("Akun/guild/rank AKTIF (staging tertutup), data:", social.path)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8105"
	}
	go func() {
		t := time.NewTicker(time.Second / 30)
		n := 0
		for range t.C {
			for _, g := range allRoomGames() {
				g.tick(1.0 / 30)
			}
			n++
			if n%900 == 0 { // +-30 detik
				cleanupRooms()
			}
		}
	}()
	game.hubStarted = true
	go game.hub.broadcastLoop(game)
	mux := http.NewServeMux()
	registerSocialRoutes(mux, social, game)
	registerUsernameRoutes(mux)
	registerSubmitRoutes(mux, submits)
	registerPWARoutes(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		// Tautan ruang lama berbentuk /?ruang=KODE tetap langsung masuk game.
		// Root tanpa kode adalah etalase basecamp Markas Main.
		if r.URL.Query().Get("ruang") != "" {
			serveHTMLPage(w, r, indexHTML, indexGzip, indexETag)
			return
		}
		serveHTMLPage(w, r, basecampHTML, basecampGzip, basecampETag)
	})
	mux.HandleFunc("/basecamp", func(w http.ResponseWriter, r *http.Request) {
		serveHTMLPage(w, r, basecampHTML, basecampGzip, basecampETag)
	})
	mux.HandleFunc("/game/dua-markas", func(w http.ResponseWriter, r *http.Request) {
		serveHTMLPage(w, r, detailHTML, detailGzip, detailETag)
	})
	mux.HandleFunc("/submit", func(w http.ResponseWriter, r *http.Request) {
		serveHTMLPage(w, r, submitPageHTML, submitPageGzip, submitPageETag)
	})
	mux.HandleFunc("/main", func(w http.ResponseWriter, r *http.Request) {
		serveHTMLPage(w, r, indexHTML, indexGzip, indexETag)
	})
	mux.HandleFunc("/dua-markas", func(w http.ResponseWriter, r *http.Request) {
		serveHTMLPage(w, r, indexHTML, indexGzip, indexETag)
	})
	mux.HandleFunc("/cover-dua-markas.jpg", func(w http.ResponseWriter, r *http.Request) {
		serveCoverJPG(w, r, coverDuaMarkasJPG)
	})
	mux.HandleFunc("/cover-delta-muara.jpg", func(w http.ResponseWriter, r *http.Request) {
		serveCoverJPG(w, r, coverDeltaMuaraJPG)
	})
	mux.HandleFunc("/cover-mini-bos.jpg", func(w http.ResponseWriter, r *http.Request) {
		serveCoverJPG(w, r, coverMiniBosJPG)
	})
	mux.HandleFunc("/preview-lembah.jpg", func(w http.ResponseWriter, r *http.Request) {
		serveCoverJPG(w, r, previewLembahJPG)
	})
	mux.HandleFunc("/preview-delta.jpg", func(w http.ResponseWriter, r *http.Request) {
		serveCoverJPG(w, r, previewDeltaJPG)
	})
	mux.HandleFunc("/logo-markas-main.png", func(w http.ResponseWriter, r *http.Request) { serveBrandAsset(w, r, logoMarkasMainPNG, "image/png") })
	mux.HandleFunc("/logo-markas-main-192.png", func(w http.ResponseWriter, r *http.Request) { serveBrandAsset(w, r, logoMarkasMain192PNG, "image/png") })
	mux.HandleFunc("/og-preview.jpg", func(w http.ResponseWriter, r *http.Request) { serveBrandAsset(w, r, ogPreviewJPG, "image/jpeg") })
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) { serveBrandAsset(w, r, faviconICO, "image/x-icon") })
	mux.HandleFunc("/lb-icons.png", func(w http.ResponseWriter, r *http.Request) { serveBrandAsset(w, r, lbIconsPNG, "image/png") })
	mux.HandleFunc("/mode-solo.webp", func(w http.ResponseWriter, r *http.Request) { serveBrandAsset(w, r, modeSoloWEBP, "image/webp") })
	mux.HandleFunc("/mode-matchmaking.webp", func(w http.ResponseWriter, r *http.Request) { serveBrandAsset(w, r, modeMatchmakingWEBP, "image/webp") })
	mux.HandleFunc("/mode-custom.webp", func(w http.ResponseWriter, r *http.Request) { serveBrandAsset(w, r, modeCustomWEBP, "image/webp") })
	mux.HandleFunc("/skill-icons.webp", func(w http.ResponseWriter, r *http.Request) {
		etag := coverETags[r.URL.Path]
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Write(skillIconsWEBP)
	})
	mux.HandleFunc("/atlas.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		// URL atlas berversi (?v=...) di client: cache panjang aman,
		// ETag menjaga bila versi lupa dinaikkan.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("ETag", atlasETag)
		if r.Header.Get("If-None-Match") == atlasETag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Write(atlasPNG)
	})
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, "User-agent: *\nAllow: /\nDisallow: /kurasi\nDisallow: /api/\nDisallow: /main\nSitemap: https://markasmain.web.id/sitemap.xml\n")
	})
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><url><loc>https://markasmain.web.id/</loc><changefreq>weekly</changefreq><priority>1.0</priority></url><url><loc>https://markasmain.web.id/game/dua-markas</loc><changefreq>weekly</changefreq><priority>0.9</priority></url><url><loc>https://markasmain.web.id/submit</loc><changefreq>monthly</changefreq><priority>0.7</priority></url></urlset>`)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		roomsMu.Lock()
		nr := len(rooms)
		roomsMu.Unlock()
		fmt.Fprintf(w, `{"ok":true,"game":"dua-markas","basecamp":"markas-main","update":"pulau-bertingkat-audit","bytes":%d,"gzip":%d,"basecampBytes":%d,"basecampGzip":%d,"atlas":%d,"rooms":%d,"usernames":%d}`, len(indexHTML), len(indexGzip), len(basecampHTML), len(basecampGzip), len(atlasPNG), nr, usernames.count())
	})
	mux.HandleFunc("/room/create", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !roomCreateLimiter.try(clientIP(r), time.Now()) {
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Terlalu banyak ruang dibuat, tunggu sebentar."})
			return
		}
		var in struct {
			Map int `json:"map"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Permintaan tidak terbaca, coba lagi."})
			return
		}
		if in.Map < 0 || in.Map > 1 {
			in.Map = 0
		}
		for i := 0; i < 20; i++ {
			code := randomRoomCode()
			roomsMu.Lock()
			_, taken := rooms[code]
			roomsMu.Unlock()
			if taken {
				continue
			}
			g := roomGame(code, true, in.Map)
			if g == nil {
				break
			}
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "code": code, "map": g.mapID})
			return
		}
		w.WriteHeader(http.StatusTooManyRequests)
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Ruang penuh, coba lagi sebentar."})
	})
	mux.HandleFunc("/match/join", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !matchJoinLimiter.try(clientIP(r), time.Now()) {
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Terlalu banyak antre, tunggu sebentar."})
			return
		}
		var in struct {
			Name     string `json:"name"`
			Username string `json:"username"`
			OwnerKey string `json:"ownerKey"`
			Class    int    `json:"class"`
			Map      int    `json:"map"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Permintaan tidak terbaca, coba lagi."})
			return
		}
		if in.Class < 0 || in.Class > 4 {
			in.Class = 0
		}
		if in.Map < -1 || in.Map > 1 {
			in.Map = -1 // pilihan tidak dikenal = acak
		}
		matchName, nameOK := resolveJoinName(in.Username, in.OwnerKey)
		if !nameOK {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Username itu bukan milikmu atau sudah kedaluwarsa. Klaim username dulu di layar awal."})
			return
		}
		now := time.Now()
		e := &matchEntry{ticket: randomHex(12), name: matchName,
			class: in.Class, mapPref: in.Map, joined: now, seen: now, faction: 2}
		matchMu.Lock()
		matchQueue = append(matchQueue, e)
		matchTickets[e.ticket] = e
		tryMatchLocked(now)
		out := matchStatusOf(e, now)
		matchMu.Unlock()
		out["ticket"] = e.ticket
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/match/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		now := time.Now()
		matchMu.Lock()
		defer matchMu.Unlock()
		e := matchTickets[r.URL.Query().Get("ticket")]
		if e == nil {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Antrean tidak ditemukan, antre lagi."})
			return
		}
		e.seen = now
		tryMatchLocked(now)
		json.NewEncoder(w).Encode(matchStatusOf(e, now))
	})
	mux.HandleFunc("/match/cancel", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var in struct {
			Ticket string `json:"ticket"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		matchMu.Lock()
		defer matchMu.Unlock()
		if e := matchTickets[in.Ticket]; e != nil && !e.matched {
			delete(matchTickets, in.Ticket)
			for i, q := range matchQueue {
				if q == e {
					matchQueue = append(matchQueue[:i], matchQueue[i+1:]...)
					break
				}
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
	mux.HandleFunc("/join", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name     string `json:"name"`
			Username string `json:"username"`
			OwnerKey string `json:"ownerKey"`
			Faction  int    `json:"faction"` // 0,1,2=otomatis
			Class    int    `json:"class"`
			Room     string `json:"room"`
			Map      int    `json:"map"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Permintaan tidak terbaca, coba lagi."})
			return
		}
		ip := clientIP(r)
		if !joinAllowed(ip, time.Now()) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Terlalu banyak percobaan masuk, tunggu sebentar."})
			return
		}
		// Identitas = username unik terverifikasi milik perangkat ini.
		// Client lama tanpa kunci pemilik dapat username sementara unik.
		name, nameOK := resolveJoinName(in.Username, in.OwnerKey)
		if !nameOK {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Username itu bukan milikmu atau sudah kedaluwarsa. Klaim username dulu di layar awal."})
			return
		}
		acct := social.accountFromRequest(r) // nil saat fitur nonaktif/guest
		code, codeOK := normalizeRoomCode(in.Room)
		if !codeOK {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Kode ruang 4-6 huruf/angka."})
			return
		}
		if in.Map < 0 || in.Map > 1 {
			in.Map = 0
		}
		// Kode ruang hanya dibuat lewat /room/create. Kode tak dikenal
		// ditolak jelas, TIDAK diam-diam membuat ruang baru. Kode kosong
		// tetap ruang publik.
		g := roomGame(code, false, in.Map)
		if g == nil {
			authFailLimiter.record(ip, time.Now())
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Kode ruang " + code + " tidak ditemukan. Periksa kodenya, atau buat ruang baru dulu."})
			return
		}
		g.mu.Lock()
		if g.deleted { // race dengan cleanupRooms: jangan masuk ruang yatim
			g.mu.Unlock()
			authFailLimiter.record(ip, time.Now())
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Ruang sudah ditutup, buat ruang baru dulu."})
			return
		}
		g.lastActive = time.Now()
		f := in.Faction
		if f != 0 && f != 1 {
			if g.countLocked(0, false) <= g.countLocked(1, false) {
				f = 0
			} else {
				f = 1
			}
		}
		if g.countLocked(f, false) >= teamSize {
			if g.countLocked(1-f, false) < teamSize {
				f = 1 - f
			} else {
				g.mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Ronde penuh (5 lawan 5), coba lagi sebentar."})
				return
			}
		}
		firstHuman := g.countLocked(0, false)+g.countLocked(1, false) == 0
		g.seq++
		cls := in.Class
		if cls < 0 || cls > 4 {
			cls = 0
		}
		p := &Player{
			ID:   fmt.Sprintf("p%d", g.seq),
			Name: name, F: f, Class: cls, Level: 1, XPNext: 60, lastSeen: time.Now(), token: newGuestToken(),
			joinedElapsed: g.elapsed, lastActionAt: time.Now(), role: cls,
		}
		if acct != nil {
			p.accountID = acct.ID
			p.guildTag = social.guildTagOf(acct.ID)
		}
		applyClass(p)
		p.HP = p.MaxHP
		g.players[p.ID] = p
		g.spawnLocked(p)
		g.balanceBotsLocked()
		if firstHuman {
			// Manusia pertama masuk server kosong: ronde baru bersih.
			// Semua — manusia dan bot — mulai level 1, XP 0, kill 0,
			// lalu naik hanya dari aksi masing-masing selama ronde ini.
			if g.started {
				g.round++
			}
			g.started = true
			g.resetRoundLocked()
		}
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": p.ID, "token": p.token, "faction": f, "class": p.Class, "room": g.code, "map": g.mapID, "username": p.Name})
	})
	mux.HandleFunc("/rejoin", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID    string `json:"id"`
			Token string `json:"token"`
			Room  string `json:"room"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		w.Header().Set("Content-Type", "application/json")
		g := roomGame(mustRoom(in.Room), false, 0)
		if g == nil {
			w.WriteHeader(404)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Ruang tidak ditemukan."})
			return
		}
		g.mu.Lock()
		p, ok := g.authPlayerLocked(in.ID, in.Token)
		if ok {
			p.lastSeen = time.Now()
			p.lastActionAt = time.Now()
			p.takeoverLocked()
			g.lastActive = time.Now()
		}
		g.mu.Unlock()
		if !ok {
			w.WriteHeader(404)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Sesi sudah berakhir, masuk lagi sebagai guest."})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": p.ID, "faction": p.F, "class": p.Class, "room": g.code, "map": g.mapID, "name": p.Name})
	})
	mux.HandleFunc("/input", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID     string  `json:"id"`
			Token  string  `json:"token"`
			Room   string  `json:"room"`
			DX     float64 `json:"dx"`
			DY     float64 `json:"dy"`
			Attack bool    `json:"attack"`
			Skill  int     `json:"skill"`
			Seq    int64   `json:"seq"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		g := roomGame(mustRoom(in.Room), false, 0)
		if g == nil {
			w.WriteHeader(404)
			return
		}
		g.mu.Lock()
		if p, ok := g.authPlayerLocked(in.ID, in.Token); ok {
			g.lastActive = time.Now()
			p.lastSeen = time.Now() // input terautentikasi = pemain masih ada
			if in.DX != 0 || in.DY != 0 || in.Attack || in.Skill != 0 {
				p.lastActionAt = time.Now()
				p.takeoverLocked()
			}
			if in.Seq > p.inputSeq && time.Since(p.lastInputAt) >= 12*time.Millisecond {
				p.lastInputAt = time.Now()
				if in.Seq > 0 {
					p.inputSeq = in.Seq
				}
				p.dx = math.Max(-1, math.Min(1, in.DX))
				p.dy = math.Max(-1, math.Min(1, in.DY))
				p.attack = in.Attack
				if in.Skill >= 1 && in.Skill <= 3 {
					p.skill = in.Skill
				}
				p.lastSeen = time.Now()
			}
		}
		g.mu.Unlock()
		w.WriteHeader(204)
	})
	mux.HandleFunc("/upgrade", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID    string `json:"id"`
			Token string `json:"token"`
			Room  string `json:"room"`
			Kind  string `json:"kind"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		g := roomGame(mustRoom(in.Room), false, 0)
		if g == nil {
			w.WriteHeader(404)
			return
		}
		g.mu.Lock()
		msg := "Pemain tidak ditemukan."
		ok := false
		if p, found := g.authPlayerLocked(in.ID, in.Token); found {
			g.lastActive = time.Now()
			p.takeoverLocked()
			msg = g.buyUpgradeLocked(p, in.Kind)
			ok = msg == ""
			p.lastSeen = time.Now()
			p.lastActionAt = time.Now()
		}
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": ok, "msg": msg})
	})
	mux.HandleFunc("/command", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID    string `json:"id"`
			Token string `json:"token"`
			Room  string `json:"room"`
			Cmd   string `json:"cmd"`
			Kind  string `json:"kind"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		g := roomGame(mustRoom(in.Room), false, 0)
		if g == nil {
			w.WriteHeader(404)
			return
		}
		g.mu.Lock()
		msg := "Pemain tidak ditemukan."
		ok := false
		if pl, found := g.authPlayerLocked(in.ID, in.Token); found {
			g.lastActive = time.Now()
			pl.lastSeen = time.Now()
			pl.lastActionAt = time.Now()
			pl.takeoverLocked()
			if pl.Dead {
				msg = "Kamu sedang menunggu hidup lagi."
			} else if pl.cmdCD > 0 {
				msg = "Perintah terlalu cepat, tunggu sebentar."
			} else {
				pl.cmdCD = 1.5
				switch in.Cmd {
				case "serang", "bertahan", "kawal":
					g.stance[pl.F] = in.Cmd
					ok = true
					msg = "Perintah kubu: " + in.Cmd
				case "auto":
					g.autoTrain[pl.F] = !g.autoTrain[pl.F]
					ok = true
					onOff := "OFF"
					if g.autoTrain[pl.F] {
						onOff = "ON"
					}
					msg = "Latih otomatis " + onOff
				case "latih":
					msg = g.trainUnitLocked(pl.F, in.Kind)
					ok = msg == ""
					if ok {
						msg = "Pasukan " + in.Kind + " dilatih"
					}
				case "bangun":
					msg = g.buyUpgradeLocked(pl, in.Kind)
					ok = msg == ""
					if ok {
						msg = in.Kind + " dibangun/dinaikkan"
					}
				}
			}
		}
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": ok, "msg": msg})
	})
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID    string  `json:"id"`
			Token string  `json:"token"`
			Room  string  `json:"room"`
			Kind  string  `json:"kind"`
			X     float64 `json:"x"`
			Y     float64 `json:"y"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		w.Header().Set("Content-Type", "application/json")
		g := roomGame(mustRoom(in.Room), false, 0)
		if g == nil {
			w.WriteHeader(404)
			return
		}
		g.mu.Lock()
		ok, msg := false, "Pemain tidak ditemukan."
		if p, found := g.authPlayerLocked(in.ID, in.Token); found {
			g.lastActive = time.Now()
			ok, msg = g.applyPingLocked(p, in.Kind, in.X, in.Y, time.Now())
		}
		g.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"ok": ok, "msg": msg})
	})
	mux.HandleFunc("/chat", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID    string `json:"id"`
			Token string `json:"token"`
			Room  string `json:"room"`
			Text  string `json:"text"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		g := roomGame(mustRoom(in.Room), false, 0)
		if g == nil {
			w.WriteHeader(404)
			return
		}
		g.mu.Lock()
		ok, msg, mute := false, "Pemain tidak ditemukan.", 0
		if p, found := g.authPlayerLocked(in.ID, in.Token); found {
			g.lastActive = time.Now()
			p.takeoverLocked()
			ok, msg, mute = g.moderateChatLocked(p, in.Text, time.Now())
			p.lastSeen = time.Now()
			p.lastActionAt = time.Now()
		}
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": ok, "msg": msg, "mute": mute})
	})
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID     string `json:"id"`
			Token  string `json:"token"`
			Room   string `json:"room"`
			ChatID int    `json:"chatId"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		g := roomGame(mustRoom(in.Room), false, 0)
		if g == nil {
			w.WriteHeader(404)
			return
		}
		g.mu.Lock()
		ok, msg := false, "Pemain tidak ditemukan."
		if p, found := g.authPlayerLocked(in.ID, in.Token); found {
			g.lastActive = time.Now()
			p.takeoverLocked()
			ok, msg = g.reportChatLocked(p, in.ChatID, time.Now())
			p.lastSeen = time.Now()
			p.lastActionAt = time.Now()
		}
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": ok, "msg": msg})
	})
	mux.HandleFunc("/mapdata", func(w http.ResponseWriter, r *http.Request) {
		mapID := 0
		if r.URL.Query().Get("map") == "1" {
			mapID = 1
		}
		g := &Game{mapID: mapID}
		b0x, b0y := g.basePos(0)
		b1x, b1y := g.basePos(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		json.NewEncoder(w).Encode(map[string]any{"map": mapID, "trees": g.treesList(), "towns": g.towns(),
			"bridges": g.bridges(), "bases": [][2]float64{{b0x, b0y}, {b1x, b1y}},
			"rivers": mapRivers[mapID], "roads": mapRoads[mapID], "routes": mapCartRoutes[mapID],
			"zones": mapWorkerZones[mapID], "monsters": mapMonsters[mapID]})
	})
	mux.HandleFunc("/replay", func(w http.ResponseWriter, r *http.Request) {
		if !authFailLimiter.allowed(clientIP(r), time.Now()) {
			http.Error(w, "terlalu banyak percobaan", http.StatusTooManyRequests)
			return
		}
		g := roomGame(mustRoom(r.URL.Query().Get("room")), false, 0)
		if g == nil {
			authFailLimiter.record(clientIP(r), time.Now())
			http.NotFound(w, r)
			return
		}
		if _, ok := g.authViewer(r); !ok {
			authFailLimiter.record(clientIP(r), time.Now())
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "Replay hanya untuk peserta ronde. Masuk main dulu."})
			return
		}
		g.mu.Lock()
		out := map[string]any{"ok": true, "room": g.code, "map": g.mapID,
			"history": g.history,
			"current": map[string]any{"round": g.round, "log": g.log, "score": [2]int{g.scoreLocked(0), g.scoreLocked(1)}, "ended": g.ended, "winner": g.winner}}
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		if !authFailLimiter.allowed(clientIP(r), time.Now()) {
			http.Error(w, "terlalu banyak percobaan", http.StatusTooManyRequests)
			return
		}
		g := roomGame(mustRoom(r.URL.Query().Get("room")), false, 0)
		if g == nil {
			authFailLimiter.record(clientIP(r), time.Now())
			http.NotFound(w, r)
			return
		}
		viewerF, ok := g.authViewer(r)
		if !ok {
			authFailLimiter.record(clientIP(r), time.Now())
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "State hanya untuk peserta. Masuk main dulu."})
			return
		}
		b, _, _ := g.snapshot(1<<30, -1, false, viewerF)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if wantsGzip(r) {
			w.Header().Set("Content-Encoding", "gzip")
			zw := gzip.NewWriter(w)
			zw.Write(b)
			zw.Close()
			return
		}
		w.Write(b)
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		if !authFailLimiter.allowed(clientIP(r), time.Now()) {
			http.Error(w, "terlalu banyak percobaan", http.StatusTooManyRequests)
			return
		}
		g := roomGame(mustRoom(r.URL.Query().Get("room")), false, 0)
		if g == nil {
			authFailLimiter.record(clientIP(r), time.Now())
			http.NotFound(w, r)
			return
		}
		viewerF, okAuth := g.authViewer(r)
		if !okAuth {
			authFailLimiter.record(clientIP(r), time.Now())
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": "State hanya untuk peserta. Masuk main dulu."})
			return
		}
		ch, okSub := g.hub.subscribe(viewerF)
		if !okSub {
			http.Error(w, "penuh", http.StatusTooManyRequests)
			return
		}
		defer g.hub.unsubscribe(ch)
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "no flush", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		var out http.ResponseWriter = w
		var zw *gzip.Writer
		if wantsGzip(r) {
			w.Header().Set("Content-Encoding", "gzip")
			zw, _ = gzip.NewWriterLevel(w, gzip.DefaultCompression)
			defer zw.Close()
			out = &gzipResponseWriter{ResponseWriter: w, zw: zw}
		}
		writeFrame := func(b []byte) {
			out.Write([]byte("data: "))
			out.Write(b)
			out.Write([]byte("\n\n"))
			if zw != nil {
				zw.Flush()
			}
			fl.Flush()
		}
		// Frame pertama: chat utuh, event lama tidak diputar ulang.
		g.mu.Lock()
		evNow := g.evSeq
		g.mu.Unlock()
		first, _, _ := g.snapshot(evNow, -1, true, viewerF)
		writeFrame(first)
		for {
			select {
			case <-r.Context().Done():
				return
			case b := <-ch:
				writeFrame(b)
			}
		}
	})
	fmt.Println("Dua Markas jalan di port", port)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; media-src 'self' data:; font-src 'self' data:; connect-src 'self'; frame-src https:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if r.TLS != nil || (remoteIsPrivate(r) && r.Header.Get("X-Forwarded-Proto") == "https") {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		switch r.URL.Path {
		case "/join", "/room/create", "/match/join", "/match/cancel", "/rejoin", "/input", "/upgrade", "/command", "/ping", "/chat", "/report", "/username/claim", "/username/guest", "/username/check", "/api/submit", "/api/submit/update", "/api/submit/check", "/api/admin/submissions/action", "/social/register", "/social/login", "/social/logout", "/social/guild/create", "/social/guild/join", "/social/guild/leave", "/social/guild/member":
			if r.Method != http.MethodPost {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
	srv := &http.Server{Addr: ":" + port, Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 16384}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
