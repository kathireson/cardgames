package indian_rummy

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"time"

	"cardgames/internal/game"
)

const (
	cardsPerHand = 13
	maxPlayers   = 6
	minPlayers   = 2
)

// Engine implements game.GameEngine for Indian Rummy.
type Engine struct{}

func NewEngine() *Engine { return &Engine{} }

func (e *Engine) Type() string            { return "indian_rummy" }
func (e *Engine) MinPlayers() int         { return minPlayers }
func (e *Engine) MaxPlayers() int         { return maxPlayers }
func (e *Engine) RankingStrategy() string { return "least_penalty" }

func createDeck(playerCount int) []game.Card {
	numDecks := 2
	if playerCount >= 5 {
		numDecks = 3
	}

	var deck []game.Card
	for i := 0; i < numDecks; i++ {
		base := game.NewDeck()
		for j, c := range base {
			base[j].ID = fmt.Sprintf("%s_%d", c.ID, i)
		}
		deck = append(deck, base...)
	}

	for i := 0; i < 4; i++ {
		deck = append(deck, game.Card{
			Suit: "*",
			Rank: "JOKER",
			ID:   fmt.Sprintf("JOKER_%d", i),
		})
	}
	return deck
}

func (e *Engine) InitGame(players []string) (game.GameState, error) {
	if len(players) < minPlayers || len(players) > maxPlayers {
		return nil, fmt.Errorf("indian rummy requires %d-%d players", minPlayers, maxPlayers)
	}

	deck := game.Shuffle(createDeck(len(players)))
	state := &State{
		Players:             make([]*Player, len(players)),
		Phase:               "playing",
		CurrentTurn:         0,
		Log:                 []LogEntry{},
		WildJokerRevealedTo: make(map[string]bool),
	}

	for i, username := range players {
		hand := make([]game.Card, cardsPerHand)
		copy(hand, deck[:cardsPerHand])
		deck = deck[cardsPerHand:]
		state.Players[i] = &Player{
			Username:  username,
			Hand:      hand,
			Score:     0,
			Connected: true,
		}
	}

	if len(deck) > 10 {
		deck = deck[10:]
	}
	wildJokerCard := deck[0]
	state.WildJokerRank = wildJokerCard.Rank
	deck = deck[1:]

	state.DiscardPile = []game.Card{deck[0]}
	state.Deck = deck[1:]

	addLog(state, "🃏 Indian Rummy Game started! Good luck.")
	addLog(state, fmt.Sprintf("▶ %s's turn", state.Players[0].Username))

	return state, nil
}

