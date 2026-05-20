package ace

import (
	"testing"

	"cardgames/internal/game"
)

func TestInitGame(t *testing.T) {
	engine := NewEngine()

	// Minimum players check
	_, err := engine.InitGame([]string{"Alice", "Bob"})
	if err == nil {
		t.Fatal("expected error with less than 3 players")
	}

	players := []string{"Alice", "Bob", "Charlie"}
	gs, err := engine.InitGame(players)
	if err != nil {
		t.Fatalf("failed to init game: %v", err)
	}

	state := gs.(*State)
	if len(state.Players) != 3 {
		t.Fatalf("expected 3 players, got %d", len(state.Players))
	}

	// 52 cards round-robin: 52 / 3 = 17, 17, 18
	totalCards := 0
	for _, p := range state.Players {
		totalCards += len(p.Hand)
		if len(p.Hand) < 17 || len(p.Hand) > 18 {
			t.Errorf("player %s has unexpected hand size: %d", p.Username, len(p.Hand))
		}
	}
	if totalCards != 52 {
		t.Fatalf("expected 52 cards total, got %d", totalCards)
	}

	// Verify starting turn is set to player holding A♠
	starter := state.Players[state.CurrentTurn]
	hasASpades := false
	for _, c := range starter.Hand {
		if c.ID == "A♠" {
			hasASpades = true
			break
		}
	}
	if !hasASpades {
		t.Errorf("starting player %s does not hold A♠", starter.Username)
	}
}

func TestHandleActionDiscardRules(t *testing.T) {
	engine := NewEngine()
	players := []string{"Alice", "Bob", "Charlie"}
	gs, _ := engine.InitGame(players)
	state := gs.(*State)

	// Mock hands to control testing scenario
	// Alice: 2♠, 3♠
	// Bob: 4♠, 5♦ (has no spades if we force it, but has matching suit here)
	// Charlie: K♠, A♦
	state.Players[0].Hand = []game.Card{
		{Suit: "♠", Rank: "2", ID: "2♠"},
		{Suit: "♠", Rank: "3", ID: "3♠"},
	}
	state.Players[1].Hand = []game.Card{
		{Suit: "♠", Rank: "4", ID: "4♠"},
		{Suit: "♦", Rank: "5", ID: "5♦"},
	}
	state.Players[2].Hand = []game.Card{
		{Suit: "♠", Rank: "K", ID: "K♠"},
		{Suit: "♦", Rank: "A", ID: "A♦"},
	}

	// Ensure Alice starts
	state.CurrentTurn = 0

	// Alice plays 2♠ (Starts the trick, sets CurrentSuit to "♠")
	var err error
	_, _, err = engine.HandleAction(state, "Alice", game.Action{
		Type: "discard",
		Payload: map[string]interface{}{
			"card_id": "2♠",
		},
	})
	if err != nil {
		t.Fatalf("Alice discard failed: %v", err)
	}

	if state.CurrentSuit != "♠" {
		t.Fatalf("expected current suit to be ♠, got %s", state.CurrentSuit)
	}
	if state.CurrentTurn != 1 {
		t.Fatalf("expected next turn to be Bob (1), got %d", state.CurrentTurn)
	}

	// Bob attempts to cut with 5♦ even though he has 4♠ (should fail)
	_, _, err = engine.HandleAction(state, "Bob", game.Action{
		Type: "discard",
		Payload: map[string]interface{}{
			"card_id": "5♦",
		},
	})
	if err == nil {
		t.Fatal("expected error when Bob fails to follow suit")
	}

	// Bob plays 4♠ (succeeds)
	_, _, err = engine.HandleAction(state, "Bob", game.Action{
		Type: "discard",
		Payload: map[string]interface{}{
			"card_id": "4♠",
		},
	})
	if err != nil {
		t.Fatalf("Bob discard failed: %v", err)
	}

	if state.CurrentTurn != 2 {
		t.Fatalf("expected next turn to be Charlie (2), got %d", state.CurrentTurn)
	}

	// Charlie plays K♠ (trick ends without cut, K♠ is highest card so Charlie wins and starts next trick)
	_, _, err = engine.HandleAction(state, "Charlie", game.Action{
		Type: "discard",
		Payload: map[string]interface{}{
			"card_id": "K♠",
		},
	})
	if err != nil {
		t.Fatalf("Charlie discard failed: %v", err)
	}

	// Discards should be cleared, current suit reset
	if len(state.Discards) != 0 {
		t.Errorf("expected discards to be cleared, got %d", len(state.Discards))
	}
	if state.CurrentSuit != "" {
		t.Errorf("expected current suit to be reset, got %s", state.CurrentSuit)
	}
	if state.CurrentTurn != 2 {
		t.Errorf("expected trick winner Charlie (2) to start next trick, got %d", state.CurrentTurn)
	}
}

