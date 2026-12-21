package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/kaitou-1412/north-star/internal/app"
	"github.com/kaitou-1412/north-star/internal/plan"
	"github.com/kaitou-1412/north-star/internal/weather"
)

func (s *Server) ambientRoutes(r chi.Router) {
	r.Get("/ambient", s.ambient)
	r.Post("/weather/location", s.weatherLocation)
	r.Get("/context", s.getContext)
	r.Put("/context", s.putContext)
}

// ambient is Home's top: the thought for this part of the day, and the weather when a location is set.
func (s *Server) ambient(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := s.Store.Now()
	out := map[string]any{"thought": app.ThoughtFor(now), "weather": nil, "needs_location": false}
	lat, _ := s.Store.Setting(ctx, "weather_lat", "")
	lon, _ := s.Store.Setting(ctx, "weather_lon", "")
	if lat == "" || lon == "" || s.Weather == nil {
		out["needs_location"] = s.Weather != nil
		writeJSON(w, http.StatusOK, out)
		return
	}
	la, err1 := strconv.ParseFloat(lat, 64)
	lo, err2 := strconv.ParseFloat(lon, 64)
	if err1 != nil || err2 != nil {
		out["needs_location"] = true
		writeJSON(w, http.StatusOK, out)
		return
	}
	f, err := s.Weather.Get(ctx, la, lo, now)
	if err != nil {
		s.Log.Warn("weather", "err", err) // offline or the service is down: the card hides, nothing else moves
		writeJSON(w, http.StatusOK, out)
		return
	}
	city, _ := s.Store.Setting(ctx, "weather_city", "Your area")
	src, _ := s.Store.Setting(ctx, "weather_source", "")
	out["weather"] = map[string]any{"live": src == "live",
		"temp": f.Temp, "hi": f.Hi, "lo": f.Lo, "city": city, "sky": weather.Sky(f.Code),
		"icon": weather.Icon(f), "tip": weather.Tip(f, now.Hour()),
	}
	writeJSON(w, http.StatusOK, out)
}

// weatherLocation saves where you are, rounded to about 1 km.
func (s *Server) weatherLocation(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Lat  float64 `json:"lat"`
		Lon  float64 `json:"lon"`
		City string  `json:"city"`
	}
	if err := decode(r, &b); err != nil || b.Lat < -90 || b.Lat > 90 || b.Lon < -180 || b.Lon > 180 {
		s.fail(w, http.StatusBadRequest, errors.New("lat and lon are required"))
		return
	}
	ctx := r.Context()
	lat, lon := strconv.FormatFloat(weather.Round2(b.Lat), 'f', 2, 64), strconv.FormatFloat(weather.Round2(b.Lon), 'f', 2, 64)
	oldLat, _ := s.Store.Setting(ctx, "weather_lat", "")
	oldLon, _ := s.Store.Setting(ctx, "weather_lon", "")
	moved := lat != oldLat || lon != oldLon
	for k, v := range map[string]string{"weather_lat": lat, "weather_lon": lon, "weather_source": "live"} {
		if err := s.Store.SetSetting(ctx, k, v); err != nil {
			s.fail(w, http.StatusInternalServerError, err)
			return
		}
	}
	city := b.City
	if city == "" && moved && s.Weather != nil {
		// Name the new place once per move; the same ~1 km coordinates as the forecast.
		c, err := s.Weather.ReverseCity(ctx, b.Lat, b.Lon)
		if err != nil {
			s.Log.Warn("place lookup", "err", err)
		}
		city = c
		if city == "" {
			city = "Near you"
		}
	}
	if city != "" {
		s.Store.SetSetting(ctx, "weather_city", city)
	}
	cur, _ := s.Store.Setting(ctx, "weather_city", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "city": cur, "moved": moved})
}

func (s *Server) contextPath() string { return filepath.Join(s.DataDir, "context.md") }

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// getContext returns context.md, the file Claude reads before planning. The file is
// the only record; the database copy follows it.
func (s *Server) getContext(w http.ResponseWriter, r *http.Request) {
	b, err := os.ReadFile(s.contextPath())
	if err != nil {
		body, _ := s.Store.Context(r.Context())
		writeJSON(w, http.StatusOK, map[string]any{"body": body, "hash": "", "path": s.contextPath(), "exists": false})
		return
	}
	if cur, _ := s.Store.Context(r.Context()); cur != string(b) {
		s.Store.SetContext(r.Context(), string(b))
	}
	info, _ := os.Stat(s.contextPath())
	writeJSON(w, http.StatusOK, map[string]any{"body": string(b), "hash": hashOf(b), "path": s.contextPath(), "exists": true,
		"saved_at": info.ModTime().In(s.Store.Now().Location()).Format("3:04 PM")})
}

// putContext saves the page's text to context.md, unless the file changed since the page
// loaded it (409, with the file's version, so the page can offer Reload or Keep mine).
func (s *Server) putContext(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Body     string `json:"body"`
		BaseHash string `json:"base_hash"`
		Force    bool   `json:"force"` // Keep mine: overwrite a file that changed
	}
	if err := decode(r, &b); err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	cur, err := os.ReadFile(s.contextPath())
	if err == nil && !b.Force && b.BaseHash != hashOf(cur) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "context.md changed in the file since you opened it", "body": string(cur), "hash": hashOf(cur)})
		return
	}
	if err := os.MkdirAll(s.DataDir, 0o700); err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	if err := plan.WriteAtomic(s.contextPath(), []byte(b.Body)); err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	os.Chmod(s.contextPath(), 0o600)
	if err := s.Store.SetContext(r.Context(), b.Body); err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hash": hashOf([]byte(b.Body)), "saved_at": s.Store.Now().Format("3:04 PM")})
}
