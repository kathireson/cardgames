package rummy

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"cardgames/internal/game"
)

const (
	cardsPerHand = 7
	maxPlayers   = 6
	minPlayers   = 2
)

// Engine implements game.GameEngine for Rummy.
type Engine struct{}

func NewEngine() *Engine { return &Engine{} }

func (e *Engine) Type() string            { return "rummy" }
func (e *Engine) MinPlayers() int          { return minPlayers }
func (e *Engine) MaxPlayers() int          { return maxPlayers }
func (e *Engine) RankingStrategy() string  { return "least_penalty" }

func (e *Engine) InitGame(players []string) (game.GameState, error) {
	if len(players) < minPlayers || len(players) > maxPlayers {
		return nil, fmt.Errorf("rummy requires %d-%d players", minPlayers, maxPlayers)
	}

	deck := game.Shuffle(game.NewDeck())
	state := &State{
		Players:     make([]*Player, len(players)),
		Phase:       "playing",
		CurrentTurn: 0,
		Melds:       [][]game.Card{},
		Log:         []LogEntry{},
	}

	// Deal cards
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

	// Set up discard pile with first card from deck
	state.DiscardPile = []game.Card{deck[0]}
	state.Deck = deck[1:]

	addLog(state, "🃏 Game started! Good luck everyone.")
	addLog(state, fmt.Sprintf("▶ %s's turn", state.Players[0].Username))

	return state, nil
}