func TestHandleActionCutResolution(t *testing.T) {
	engine := NewEngine()
	players := []string{"Alice", "Bob", "Charlie"}
	gs, _ := engine.InitGame(players)
	state := gs.(*State)

	// Mock hands:
	// Alice: Q♠
	// Bob: 5♦ (Bob has no spades!)
	// Charlie: K♠
	state.Players[0].Hand = []game.Card{{Suit: "♠", Rank: "Q", ID: "Q♠"}}
	state.Players[1].Hand = []game.Card{{Suit: "♦", Rank: "5", ID: "5♦"}}
	state.Players[2].Hand = []game.Card{{Suit: "♠", Rank: "K", ID: "K♠"}}

	state.CurrentTurn = 0

	// Alice plays Q♠
	_, _, _ = engine.HandleAction(state, "Alice", game.Action{
		Type: "discard",
		Payload: map[string]interface{}{
			"card_id": "Q♠",
		},
	})

	// Bob plays 5♦ (cut, because he has no spades in hand)
	_, _, err := engine.HandleAction(state, "Bob", game.Action{
		Type: "discard",
		Payload: map[string]interface{}{
			"card_id": "5♦",
		},
	})
	if err != nil {
		t.Fatalf("Bob cut play failed: %v", err)
	}

	// Since a cut occurred, the trick resolves immediately.
	// The highest card in the trick was Alice's Q♠ (weight 80, vs Bob's 5♦ weight 10).
	// So Alice receives all the trick cards (Q♠, 5♦).
	if len(state.Players[0].Hand) != 2 {
		t.Errorf("expected Alice to have 2 cards after cut, got %d", len(state.Players[0].Hand))
	}
	if len(state.Players[1].Hand) != 0 {
		t.Errorf("expected Bob to have 0 cards after cut, got %d", len(state.Players[1].Hand))
	}

	// Alice should start the next trick
	if state.CurrentTurn != 0 {
		t.Errorf("expected Alice (0) to start next trick after cut, got %d", state.CurrentTurn)
	}
}

func TestMatchAndTournamentEnd(t *testing.T) {
	engine := NewEngine()
	players := []string{"Alice", "Bob", "Charlie"}
	gs, _ := engine.InitGame(players)
	state := gs.(*State)

	// Force match ending: Alice and Bob have 0 cards, Charlie has 1 card.
	state.Players[0].Hand = []game.Card{}
	state.Players[1].Hand = []game.Card{}
	state.Players[2].Hand = []game.Card{{Suit: "♠", Rank: "2", ID: "2♠"}}

	state.Players[2].AceAssignments = []string{"♠", "♦", "♣"} // Charlie has 3 ACEs already

	// Resolve match
	ended, events := engine.checkMatchEnd(state)
	if !ended {
		t.Fatal("expected match to end")
	}

	if state.Phase != "ended" {
		t.Errorf("expected tournament phase to be ended, got %s", state.Phase)
	}
	if state.Loser != "Charlie" {
		t.Errorf("expected Charlie to be the loser, got %s", state.Loser)
	}

	hasGameOver := false
	for _, e := range events {
		if e.Type == "game_over" {
			hasGameOver = true
		}
	}
	if !hasGameOver {
		t.Errorf("expected game_over event")
	}
}

func TestHandleActionCutResolutionHighestWeightExcludeCutPlayer(t *testing.T) {
	engine := NewEngine()
	players := []string{"Alice", "Bob", "Charlie"}
	gs, _ := engine.InitGame(players)
	state := gs.(*State)

	// Mock hands:
	// Alice: 5♠ (Alice plays low matching card)
	// Bob: A♦ (Bob cuts the trick with high card)
	// Charlie: K♠
	state.Players[0].Hand = []game.Card{{Suit: "♠", Rank: "5", ID: "5♠"}}
	state.Players[1].Hand = []game.Card{{Suit: "♦", Rank: "A", ID: "A♦"}}
	state.Players[2].Hand = []game.Card{{Suit: "♠", Rank: "K", ID: "K♠"}}

	state.CurrentTurn = 0

	// Alice plays 5♠
	_, _, _ = engine.HandleAction(state, "Alice", game.Action{
		Type: "discard",
		Payload: map[string]interface{}{
			"card_id": "5♠",
		},
	})

	// Bob plays A♦ (cut, because he has no spades in hand)
	// Bob's card weight (110 for Ace) is higher than Alice's 5♠ (10).
	// But Bob is the cut player, so he must be EXCLUDED from the highest card check.
	// So Alice (the highest non-cut player) must get the cards!
	_, _, err := engine.HandleAction(state, "Bob", game.Action{
		Type: "discard",
		Payload: map[string]interface{}{
			"card_id": "A♦",
		},
	})
	if err != nil {
		t.Fatalf("Bob cut play failed: %v", err)
	}

	// Alice must have the cards (5♠ and A♦) added to her hand
	if len(state.Players[0].Hand) != 2 {
		t.Errorf("expected Alice to get the cut cards (hand size 2), got %d", len(state.Players[0].Hand))
	}
	if len(state.Players[1].Hand) != 0 {
		t.Errorf("expected Bob to have 0 cards, got %d", len(state.Players[1].Hand))
	}
	if state.CurrentTurn != 0 {
		t.Errorf("expected Alice (0) to start next trick, got %d", state.CurrentTurn)
	}
}

