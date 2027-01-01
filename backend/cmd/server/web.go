package main

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type config struct {
	addr, origin, web string
	proxies           []string
}

func settings() (config, error) {
	cfg := config{origin: os.Getenv("APP_ORIGIN"), web: os.Getenv("WEB_DIR")}
	port := os.Getenv("PORT")
	host := "127.0.0.1"
	render := os.Getenv("RENDER") == "true"
	if port != "" || render {
		host = "0.0.0.0"
		if port == "" {
			port = "10000"
		}
	} else {
		port = os.Getenv("POLL_API_PORT")
		if port == "" {
			port = "9090"
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return cfg, errors.New("invalid listening port")
	}
	cfg.addr = net.JoinHostPort(host, strconv.Itoa(n))
	if render && cfg.origin == "" {
		cfg.origin = os.Getenv("RENDER_EXTERNAL_URL")
	}
	if cfg.origin == "" && host == "127.0.0.1" {
		cfg.origin = "http://127.0.0.1:5173"
	}
	u, err := url.Parse(cfg.origin)
	if err != nil || u.Hostname() == "" || u.User != nil || cfg.origin != u.Scheme+"://"+u.Host ||
		(u.Scheme != "https" && !(u.Scheme == "http" && !render && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"))) {
		return cfg, errors.New("set APP_ORIGIN to the exact HTTPS origin without a trailing slash (HTTP only on local loopback)")
	}
	if render || u.Scheme == "https" {
		if cfg.web == "" || !strings.HasPrefix(os.Getenv("MONGODB_URI"), "mongodb+srv://") || !strings.HasPrefix(os.Getenv("REDIS_URL"), "rediss://") {
			return cfg, errors.New("set WEB_DIR, Atlas MONGODB_URI and TLS REDIS_URL")
		}
	}
	if raw := os.Getenv("TRUSTED_PROXY_CIDRS"); raw != "" {
		for _, v := range strings.Split(raw, ",") {
			v = strings.TrimSpace(v)
			_, network, err := net.ParseCIDR(v)
			if err != nil {
				return cfg, errors.New("invalid trusted proxy CIDR")
			}
			if ones, _ := network.Mask.Size(); ones == 0 {
				return cfg, errors.New("cannot trust all proxies")
			}
			cfg.proxies = append(cfg.proxies, v)
		}
	}
	return cfg, nil
}

// Only the browser routes serve index.html. Missing assets and API paths stay 404s.
func mountWeb(r *gin.Engine, dir string) error {
	if dir == "" {
		return nil
	}
	index := filepath.Join(dir, "index.html")
	if info, err := os.Stat(index); err != nil || !info.Mode().IsRegular() {
		return errors.New("WEB_DIR must contain a compiled index.html")
	}
	shell := func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.File(index)
	}
	for _, route := range []string{"/", "/login", "/signup", "/create", "/my-polls", "/status", "/p/:id", "/p/:id/share"} {
		r.GET(route, shell)
		r.HEAD(route, shell)
	}
	asset := func(c *gin.Context) {
		name := c.Param("name")
		if !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, ".") {
			c.Status(404)
			return
		}
		path := filepath.Join(dir, "assets", name)
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Header("X-Content-Type-Options", "nosniff")
		c.File(path)
	}
	r.GET("/assets/:name", asset)
	r.HEAD("/assets/:name", asset)
	return nil
}
