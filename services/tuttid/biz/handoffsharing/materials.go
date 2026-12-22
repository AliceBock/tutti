package handoffsharing

import (
	"errors"
	"strings"
)

var ErrInvalidMaterials = errors.New("invalid Handoff materials")

type Material struct {
	ID              string `json:"id"`
	Kind            string `json:"kind"`
	Title           string `json:"title"`
	Text            string `json:"text"`
	SourceSessionID string `json:"sourceSessionId"`
	Revision        int    `json:"revision"`
}

type Materials struct {
	GroupID  string
	ID       string
	Revision int
	Epoch    int
	Items    []Material
	Commit   *CommitRecord
}

func NormalizeMaterials(items []Material) ([]Material, error) {
	if len(items) > 16 {
		return nil, ErrInvalidMaterials
	}
	result := make([]Material, 0, len(items))
	total := 0
	for _, item := range items {
		item.Title, item.Text = strings.TrimSpace(item.Title), strings.TrimSpace(item.Text)
		total += len(item.Title) + len(item.Text)
		if item.Title == "" || len(item.Title) > 200 || item.Text == "" || len(item.Text) > 4000 || total > 20000 {
			return nil, ErrInvalidMaterials
		}
		switch item.Kind {
		case "artifact", "decision", "task":
		default:
			return nil, ErrInvalidMaterials
		}
		result = append(result, item)
	}
	return result, nil
}