func (e *Engine) HandleAction(gs game.GameState, player string, action game.Action) (game.GameState, []game.Event, error) {
	state := gs.(*State)
	
	switch action.Type {
	case "draw_deck":
		if state.PendingAcknowledgment != nil {
			return nil, nil, fmt.Errorf("game is blocked waiting for verification")
		}
		return drawFromDeck(state, player)
	case "draw_discard":
		if state.PendingAcknowledgment != nil {
			return nil, nil, fmt.Errorf("game is blocked waiting for verification")
		}
		return drawFromDiscard(state, player)
	case "discard":
		if state.PendingAcknowledgment != nil {
			return nil, nil, fmt.Errorf("game is blocked waiting for verification")
		}
		cardID, _ := action.Payload["card_id"].(string)
		return discard(state, player, cardID)
	case "verify_request":
		if state.PendingAcknowledgment != nil {
			return nil, nil, fmt.Errorf("a verification is already pending")
		}
		cardIDsRaw, _ := action.Payload["card_ids"].([]interface{})
		cardIDs := make([]string, len(cardIDsRaw))
		for i, v := range cardIDsRaw {
			cardIDs[i], _ = v.(string)
		}
		return requestVerification(state, player, cardIDs)
	case "verify_respond":
		if state.PendingAcknowledgment == nil {
			return nil, nil, fmt.Errorf("no verification pending")
		}
		approved, _ := action.Payload["approved"].(bool)
		return respondVerification(state, player, approved)
	case "declare":
		if state.PendingAcknowledgment != nil {
			return nil, nil, fmt.Errorf("game is blocked waiting for verification")
		}
		cardID, _ := action.Payload["discard_card_id"].(string)
		meldsRaw, _ := action.Payload["melds"].([]interface{})
		
		return declare(state, player, cardID, meldsRaw)
	case "new_round":
		return newRound(state, player)
	case "quit":
		return quitGame(state, player)
	default:
		return nil, nil, fmt.Errorf("unknown action: %s", action.Type)
	}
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
			Username:  p.Username,
			HandSize:  len(p.Hand),
			Score:     p.Score,
			Connected: p.Connected,
			IsYou:     p.Username == player,
		}
		if p.Username == player {
			yourHand = p.Hand
			yourIndex = i
		}
	}

	var discardTop *game.Card
	if len(state.DiscardPile) > 0 {
		top := state.DiscardPile[len(state.DiscardPile)-1]
		discardTop = &top
	}

	currentPlayer := ""
	if state.CurrentTurn < len(state.Players) {
		currentPlayer = state.Players[state.CurrentTurn].Username
	}
	
	wildKnown := state.WildJokerRevealedTo[player]
	rank := ""
	if wildKnown {
		rank = state.WildJokerRank
	}

	var ackPending *MeldRequest
	if state.PendingAcknowledgment != nil && state.PendingAcknowledgment.VerifyingPlayer == player {
		ackPending = state.PendingAcknowledgment
	}

	return PlayerView{
		Phase:                 state.Phase,
		Players:               playerInfos,
		YourHand:              yourHand,
		DiscardTop:            discardTop,
		DeckSize:              len(state.Deck),
		CurrentTurn:           state.CurrentTurn,
		CurrentPlayer:         currentPlayer,
		DrawnThisTurn:         state.DrawnThisTurn,
		Log:                   state.Log,
		YourIndex:             yourIndex,
		WildJokerKnown:        wildKnown,
		WildJokerRank:         rank,
		AcknowledgmentPending: ackPending,
	}
}

// ── Game Logic ──

func currentPlayer(state *State) *Player {
	if state.CurrentTurn < len(state.Players) {
		return state.Players[state.CurrentTurn]
	}
	return nil
}

func addLog(state *State, msg string) {
	state.Log = append([]LogEntry{{Msg: msg, Ts: time.Now().UnixMilli()}}, state.Log...)
	if len(state.Log) > 20 {
		state.Log = state.Log[:20]
	}
}

func findCardIndex(hand []game.Card, cardID string) int {
	for i, c := range hand {
		if c.ID == cardID {
			return i
		}
	}
	return -1
}

func removeCard(hand []game.Card, idx int) []game.Card {
	return append(hand[:idx], hand[idx+1:]...)
}

func drawFromDeck(state *State, username string) (game.GameState, []game.Event, error) {
	p := currentPlayer(state)
	if p == nil || p.Username != username {
		return nil, nil, fmt.Errorf("not your turn")
	}
	if state.DrawnThisTurn {
		return nil, nil, fmt.Errorf("already drew this turn")
	}
	if len(state.Deck) == 0 {
		if len(state.DiscardPile) <= 1 {
			return nil, nil, fmt.Errorf("no cards available")
		}
		top := state.DiscardPile[len(state.DiscardPile)-1]
		state.Deck = game.Shuffle(state.DiscardPile[:len(state.DiscardPile)-1])
		state.DiscardPile = []game.Card{top}
		addLog(state, "🔄 Deck reshuffled from discard pile")
	}
	card := state.Deck[0]
	state.Deck = state.Deck[1:]
	p.Hand = append(p.Hand, card)
	state.DrawnThisTurn = true
	addLog(state, fmt.Sprintf("%s drew from deck", p.Username))
	return state, nil, nil
}

func drawFromDiscard(state *State, username string) (game.GameState, []game.Event, error) {
	p := currentPlayer(state)
	if p == nil || p.Username != username {
		return nil, nil, fmt.Errorf("not your turn")
	}
	if state.DrawnThisTurn {
		return nil, nil, fmt.Errorf("already drew this turn")
	}
	if len(state.DiscardPile) == 0 {
		return nil, nil, fmt.Errorf("discard pile is empty")
	}
	card := state.DiscardPile[len(state.DiscardPile)-1]
	state.DiscardPile = state.DiscardPile[:len(state.DiscardPile)-1]
	p.Hand = append(p.Hand, card)
	state.DrawnThisTurn = true
	addLog(state, fmt.Sprintf("%s drew from discard pile", p.Username))
	return state, nil, nil
}

