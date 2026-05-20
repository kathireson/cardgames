package ace

import (
	"encoding/json"
	"fmt"
	"time"

	"cardgames/internal/game"
)

// Engine implements game.GameEngine for the ACE card game.
type Engine struct{}

// NewEngine creates a new ACE game engine.
func NewEngine() *Engine {
	return &Engine{}
}

func (e *Engine) Type() string            { return "ace" }
func (e *Engine) MinPlayers() int         { return 3 }
func (e *Engine) MaxPlayers() int         { return 6 }
func (e *Engine) RankingStrategy() string { return "least_penalty" }

// InitGame initializes a new ACE game.
func (e *Engine) InitGame(players []string) (game.GameState, error) {
	if len(players) < 3 || len(players) > 6 {
		return nil, fmt.Errorf("ACE game requires 3-6 players")
	}

	state := &State{
		Players:     make([]*Player, len(players)),
		Phase:       "playing",
		CurrentTurn: 0,
		Discards:    []DiscardEntry{},
		Log:         []LogEntry{},
	}

	for i, username := range players {
		state.Players[i] = &Player{
			Username:       username,
			Hand:           []game.Card{},
			AceAssignments: []string{},
			Connected:      true,
		}
	}

	e.startNewMatch(state)
	return state, nil
}

// startNewMatch starts a new match (dealing a new round of cards).
func (e *Engine) startNewMatch(state *State) {
	deck := game.Shuffle(game.NewDeck())
	numPlayers := len(state.Players)

	// Clear player hands
	for _, p := range state.Players {
		p.Hand = []game.Card{}
	}

	// Deal all 52 cards round-robin
	for i, card := range deck {
		playerIdx := i % numPlayers
		state.Players[playerIdx].Hand = append(state.Players[playerIdx].Hand, card)
	}

	// Find the player holding Ace of Spades (ID: "A♠")
	startingPlayerIdx := 0
	found := false
	for pIdx, p := range state.Players {
		for _, c := range p.Hand {
			if c.ID == "A♠" {
				startingPlayerIdx = pIdx
				found = true
				break
			}
		}
		if found {
			break
		}
	}

	state.CurrentTurn = startingPlayerIdx
	state.CurrentSuit = ""
	state.Discards = []DiscardEntry{}
	state.Phase = "playing"
	state.Loser = ""
	state.AssignedAce = ""

	addLog(state, "🃏 New match started! Shuffled and dealt 52 cards.")
	addLog(state, fmt.Sprintf("▶ %s holds the Ace of Spades and starts the trick.", state.Players[startingPlayerIdx].Username))
}

// Helper to add a log entry
func addLog(state *State, msg string) {
	state.Log = append([]LogEntry{{Msg: msg, Ts: time.Now().UnixMilli()}}, state.Log...)
	if len(state.Log) > 20 {
		state.Log = state.Log[:20]
	}
}

// getHighestDiscard returns the player who discarded the highest weighted card in the trick.
func getHighestDiscard(discards []DiscardEntry) (string, game.Card) {
	if len(discards) == 0 {
		return "", game.Card{}
	}
	highest := discards[0]
	highestKey := game.SortCardSortKey(highest.Card)
	for _, d := range discards[1:] {
		key := game.SortCardSortKey(d.Card)
		if key > highestKey {
			highest = d
			highestKey = key
		}
	}
	return highest.Player, highest.Card
}

// playerPlayedInTrick checks if a player has discarded in the current trick.
func playerPlayedInTrick(state *State, username string) bool {
	for _, d := range state.Discards {
		if d.Player == username {
			return true
		}
	}
	return false
}

// getAceName returns a string name for an Ace symbol.
func getAceName(ace string) string {
	switch ace {
	case "♠":
		return "Spades"
	case "♦":
		return "Diamonds"
	case "♣":
		return "Clubs"
	case "♥":
		return "Hearts"
	}
	return ace
}

