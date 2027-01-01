// Package polls manages unlisted polls. Only the creator can end a poll.
package polls

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type input struct {
	Question    string   `json:"question"`
	Description string   `json:"description"`
	Options     []string `json:"options"`
}

func (in *input) validate() error {
	in.Question = strings.TrimSpace(in.Question)
	in.Description = strings.TrimSpace(in.Description)
	if in.Question == "" || utf8.RuneCountInString(in.Question) > 200 {
		return errors.New("Enter a question of 1–200 characters.")
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		return errors.New("Use at most 500 characters for the description.")
	}
	if len(in.Options) < 2 || len(in.Options) > 10 {
		return errors.New("Provide 2–10 options.")
	}
	seen := map[string]bool{}
	for i, v := range in.Options {
		label := strings.TrimSpace(v)
		key := strings.ToLower(label)
		if label == "" || utf8.RuneCountInString(label) > 100 {
			return errors.New("Each option must have 1–100 characters.")
		}
		if seen[key] {
			return errors.New("Use a different label for each option.")
		}
		seen[key] = true
		in.Options[i] = label
	}
	return nil
}

type option struct {
	ID    string `bson:"id" json:"id"`
	Label string `bson:"label" json:"label"`
	Count int    `bson:"count" json:"count"`
}
type poll struct {
	EndsAt       *time.Time    `bson:"endsAt,omitempty" json:"endsAt,omitempty"`
	Rules        rules         `json:"rules" bson:"rules"`
	Participants int           `json:"-" bson:"participants"`
	ID           string        `bson:"_id" json:"id"`
	Owner        bson.ObjectID `bson:"ownerId" json:"-"`
	Question     string        `bson:"question" json:"question"`
	Description  string        `bson:"description" json:"description"`
	Options      []option      `bson:"options" json:"options"`
	Voters       []ballot      `bson:"voters" json:"-"`
	State        string        `bson:"status" json:"state"`
	Version      int64         `bson:"version" json:"version"`
	Created      time.Time     `bson:"createdAt" json:"createdAt"`
	Closed       *time.Time    `bson:"closedAt" json:"closedAt"`
	Total        int           `bson:"-" json:"total"`
}

var validID = regexp.MustCompile("^[A-Za-z0-9_-]{22}$")

func newPoll(in input, owner bson.ObjectID) poll {
	var id [16]byte
	rand.Read(id[:])
	p := poll{ID: base64.RawURLEncoding.EncodeToString(id[:]), Owner: owner, Question: in.Question, Description: in.Description,
		State: "open", Created: time.Now().UTC().Truncate(time.Millisecond), Voters: []ballot{}}
	for i, label := range in.Options {
		p.Options = append(p.Options, option{ID: string(rune('A' + i)), Label: label})
	}
	return p
}

func (p *poll) total() {
	// Render a due poll consistently while the worker persists the transition.
	if p.State == "open" && p.EndsAt != nil && !time.Now().Before(*p.EndsAt) {
		p.State = "closed"
		p.Closed = p.EndsAt
		p.Version++
	}
	p.Total = 0
	for _, o := range p.Options {
		p.Total += o.Count
	}
	if p.counted() {
		p.Total = p.Participants
	}
	if p.Total >= 1000 && p.State == "open" {
		p.State = "full"
	}
}