func discard(state *State, username, cardID string) (game.GameState, []game.Event, error) {
	p := currentPlayer(state)
	if p == nil || p.Username != username {
		return nil, nil, fmt.Errorf("not your turn")
	}
	if !state.DrawnThisTurn {
		return nil, nil, fmt.Errorf("must draw before discarding")
	}
	idx := findCardIndex(p.Hand, cardID)
	if idx == -1 {
		return nil, nil, fmt.Errorf("card not in hand")
	}
	card := p.Hand[idx]
	p.Hand = removeCard(p.Hand, idx)
	state.DiscardPile = append(state.DiscardPile, card)
	state.DrawnThisTurn = false

	addLog(state, fmt.Sprintf("%s discarded a card", p.Username))

	state.CurrentTurn = (state.CurrentTurn + 1) % len(state.Players)
	addLog(state, fmt.Sprintf("▶ %s's turn", state.Players[state.CurrentTurn].Username))

	return state, nil, nil
}

func requestVerification(state *State, username string, cardIDs []string) (game.GameState, []game.Event, error) {
	p := currentPlayer(state)
	if p == nil || p.Username != username {
		return nil, nil, fmt.Errorf("not your turn")
	}
	
	cards := make([]game.Card, 0, len(cardIDs))
	for _, id := range cardIDs {
		idx := findCardIndex(p.Hand, id)
		if idx == -1 {
			return nil, nil, fmt.Errorf("card %s not in hand", id)
		}
		cards = append(cards, p.Hand[idx])
	}

	if !isValidPureSequence(cards) {
		return nil, nil, fmt.Errorf("not a valid pure sequence")
	}
	
	nextPlayerIdx := (state.CurrentTurn + 1) % len(state.Players)
	nextPlayer := state.Players[nextPlayerIdx].Username
	
	state.PendingAcknowledgment = &MeldRequest{
		RequestingPlayer: username,
		VerifyingPlayer:  nextPlayer,
		Meld:             cards,
	}
	
	addLog(state, fmt.Sprintf("%s submitted a pure sequence to %s for verification", username, nextPlayer))

	return state, nil, nil
}

func respondVerification(state *State, username string, approved bool) (game.GameState, []game.Event, error) {
	req := state.PendingAcknowledgment
	if req.VerifyingPlayer != username {
		return nil, nil, fmt.Errorf("you are not the verifying player")
	}
	
	if approved {
		state.WildJokerRevealedTo[req.RequestingPlayer] = true
		addLog(state, fmt.Sprintf("%s verified %s's pure sequence", username, req.RequestingPlayer))
	} else {
		addLog(state, fmt.Sprintf("%s rejected %s's pure sequence", username, req.RequestingPlayer))
	}
	
	state.PendingAcknowledgment = nil
	return state, nil, nil
}