// HandleAction processes a player action.
func (e *Engine) HandleAction(gs game.GameState, player string, action game.Action) (game.GameState, []game.Event, error) {
	state := gs.(*State)

	switch action.Type {
	case "discard":
		if state.Phase != "playing" {
			return nil, nil, fmt.Errorf("cannot discard: game is in phase %s", state.Phase)
		}

		// Verify it is the player's turn
		if state.Players[state.CurrentTurn].Username != player {
			return nil, nil, fmt.Errorf("not your turn")
		}

		cardID, ok := action.Payload["card_id"].(string)
		if !ok {
			return nil, nil, fmt.Errorf("discard action requires 'card_id' payload")
		}

		// Find card in player's hand
		currentPlayer := state.Players[state.CurrentTurn]
		cardIdx := -1
		for i, c := range currentPlayer.Hand {
			if c.ID == cardID {
				cardIdx = i
				break
			}
		}
		if cardIdx == -1 {
			return nil, nil, fmt.Errorf("card not found in hand")
		}
		discardedCard := currentPlayer.Hand[cardIdx]

		// Validate suit following
		if state.CurrentSuit != "" {
			if discardedCard.Suit != state.CurrentSuit {
				// Player played a different suit. Check if they have the active suit in hand.
				hasMatchingSuit := false
				for _, c := range currentPlayer.Hand {
					if c.Suit == state.CurrentSuit {
						hasMatchingSuit = true
						break
					}
				}
				if hasMatchingSuit {
					return nil, nil, fmt.Errorf("must follow suit (%s) if you have it", state.CurrentSuit)
				}
			}
		}

		// Remove card from hand
		currentPlayer.Hand = append(currentPlayer.Hand[:cardIdx], currentPlayer.Hand[cardIdx+1:]...)

		// Record the discard
		state.Discards = append(state.Discards, DiscardEntry{
			Player: player,
			Card:   discardedCard,
		})

		addLog(state, fmt.Sprintf("%s discarded %s%s", player, discardedCard.Rank, discardedCard.Suit))

		// Check if this card represents a cut
		isCut := false
		if state.CurrentSuit != "" && discardedCard.Suit != state.CurrentSuit {
			isCut = true
		}

		// Set suit if this was the first card of the trick
		if state.CurrentSuit == "" {
			state.CurrentSuit = discardedCard.Suit
		}

		events := []game.Event{}

		if isCut {
			// Resolve Cut: winner of trick receives all discarded cards.
			// Exclude the player who cut the round (the last discard entry) from the highest card calculation.
			winner, winningCard := getHighestDiscard(state.Discards[:len(state.Discards)-1])
			addLog(state, fmt.Sprintf("✂️ %s cut the trick with %s%s!", player, discardedCard.Rank, discardedCard.Suit))

			var winnerPlayer *Player
			var winnerIdx int
			for idx, p := range state.Players {
				if p.Username == winner {
					winnerPlayer = p
					winnerIdx = idx
					break
				}
			}

			// Add discarded cards to winner's hand
			for _, d := range state.Discards {
				winnerPlayer.Hand = append(winnerPlayer.Hand, d.Card)
			}

			addLog(state, fmt.Sprintf("📥 %s played the highest card (%s%s) and received all %d discarded cards.", winner, winningCard.Rank, winningCard.Suit, len(state.Discards)))

			// Clear trick state
			state.Discards = []DiscardEntry{}
			state.CurrentSuit = ""

			// Winner of the trick starts the next trick
			state.CurrentTurn = winnerIdx

			// Check for match completion
			if ended, matchEvents := e.checkMatchEnd(state); ended {
				events = append(events, matchEvents...)
			}
			return state, events, nil
		}

		// Calculate how many players had cards at the start of this trick
		startedCount := 0
		for _, p := range state.Players {
			if len(p.Hand) > 0 || playerPlayedInTrick(state, p.Username) {
				startedCount++
			}
		}

		// Check if the trick is complete
		if len(state.Discards) == startedCount {
			// Resolve Trick Completion (no cut): cards are removed from play
			winner, winningCard := getHighestDiscard(state.Discards)
			addLog(state, fmt.Sprintf("🗑️ Trick completed. %s played the highest card (%s%s). Discarded cards removed from play.", winner, winningCard.Rank, winningCard.Suit))

			// Clear trick state
			state.Discards = []DiscardEntry{}
			state.CurrentSuit = ""

			// Winner starts the next trick
			var winnerIdx int
			for idx, p := range state.Players {
				if p.Username == winner {
					winnerIdx = idx
					break
				}
			}
			state.CurrentTurn = winnerIdx

			// If the winner of the trick now has 0 cards, find the next player with cards
			if len(state.Players[state.CurrentTurn].Hand) == 0 {
				e.advanceTurn(state)
			}

			// Check for match completion
			if ended, matchEvents := e.checkMatchEnd(state); ended {
				events = append(events, matchEvents...)
			} else {
				// Log who starts the next trick
				addLog(state, fmt.Sprintf("▶ %s starts the next trick.", state.Players[state.CurrentTurn].Username))
			}

			return state, events, nil
		}

		// Trick is not complete. Advance turn to the next player with cards.
		e.advanceTurn(state)
		return state, events, nil

	case "new_match":
		if state.Phase != "match_ended" {
			return nil, nil, fmt.Errorf("cannot start a new match unless the previous match has ended")
		}
		e.startNewMatch(state)
		return state, []game.Event{}, nil

	default:
		return nil, nil, fmt.Errorf("unknown action type: %s", action.Type)
	}
}

