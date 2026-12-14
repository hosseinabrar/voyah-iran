package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Allow only public map providers, including every individual redirect.
// Neither credentials nor response bodies are forwarded to the browser.
func mapURL(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || len(u.String()) > 4096 || strings.Contains(u.Path, "..") {
		return false
	}
	switch u.Host {
	case "maps.app.goo.gl", "nshn.ir", "neshan.org", "www.neshan.org", "balad.ir", "www.balad.ir", "maps.apple.com", "maps.google.com", "waze.com", "www.waze.com", "ul.waze.com", "2gis.ir", "yandex.com", "yandex.ru", "yandex.eu", "map.ir", "www.openstreetmap.org", "osm.org":
		return true
	case "www.google.com", "google.com", "goo.gl":
		return strings.HasPrefix(u.Path, "/maps")
	}
	return false
}

var mapClient = &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 5 || !mapURL(r.URL) {
		return errors.New("unsupported redirect")
	}
	return nil
}}
var mapPairs = []*regexp.Regexp{
	regexp.MustCompile(`data-ssr-loc="(-?[0-9.]+),(-?[0-9.]+)"`),
	regexp.MustCompile(`"longitude"\s*:\s*"?(-?[0-9.]+)"?\s*,\s*"latitude"\s*:\s*"?(-?[0-9.]+)`),
	regexp.MustCompile(`"latitude"\s*:\s*"?(-?[0-9.]+)"?\s*,\s*"longitude"\s*:\s*"?(-?[0-9.]+)`),
	regexp.MustCompile(`!3d(-?[0-9.]+)!4d(-?[0-9.]+)`),
}

func mapPoint(raw string) string {
	for i, re := range mapPairs {
		if m := re.FindStringSubmatch(raw); m != nil {
			if i < 2 {
				return m[2] + "," + m[1]
			}
			return m[1] + "," + m[2]
		}
	}
	return ""
}
func resolveMap(ctx context.Context, link string) (map[string]string, error) {
	u, e := url.Parse(link)
	if e != nil || !mapURL(u) {
		return nil, errors.New("invalid link")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if e != nil {
		return nil, e
	}
	res, e := mapClient.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	final := res.Request.URL
	result := map[string]string{"url": final.String()}
	if res.StatusCode == 200 && strings.Contains(res.Header.Get("Content-Type"), "text/html") {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 1024*1024))
		result["point"] = mapPoint(string(raw))
	}
	return result, nil
}
func searchURL(term string, lat, lon float64) (string, error) {
	body, err := json.Marshal(map[string]any{"term": term, "center": map[string]float64{"latitude": lat, "longitude": lon}})
	if err != nil {
		return "", err
	}
	return "https://api.neshan.org/v3/search?" + url.Values{"q": {string(body)}}.Encode(), nil
}

func searchMap(ctx context.Context, term string, lat, lon float64) ([]map[string]any, error) {
	key := os.Getenv("NESHAN_SEARCH_KEY")
	if key == "" {
		return nil, errors.New("missing key")
	}
	endpoint, e := searchURL(term, lat, lon)
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Api-Key", key)
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	var data struct {
		Items []struct {
			Title, Address string
			Location       struct{ X, Y *float64 }
		}
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 512*1024)).Decode(&data) != nil {
		return nil, errors.New("search unavailable")
	}
	out := []map[string]any{}
	for _, v := range data.Items {
		if v.Location.X == nil || v.Location.Y == nil {
			continue
		}
		out = append(out, map[string]any{"title": v.Title, "address": v.Address, "lat": *v.Location.Y, "lon": *v.Location.X})
		if len(out) == 10 {
			break
		}
	}
	return out, nil
}

var mapSlots = make(chan struct{}, 8)

func mapHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	var v struct {
		Link, Term string
		Lat, Lon   float64
	}
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&v) != nil {
		w.WriteHeader(400)
		return
	}
	select {
	case mapSlots <- struct{}{}:
		defer func() { <-mapSlots }()
	default:
		w.WriteHeader(429)
		return
	}
	var out any
	var err error
	if v.Link != "" {
		out, err = resolveMap(r.Context(), v.Link)
	} else if len([]rune(strings.TrimSpace(v.Term))) >= 2 && len(v.Term) <= 400 && v.Lat >= -90 && v.Lat <= 90 && v.Lon >= -180 && v.Lon <= 180 {
		out, err = searchMap(r.Context(), v.Term, v.Lat, v.Lon)
	} else {
		w.WriteHeader(400)
		return
	}
	if err != nil {
		w.WriteHeader(502)
		return
	}
	json.NewEncoder(w).Encode(out)
}
