package tournament

import (
	"fmt"
	"math/rand"
	"strings"
)

// BracketMatch is a position in a single-elimination bracket. A bye is
// represented by a completed first-round match with only Player1 populated.
type BracketMatch struct {
	Round     int    `json:"round"`
	Position  int    `json:"position"`
	Player1   string `json:"player1,omitempty"`
	Player2   string `json:"player2,omitempty"`
	Winner    string `json:"winner,omitempty"`
	Completed bool   `json:"completed"`
	IsBye     bool   `json:"is_bye"`
}

// BracketRound groups matches belonging to one round.
type BracketRound struct {
	Number  int            `json:"number"`
	Name    string         `json:"name"`
	Matches []BracketMatch `json:"matches"`
}

// Bracket stores the randomized draw and its progress. Persist this structure
// to resume a tournament without changing its draw.
type Bracket struct {
	Participants []string       `json:"participants"`
	Rounds       []BracketRound `json:"rounds"`
}

// GenerateBracket creates a randomized single-elimination bracket.
func GenerateBracket(participants []string) (Bracket, error) {
	return GenerateBracketWithRand(participants, rand.New(rand.NewSource(rand.Int63())))
}

// GenerateBracketWithRand is the deterministic, testable variant of GenerateBracket.
func GenerateBracketWithRand(participants []string, random *rand.Rand) (Bracket, error) {
	if random == nil {
		return Bracket{}, fmt.Errorf("random source is required")
	}
	names := make([]string, len(participants))
	seen := make(map[string]struct{}, len(participants))
	for i, participant := range participants {
		name := strings.TrimSpace(participant)
		if name == "" {
			return Bracket{}, fmt.Errorf("participant names cannot be empty")
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			return Bracket{}, fmt.Errorf("duplicate participant: %s", name)
		}
		seen[key] = struct{}{}
		names[i] = name
	}
	if len(names) < 2 {
		return Bracket{}, fmt.Errorf("at least two participants are required")
	}
	random.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })

	slots := 2
	roundCount := 1
	for slots < len(names) {
		slots *= 2
		roundCount++
	}
	matchCount := slots / 2
	byeCount := slots - len(names)
	firstMatches := make([]BracketMatch, matchCount)
	nextName := 0
	for i := range firstMatches {
		match := BracketMatch{Round: 1, Position: i + 1}
		if i < byeCount {
			match.Player1 = names[nextName]
			nextName++
			match.Winner = match.Player1
			match.Completed = true
			match.IsBye = true
		} else {
			match.Player1 = names[nextName]
			match.Player2 = names[nextName+1]
			nextName += 2
		}
		firstMatches[i] = match
	}
	random.Shuffle(len(firstMatches), func(i, j int) {
		firstMatches[i], firstMatches[j] = firstMatches[j], firstMatches[i]
		for k := range firstMatches {
			firstMatches[k].Position = k + 1
		}
	})

	rounds := make([]BracketRound, roundCount)
	rounds[0] = BracketRound{Number: 1, Name: bracketRoundName(1, roundCount), Matches: firstMatches}
	for round := 2; round <= roundCount; round++ {
		count := slots / (1 << round)
		matches := make([]BracketMatch, count)
		for i := range matches {
			matches[i] = BracketMatch{Round: round, Position: i + 1}
		}
		rounds[round-1] = BracketRound{Number: round, Name: bracketRoundName(round, roundCount), Matches: matches}
	}
	bracket := Bracket{Participants: names, Rounds: rounds}
	for i, match := range firstMatches {
		if match.IsBye {
			bracket.setNextRoundPlayer(0, i, match.Winner)
		}
	}
	return bracket, nil
}

// ResolveMatch records a winner and advances them to the next round.
func (bracket *Bracket) ResolveMatch(roundIndex, matchIndex int, winner string) error {
	if bracket == nil || roundIndex < 0 || roundIndex >= len(bracket.Rounds) {
		return fmt.Errorf("invalid bracket round")
	}
	round := &bracket.Rounds[roundIndex]
	if matchIndex < 0 || matchIndex >= len(round.Matches) {
		return fmt.Errorf("invalid match position")
	}
	match := &round.Matches[matchIndex]
	if match.IsBye {
		return fmt.Errorf("bye matches are resolved automatically")
	}
	if match.Completed {
		return fmt.Errorf("match is already completed")
	}
	if winner != match.Player1 && winner != match.Player2 {
		return fmt.Errorf("winner must be one of the two participants")
	}
	match.Winner = winner
	match.Completed = true
	if roundIndex+1 < len(bracket.Rounds) {
		bracket.setNextRoundPlayer(roundIndex, matchIndex, winner)
	}
	return nil
}

func (bracket *Bracket) setNextRoundPlayer(roundIndex, matchIndex int, winner string) {
	if roundIndex+1 >= len(bracket.Rounds) {
		return
	}
	nextMatch := &bracket.Rounds[roundIndex+1].Matches[matchIndex/2]
	if matchIndex%2 == 0 {
		nextMatch.Player1 = winner
	} else {
		nextMatch.Player2 = winner
	}
}

func bracketRoundName(round, total int) string {
	switch {
	case round == total:
		return "Final"
	case round == total-1:
		return "Semi-finals"
	case round == total-2:
		return "Quarter-finals"
	default:
		return fmt.Sprintf("Round %d", round)
	}
}