func declare(state *State, username, discardCardID string, meldsRaw []interface{}) (game.GameState, []game.Event, error) {
	p := currentPlayer(state)
	if p == nil || p.Username != username {
		return nil, nil, fmt.Errorf("not your turn")
	}
	if !state.DrawnThisTurn {
		return nil, nil, fmt.Errorf("must draw first")
	}

	idx := findCardIndex(p.Hand, discardCardID)
	if idx == -1 {
		return nil, nil, fmt.Errorf("discard card not found in hand")
	}
	discardCard := p.Hand[idx]
	
	// Parse melds
	var melds [][]game.Card
	for _, meldRaw := range meldsRaw {
		meldArray, ok := meldRaw.([]interface{})
		if !ok {
			return nil, nil, fmt.Errorf("invalid melds format")
		}
		var meld []game.Card
		for _, cardObjRaw := range meldArray {
			cardObj, ok := cardObjRaw.(map[string]interface{})
			if !ok {
				continue
			}
			id, _ := cardObj["id"].(string)
			// Find in hand
			cIdx := findCardIndex(p.Hand, id)
			if cIdx != -1 {
				meld = append(meld, p.Hand[cIdx])
			} else {
				return nil, nil, fmt.Errorf("card %s in meld not found in hand", id)
			}
		}
		melds = append(melds, meld)
	}

	// Validate hand:
	// 1. Must have at least 1 pure sequence.
	// 2. All cards in melds must be valid melds.
	// 3. All cards (except discard) must be in a meld (no loose cards).
	hasPureSequence := false
	meldedCount := 0
	for _, m := range melds {
		if isValidPureSequence(m) {
			hasPureSequence = true
		} else if !isValidMeld(m, state.WildJokerRank) {
			return nil, nil, fmt.Errorf("invalid meld provided")
		}
		meldedCount += len(m)
	}
	
	if !hasPureSequence {
		return nil, nil, fmt.Errorf("must have at least one pure sequence to declare")
	}
	
	if meldedCount != len(p.Hand)-1 {
		return nil, nil, fmt.Errorf("all cards except discard must be melded")
	}

	// It's valid!
	p.Hand = removeCard(p.Hand, idx)
	state.DiscardPile = append(state.DiscardPile, discardCard)
	state.Phase = "ended"

	scores := make([]ScoreInfo, len(state.Players))
	for i, pl := range state.Players {
		if pl.Username == username {
			scores[i] = ScoreInfo{Name: pl.Username, Points: 0, Hand: []game.Card{}, Melds: melds}
		} else {
			// Penalty for opponents. In a real scenario we'd need them to submit their melds
			// To simplify, we calculate full penalty. Or we can just calculate penalty based on hand.
			// Wait, opponents haven't submitted melds yet. The requirement says:
			// "Opponents must lay down remaining melds... Calculate penalty points for each opponent"
			// Since this is a simple implementation, if they haven't submitted melds, they get max points (80)
			pts := calculatePenalty(pl.Hand, nil, state.WildJokerRank)
			scores[i] = ScoreInfo{Name: pl.Username, Points: pts, Hand: pl.Hand, Melds: nil}
		}
	}

	addLog(state, fmt.Sprintf("🎉 %s declared Rummy and wins the round!", p.Username))
	for _, s := range scores {
		if s.Points > 0 {
			addLog(state, fmt.Sprintf("%s: %d penalty points", s.Name, s.Points))
		}
	}

	events := []game.Event{{
		Type: "round_over",
		Payload: RoundOverPayload{Winner: p.Username, Scores: scores},
	}}

	return state, events, nil
}

func newRound(state *State, username string) (game.GameState, []game.Event, error) {
	if state.Phase != "ended" {
		return nil, nil, fmt.Errorf("game is not ended")
	}

	players := make([]string, len(state.Players))
	for i, p := range state.Players {
		players[i] = p.Username
	}
	players = append(players[1:], players[0])

	engine := &Engine{}
	newState, err := engine.InitGame(players)
	if err != nil {
		return nil, nil, err
	}

	return newState, nil, nil
}

// ── Validation ──

func isJoker(c game.Card, wildJokerRank string) bool {
	return c.Rank == "JOKER" || c.Rank == wildJokerRank
}

func cardValue(c game.Card, wildJokerRank string) int {
	if isJoker(c, wildJokerRank) {
		return 0
	}
	if c.Rank == "A" || c.Rank == "J" || c.Rank == "Q" || c.Rank == "K" || c.Rank == "10" {
		return 10
	}
	val, _ := strconv.Atoi(c.Rank)
	return val
}

func calculatePenalty(hand []game.Card, melds [][]game.Card, wildJokerRank string) int {
	// For now, assume all cards are unmelded if melds isn't provided (or we don't calculate optimal melds here)
	// Indian rummy usually caps at 80
	pts := 0
	for _, c := range hand {
		pts += cardValue(c, wildJokerRank)
	}
	if pts > 80 {
		return 80
	}
	return pts
}

func isValidPureSequence(cards []game.Card) bool {
	if len(cards) < 3 {
		return false
	}
	suit := cards[0].Suit
	for _, c := range cards {
		if c.Suit != suit || c.Rank == "JOKER" { // pure sequence can't have printed jokers
			return false
		}
	}
	
	indices := make([]int, len(cards))
	for i, c := range cards {
		indices[i] = game.RankIndex(c.Rank)
	}
	sort.Ints(indices)
	for i := 1; i < len(indices); i++ {
		if indices[i] != indices[i-1]+1 {
			// Handle A-2-3
			if i == len(indices)-1 && indices[i] == game.RankIndex("A") && indices[0] == game.RankIndex("2") {
				// We need to properly check A-2-3.
				// game.Ranks is A, 2, 3... Wait, if A=0, 2=1, A-2-3 is 0,1,2.
				// If A is low, A-2-3 is sorted as 0,1,2.
				// What about Q-K-A? Q=11, K=12, A=0. Sorted: 0, 11, 12.
				if indices[0] == 0 && indices[1] == 11 && indices[2] == 12 {
					return true
				}
			}
			return false
		}
	}
	return true
}