func (e *Engine) HandleAction(gs game.GameState, player string, action game.Action) (game.GameState, []game.Event, error) {
	state := gs.(*State)
	switch action.Type {
	case "draw_deck":
		return drawFromDeck(state, player)
	case "draw_discard":
		return drawFromDiscard(state, player)
	case "discard":
		cardID, _ := action.Payload["card_id"].(string)
		return discard(state, player, cardID)
	case "lay_meld":
		cardIDsRaw, _ := action.Payload["card_ids"].([]interface{})
		cardIDs := make([]string, len(cardIDsRaw))
		for i, v := range cardIDsRaw {
			cardIDs[i], _ = v.(string)
		}
		return layMeld(state, player, cardIDs)
	case "declare":
		cardID, _ := action.Payload["discard_card_id"].(string)
		return declare(state, player, cardID)
	case "new_round":
		return newRound(state, player)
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

	return PlayerView{
		Phase:         state.Phase,
		Players:       playerInfos,
		YourHand:      yourHand,
		DiscardTop:    discardTop,
		DeckSize:      len(state.Deck),
		CurrentTurn:   state.CurrentTurn,
		CurrentPlayer: currentPlayer,
		DrawnThisTurn: state.DrawnThisTurn,
		Melds:         state.Melds,
		Log:           state.Log,
		YourIndex:     yourIndex,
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

func handPoints(hand []game.Card) int {
	sum := 0
	for _, c := range hand {
		sum += game.RankValue[c.Rank]
	}
	return sum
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
		// Reshuffle discard except top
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

	addLog(state, fmt.Sprintf("%s discarded %s%s", p.Username, card.Rank, card.Suit))

	state.CurrentTurn = (state.CurrentTurn + 1) % len(state.Players)
	addLog(state, fmt.Sprintf("▶ %s's turn", state.Players[state.CurrentTurn].Username))

	return state, nil, nil
}

func layMeld(state *State, username string, cardIDs []string) (game.GameState, []game.Event, error) {
	p := currentPlayer(state)
	if p == nil || p.Username != username {
		return nil, nil, fmt.Errorf("not your turn")
	}
	if !state.DrawnThisTurn {
		return nil, nil, fmt.Errorf("must draw before laying melds")
	}

	cards := make([]game.Card, 0, len(cardIDs))
	for _, id := range cardIDs {
		idx := findCardIndex(p.Hand, id)
		if idx == -1 {
			return nil, nil, fmt.Errorf("card %s not in hand", id)
		}
		cards = append(cards, p.Hand[idx])
	}

	if !isValidMeld(cards) {
		return nil, nil, fmt.Errorf("not a valid meld (need a set or run of 3+)")
	}

	// Remove from hand
	idSet := make(map[string]bool)
	for _, id := range cardIDs {
		idSet[id] = true
	}
	newHand := make([]game.Card, 0, len(p.Hand)-len(cardIDs))
	for _, c := range p.Hand {
		if !idSet[c.ID] {
			newHand = append(newHand, c)
		}
	}
	p.Hand = newHand
	state.Melds = append(state.Melds, cards)

	meldType := "set"
	if isValidRun(cards) {
		meldType = "run"
	}
	meldStr := ""
	for _, c := range cards {
		meldStr += c.Rank + c.Suit + " "
	}
	addLog(state, fmt.Sprintf("%s laid a %s: %s", p.Username, meldType, meldStr))

	return state, nil, nil
}

func declare(state *State, username, discardCardID string) (game.GameState, []game.Event, error) {
	p := currentPlayer(state)
	if p == nil || p.Username != username {
		return nil, nil, fmt.Errorf("not your turn")
	}
	if !state.DrawnThisTurn {
		return nil, nil, fmt.Errorf("must draw first")
	}

	idx := findCardIndex(p.Hand, discardCardID)
	if idx == -1 {
		return nil, nil, fmt.Errorf("card not found")
	}

	discardCard := p.Hand[idx]
	if !canDeclare(p.Hand, discardCard) {
		return nil, nil, fmt.Errorf("cannot declare — remaining cards don't form valid melds")
	}

	// Remove discard card from hand
	p.Hand = removeCard(p.Hand, idx)
	state.DiscardPile = append(state.DiscardPile, discardCard)

	// Calculate scores
	state.Phase = "ended"
	scores := make([]ScoreInfo, len(state.Players))
	for i, pl := range state.Players {
		pts := 0
		if pl.Username != username {
			pts = handPoints(pl.Hand)
		}
		scores[i] = ScoreInfo{Name: pl.Username, Points: pts, Hand: pl.Hand}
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

	// Rotate dealer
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

// ── Meld Validation ──

func isValidSet(cards []game.Card) bool {
	if len(cards) < 3 || len(cards) > 4 {
		return false
	}
	rank := cards[0].Rank
	suits := make(map[string]bool)
	for _, c := range cards {
		if c.Rank != rank {
			return false
		}
		suits[c.Suit] = true
	}
	return len(suits) == len(cards)
}

func isValidRun(cards []game.Card) bool {
	if len(cards) < 3 {
		return false
	}
	suit := cards[0].Suit
	for _, c := range cards {
		if c.Suit != suit {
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
			return false
		}
	}
	return true
}

func isValidMeld(cards []game.Card) bool {
	return isValidSet(cards) || isValidRun(cards)
}

func canDeclare(hand []game.Card, discardCard game.Card) bool {
	remaining := make([]game.Card, 0, len(hand)-1)
	for _, c := range hand {
		if c.ID != discardCard.ID {
			remaining = append(remaining, c)
		}
	}
	return tryFormMelds(remaining)
}

func tryFormMelds(cards []game.Card) bool {
	if len(cards) == 0 {
		return true
	}
	for size := 3; size <= min(len(cards), 4); size++ {
		combos := getCombinations(cards[1:], size-1)
		for _, combo := range combos {
			meld := append([]game.Card{cards[0]}, combo...)
			if isValidMeld(meld) {
				idSet := make(map[string]bool)
				for _, c := range meld {
					idSet[c.ID] = true
				}
				rest := make([]game.Card, 0)
				for _, c := range cards {
					if !idSet[c.ID] {
						rest = append(rest, c)
					}
				}
				if tryFormMelds(rest) {
					return true
				}
			}
		}
	}
	return false
}

func getCombinations(arr []game.Card, k int) [][]game.Card {
	if k == 0 {
		return [][]game.Card{{}}
	}
	if len(arr) < k {
		return nil
	}
	first := arr[0]
	rest := arr[1:]
	var result [][]game.Card
	for _, combo := range getCombinations(rest, k-1) {
		withFirst := append([]game.Card{first}, combo...)
		result = append(result, withFirst)
	}
	result = append(result, getCombinations(rest, k)...)
	return result
}
