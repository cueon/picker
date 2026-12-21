package situation

import (
	"strings"

	"golang.org/x/text/unicode/norm"

	"picker/domain/ranking"
)

// A topic is a checklist made on the spot for a word nobody wrote a situation
// for ("고양이", "신생아"): the shoppable categories the word leads to. It is
// only as good as the categories behind it, so too few of them is not a topic.
const (
	MinTopicItems = 3
	MaxTopicItems = 5
	TopicID       = "topic"
	// BasisQuestions marks a topic found through the questions GenRank asked the AI services.
	BasisQuestions = "questions"
	// BasisNearest marks a topic made of the closest categories when nothing fitted well.
	BasisNearest = "nearest"
)

// stopWords are the words of a question that say nothing about the topic.
var stopWords = map[string]bool{
	"필요한": true, "필요해": true, "필요": true, "것": true, "거": true, "뭐": true, "뭘": true, "어떤": true,
	"추천": true, "준비": true, "준비물": true, "처음": true, "키우는데": true, "키우는": true, "키우기": true,
	"키워요": true, "시작": true, "하는데": true, "할때": true, "알려줘": true, "찾아줘": true, "좀": true,
	"사려면": true, "살때": true, "살": true, "뭐가": true, "있어요": true, "있을까": true,
	"입문": true, "용품": true, "꾸미기": true, "좋은": true, "해줘": true, "추천해": true, "줘": true,
}

// endings that are cut off a word to get to the noun: "이사하는데" -> "이사".
var endings = []string{"꾸미기", "하는데", "하려면", "하는", "하기", "할때", "에서", "으로", "하고", "를", "을", "이", "가", "은", "는", "도", "로", "에"}

// TopicWords lists the words of a query worth looking up as a topic, best first:
// the words that are not filler, each with its endings cut off. Spaces and case
// do not matter. At most three come back, so one question cannot cost many lookups.
func TopicWords(query string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(w string) {
		if len([]rune(w)) >= 2 && !stopWords[w] && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	for _, field := range strings.Fields(strings.ToLower(norm.NFKC.String(query))) {
		field = strings.Trim(field, "?!.,~")
		if stopWords[field] {
			continue
		}
		stripped := false
		for _, e := range endings {
			// A one-letter particle is only cut from a longer word, or "고양이" would lose its "이".
			if len([]rune(e)) == 1 && len([]rune(field)) < 4 {
				continue
			}
			if rest := strings.TrimSuffix(field, e); rest != field && len([]rune(rest)) >= 2 {
				add(rest)
				stripped = true
				break
			}
		}
		if !stripped {
			add(field)
		}
	}
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

// TopicItems picks the shoppable categories of a topic: products with a ranking,
// each once, and the narrower ones when a category and its parent both came back.
// It returns nothing when there are fewer than MinTopicItems.
func TopicItems(cats []ranking.CategoryRef) []SituationItem {
	return TopicItemsMin(cats, MinTopicItems)
}

// TopicItemsMin is TopicItems with its own least number of items; the nearest
// categories are taken even when there is only one.
func TopicItemsMin(cats []ranking.CategoryRef, min int) []SituationItem {
	var products []ranking.CategoryRef
	seen := map[string]bool{}
	for _, c := range cats {
		if strings.HasPrefix(c.Key, "products-") && c.Brands > 0 && !seen[c.Key] {
			seen[c.Key] = true
			products = append(products, c)
		}
	}
	parents := map[string]bool{}
	for _, c := range products {
		parents[c.Parent] = true
	}
	var items []SituationItem
	for _, c := range products {
		if parents[c.Key] {
			continue
		}
		items = append(items, SituationItem{Label: c.Name, Category: c.Key})
		if len(items) == MaxTopicItems {
			break
		}
	}
	if len(items) < min || len(items) == 0 {
		return nil
	}
	return items
}

// NewTopic is the checklist for a topic word; basis says how it was found, or is empty.
func NewTopic(word, basis string, items []SituationItem) Situation {
	return Situation{
		ID:    TopicID,
		Name:  word,
		Desc:  word + "에 관련된 물건",
		Items: items,
		Topic: true,
		Basis: basis,
	}
}
