package game

import "math/rand"

// Card represents a playing card.
type Card struct {
	Suit string `json:"suit"`
	Rank string `json:"rank"`
	ID   string `json:"id"`
}

var (
	Suits = []string{"♠", "♥", "♦", "♣"}
	Ranks = []string{"A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"}
	CardSortOrder = map[string]int{
		"A": 100, "K": 90, "Q": 80, "J": 70, "10": 60, "9": 50, "8": 40, "7": 30, "6": 20, "5": 10, "4": 5, "3": 1, "2": 0, "1": -1,
	}
	RankValue = map[string]int{
		"A": 1, "2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7,
		"8": 8, "9": 9, "10": 10, "J": 10, "Q": 10, "K": 10,
	}
)

// NewDeck creates a standard 52-card deck.
func NewDeck() []Card {
	deck := make([]Card, 0, 52)
	for _, suit := range Suits {
		for _, rank := range Ranks {
			deck = append(deck, Card{
				Suit: suit,
				Rank: rank,
				ID:   rank + suit,
			})
		}
	}
	return deck
}

// Shuffle randomizes a slice of cards in-place and returns it.
func Shuffle(cards []Card) []Card {
	rand.Shuffle(len(cards), func(i, j int) {
		cards[i], cards[j] = cards[j], cards[i]
	})
	return cards
}

// RankIndex returns the index of a rank in the standard ordering.
func RankIndex(rank string) int {
	for i, r := range Ranks {
		if r == rank {
			return i
		}
	}
	return -1
}

// SortCardSortKey returns the numerical key used for sorting cards in descending order of weight.
func SortCardSortKey(card Card) int {
	key, ok := CardSortOrder[card.Rank]
	if !ok {
		return 99999 // Assign a very low priority if rank is unknown
	}
	return key
}