package tournament

import (
	"encoding/json"
	"fmt"
)

// BracketState is the durable snapshot needed to resume an interrupted
// single-elimination tournament without changing its draw or match settings.
type BracketState struct {
	Bracket Bracket `json:"bracket"`
	Config  Config  `json:"config"`
}

// MarshalBracketState encodes the bracket and the exact settings used to run it.
func MarshalBracketState(bracket Bracket, config Config) ([]byte, error) {
	if len(bracket.Rounds) == 0 {
		return nil, fmt.Errorf("bracket has no rounds")
	}
	if len(config.Participants) == 0 {
		return nil, fmt.Errorf("bracket configuration has no participants")
	}
	return json.Marshal(BracketState{Bracket: bracket, Config: config})
}

// UnmarshalBracketState decodes a resumable snapshot.
func UnmarshalBracketState(data []byte) (BracketState, error) {
	var state BracketState
	if err := json.Unmarshal(data, &state); err != nil {
		return BracketState{}, fmt.Errorf("could not decode saved bracket state: %w", err)
	}
	if len(state.Bracket.Rounds) == 0 {
		return BracketState{}, fmt.Errorf("saved bracket has no rounds")
	}
	if len(state.Config.Participants) == 0 {
		return BracketState{}, fmt.Errorf("saved bracket does not contain its run configuration")
	}
	return state, nil
}
