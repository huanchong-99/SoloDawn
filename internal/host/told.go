package host

import "strings"

// untoldLimit is how long the text of a turn may be, in bytes, that also tells
// again what was lost. It keeps a text that no model takes from going into
// every turn that follows.
const untoldLimit = 128 << 10

// tell notes the text of a turn that a session is about to get and returns it
// with what earlier turns told in vain before it (flows/agent-turn.md step 7).
// That a CLI has a session does not say that its model has the text: a turn may
// end, or its CLI fail to start, before the model was asked.
func (h *Host) tell(key SessionKey, text string, turn Turn) (string, Turn, error) {
	err := h.Sessions.Update(key, func(s *Session) {
		if s.Untold != "" && len(s.Untold)+len(text) <= untoldLimit {
			text, turn.Again = s.Untold+"\n\n"+text, true
		}
		if s.CLISession == "" && DriverCaps[s.Agent].InstructionsAsText {
			instructions := Instructions(*s) + "\n"
			text = instructions + strings.TrimPrefix(text, instructions)
		}
		s.Untold = text
	})
	return text, turn, err
}

// hear notes an event that only a model that was asked can cause: words, an
// action or the completed end of a turn.
func (t *Sessions) hear(key SessionKey, e Event) {
	if e.Kind == Said || e.Kind == Did || e.Status == "completed" {
		t.heard(key)
	}
}

// heard notes that something came back for the turn a session is running, which
// a call of one of the node's tools and a permission request do as well
// (Calling). The model was asked, so it has all it was told.
func (t *Sessions) heard(key SessionKey) {
	if s, _ := t.Get(key); s.State == Working && s.Untold != "" {
		t.Update(key, func(s *Session) { s.Untold = "" })
	}
}
