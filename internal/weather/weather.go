// Package weather fetches today's forecast from Open-Meteo (free, no key) and
// turns it into one short tip. Only coordinates rounded to 2 decimals (about 1 km)
// leave the machine; results are cached for 30 minutes.
package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Forecast is what the Home card needs.
type Forecast struct {
	Temp     float64 `json:"temp"`
	Hi       float64 `json:"hi"`
	Lo       float64 `json:"lo"`
	Code     int     `json:"code"`
	IsDay    bool    `json:"is_day"`
	UVMax    float64 `json:"uv_max"`
	RainHour int     `json:"rain_hour"` // first hour from now to 22:00 with rain chance 40%+, or -1
	RainMax  int     `json:"rain_max"`  // highest rain chance in that window
}

// Client calls Open-Meteo.
type Client struct {
	HTTP    *http.Client
	BaseURL string        // default https://api.open-meteo.com
	GeoURL  string        // default https://nominatim.openstreetmap.org
	TTL     time.Duration // default 15 min: Open-Meteo updates current conditions every 15 minutes

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	at time.Time
	f  Forecast
}

// Round2 rounds a coordinate to 2 decimals (about 1 km), the most that is sent.
func Round2(v float64) float64 { return math.Round(v*100) / 100 }

type apiResp struct {
	Current struct {
		Temp  float64 `json:"temperature_2m"`
		Code  int     `json:"weather_code"`
		IsDay int     `json:"is_day"`
	} `json:"current"`
	Hourly struct {
		Time []string `json:"time"`
		Rain []int    `json:"precipitation_probability"`
	} `json:"hourly"`
	Daily struct {
		Max []float64 `json:"temperature_2m_max"`
		Min []float64 `json:"temperature_2m_min"`
		UV  []float64 `json:"uv_index_max"`
	} `json:"daily"`
}

