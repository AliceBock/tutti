package agenthost

type PromptContentBlock struct {
	Type         string               `json:"type"`
	Text         string               `json:"text,omitempty"`
	MimeType     string               `json:"mimeType,omitempty"`
	Data         string               `json:"data,omitempty"`
	URL          string               `json:"url,omitempty"`
	AttachmentID string               `json:"attachmentId,omitempty"`
	Name         string               `json:"name,omitempty"`
	Path         string               `json:"path,omitempty"`
	ConnectorKey string               `json:"connectorKey,omitempty"`
	Source       *PromptContentSource `json:"source,omitempty"`
}

// PromptContentSource identifies trusted, adapter-resolved text in a submission.
type PromptContentSource struct {
	// Components records independent cursors for a composite, adapter-owned source.
	Components map[string]int `json:"components,omitempty"`
	Kind       string         `json:"kind"`
	ID         string         `json:"id"`
	Revision   int            `json:"revision"`
}

type preparedPromptContent struct {
	Persisted   []PromptContentBlock
	Hydrated    []PromptContentBlock
	DisplayText string
}

func (h *Host) prepareContent(workspaceID, sessionID string, content []PromptContentBlock) (preparedPromptContent, error) {
	if h.attachments == nil {
		cloned := append([]PromptContentBlock(nil), content...)
		return preparedPromptContent{
			Persisted: cloned,
			Hydrated:  append([]PromptContentBlock(nil), cloned...),
		}, nil
	}
	persisted, err := h.attachments.PersistRequestContent(workspaceID, sessionID, content)
	if err != nil {
		return preparedPromptContent{}, err
	}
	hydrated, err := h.attachments.HydrateRuntimeContent(workspaceID, sessionID, persisted)
	if err != nil {
		return preparedPromptContent{}, err
	}
	return preparedPromptContent{
		Persisted:   append([]PromptContentBlock(nil), persisted...),
		Hydrated:    append([]PromptContentBlock(nil), hydrated...),
		DisplayText: imageOnlyDisplayText(persisted),
	}, nil
}
