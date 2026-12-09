package ghactions

import (
	"errors"
	"testing"
)

func TestRangeForEvent(t *testing.T) {
	mergeBase := func(a, b string) (string, error) {
		if a == "nobase" {
			return "", errors.New("no merge base")
		}
		return "mb", nil
	}
	exists := func(c string) bool { return c != "gone" }

	set := []struct {
		name    string
		event   string
		payload string
		want    string
		skip    bool
		wantErr bool
	}{
		{name: "pull_request", event: "pull_request",
			payload: `{"pull_request":{"base":{"sha":"base"},"head":{"sha":"head"}}}`, want: "mb..head"},
		{name: "pull_request_target", event: "pull_request_target",
			payload: `{"pull_request":{"base":{"sha":"base"},"head":{"sha":"head"}}}`, want: "mb..head"},
		{name: "pull_request without merge-base", event: "pull_request",
			payload: `{"pull_request":{"base":{"sha":"nobase"},"head":{"sha":"head"}}}`, want: "nobase..head"},
		{name: "pull_request missing shas", event: "pull_request",
			payload: `{}`, wantErr: true},
		{name: "merge_group", event: "merge_group",
			payload: `{"merge_group":{"base_sha":"base","head_sha":"head"}}`, want: "base..head"},
		{name: "merge_group missing shas", event: "merge_group",
			payload: `{"merge_group":{}}`, wantErr: true},
		{name: "push", event: "push",
			payload: `{"before":"before","after":"after"}`, want: "before..after"},
		{name: "push new ref", event: "push",
			payload: `{"before":"` + zeroSHA + `","after":"after"}`, skip: true},
		{name: "push deleted ref", event: "push",
			payload: `{"before":"before","after":"` + zeroSHA + `"}`, skip: true},
		{name: "push force-pushed", event: "push",
			payload: `{"before":"gone","after":"after"}`, skip: true},
		{name: "push without payload", event: "push", want: "sha..HEAD"},
		{name: "bad payload", event: "push", payload: `{`, wantErr: true},
		{name: "other event", event: "workflow_dispatch", payload: `{}`, want: "sha..HEAD"},
	}

	for _, tc := range set {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rangeForEvent(tc.event, []byte(tc.payload), "sha", mergeBase, exists)
			var skipErr SkipError
			switch {
			case tc.skip:
				if !errors.As(err, &skipErr) {
					t.Fatalf("expected SkipError, got range %q, err %v", got, err)
				}
			case tc.wantErr:
				if err == nil || errors.As(err, &skipErr) {
					t.Fatalf("expected a non-skip error, got range %q, err %v", got, err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if got != tc.want {
					t.Errorf("expected %q, got %q", tc.want, got)
				}
			}
		})
	}
}
