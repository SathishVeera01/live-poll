package polls

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"github.com/gin-gonic/gin"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type keys struct{ sign, derive []byte }

var raw = base64.RawURLEncoding

// Keep development identities across restarts and ZIP upgrades, outside the repo.
func loadKeys(origin string) (keys, error) {
	s, d := os.Getenv("VOTER_SIGNING_KEY"), os.Getenv("VOTER_DERIVATION_KEY")
	if s != "" || d != "" || origin != "http://127.0.0.1:5173" {
		if len(s) < 32 || len(d) < 32 || s == d {
			return keys{}, errors.New("set distinct VOTER_SIGNING_KEY and VOTER_DERIVATION_KEY of at least 32 bytes each")
		}
		return keys{[]byte(s), []byte(d)}, nil
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return keys{}, err
	}
	dir := filepath.Join(root, "guvi-live-poll")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return keys{}, err
	}
	path := filepath.Join(dir, "voter.keys")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		buf := make([]byte, 64)
		rand.Read(buf)
		_, err = f.Write(buf)
		closeErr := f.Close()
		if err != nil {
			return keys{}, err
		}
		if closeErr != nil {
			return keys{}, closeErr
		}
	} else if !errors.Is(err, os.ErrExist) {
		return keys{}, err
	}
	buf, err := os.ReadFile(path)
	if err != nil {
		return keys{}, err
	}
	if len(buf) != 64 {
		return keys{}, errors.New("invalid local voter.keys file")
	}
	return keys{buf[:32], buf[32:]}, nil
}
func mac(key []byte, data string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return raw.EncodeToString(h.Sum(nil))
}

const lifetime = 90 * 24 * 60 * 60
const cookieName = "poll_voter"

func (k keys) issue(c *gin.Context, secure bool) {
	buf := make([]byte, 32)
	rand.Read(buf)
	expiry := time.Now().Unix() + lifetime
	body := raw.EncodeToString(buf) + "." + strconv.FormatInt(expiry, 10)
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Value: body + "." + mac(k.sign, body), Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure, MaxAge: lifetime, Expires: time.Unix(expiry, 0)})
}
func (k keys) voter(c *gin.Context) string {
	cookie, err := c.Request.Cookie(cookieName)
	if err != nil {
		return ""
	}
	body, sig, ok := strings.Cut(cookie.Value, ".") // split off random token
	if !ok || len(body) != 43 {
		return ""
	}
	deadline, signature, ok := strings.Cut(sig, ".")
	expiry, err := strconv.ParseInt(deadline, 10, 64)
	if !ok || err != nil || time.Now().Unix() >= expiry || !hmac.Equal([]byte(signature), []byte(mac(k.sign, body+"."+deadline))) {
		return ""
	}
	return mac(k.derive, c.Param("id")+"."+body)
}
