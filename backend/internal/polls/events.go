package polls

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (a api) events(c *gin.Context) {
	id := c.Param("id")
	if !validID.MatchString(id) {
		missing(c)
		return
	}
	// Register before the first public snapshot. The stream never reads auth
	// cookies or touches the creator's last activity.
	frames, leave := a.live.join(id)
	defer leave()
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store, no-transform")
	c.Header("X-Accel-Buffering", "no")
	ctl := http.NewResponseController(c.Writer)

	send := func(event string, f frame) bool {
		if f.Status == "Live" {
			a.live.mu.Lock()
			if !a.live.healthy {
				f.Status = "Delayed"
			}
			a.live.mu.Unlock()
		}
		data, _ := json.Marshal(f)
		defer ctl.SetWriteDeadline(time.Time{})
		ctl.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, data); err != nil {
			return false
		}
		return ctl.Flush() == nil
	}
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	status := "Connecting"
	for {
		select {
		case <-a.live.ctx.Done():
			return
		case <-c.Request.Context().Done():
			return
		case f := <-frames:
			if f.Status == "Missing" {
				missing(c)
				return
			}
			status = f.Status
			if !send("snapshot", f) || status == "Closed" {
				return
			}
		case <-tick.C:
			if !send("heartbeat", frame{Status: status}) {
				return
			}
		}
	}
}
