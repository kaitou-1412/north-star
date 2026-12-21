package weather

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const reply = `{"current":{"temperature_2m":24.3,"weather_code":1,"is_day":1},
"hourly":{"time":["2026-12-21T09:00","2026-12-21T15:00","2026-12-21T16:00","2026-12-21T23:00"],"precipitation_probability":[0,10,55,90]},
"daily":{"temperature_2m_max":[27.1],"temperature_2m_min":[15.2],"uv_index_max":[7.5]}}`

func TestGetRoundsCachesAndReadsTheForecast(t *testing.T) {
	var calls atomic.Int32
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotQuery = r.URL.RawQuery
		w.Write([]byte(reply))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL}
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	f, err := c.Get(context.Background(), 12.971598, 77.594566, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotQuery, "latitude=12.97") || !strings.Contains(gotQuery, "longitude=77.59") || strings.Contains(gotQuery, "12.9715") {
		t.Errorf("must send only 2 decimals: %s", gotQuery)
	}
	if f.Temp != 24.3 || f.Hi != 27.1 || f.Lo != 15.2 || f.RainHour != 16 || f.RainMax != 55 {
		t.Errorf("forecast: %+v (rain after 22:00 must not count)", f)
	}
	c.Get(context.Background(), 12.97, 77.59, now.Add(10*time.Minute))
	if calls.Load() != 1 {
		t.Errorf("cached call hit the service: %d calls", calls.Load())
	}
	c.Get(context.Background(), 12.97, 77.59, now.Add(16*time.Minute))
	if calls.Load() != 2 {
		t.Errorf("stale cache not refreshed: %d calls", calls.Load())
	}
}

func TestTipRules(t *testing.T) {
	base := Forecast{Hi: 27, Lo: 18, RainHour: -1}
	cases := []struct {
		f    Forecast
		hour int
		want string
	}{
		{Forecast{Hi: 27, Lo: 18, RainHour: 16}, 10, "Rain likely around 4 PM: carry an umbrella."},
		{Forecast{Hi: 27, Lo: 18, RainHour: 20}, 20, "Rain likely tonight: an umbrella if you head out."},
		{Forecast{Hi: 25, Lo: 13, RainHour: -1}, 10, "Cool tonight (13°): take a light jacket if you will be out late."},
		{Forecast{Hi: 25, Lo: 13, RainHour: -1}, 21, "13° by late night: a jacket if you step out."},
		{Forecast{Hi: 35, Lo: 22, RainHour: -1}, 11, "Hot afternoon (35°): carry water."},
		{Forecast{Hi: 30, Lo: 22, UVMax: 9, RainHour: -1}, 9, "Strong sun at midday: sunscreen if you go out."},
		{base, 10, "Nothing extra to carry today."},
	}
	for _, c := range cases {
		if got := Tip(c.f, c.hour); got != c.want {
			t.Errorf("Tip(%+v, %d) = %q, want %q", c.f, c.hour, got, c.want)
		}
	}
	if Icon(Forecast{Code: 0, IsDay: false, RainHour: -1}) != "moon" || Icon(Forecast{Code: 63, RainHour: -1}) != "rain" {
		t.Error("icons")
	}
}

func TestReverseCity(t *testing.T) {
	var ua, q string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua, q = r.Header.Get("User-Agent"), r.URL.RawQuery
		w.Write([]byte(`{"address":{"suburb":"Koramangala","city":"Bengaluru","state":"Karnataka"}}`))
	}))
	defer srv.Close()
	c := &Client{GeoURL: srv.URL}
	city, err := c.ReverseCity(context.Background(), 12.934567, 77.623456)
	if err != nil || city != "Bengaluru" {
		t.Fatalf("city %q %v", city, err)
	}
	if !strings.Contains(q, "lat=12.93") || strings.Contains(q, "12.9345") || ua == "" || strings.Contains(ua, "@") {
		t.Errorf("query %q ua %q: 2 decimals only, a generic client name, no contact details", q, ua)
	}
}