// Get returns today's forecast at (lat, lon), from cache when fresh. now is the local time.
func (c *Client) Get(ctx context.Context, lat, lon float64, now time.Time) (Forecast, error) {
	// Drop the monotonic reading so the cache age is wall-clock time. On macOS the monotonic
	// clock stops while the machine sleeps, so after a night asleep a reading from the
	// afternoon would still look minutes old and Home would show the afternoon's weather.
	now = now.Round(0)
	lat, lon = Round2(lat), Round2(lon)
	key := fmt.Sprintf("%.2f,%.2f", lat, lon)
	ttl := c.TTL
	if ttl == 0 {
		ttl = 15 * time.Minute
	}
	c.mu.Lock()
	if e, ok := c.cache[key]; ok && now.Sub(e.at) < ttl {
		c.mu.Unlock()
		return e.f, nil
	}
	c.mu.Unlock()
	base := c.BaseURL
	if base == "" {
		base = "https://api.open-meteo.com"
	}
	q := url.Values{
		"latitude": {fmt.Sprintf("%.2f", lat)}, "longitude": {fmt.Sprintf("%.2f", lon)},
		"current": {"temperature_2m,weather_code,is_day"}, "hourly": {"precipitation_probability"},
		"daily": {"temperature_2m_max,temperature_2m_min,uv_index_max"}, "timezone": {"auto"}, "forecast_days": {"1"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/forecast?"+q.Encode(), nil)
	if err != nil {
		return Forecast{}, err
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 8 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return Forecast{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Forecast{}, fmt.Errorf("weather service answered %s", res.Status)
	}
	var a apiResp
	if err := json.NewDecoder(res.Body).Decode(&a); err != nil {
		return Forecast{}, err
	}
	if len(a.Daily.Max) == 0 || len(a.Daily.Min) == 0 {
		return Forecast{}, fmt.Errorf("weather service sent no forecast")
	}
	f := Forecast{Temp: a.Current.Temp, Code: a.Current.Code, IsDay: a.Current.IsDay == 1, Hi: a.Daily.Max[0], Lo: a.Daily.Min[0], RainHour: -1}
	if len(a.Daily.UV) > 0 {
		f.UVMax = a.Daily.UV[0]
	}
	for i, ts := range a.Hourly.Time {
		t, err := time.Parse("2006-01-02T15:04", ts)
		if err != nil || i >= len(a.Hourly.Rain) || t.Hour() < now.Hour() || t.Hour() > 22 {
			continue
		}
		if a.Hourly.Rain[i] > f.RainMax {
			f.RainMax = a.Hourly.Rain[i]
		}
		if a.Hourly.Rain[i] >= 40 && f.RainHour < 0 {
			f.RainHour = t.Hour()
		}
	}
	c.mu.Lock()
	if c.cache == nil {
		c.cache = map[string]cached{}
	}
	c.cache[key] = cached{at: now, f: f}
	c.mu.Unlock()
	return f, nil
}

// Sky names a WMO weather code.
func Sky(code int) string {
	switch {
	case code == 0:
		return "Clear"
	case code <= 2:
		return "Partly cloudy"
	case code == 3:
		return "Cloudy"
	case code == 45 || code == 48:
		return "Fog"
	case code >= 51 && code <= 67, code >= 80 && code <= 82:
		return "Rain"
	case code >= 71 && code <= 77, code == 85 || code == 86:
		return "Snow"
	case code >= 95:
		return "Thunderstorms"
	}
	return "Mixed"
}

// Icon picks the card's icon: sun, moon, cloud or rain.
func Icon(f Forecast) string {
	switch s := Sky(f.Code); {
	case s == "Rain" || s == "Thunderstorms" || f.RainHour >= 0:
		return "rain"
	case s == "Clear" || s == "Partly cloudy":
		if f.IsDay {
			return "sun"
		}
		return "moon"
	}
	return "cloud"
}

func clock(h int) string {
	switch {
	case h == 0:
		return "midnight"
	case h < 12:
		return fmt.Sprintf("%d AM", h)
	case h == 12:
		return "noon"
	}
	return fmt.Sprintf("%d PM", h-12)
}

// Tip is one line: the first rule that matches wins.
// Rain 40%+ in your waking hours → umbrella; cool night → jacket; hot → water; strong sun → sunscreen.
func Tip(f Forecast, hour int) string {
	night := hour >= 19 || hour < 5
	switch {
	case f.RainHour >= 0 && night:
		return "Rain likely tonight: an umbrella if you head out."
	case f.RainHour >= 0:
		return "Rain likely around " + clock(f.RainHour) + ": carry an umbrella."
	case f.Lo <= 16 && night:
		return fmt.Sprintf("%.0f° by late night: a jacket if you step out.", f.Lo)
	case f.Lo <= 16 && hour < 22:
		return fmt.Sprintf("Cool tonight (%.0f°): take a light jacket if you will be out late.", f.Lo)
	case f.Hi >= 33 && hour < 16:
		return fmt.Sprintf("Hot afternoon (%.0f°): carry water.", f.Hi)
	case f.UVMax >= 8 && hour < 14:
		return "Strong sun at midday: sunscreen if you go out."
	}
	return "Nothing extra to carry today."
}

// ReverseCity names the town or city at (lat, lon), using OpenStreetMap's Nominatim
// (free; same ~1 km rounded coordinates as the forecast). Empty when it can't tell.
func (c *Client) ReverseCity(ctx context.Context, lat, lon float64) (string, error) {
	base := c.GeoURL
	if base == "" {
		base = "https://nominatim.openstreetmap.org"
	}
	q := url.Values{"format": {"jsonv2"}, "lat": {fmt.Sprintf("%.2f", Round2(lat))}, "lon": {fmt.Sprintf("%.2f", Round2(lon))},
		"zoom": {"10"}, "accept-language": {"en"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/reverse?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "north-star-dashboard/1.0 (personal, local)") // Nominatim asks clients to identify themselves
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 8 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("place lookup answered %s", res.Status)
	}
	var r struct {
		Address map[string]string `json:"address"`
	}
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return "", err
	}
	for _, k := range []string{"city", "town", "village", "municipality", "suburb", "county", "state_district", "state"} {
		if v := r.Address[k]; v != "" {
			return v, nil
		}
	}
	return "", nil
}
