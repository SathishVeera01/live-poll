// Package auth handles creator accounts. Anonymous voting will use a different cookie.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/guvi-live-poll/backend/internal/polls"
	"example.com/guvi-live-poll/backend/internal/storage"
	"github.com/alexedwards/argon2id"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const cookieName = "poll_session"
const lifetime = 7 * 24 * time.Hour

var params = &argon2id.Params{Memory: 19 * 1024, Iterations: 2, Parallelism: 1, SaltLength: 16, KeyLength: 32}

type API struct {
	idle   time.Duration
	stores *storage.Stores
	origin string
	ready  func() bool
	limit  limiter
	slots  chan struct{}
	dummy  string
}
type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type account struct {
	ID      bson.ObjectID `bson:"_id" json:"id"`
	Email   string        `bson:"emailNormalized" json:"email"`
	Hash    string        `bson:"passwordHash" json:"-"`
	Created time.Time     `bson:"createdAt" json:"-"`
}

func fail(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": msg})
}
func unavailable(c *gin.Context) {
	fail(c, 503, "UNAVAILABLE", "Account service unavailable. Please retry shortly.")
}
func allowedOrigin(r *http.Request, want string) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		return origin == want
	}
	u, err := url.Parse(r.Referer())
	return err == nil && u.User == nil && u.Scheme+"://"+u.Host == want
}

func (a *API) guard(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if c.Request.Method == "POST" {
		if !allowedOrigin(c.Request, a.origin) || c.GetHeader("X-Poll-Request") != "1" {
			fail(c, 403, "ORIGIN", "Open the app from its configured address.")
			return
		}
		typ, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || typ != "application/json" {
			fail(c, 415, "JSON", "Send JSON.")
			return
		}
		limit := int64(4096)
		if c.FullPath() == "/api/polls" {
			limit = 24576
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	}
	if !a.ready() {
		unavailable(c)
		return
	}
	// SSE handlers bound individual database reads and socket writes.
	if c.FullPath() == "/api/polls/:id/events" || c.FullPath() == "/api/me/dashboard" {
		c.Next()
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 6*time.Second)
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	c.Next()
}

func Register(lifetime context.Context, r *gin.Engine, s *storage.Stores, origin string, ready func() bool) error {
	idle, err := idleTimeout()
	if err != nil {
		return err
	}
	dummy, err := argon2id.CreateHash("unused timing placeholder", params)
	if err != nil {
		return err
	}
	a := &API{idle: idle, stores: s, origin: origin, ready: ready, slots: make(chan struct{}, 4), dummy: dummy}
	g := r.Group("/api", a.guard)
	g.POST("/auth/signup", a.authenticate(true))
	g.POST("/auth/login", a.authenticate(false))
	g.POST("/auth/logout", a.logout)
	g.GET("/auth/me", a.viewer(false, false))
	g.GET("/creator", a.viewer(true, false))
	if err := polls.Register(lifetime, g, s.Redis, s.DB, origin, func(c *gin.Context, touch bool) (bson.ObjectID, error) {
		u, end, err := a.current(c, touch)
		if err != nil || u == nil {
			return bson.NilObjectID, err
		}
		if c.FullPath() == "/api/me/dashboard" && c.Query("session") == "1" {
			// The dashboard only needs the signed-in ID and the two timer values.
			c.Set("dashboardSession", gin.H{
				"user": gin.H{"id": u.ID}, "idleMinutes": c.GetInt64("sessionIdleMinutes"),
				"remainingMs": max(0, time.Until(end).Milliseconds()),
			})
		}
		return u.ID, nil
	}); err != nil {
		return err
	}
	g.POST("/auth/activity", a.viewer(true, true))
	return nil
}

func validate(in *credentials) bool {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	addr, err := mail.ParseAddress(in.Email)
	n := utf8.RuneCountInString(in.Password)
	return err == nil && addr.Address == in.Email && len(in.Email) <= 254 && n >= 8 && n <= 128
}

func (a *API) authenticate(signup bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		if retry := a.retryAfter(ctx, c.ClientIP()); retry > 0 {
			c.Header("Retry-After", strconv.Itoa(retry))
			fail(c, 429, "RATE_LIMIT", "Too many attempts. Try again in "+strconv.Itoa(retry)+" seconds.")
			return
		}
		var in credentials
		d := json.NewDecoder(c.Request.Body)
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF || !validate(&in) {
			fail(c, 422, "INVALID_INPUT", "Use a valid email and a password of 8–128 characters.")
			return
		}
		select {
		case a.slots <- struct{}{}:
			defer func() { <-a.slots }()
		default:
			unavailable(c)
			return
		}
		users := a.stores.DB.Collection("users")
		var user account
		status := 200
		if signup {
			hash, err := argon2id.CreateHash(in.Password, params)
			if err != nil {
				unavailable(c)
				return
			}
			user = account{bson.NewObjectID(), in.Email, hash, time.Now().UTC()}
			_, err = users.InsertOne(ctx, user)
			if mongo.IsDuplicateKeyError(err) {
				fail(c, 409, "EMAIL_TAKEN", "This email is already registered. Try signing in.")
				return
			}
			if err != nil {
				unavailable(c)
				return
			}
			status = 201
		} else {
			err := users.FindOne(ctx, bson.M{"emailNormalized": in.Email}).Decode(&user)
			missing := errors.Is(err, mongo.ErrNoDocuments)
			if err != nil && !missing {
				unavailable(c)
				return
			}
			hash := user.Hash
			if missing {
				hash = a.dummy
			}
			ok, err := argon2id.ComparePasswordAndHash(in.Password, hash)
			if err != nil {
				unavailable(c)
				return
			}
			if missing || !ok {
				fail(c, 401, "BAD_LOGIN", "Incorrect email or password.")
				return
			}
		}
		if err := a.issue(c, user.ID); err != nil {
			if signup {
				fail(c, 503, "SIGNIN_REQUIRED", "Account created. Please sign in again.")
				return
			}
			unavailable(c)
			return
		}
		c.JSON(status, gin.H{"user": user})
	}
}

func digest(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func (a *API) setCookie(c *gin.Context, token string, age int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: age, HttpOnly: true, Secure: strings.HasPrefix(a.origin, "https://"), SameSite: http.SameSiteLaxMode})
}
func (a *API) revoke(c *gin.Context) error {
	tok, err := c.Cookie(cookieName)
	if err != nil {
		return nil
	}
	_, err = a.stores.DB.Collection("sessions").DeleteOne(c.Request.Context(), bson.M{"_id": digest(tok)})
	return err
}
func (a *API) issue(c *gin.Context, id bson.ObjectID) error {
	if err := a.revoke(c); err != nil {
		return err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	tok := base64.RawURLEncoding.EncodeToString(buf)
	now := time.Now().UTC()
	_, err := a.stores.DB.Collection("sessions").InsertOne(c.Request.Context(), bson.M{
		"_id": digest(tok), "userId": id, "createdAt": now, "expiresAt": now.Add(lifetime), "lastActivityAt": now, "idleMinutes": int64(a.idle / time.Minute),
	})
	if err == nil {
		a.setCookie(c, tok, int(lifetime.Seconds()))
	}
	return err
}
func (a *API) logout(c *gin.Context) {
	if a.revoke(c) != nil {
		unavailable(c)
		return
	}
	a.setCookie(c, "", -1)
	c.Status(204)
}
