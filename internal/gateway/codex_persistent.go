package gateway

import (
	"net/http"

	"github.com/yetone/magpie/internal/provider"
)

// Codex 0.177.1 names the user's choice in turn metadata. For a
// persistent turn it disables the fixed effort on the wire, keeps the
// clock and sends its own instructions. Never write this display name
// back into reasoning.effort. Neither "disabled" nor a clock alone is
// evidence of a persistent turn.
const persistentMode = "persistent"

func (m sessionMetadata) reasoningMode(from provider.Protocol, body []byte, effort string) string {
	if from == provider.Responses {
		switch effort {
		case "disabled":
			if m.Persistent {
				return persistentMode
			}
		case "":
			// The public Responses API uses a deadline without a fixed
			// effort. Only read that field, never the conversation text.
			if topValue(body, "reasoning").Get("experimental.persistent.deadline").Str == "24h" {
				return persistentMode
			}
		}
	}
	return effort
}

// A caller asking for one JSON reply still needs the original request
// relayed. A translation drops the deadline, clock and native Lite fields.
func persistentResponses(h http.Header, body []byte) bool {
	e := bodyEffort(provider.Responses, body)
	var meta sessionMetadata
	if e == "disabled" {
		meta = requestSessionMetadata(h, body)
	}
	return meta.reasoningMode(provider.Responses, body, e) == persistentMode
}
