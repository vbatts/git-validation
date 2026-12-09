// Package ghactions determines the range of commits to validate when running
// inside GitHub Actions, based on the event that triggered the workflow.
package ghactions

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/sirupsen/logrus"
	"github.com/vbatts/git-validation/git"
)

const zeroSHA = "0000000000000000000000000000000000000000"

// SkipError means there are no commits to validate for this event.
type SkipError struct {
	Reason string
}

func (e SkipError) Error() string {
	return e.Reason
}

// IsActions reports whether we are running inside GitHub Actions.
func IsActions() bool {
	return strings.ToLower(os.Getenv("GITHUB_ACTIONS")) == "true"
}

// CommitRange returns the commit range to validate for the current GitHub
// Actions event, using GITHUB_EVENT_NAME and the payload at GITHUB_EVENT_PATH.
// It returns a SkipError when the event has nothing to validate.
func CommitRange() (string, error) {
	name := os.Getenv("GITHUB_EVENT_NAME")
	var payload []byte
	if p := os.Getenv("GITHUB_EVENT_PATH"); p != "" {
		buf, err := os.ReadFile(p)
		if err != nil {
			return "", fmt.Errorf("reading GitHub event payload %q: %w", p, err)
		}
		payload = buf
	}
	return rangeForEvent(name, payload, os.Getenv("GITHUB_SHA"), git.MergeBase, git.CommitExists)
}

type eventPayload struct {
	Before      string `json:"before"`
	After       string `json:"after"`
	PullRequest *struct {
		Base struct {
			SHA string `json:"sha"`
		} `json:"base"`
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
	} `json:"pull_request"`
	MergeGroup *struct {
		BaseSHA string `json:"base_sha"`
		HeadSHA string `json:"head_sha"`
	} `json:"merge_group"`
}

func rangeForEvent(name string, payload []byte, sha string, mergeBase func(a, b string) (string, error), exists func(string) bool) (string, error) {
	fallback := fmt.Sprintf("%s..HEAD", sha)

	var ev eventPayload
	switch name {
	case "pull_request", "pull_request_target", "merge_group", "push":
		if len(payload) == 0 {
			logrus.Warnf("no GitHub event payload for %q event; falling back to %q", name, fallback)
			return fallback, nil
		}
		if err := json.Unmarshal(payload, &ev); err != nil {
			return "", fmt.Errorf("parsing GitHub event payload: %w", err)
		}
	default:
		return fallback, nil
	}

	switch name {
	case "pull_request", "pull_request_target":
		if ev.PullRequest == nil || ev.PullRequest.Base.SHA == "" || ev.PullRequest.Head.SHA == "" {
			return "", fmt.Errorf("%s event payload is missing pull_request base/head sha", name)
		}
		base, head := ev.PullRequest.Base.SHA, ev.PullRequest.Head.SHA
		mb, err := mergeBase(base, head)
		if err != nil {
			// most likely a shallow clone; base..head is the next best thing
			logrus.Warnf("could not find merge-base of %s and %s (is the clone shallow? try fetch-depth: 0): %s", base, head, err)
			return fmt.Sprintf("%s..%s", base, head), nil
		}
		return fmt.Sprintf("%s..%s", mb, head), nil
	case "merge_group":
		if ev.MergeGroup == nil || ev.MergeGroup.BaseSHA == "" || ev.MergeGroup.HeadSHA == "" {
			return "", fmt.Errorf("merge_group event payload is missing base_sha/head_sha")
		}
		return fmt.Sprintf("%s..%s", ev.MergeGroup.BaseSHA, ev.MergeGroup.HeadSHA), nil
	default: // push
		if ev.After == "" || ev.After == zeroSHA {
			return "", SkipError{Reason: "push event deleted the ref; nothing to validate"}
		}
		if ev.Before == "" || ev.Before == zeroSHA {
			return "", SkipError{Reason: "push event created a new ref; nothing to validate (validate the pull request instead)"}
		}
		if !exists(ev.Before) {
			return "", SkipError{Reason: fmt.Sprintf("push event's previous commit %s is not available (force-push or shallow clone); nothing to validate", ev.Before)}
		}
		return fmt.Sprintf("%s..%s", ev.Before, ev.After), nil
	}
}