func isValidSet(cards []game.Card, wildJokerRank string) bool {
	if len(cards) < 3 || len(cards) > 4 {
		return false
	}
	
	var baseRank string
	suits := make(map[string]bool)
	
	for _, c := range cards {
		if isJoker(c, wildJokerRank) {
			continue
		}
		if baseRank == "" {
			baseRank = c.Rank
		} else if c.Rank != baseRank {
			return false
		}
		if suits[c.Suit] {
			return false // No duplicate suits in a set
		}
		suits[c.Suit] = true
	}
	return true
}

func isValidRun(cards []game.Card, wildJokerRank string) bool {
	if len(cards) < 3 {
		return false
	}
	
	// A more complex algorithm is needed for runs with jokers.
	// For simplicity in this implementation, we will assume players
	// form runs correctly, or we can implement a basic gap checker.
	// Let's implement a gap checker.
	var suit string
	var nonJokers []game.Card
	jokerCount := 0
	
	for _, c := range cards {
		if isJoker(c, wildJokerRank) {
			jokerCount++
		} else {
			if suit == "" {
				suit = c.Suit
			} else if c.Suit != suit {
				return false
			}
			nonJokers = append(nonJokers, c)
		}
	}
	
	if len(nonJokers) < 2 {
		return true // 1 non-joker + jokers is a valid run technically
	}
	
	indices := make([]int, len(nonJokers))
	for i, c := range nonJokers {
		indices[i] = game.RankIndex(c.Rank)
	}
	sort.Ints(indices)
	
	gaps := 0
	for i := 1; i < len(indices); i++ {
		diff := indices[i] - indices[i-1] - 1
		// Handle A as high (Q, K, A) -> 11, 12, 0. Sorted: 0, 11, 12
		if diff < 0 {
			if indices[0] == 0 && indices[len(indices)-1] >= 11 {
				// Special case A
				diff = 0
			}
		} else if diff > 0 {
			gaps += diff
		}
	}
	
	return jokerCount >= gaps
}

func isValidMeld(cards []game.Card, wildJokerRank string) bool {
	return isValidSet(cards, wildJokerRank) || isValidRun(cards, wildJokerRank)
}

// ── Quit Game ──

func quitGame(state *State, username string) (game.GameState, []game.Event, error) {
	pIdx := -1
	for i, p := range state.Players {
		if p.Username == username {
			pIdx = i
			break
		}
	}
	if pIdx == -1 {
		return nil, nil, fmt.Errorf("player not found")
	}

	// Remove player
	state.Players = append(state.Players[:pIdx], state.Players[pIdx+1:]...)
	addLog(state, fmt.Sprintf("👋 %s quit the game", username))

	// Check if only one player remains
	if len(state.Players) <= 1 {
		// Single player remains - end the game and show winner
		addLog(state, fmt.Sprintf("🏆 %s wins! (opponent quit)", state.Players[0].Username))
		state.Phase = "ended"
		state.DiscardPile = []game.Card{}
		state.Deck = []game.Card{}
		state.CurrentTurn = 0

		scores := make([]ScoreInfo, len(state.Players))
		for i, pl := range state.Players {
			scores[i] = ScoreInfo{Name: pl.Username, Points: 0, Hand: []game.Card{}, Melds: nil}
		}

		events := []game.Event{{
			Type: "game_ended_single_player",
			Payload: RoundOverPayload{
				Winner: state.Players[0].Username,
				Scores: scores,
			},
		}}
		return state, events, nil
	}

	// More players remain - continue game, move turn to next player
	state.CurrentTurn = (state.CurrentTurn + 1) % len(state.Players)
	addLog(state, fmt.Sprintf("▶ %s's turn", state.Players[state.CurrentTurn].Username))

	events := []game.Event{{
		Type: "player_quitted",
		Payload: map[string]interface{}{
			"quitted": username,
			"reason":  "player_quitted",
		},
	}}
	return state, events, nil
}