// advanceTurn moves the CurrentTurn to the next player who has cards in hand.
func (e *Engine) advanceTurn(state *State) {
	numPlayers := len(state.Players)
	nextTurn := (state.CurrentTurn + 1) % numPlayers
	for i := 0; i < numPlayers; i++ {
		if len(state.Players[nextTurn].Hand) > 0 {
			state.CurrentTurn = nextTurn
			return
		}
		nextTurn = (nextTurn + 1) % numPlayers
	}
}

// checkMatchEnd checks if the match has finished (only one player holds cards).
func (e *Engine) checkMatchEnd(state *State) (bool, []game.Event) {
	activePlayers := []*Player{}
	for _, p := range state.Players {
		if len(p.Hand) > 0 {
			activePlayers = append(activePlayers, p)
		}
	}

	// Match ends if only 1 player has cards left
	if len(activePlayers) == 1 {
		loserPlayer := activePlayers[0]
		state.Loser = loserPlayer.Username

		// Assign next Ace
		nextAce := ""
		switch len(loserPlayer.AceAssignments) {
		case 0:
			nextAce = "♠"
		case 1:
			nextAce = "♦"
		case 2:
			nextAce = "♣"
		case 3:
			nextAce = "♥"
		}

		loserPlayer.AceAssignments = append(loserPlayer.AceAssignments, nextAce)
		state.AssignedAce = nextAce

		// Find the match winner (first player to shed all cards, or just pick another active player as placeholder)
		winner := ""
		for _, p := range state.Players {
			if p.Username != state.Loser {
				winner = p.Username // Default to any non-loser
				break
			}
		}
		// If we can find someone with 0 cards, choose them
		for _, p := range state.Players {
			if len(p.Hand) == 0 && p.Username != state.Loser {
				winner = p.Username
				break
			}
		}

		// Prepare leaderboard scores
		scores := make([]ScoreInfo, len(state.Players))
		for idx, p := range state.Players {
			scores[idx] = ScoreInfo{
				Name:   p.Username,
				Points: len(p.AceAssignments), // Less points is better in "least_penalty"
			}
		}

		events := []game.Event{}

		if len(loserPlayer.AceAssignments) == 4 {
			// Tournament ends
			state.Phase = "ended"
			addLog(state, fmt.Sprintf("🏆 TOURNAMENT OVER! %s accumulated all 4 ACEs (♠, ♦, ♣, ♥) and is the ultimate loser!", state.Loser))

			events = append(events, game.Event{
				Type: "round_over", // This triggers leaderboard recording in room manager
				Payload: MatchOverPayload{
					Loser:          state.Loser,
					AssignedAce:    nextAce,
					AceAssignments: loserPlayer.AceAssignments,
					Scores:         scores,
				},
			})
			events = append(events, game.Event{
				Type: "game_over",
				Payload: map[string]interface{}{
					"loser":  state.Loser,
					"winner": winner,
				},
			})
		} else {
			// Match ends, but tournament continues
			state.Phase = "match_ended"
			addLog(state, fmt.Sprintf("⚠️ Match ended! %s holds all remaining cards and is assigned the Ace of %s.", state.Loser, getAceName(nextAce)))

			events = append(events, game.Event{
				Type: "round_over",
				Payload: MatchOverPayload{
					Loser:          state.Loser,
					AssignedAce:    nextAce,
					AceAssignments: loserPlayer.AceAssignments,
					Scores:         scores,
				},
			})
		}

		return true, events
	}

	return false, nil
}

func (e *Engine) MarshalState(gs game.GameState) ([]byte, error) {
	return json.Marshal(gs)
}

func (e *Engine) UnmarshalState(data []byte) (game.GameState, error) {
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

func (e *Engine) PlayerView(gs game.GameState, player string) interface{} {
	state := gs.(*State)
	var yourHand []game.Card
	yourIndex := -1

	playerInfos := make([]PlayerInfo, len(state.Players))
	for i, p := range state.Players {
		playerInfos[i] = PlayerInfo{
			Username:       p.Username,
			HandSize:       len(p.Hand),
			AceAssignments: p.AceAssignments,
			Connected:      p.Connected,
			IsYou:          p.Username == player,
		}
		if p.Username == player {
			yourHand = p.Hand
			yourIndex = i
		}
	}

	currentPlayerName := ""
	if state.CurrentTurn >= 0 && state.CurrentTurn < len(state.Players) {
		currentPlayerName = state.Players[state.CurrentTurn].Username
	}

	return PlayerView{
		Players:       playerInfos,
		YourHand:      yourHand,
		CurrentTurn:   state.CurrentTurn,
		CurrentPlayer: currentPlayerName,
		CurrentSuit:   state.CurrentSuit,
		Discards:      state.Discards,
		Log:           state.Log,
		Phase:         state.Phase,
		Loser:         state.Loser,
		AssignedAce:   state.AssignedAce,
		YourIndex:     yourIndex,
	}
}
