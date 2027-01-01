package polls

import (
	"go.mongodb.org/mongo-driver/v2/bson"
	"strings"
	"testing"
)

func TestValidation(t *testing.T) {
	good := input{"  Time? ", strings.Repeat("é", 500), []string{" Morning ", "Night"}}
	if good.validate() != nil || good.Question != "Time?" || good.Options[0] != "Morning" {
		t.Fatal("trim or Unicode limits")
	}
	for _, bad := range []input{
		{"  ", "", []string{"a", "b"}}, {"Question", "", []string{"cat", " Cat "}}, {"Q", "", []string{"x", "  "}}, {"Q", "", []string{"a"}}, {"Q", "", make([]string, 11)}, {"Q", "", []string{strings.Repeat("x", 101), "y"}}, {strings.Repeat("é", 201), "", []string{"x", "y"}}, {"Q", strings.Repeat("x", 501), []string{"a", "b"}},
	} {
		if bad.validate() == nil {
			t.Fatal("accepted invalid input")
		}
	}
	p := newPoll(good, bson.NewObjectID())
	if !validID.MatchString(p.ID) || p.State != "open" || len(p.Options) != 2 || p.Options[0].ID == p.Options[1].ID {
		t.Fatal("invalid poll")
	}
}
