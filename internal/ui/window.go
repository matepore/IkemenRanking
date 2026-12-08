package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	pathpkg "path"
	"sort"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/matepore/IkemenRanking/internal/ikemen"
	"github.com/matepore/IkemenRanking/internal/ranking"
	"github.com/matepore/IkemenRanking/internal/storage"
	"github.com/matepore/IkemenRanking/internal/tournament"
)

// NewMainWindow builds the main application window.
func NewMainWindow(application fyne.App) fyne.Window {
	window := application.NewWindow("IkemenRanking")
	window.Resize(fyne.NewSize(1000, 760))

	description := widget.NewLabel(
		"Automate CPU-vs-CPU fights in Ikemen GO and generate character rankings.",
	)
	installationPathEntry := newPathEntry("Path to Ikemen GO folder")
	executablePathEntry := newPathEntry("Path to Ikemen GO executable")
	installationPathStatus := widget.NewLabel("No installation folder selected.")
	executablePathStatus := widget.NewLabel("No executable selected.")
	characterCount := widget.NewLabel("Characters found: 0")
	selectedCount := widget.NewLabel("Selected characters: 0")
	totalFights := widget.NewLabel("Total fights: 0")
	status := widget.NewLabel("Select the root folder of your Ikemen GO installation.")
	tournamentProgressLabel := widget.NewLabel("Tournament progress: not started.")
	rankingSummary := widget.NewLabel("Final ranking will appear here.")
	tournamentProgress := widget.NewProgressBar()

	var installationDir string
	var executablePath string
	var tournamentCancel context.CancelFunc
	var tournamentPause *tournament.PauseController
	var refreshSavedTournaments func()
	tournamentRunning := false

	characters := make([]string, 0)
	selected := make(map[string]bool)

	aiLevel := widget.NewEntry()
	aiLevel.SetText("8")
	roundsToWin := widget.NewEntry()
	roundsToWin.SetText("2")
	stage := widget.NewSelect([]string{ikemen.RandomStage}, nil)
	stage.SetSelected(ikemen.RandomStage)
	stagePaths := map[string]string{ikemen.RandomStage: ikemen.RandomStage}
	replayPreviouslyCompleted := widget.NewCheck("Replay previously completed fights", nil)
	retryCrashes := widget.NewCheck("Retry fights if Ikemen GO crashes unexpectedly (up to 3 retries)", nil)
	concurrentMatches := widget.NewSelect([]string{"1", "2", "3", "4", "6", "8", "12", "16"}, nil)
	concurrentMatches.SetSelected("1")
	var gameSpeedMode ikemen.GameSpeedMode
	gameSpeedModeDetected := false
	gameSpeedValues := map[string]int{}
	gameSpeed := widget.NewSelect(nil, nil)
	gameSpeed.Disable()
	tournamentFormat := widget.NewSelect([]string{"Round-robin", "Single elimination (brackets)"}, nil)
	tournamentFormat.SetSelected("Round-robin")
	gameSpeedInfo := widget.NewLabel("Game speed system: select an Ikemen GO installation to detect compatibility.")
	updateGameSpeedOptions := func(mode ikemen.GameSpeedMode) error {
		options, values, defaultValue, err := ikemen.GameSpeedOptions(mode)
		if err != nil { return err }
		gameSpeedMode = mode
		gameSpeedValues = values
		gameSpeed.Options = options
		gameSpeed.SetSelected(defaultValue)
		gameSpeed.Enable()
		gameSpeedModeDetected = true
		gameSpeedInfo.SetText("Detected game speed system: " + mode.String())
		return nil
	}

	updateTournamentSummary := func() {
		participantCount := len(selected)
		matchupCount := participantCount * (participantCount - 1) / 2
		if tournamentFormat.Selected == "Single elimination (brackets)" && participantCount > 1 {
			matchupCount = participantCount - 1
		}
		totalFights.SetText(fmt.Sprintf("Total fights: %d", matchupCount))
	}
	tournamentFormat.OnChanged = func(string) { updateTournamentSummary() }

	updateSelectedCount := func() {
		selectedCount.SetText(fmt.Sprintf("Selected characters: %d", len(selected)))
		updateTournamentSummary()
	}

	characterList := widget.NewList(
		func() int { return len(characters) },
		func() fyne.CanvasObject {
			return container.NewHBox(
				widget.NewCheck("", nil),
				widget.NewLabel(""),
			)
		},
		func(item widget.ListItemID, object fyne.CanvasObject) {
			row := object.(*fyne.Container)
			check := row.Objects[0].(*widget.Check)
			name := row.Objects[1].(*widget.Label)
			character := characters[item]

			// List rows are recycled while scrolling; always refresh both the
			// label and checkbox callback for the character at this row index.
			name.SetText(character)
			check.OnChanged = func(checked bool) {
				if checked {
					selected[character] = true
				} else {
					delete(selected, character)
				}
				updateSelectedCount()
			}
			check.SetChecked(selected[character])
		},
	)

	loadInstallation := func(path string) error {
		loaded, err := ikemen.LoadCharacters(path)
		if err != nil {
			return err
		}

		installationDir = path
		installationPathStatus.SetText("✓ Valid Ikemen GO folder.")
		installationPathEntry.SetText(path)
		gameSpeedModeDetected = false
		gameSpeed.Disable()
		gameSpeedInfo.SetText("Detecting Ikemen GO game speed system...")
		if detectedMode, detectErr := ikemen.DetectGameSpeedMode(path); detectErr != nil {
			gameSpeedInfo.SetText("Game speed system: detection failed. Select the Ikemen GO root folder.")
		} else if err := updateGameSpeedOptions(detectedMode); err != nil {
			gameSpeedInfo.SetText("Game speed system: detection failed.")
		}
		executablePath = ""
		executablePathEntry.SetText("")
		executablePathStatus.SetText("No executable selected.")
		characters = loaded
		stages, stagesErr := ikemen.LoadStages(path)
		stageOptions := []string{ikemen.RandomStage}
		stagePaths = map[string]string{ikemen.RandomStage: ikemen.RandomStage}
		if stagesErr == nil {
			usedLabels := map[string]int{}
			for _, stagePath := range stages {
				label := stagePath
				if len(label) >= len("stages/") {
					label = label[len("stages/"):]
				}
				if strings.EqualFold(pathpkg.Ext(label), ".def") {
					label = label[:len(label)-len(pathpkg.Ext(label))]
				}
				baseLabel := label
				usedLabels[strings.ToLower(baseLabel)]++
				if usedLabels[strings.ToLower(baseLabel)] > 1 {
					label = fmt.Sprintf("%s (%d)", baseLabel, usedLabels[strings.ToLower(baseLabel)])
				}
				stageOptions = append(stageOptions, label)
				stagePaths[label] = stagePath
			}
		}
		stage.Options = stageOptions
		stage.SetSelected(ikemen.RandomStage)
		selected = make(map[string]bool)
		characterCount.SetText(fmt.Sprintf("Characters found: %d", len(characters)))
		updateSelectedCount()

		if len(characters) == 0 {
			status.SetText("data/select.def was read, but [Characters] contains no entries.")
		} else if stagesErr != nil {
			status.SetText("Characters loaded, but stages could not be read from [ExtraStages].")
			dialog.ShowError(stagesErr, window)
		} else {
			status.SetText(fmt.Sprintf("Loaded %d characters and %d stages. Select the tournament participants.", len(characters), len(stages)))
		}
		characterList.Refresh()
		if refreshSavedTournaments != nil {
			refreshSavedTournaments()
		}
		return nil
	}

	selectAll := widget.NewButton("Select all", func() {
		for _, character := range characters {
			selected[character] = true
		}
		updateSelectedCount()
		characterList.Refresh()
	})

	deselectAll := widget.NewButton("Deselect all", func() {
		selected = make(map[string]bool)
		updateSelectedCount()
		characterList.Refresh()
	})

	clearInvalidInstallation := func(message string) {
		installationDir = ""
		gameSpeedModeDetected = false
		gameSpeed.Disable()
		gameSpeedInfo.SetText("Game speed system: select an Ikemen GO installation to detect compatibility.")
		characters = nil
		selected = make(map[string]bool)
		characterCount.SetText("Characters found: 0")
		stage.Options = []string{ikemen.RandomStage}
		stagePaths = map[string]string{ikemen.RandomStage: ikemen.RandomStage}
		stage.SetSelected(ikemen.RandomStage)
		updateSelectedCount()
		characterList.Refresh()
		installationPathStatus.SetText(message)
	}

	validateInstallationPath := func() {
		if tournamentRunning {
			installationPathEntry.SetText(installationDir)
			installationPathStatus.SetText("Finish or cancel the current tournament before changing installations.")
			return
		}
		path := strings.TrimSpace(installationPathEntry.Text)
		if path == "" {
			clearInvalidInstallation("⚠ Invalid folder path. Enter an Ikemen GO installation folder.")
			return
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			clearInvalidInstallation("⚠ Invalid folder path. The folder does not exist or is not accessible.")
			return
		}
		if tournamentRunning {
			installationPathStatus.SetText("Finish or cancel the current tournament before changing installations.")
			installationPathEntry.SetText(installationDir)
			return
		}
		if installationDir != "" && filepath.Clean(path) == filepath.Clean(installationDir) {
			installationPathStatus.SetText("✓ Valid Ikemen GO folder.")
			return
		}
		if err := loadInstallation(path); err != nil {
			clearInvalidInstallation("⚠ Invalid Ikemen GO folder: " + err.Error())
			status.SetText("Could not load the selected Ikemen GO installation.")
		}
	}

	validateExecutablePath := func() {
		if tournamentRunning {
			executablePathEntry.SetText(executablePath)
			executablePathStatus.SetText("Finish or cancel the current tournament before changing executables.")
			return
		}
		path := strings.TrimSpace(executablePathEntry.Text)
		info, err := os.Stat(path)
		if path == "" || err != nil || !info.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(path), ".exe") {
			executablePath = ""
			executablePathStatus.SetText("⚠ Invalid executable path. Select an existing .exe file.")
			return
		}
		executablePath = path
		executablePathStatus.SetText("✓ Valid executable.")
	}

	installationPathEntry.OnSubmitted = func(string) { validateInstallationPath() }
	installationPathEntry.onFocusLost = validateInstallationPath
	executablePathEntry.OnSubmitted = func(string) { validateExecutablePath() }
	executablePathEntry.onFocusLost = validateExecutablePath

	browseFolder := widget.NewButton("Browse", func() {
		showFolderPicker(window, installationPathEntry.Text, func(path string) {
			installationPathEntry.SetText(path)
			validateInstallationPath()
		}, func(err error) { dialog.ShowError(err, window) })
	})
	browseExecutable := widget.NewButton("Browse", func() {
		showExecutablePicker(window, executablePathEntry.Text, func(path string) {
			executablePathEntry.SetText(path)
			validateExecutablePath()
		}, func(err error) { dialog.ShowError(err, window) })
	})

	selectionControls := container.NewHBox(selectAll, deselectAll, selectedCount)
	tournamentControls := container.NewVBox(
		container.NewHBox(widget.NewLabel("Format"), tournamentFormat),
		totalFights, replayPreviouslyCompleted, retryCrashes,
	)

	newTournamentWindowButton := widget.NewButton("New tournament window", func() {
		newWindow := NewMainWindow(application)
		newWindow.SetIcon(AppIcon())
		newWindow.Show()
	})
	header := newSectionCard(
		"IkemenRanking",
		"CPU-vs-CPU tournament manager",
		container.NewVBox(
			container.NewHBox(newTournamentWindowButton),
			description,
			widget.NewLabel("Ikemen GO folder"),
			newPathRow(installationPathEntry, browseFolder),
			installationPathStatus,
			widget.NewLabel("Executable"),
			newPathRow(executablePathEntry, browseExecutable),
			executablePathStatus,
			status,
		),
	)
	selectionPanel := newSectionCard(
		"Character selection",
		"Choose the participants for the round-robin tournament",
		selectionControls,
	)
	tournamentSettingsPanel := newSectionCard(
		"Tournament settings",
		"Current selection overview",
		tournamentControls,
	)
	var startBracketTournament func([]string, int, int, string)
	var resumeSavedTournamentButton *widget.Button
	var savedTournamentByLabel = make(map[string]storage.Tournament)
	var savedTournamentDirectoryByLabel = make(map[string]string)
	var deleteSavedTournamentButton *widget.Button
	savedTournamentSelect := widget.NewSelect(nil, nil)
	savedTournamentSelect.PlaceHolder = "Select a saved tournament"
	savedTournamentSelect.OnChanged = func(value string) {
		if item, exists := savedTournamentByLabel[value]; exists {
			deleteSavedTournamentButton.Enable()
			if item.Format == storage.TournamentBrackets && item.Status == storage.TournamentInProgress {
				resumeSavedTournamentButton.Enable()
			} else {
				resumeSavedTournamentButton.Disable()
			}
		} else {
			deleteSavedTournamentButton.Disable()
			resumeSavedTournamentButton.Disable()
		}
	}
	savedTournamentStatus := widget.NewLabel("Select an Ikemen GO installation to inspect saved tournaments.")
	refreshSavedTournaments = func() {
		savedTournamentByLabel = make(map[string]storage.Tournament)
		savedTournamentDirectoryByLabel = make(map[string]string)
		savedTournamentSelect.Options = nil
		savedTournamentSelect.ClearSelected()
		if resumeSavedTournamentButton != nil { resumeSavedTournamentButton.Disable() }
		if deleteSavedTournamentButton != nil { deleteSavedTournamentButton.Disable() }
		if installationDir == "" {
			savedTournamentStatus.SetText("Select an Ikemen GO installation to inspect saved tournaments.")
			return
		}
		baseDir, err := storage.EnsureInstallationResultsDir(installationDir)
		if err != nil { savedTournamentStatus.SetText(err.Error()); return }
		found := 0
		for _, format := range []string{storage.TournamentRoundRobin, storage.TournamentBrackets} {
			dir := filepath.Join(baseDir, format)
			if _, err := os.Stat(dir); err != nil { continue }
			database, err := storage.OpenResultsDatabase(dir)
			if err != nil { savedTournamentStatus.SetText(err.Error()); return }
			items, listErr := database.ListTournaments(context.Background(), format)
			closeErr := database.Close()
			if listErr != nil { savedTournamentStatus.SetText(listErr.Error()); return }
			if closeErr != nil { savedTournamentStatus.SetText(closeErr.Error()); return }
			for _, item := range items {
				label := fmt.Sprintf("%s — %s — %s", item.Name, item.Status, item.UpdatedAt.Format("2006-01-02 15:04"))
				for suffix := 2; ; suffix++ {
					if _, exists := savedTournamentByLabel[label]; !exists { break }
					label = fmt.Sprintf("%s (%d)", item.Name, suffix)
				}
				savedTournamentByLabel[label] = item
				savedTournamentDirectoryByLabel[label] = dir
				savedTournamentSelect.Options = append(savedTournamentSelect.Options, label)
				found++
			}
		}
		if found == 0 {
			savedTournamentStatus.SetText("No saved tournaments found in this installation.")
			deleteSavedTournamentButton.Disable()
		} else {
			savedTournamentStatus.SetText(fmt.Sprintf("%d saved tournament(s) found.", found))
		}
		savedTournamentSelect.Refresh()
	}
	refreshSavedTournamentsButton := widget.NewButton("Refresh saved tournaments", refreshSavedTournaments)
	deleteSavedTournamentButton = widget.NewButton("Delete selected tournament", func() {
		label := savedTournamentSelect.Selected
		item, exists := savedTournamentByLabel[label]
		if !exists { dialog.ShowInformation("Select a tournament", "Choose a saved tournament to delete.", window); return }
		if tournamentRunning { dialog.ShowInformation("Tournament running", "Wait until the current tournament finishes or is cancelled before deleting saved data.", window); return }
		dialog.ShowConfirm("Delete saved tournament?",
			fmt.Sprintf("Permanently delete %q and all of its saved match results?", item.Name),
			func(confirmed bool) {
				if !confirmed { return }
				if tournamentRunning { return }
				database, err := storage.OpenResultsDatabase(savedTournamentDirectoryByLabel[label])
				if err != nil { dialog.ShowError(err, window); return }
				err = database.DeleteTournament(context.Background(), item.ID)
				closeErr := database.Close()
				if err != nil { dialog.ShowError(err, window); return }
				if closeErr != nil { dialog.ShowError(closeErr, window); return }
				refreshSavedTournaments()
			}, window)
	})
	deleteSavedTournamentButton.Disable()
	resumeSavedTournamentButton = widget.NewButton("Resume selected bracket", func() {
		item, exists := savedTournamentByLabel[savedTournamentSelect.Selected]
		if tournamentRunning { return }
		if !exists || item.Format != storage.TournamentBrackets || item.Status != storage.TournamentInProgress {
			dialog.ShowInformation("No resumable bracket", "Select an unfinished single-elimination bracket.", window)
			return
		}
		if tournamentRunning { return }
		startBracketTournament(item.Participants, 0, 0, item.ID)
	})
	resumeSavedTournamentButton.Disable()
	savedTournamentsPanel := newSectionCard(
		"Saved tournaments",
		"Review, resume or delete tournament data stored in the selected Ikemen GO installation",
		container.NewVBox(savedTournamentSelect, savedTournamentStatus, container.NewHBox(refreshSavedTournamentsButton, resumeSavedTournamentButton, deleteSavedTournamentButton)),
	)
	tournamentRunButton := widget.NewButton("Run tournament", nil)
	cancelTournamentButton := widget.NewButton("Cancel tournament", func() {
		if tournamentCancel != nil {
			tournamentCancel()
			status.SetText("Cancelling tournament...")
		}
	})
	cancelTournamentButton.Hide()
	var pauseTournamentButton *widget.Button
	var resumeTournamentButton *widget.Button
	pauseTournamentButton = widget.NewButton("Pause tournament", func() {
		if tournamentPause != nil {
			tournamentPause.Pause()
			pauseTournamentButton.Hide()
			resumeTournamentButton.Show()
			resumeTournamentButton.Disable()
			status.SetText("Pause requested. The current fight will finish before the tournament pauses.")
		}
	})
	resumeTournamentButton = widget.NewButton("Resume tournament", func() {
		if tournamentPause != nil {
			tournamentPause.Resume()
			resumeTournamentButton.Hide()
			pauseTournamentButton.Show()
			status.SetText("Resuming tournament...")
		}
	})
	pauseTournamentButton.Hide()
	resumeTournamentButton.Hide()
	resumeTournamentButton.Disable()


	startBracketTournament = func(participants []string, ai, rounds int, resumeID string) {
		installationResultsDir, err := storage.EnsureInstallationResultsDir(installationDir)
		if err != nil { dialog.ShowError(err, window); return }
		outputDirectory, err := storage.EnsureTournamentFormatDir(installationResultsDir, storage.TournamentBrackets)
		if err != nil { dialog.ShowError(err, window); return }
		database, err := storage.OpenResultsDatabase(outputDirectory)
		if err != nil { dialog.ShowError(err, window); return }

		var bracket tournament.Bracket
		var config tournament.Config
		var savedTournament storage.Tournament
		if resumeID != "" {
			savedTournament, err = database.GetTournament(context.Background(), resumeID)
			if err != nil { _ = database.Close(); dialog.ShowError(err, window); return }
			if savedTournament.Format != storage.TournamentBrackets || savedTournament.Status != storage.TournamentInProgress {
				_ = database.Close()
				dialog.ShowInformation("Bracket cannot be resumed", "The selected tournament is not an unfinished bracket.", window)
				return
			}
			snapshot, decodeErr := tournament.UnmarshalBracketState(savedTournament.State)
			if decodeErr != nil { _ = database.Close(); dialog.ShowError(decodeErr, window); return }
			bracket, config = snapshot.Bracket, snapshot.Config
			if filepath.Clean(config.InstallationDir) != filepath.Clean(installationDir) {
				_ = database.Close()
				dialog.ShowInformation("Different installation", "This bracket belongs to a different Ikemen GO installation.", window)
				return
			}
			if info, statErr := os.Stat(config.ExecutablePath); statErr != nil || !info.Mode().IsRegular() {
				_ = database.Close()
				dialog.ShowInformation("Executable unavailable", "The executable saved for this bracket cannot be found at its original path.", window)
				return
			}
			config.TournamentID = savedTournament.ID
			config.Participants = savedTournament.Participants
			participants = savedTournament.Participants
		} else {
			bracket, err = tournament.GenerateBracket(participants)
			if err != nil { _ = database.Close(); dialog.ShowError(err, window); return }
			existing, listErr := database.ListTournaments(context.Background(), storage.TournamentBrackets)
			if listErr != nil { _ = database.Close(); dialog.ShowError(listErr, window); return }
			for _, item := range existing {
				if item.Status == storage.TournamentInProgress {
					_ = database.Close()
					dialog.ShowInformation("Bracket already in progress", "An unfinished bracket is already saved. Resume or delete it before starting another bracket.", window)
					return
				}
			}
			if len(existing) > 0 {
				_ = database.Close()
				dialog.ShowConfirm("Replace saved bracket?", "Starting a new bracket will replace the completed bracket and its saved results.", func(confirmed bool) {
					if !confirmed { return }
					db, openErr := storage.OpenResultsDatabase(outputDirectory)
					if openErr != nil { dialog.ShowError(openErr, window); return }
					for _, item := range existing {
						if deleteErr := db.DeleteTournament(context.Background(), item.ID); deleteErr != nil {
							_ = db.Close(); dialog.ShowError(deleteErr, window); return
						}
					}
					_ = db.Close()
					startBracketTournament(participants, ai, rounds, "")
				}, window)
				return
			}
			config = tournament.Config{
				InstallationDir: installationDir, ExecutablePath: executablePath, Participants: participants,
				AILevel: ai, RoundsToWin: rounds, Stage: stagePaths[stage.Selected],
				GameSpeed: gameSpeedValues[gameSpeed.Selected], GameSpeedMode: gameSpeedMode,
				RetryOnCrash: retryCrashes.Checked,
				ConcurrentMatches: parseConcurrentMatches(concurrentMatches.Selected),
			}
			initialState, stateErr := tournament.MarshalBracketState(bracket, config)
			if stateErr != nil { _ = database.Close(); dialog.ShowError(stateErr, window); return }
			savedTournament, err = database.CreateTournament(context.Background(), storage.Tournament{
				Format: storage.TournamentBrackets,
				Name: fmt.Sprintf("Single elimination %s", time.Now().Format("2006-01-02 15:04")),
				Status: storage.TournamentInProgress, Participants: participants, State: initialState,
			})
			if err != nil { _ = database.Close(); dialog.ShowError(err, window); return }
			config.TournamentID = savedTournament.ID
		}
		releaseInstallation, lockErr := tournament.AcquireInstallationRun(installationDir)
		if lockErr != nil {
			if resumeID == "" { _ = database.DeleteTournament(context.Background(), savedTournament.ID) }
			_ = database.Close()
			dialog.ShowInformation("Installation already in use", lockErr.Error(), window)
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		tournamentCancel = cancel
		tournamentPause = nil
		tournamentRunning = true
		tournamentRunButton.Disable()
		cancelTournamentButton.Show()
		pauseTournamentButton.Hide()
		resumeTournamentButton.Hide()
		resumeTournamentButton.Disable()
		totalMatches := 0
		completedMatches := 0
		for _, round := range bracket.Rounds {
			for _, match := range round.Matches {
				if !match.IsBye {
					totalMatches++
					if match.Completed { completedMatches++ }
				}
			}
		}
		if totalMatches > 0 {
			tournamentProgress.SetValue(float64(completedMatches) / float64(totalMatches))
		} else {
			tournamentProgress.SetValue(0)
		}
		tournamentProgressLabel.SetText(fmt.Sprintf("Bracket progress: %d/%d matches completed.", completedMatches, totalMatches))
		rankingSummary.SetText("Single-elimination bracket is running.")
		status.SetText("Bracket tournament started.")
		go func() {
			defer releaseInstallation()
			defer database.Close()
			played := completedMatches
			var persistErr error
			runErr := tournament.RunBracket(ctx, &bracket, config, ikemen.RunMatch, func(roundIndex, matchIndex int, result ikemen.MatchResult, current tournament.Bracket) {
				match := current.Rounds[roundIndex].Matches[matchIndex]
				played++
				record := tournament.MatchRecord{Index: played, Match: tournament.Match{Player1: match.Player1, Player2: match.Player2}, Result: result}
				if saveErr := database.UpsertFightForTournament(context.Background(), savedTournament.ID, record); saveErr != nil {
					persistErr = errors.Join(persistErr, saveErr); cancel(); return
				}
				updatedState, marshalErr := tournament.MarshalBracketState(current, config)
				if marshalErr != nil { persistErr = errors.Join(persistErr, marshalErr); cancel(); return }
				item, loadErr := database.GetTournament(context.Background(), savedTournament.ID)
				if loadErr == nil { item.State = updatedState; loadErr = database.UpdateTournament(context.Background(), item) }
				if loadErr != nil { persistErr = errors.Join(persistErr, loadErr); cancel(); return }
				if played%32 == 0 {
					if reportErr := storage.ExportBracketHTML(filepath.Join(outputDirectory, "ikemen-ranking-bracket-report.html"), storage.BracketReport{GeneratedAt: time.Now(), Bracket: current}); reportErr != nil {
						persistErr = errors.Join(persistErr, reportErr); cancel(); return
					}
				}
				completedCount := played
				roundName := current.Rounds[roundIndex].Name
				lastWinner := match.Winner
				fyne.Do(func() {
					if totalMatches > 0 { tournamentProgress.SetValue(float64(completedCount) / float64(totalMatches)) }
					tournamentProgressLabel.SetText(fmt.Sprintf("Bracket progress: %d/%d matches completed.", completedCount, totalMatches))
					rankingSummary.SetText(fmt.Sprintf("Round: %s\\nLast winner: %s", roundName, lastWinner))
				})
			})
			if persistErr != nil { runErr = errors.Join(runErr, persistErr) }
			finalState, stateErr := tournament.MarshalBracketState(bracket, config)
			item, loadErr := database.GetTournament(context.Background(), savedTournament.ID)
			if stateErr == nil && loadErr == nil {
				item.State = finalState
				if runErr == nil { item.Status = storage.TournamentCompleted }
				loadErr = database.UpdateTournament(context.Background(), item)
			}
			if stateErr != nil { runErr = errors.Join(runErr, stateErr) }
			if loadErr != nil { runErr = errors.Join(runErr, loadErr) }
			reportErr := storage.ExportBracketHTML(filepath.Join(outputDirectory, "ikemen-ranking-bracket-report.html"), storage.BracketReport{GeneratedAt: time.Now(), Bracket: bracket})
			runErr = errors.Join(runErr, reportErr)
			fyne.Do(func() {
				defer cancel()
				tournamentCancel = nil; tournamentPause = nil; tournamentRunning = false
				tournamentRunButton.Enable(); cancelTournamentButton.Hide()
				pauseTournamentButton.Hide(); resumeTournamentButton.Hide()
				if totalMatches > 0 { tournamentProgress.SetValue(float64(played) / float64(totalMatches)) }
				tournamentProgressLabel.SetText(fmt.Sprintf("Bracket progress: %d/%d matches completed.", played, totalMatches))
				if runErr != nil {
					status.SetText("Bracket stopped. Completed matches and bracket progress were saved.")
					dialog.ShowError(runErr, window)
				} else {
					champion := ""
					if len(bracket.Rounds) > 0 && len(bracket.Rounds[len(bracket.Rounds)-1].Matches) > 0 { champion = bracket.Rounds[len(bracket.Rounds)-1].Matches[0].Winner }
					rankingSummary.SetText("Champion: " + champion)
					status.SetText(fmt.Sprintf("Bracket complete. HTML bracket report saved to %s.", outputDirectory))
				}
				refreshSavedTournaments()
			})
		}()
	}

	tournamentRunButton.OnTapped = func() {
		if tournamentRunning {
			return
		}
		validateInstallationPath()
		validateExecutablePath()
		if installationDir == "" {
			dialog.ShowInformation("Installation required", "Select the root folder of your Ikemen GO installation first.", window)
			return
		}
		if executablePath == "" {
			dialog.ShowInformation("Executable required", "Select the Ikemen GO executable you want to run.", window)
			return
		}
		if !gameSpeedModeDetected {
			dialog.ShowInformation("Unsupported Ikemen GO version", "IkemenRanking could not identify this installation's -speed implementation. Make sure you selected the root folder of the Ikemen GO installation.", window)
			return
		}

		participants := make([]string, 0, len(selected))
		for _, character := range characters {
			if selected[character] {
				participants = append(participants, character)
			}
		}
		if len(participants) < 2 {
			dialog.ShowInformation("Participants required", "Select at least two participants for the tournament.", window)
			return
		}
		ai, err := strconv.Atoi(strings.TrimSpace(aiLevel.Text))
		if err != nil || ai < 1 {
			dialog.ShowInformation("Invalid AI level", "AI level must be a whole number greater than 0.", window)
			return
		}
		rounds, err := strconv.Atoi(strings.TrimSpace(roundsToWin.Text))
		if err != nil || rounds < 1 {
			dialog.ShowInformation("Invalid rounds", "Rounds to win must be a whole number greater than 0.", window)
			return
		}
		if tournamentFormat.Selected == "Single elimination (brackets)" {
			startBracketTournament(participants, ai, rounds, "")
			return
		}
		plannedMatches, err := tournament.GenerateMatches(participants)
		if err != nil {
			dialog.ShowError(err, window)
			return
		}
		totalFightCount := len(plannedMatches)
		installationResultsDir, err := storage.EnsureInstallationResultsDir(installationDir)
		if err != nil {
			dialog.ShowError(err, window)
			return
		}
		outputDirectory, err := storage.EnsureTournamentFormatDir(installationResultsDir, "round-robin")
		if err != nil {
			dialog.ShowError(err, window)
			return
		}

		database, err := storage.OpenResultsDatabase(outputDirectory)
		if err != nil {
			dialog.ShowError(err, window)
			return
		}
		existingTournaments, err := database.ListTournaments(context.Background(), storage.TournamentRoundRobin)
		if err != nil {
			_ = database.Close()
			dialog.ShowError(err, window)
			return
		}
		for _, existing := range existingTournaments {
			if existing.Status == storage.TournamentInProgress {
				_ = database.Close()
				dialog.ShowInformation("Tournament already in progress",
					"An unfinished round-robin tournament is already saved. Its results will not be overwritten. Delete that tournament before starting another one.",
					window)
				return
			}
		}
		if len(existingTournaments) > 0 {
			_ = database.Close()
			dialog.ShowConfirm("Overwrite saved tournament?",
				"A completed round-robin tournament already exists. Starting a new one will replace its saved results and report.",
				func(confirmed bool) {
					if !confirmed { return }
					replacementDB, openErr := storage.OpenResultsDatabase(outputDirectory)
					if openErr != nil { dialog.ShowError(openErr, window); return }
					for _, existing := range existingTournaments {
						if deleteErr := replacementDB.DeleteTournament(context.Background(), existing.ID); deleteErr != nil {
							_ = replacementDB.Close()
							dialog.ShowError(deleteErr, window)
							return
						}
					}
					_ = replacementDB.Close()
					tournamentRunButton.OnTapped()
				}, window)
			return
		}
		database, err = storage.OpenResultsDatabase(outputDirectory)
		if err != nil { dialog.ShowError(err, window); return }
		initialState, err := json.Marshal(map[string]any{"total_matchups": totalFightCount, "completed_matchups": 0})
		if err != nil {
			_ = database.Close()
			dialog.ShowError(err, window)
			return
		}
		savedTournament, err := database.CreateTournament(context.Background(), storage.Tournament{
			Format: storage.TournamentRoundRobin,
			Name: fmt.Sprintf("Round-robin %s", time.Now().Format("2006-01-02 15:04")),
			Status: storage.TournamentInProgress,
			Participants: participants,
			State: initialState,
		})
		if err != nil {
			_ = database.Close()
			dialog.ShowError(err, window)
			return
		}

		config := tournament.Config{
			InstallationDir: installationDir,
			TournamentID: savedTournament.ID,
			ExecutablePath: executablePath,
			Participants: participants,
			AILevel: ai,
			RoundsToWin: rounds,
			Stage: stagePaths[stage.Selected],
			GameSpeed: gameSpeedValues[gameSpeed.Selected],
			GameSpeedMode: gameSpeedMode,
			RetryOnCrash: retryCrashes.Checked,
			ConcurrentMatches: parseConcurrentMatches(concurrentMatches.Selected),
		}
		replay := replayPreviouslyCompleted.Checked
		releaseInstallation, lockErr := tournament.AcquireInstallationRun(installationDir)
		if lockErr != nil {
			_ = database.DeleteTournament(context.Background(), savedTournament.ID)
			_ = database.Close()
			dialog.ShowInformation("Installation already in use", lockErr.Error(), window)
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		tournamentCancel = cancel
		pauseController := &tournament.PauseController{}
		tournamentPause = pauseController
		tournamentRunning = true
		tournamentRunButton.Disable()
		cancelTournamentButton.Show()
		pauseTournamentButton.Show()
		resumeTournamentButton.Hide()
		resumeTournamentButton.Disable()
		tournamentProgress.SetValue(0)
		tournamentProgressLabel.SetText("Tournament progress: starting...")
		rankingSummary.SetText("Tournament is running.")
		status.SetText("Tournament started.")

		go func() {
			defer releaseInstallation()
			defer database.Close()
			lastProgress := tournament.Progress{Total: totalFightCount}
			var progressExportErr error
			records, runErr := tournament.RunPersistentWithControl(ctx, config, database, replay, ikemen.RunMatch, func(progress tournament.Progress) {
				lastProgress = progress
				// The fight has already been persisted when this callback runs.
				// Persist lifecycle metadata so an interrupted process retains accurate progress.
				// Fight results are persisted individually by the runner. The
				// aggregate lifecycle snapshot is updated in batches to avoid a
				// second SQLite write for every matchup in a million-fight event.
				if progress.Completed%50 == 0 || progress.Completed == progress.Total {
					if state, stateErr := json.Marshal(map[string]any{
						"total_matchups": totalFightCount,
						"completed_matchups": progress.Completed,
						"played_matchups": progress.Played,
						"skipped_matchups": progress.Skipped,
					}); stateErr != nil {
						progressExportErr = errors.Join(progressExportErr, stateErr)
					} else if current, loadErr := database.GetTournament(context.Background(), savedTournament.ID); loadErr != nil {
						progressExportErr = errors.Join(progressExportErr, loadErr)
					} else {
						current.State = state
						if updateErr := database.UpdateTournament(context.Background(), current); updateErr != nil {
							progressExportErr = errors.Join(progressExportErr, updateErr)
						}
					}
				}
				// Reports are generated once at completion. Rebuilding a report
				// every N fights would repeatedly scan an ever-growing database
				// and make million-match tournaments asymptotically slower.
				// Update the visible progress after every completed matchup. The
				// runner serializes these callbacks even when fights run in parallel.
				fyne.Do(func() {
					if progress.Total > 0 {
						tournamentProgress.SetValue(float64(progress.Completed) / float64(progress.Total))
					}
					tournamentProgressLabel.SetText(fmt.Sprintf(
						" Tournament progress: %d/%d processed — played %d, skipped %d. %s vs %s",
						progress.Completed, progress.Total, progress.Played, progress.Skipped,
						progress.Match.Player1, progress.Match.Player2,
					))
				})
			}, pauseController, func() {
				fyne.Do(func() {
					status.SetText("Tournament paused. Resume to continue.")
					resumeTournamentButton.Enable()
				})
			})

			// Persist lifecycle status and progress before refreshing the report.
			state, stateErr := json.Marshal(map[string]any{
				"total_matchups": totalFightCount,
				"completed_matchups": len(records),
				"played_matchups": lastProgress.Played,
				"skipped_matchups": lastProgress.Skipped,
			})
			updatedTournament, loadTournamentErr := database.GetTournament(context.Background(), savedTournament.ID)
			var lifecycleErr error
			if stateErr != nil {
				lifecycleErr = stateErr
			} else if loadTournamentErr != nil {
				lifecycleErr = loadTournamentErr
			} else {
				updatedTournament.State = state
				if runErr == nil {
					updatedTournament.Status = storage.TournamentCompleted
				}
				lifecycleErr = database.UpdateTournament(context.Background(), updatedTournament)
			}
			standings, finalExportErr := exportGlobalRanking(context.Background(), database, outputDirectory, savedTournament.ID)
			exportErr := errors.Join(progressExportErr, finalExportErr, lifecycleErr)

			fyne.Do(func() {
				defer cancel()
				tournamentCancel = nil
				tournamentPause = nil
				tournamentRunning = false
				tournamentRunButton.Enable()
				cancelTournamentButton.Hide()
				pauseTournamentButton.Hide()
				resumeTournamentButton.Hide()

				var summary strings.Builder
				summary.WriteString("Position  Character  Points  W-L-D\n")
				for _, standing := range standings {
					summary.WriteString(fmt.Sprintf(
						"%d. %s  %d  %d-%d-%d\n",
						standing.Position, standing.Character, standing.Points,
						standing.Wins, standing.Losses, standing.Draws,
					))
				}
				rankingSummary.SetText(summary.String())
				if totalFightCount > 0 {
					tournamentProgress.SetValue(float64(len(records)) / float64(totalFightCount))
				}
				tournamentProgressLabel.SetText(fmt.Sprintf(
					"Tournament progress: %d/%d matchups have saved results. Played %d, skipped %d.",
					len(records), totalFightCount, lastProgress.Played, lastProgress.Skipped,
				))

				completionMessage := ""
				if runErr != nil {
					completionMessage = fmt.Sprintf(
						"Tournament stopped with %d/%d saved results. Played %d, skipped %d.",
						len(records), totalFightCount, lastProgress.Played, lastProgress.Skipped,
					)
				} else {
					completionMessage = fmt.Sprintf(
						"Tournament complete. Played %d fights and skipped %d previously completed matchups.",
						lastProgress.Played, lastProgress.Skipped,
					)
				}
				if exportErr != nil {
					status.SetText(completionMessage)
					dialog.ShowError(fmt.Errorf("tournament data could not be fully exported: %w", exportErr), window)
				} else {
					status.SetText(fmt.Sprintf("%s HTML report and CSV files saved to %s.", completionMessage, outputDirectory))
				}
				if runErr != nil {
					dialog.ShowError(runErr, window)
				}
			})
		}()
	}

	matchPanel := newSectionCard(
		"Match configuration",
		"Configure the fights played during the tournament",
		container.NewVBox(
		widget.NewLabel("Choose Random to select a stage at random."),
		container.NewGridWithColumns(4,
			container.NewVBox(widget.NewLabel("AI level"), aiLevel),
			container.NewVBox(widget.NewLabel("Rounds to win"), roundsToWin),
			container.NewVBox(widget.NewLabel("Stage"), stage),
			container.NewVBox(widget.NewLabel("Game speed"), gameSpeed),
			container.NewVBox(widget.NewLabel("Parallel matches"), concurrentMatches),
		),
		gameSpeedInfo,
		widget.NewLabel("Only normal and faster speeds are available. Options depend on the detected Ikemen GO version."),
		widget.NewLabel("Each parallel match starts a separate Ikemen GO process. Higher values use more CPU, memory and GPU resources."),
		),
	)

	tournamentPanel := newSectionCard(
		"Tournament execution",
		"Track progress, pause or cancel the current run",
		container.NewVBox(
		tournamentProgressLabel,
		tournamentProgress,
		container.NewHBox(tournamentRunButton, pauseTournamentButton, resumeTournamentButton, cancelTournamentButton),
		rankingSummary,
		),
	)
	characterListArea := newSectionCard(
		"Character roster",
		"Select characters from the loaded Ikemen GO installation",
		container.NewVBox(
			characterCount,
			container.NewGridWrap(fyne.NewSize(1000, 360), characterList),
		),
	)
	pageContent := container.NewVBox(
		header,
		selectionPanel,
		characterListArea,
		matchPanel,
		tournamentSettingsPanel,
		savedTournamentsPanel,
		tournamentPanel,
	)
	window.SetContent(container.NewVScroll(pageContent))
	return window
}



func parseConcurrentMatches(value string) int {
	count, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || count < 1 { return 1 }
	if count > 64 { return 64 }
	return count
}

 // exportGlobalRanking regenerates all reports from every current saved matchup.
 // It is called after each completed fight and once again when a run finishes.
func exportGlobalRanking(ctx context.Context, database *storage.Database, outputDirectory, tournamentID string) ([]ranking.Standing, error) {
	records, err := database.ListTournamentAllFights(ctx, tournamentID)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string)
	for _, record := range records {
		for _, name := range []string{record.Match.Player1, record.Match.Player2} {
			key := strings.ToLower(name)
			if _, exists := names[key]; !exists {
				names[key] = name
			}
		}
	}
	participants := make([]string, 0, len(names))
	for _, name := range names {
		participants = append(participants, name)
	}
	sort.Strings(participants)

	outcomes := make([]ranking.MatchOutcome, 0, len(records))
	for _, record := range records {
		outcomes = append(outcomes, ranking.MatchOutcome{
			Player1: record.Match.Player1,
			Player2: record.Match.Player2,
			Winner: record.Result.Winner,
			IsDraw: record.Result.IsDraw,
		})
	}
	standings, err := ranking.Calculate(participants, outcomes)
	if err != nil {
		return nil, err
	}

	var exportErr error
	if err := storage.ExportMatchResultsCSV(filepath.Join(outputDirectory, "ikemen-ranking-matches.csv"), records); err != nil {
		exportErr = errors.Join(exportErr, err)
	}
	if err := storage.ExportStandingsCSV(filepath.Join(outputDirectory, "ikemen-ranking-standings.csv"), standings); err != nil {
		exportErr = errors.Join(exportErr, err)
	}
	if err := storage.ExportRankingHTML(filepath.Join(outputDirectory, "ikemen-ranking-report.html"), storage.RankingReport{
		GeneratedAt: time.Now(),
		Standings: standings,
		Matches: records,
	}); err != nil {
		exportErr = errors.Join(exportErr, err)
	}
	return standings, exportErr
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
