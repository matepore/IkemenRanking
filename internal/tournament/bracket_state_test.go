package tournament

import (
	"math/rand"
	"testing"
	
	"github.com/matepore/IkemenRanking/internal/ikemen"
)

func TestBracketStateRoundTripPreservesDrawProgressAndConfig(t *testing.T) {
	bracket, err := GenerateBracketWithRand([]string{"A", "B", "C", "D"}, rand.New(rand.NewSource(11)))
	if err != nil { t.Fatal(err) }
	first := bracket.Rounds[0].Matches[0]
	if err := bracket.ResolveMatch(0, 0, first.Player2); err != nil { t.Fatal(err) }
	config := Config{
		InstallationDir: "C:/Ikemen", TournamentID: "tournament-id",
		ExecutablePath: "C:/Ikemen/Ikemen_GO.exe", Participants: []string{"A", "B", "C", "D"},
		AILevel: 8, RoundsToWin: 2, Stage: "stages/test.def",
		GameSpeed: 4, GameSpeedMode: ikemen.GameSpeedModeSteps, RetryOnCrash: true,
	}
	encoded, err := MarshalBracketState(bracket, config)
	if err != nil { t.Fatal(err) }
	restored, err := UnmarshalBracketState(encoded)
	if err != nil { t.Fatal(err) }
	if restored.Bracket.Rounds[0].Matches[0].Winner != first.Player2 || !restored.Bracket.Rounds[0].Matches[0].Completed {
		t.Fatalf("completed match was not preserved: %#v", restored.Bracket.Rounds[0].Matches[0])
	}
	if restored.Config.InstallationDir != config.InstallationDir ||
		restored.Config.ExecutablePath != config.ExecutablePath ||
		restored.Config.AILevel != config.AILevel ||
		restored.Config.RoundsToWin != config.RoundsToWin ||
		restored.Config.Stage != config.Stage ||
		restored.Config.GameSpeed != config.GameSpeed ||
		restored.Config.GameSpeedMode != config.GameSpeedMode ||
		restored.Config.RetryOnCrash != config.RetryOnCrash {
		t.Fatalf("configuration was not preserved: %#v", restored.Config)
	}
}

func TestUnmarshalBracketStateRejectsLegacyBracketOnlyState(t *testing.T) {
	if _, err := UnmarshalBracketState([]byte(`{"participants":["A","B"],"rounds":[{"number":1,"name":"Final","matches":[]}]}`)); err == nil {
		t.Fatal("expected legacy state without run configuration to be rejected")
	}
}
