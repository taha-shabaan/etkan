package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

type SequenceContent struct {
	Items []string `json:"items"`
}

type MatchPair struct {
	ID    string `json:"id"`
	Left  string `json:"left"`
	Right string `json:"right"`
}

type MatchContent struct {
	Pairs []MatchPair `json:"pairs"`
}

type QuizQuestion struct {
	Prompt      string   `json:"prompt"`
	Options     []string `json:"options"`
	AnswerIndex int      `json:"answer_index"`
}

type QuizContent struct {
	Questions []QuizQuestion `json:"questions"`
}

// ValidateTemplateContent validates a subject-agnostic Mini-Game Template payload
// (sequence, match, or quiz) so Quran, Arabic, or any future Subject share the exact same contracts.
func ValidateTemplateContent(template string, raw json.RawMessage) (string, json.RawMessage, error) {
	tpl := strings.ToLower(strings.TrimSpace(template))
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil, fmt.Errorf("%w: empty payload", ErrInvalidContentPayload)
	}

	switch tpl {
	case TemplateSequence:
		var c SequenceContent
		if err := json.Unmarshal(raw, &c); err != nil {
			return "", nil, fmt.Errorf("%w: %v", ErrInvalidContentPayload, err)
		}
		if len(c.Items) < 2 {
			return "", nil, fmt.Errorf("%w: sequence requires at least 2 items", ErrInvalidContentPayload)
		}
		seen := make(map[string]struct{}, len(c.Items))
		for i := range c.Items {
			c.Items[i] = strings.TrimSpace(c.Items[i])
			if c.Items[i] == "" {
				return "", nil, fmt.Errorf("%w: sequence item cannot be empty", ErrInvalidContentPayload)
			}
			if _, dup := seen[c.Items[i]]; dup {
				return "", nil, fmt.Errorf("%w: sequence items must be unique", ErrInvalidContentPayload)
			}
			seen[c.Items[i]] = struct{}{}
		}
		normalized, err := json.Marshal(c)
		return tpl, normalized, err

	case TemplateMatch:
		var c MatchContent
		if err := json.Unmarshal(raw, &c); err != nil {
			return "", nil, fmt.Errorf("%w: %v", ErrInvalidContentPayload, err)
		}
		if len(c.Pairs) < 2 {
			return "", nil, fmt.Errorf("%w: match requires at least 2 pairs", ErrInvalidContentPayload)
		}
		seenIDs := make(map[string]struct{}, len(c.Pairs))
		for i := range c.Pairs {
			c.Pairs[i].ID = strings.TrimSpace(c.Pairs[i].ID)
			c.Pairs[i].Left = strings.TrimSpace(c.Pairs[i].Left)
			c.Pairs[i].Right = strings.TrimSpace(c.Pairs[i].Right)
			if c.Pairs[i].ID == "" || c.Pairs[i].Left == "" || c.Pairs[i].Right == "" {
				return "", nil, fmt.Errorf("%w: match pair requires id, left, and right", ErrInvalidContentPayload)
			}
			if _, dup := seenIDs[c.Pairs[i].ID]; dup {
				return "", nil, fmt.Errorf("%w: match pair ids must be unique", ErrInvalidContentPayload)
			}
			seenIDs[c.Pairs[i].ID] = struct{}{}
		}
		normalized, err := json.Marshal(c)
		return tpl, normalized, err

	case TemplateQuiz:
		var c QuizContent
		if err := json.Unmarshal(raw, &c); err != nil {
			return "", nil, fmt.Errorf("%w: %v", ErrInvalidContentPayload, err)
		}
		if len(c.Questions) < 1 {
			return "", nil, fmt.Errorf("%w: quiz requires at least 1 question", ErrInvalidContentPayload)
		}
		for i := range c.Questions {
			c.Questions[i].Prompt = strings.TrimSpace(c.Questions[i].Prompt)
			if c.Questions[i].Prompt == "" || len(c.Questions[i].Options) < 2 {
				return "", nil, fmt.Errorf("%w: quiz question requires prompt and at least 2 options", ErrInvalidContentPayload)
			}
			for j := range c.Questions[i].Options {
				c.Questions[i].Options[j] = strings.TrimSpace(c.Questions[i].Options[j])
				if c.Questions[i].Options[j] == "" {
					return "", nil, fmt.Errorf("%w: quiz option cannot be empty", ErrInvalidContentPayload)
				}
			}
			if c.Questions[i].AnswerIndex < 0 || c.Questions[i].AnswerIndex >= len(c.Questions[i].Options) {
				return "", nil, fmt.Errorf("%w: quiz answer_index out of bounds", ErrInvalidContentPayload)
			}
		}
		normalized, err := json.Marshal(c)
		return tpl, normalized, err

	default:
		return "", nil, ErrInvalidTemplate
	}
}
