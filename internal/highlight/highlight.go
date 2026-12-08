package highlight

import (
	"crypto/sha256"
	"encoding/hex"
	"image/color"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/justintout/kerf/internal/config"
)

// TokenRole is a theme-independent semantic syntax category.
type TokenRole uint8

const (
	RolePlain TokenRole = iota
	RoleKeyword
	RoleString
	RoleComment
	RoleNumber
	RoleFunction
	RoleType
	RoleOperator
	RoleTag
	RoleAttr
)

// Token represents a single syntax-highlighted run inside a code line.
type Token struct {
	Text string
	Role TokenRole
}

// Line is a sequence of syntax tokens on a single source line.
type Line struct {
	Tokens []Token
}

// ColorForRole maps a semantic TokenRole to the active theme palette.
func ColorForRole(th config.Theme, role TokenRole) color.NRGBA {
	switch role {
	case RoleKeyword:
		return th.SynKeyword
	case RoleString:
		return th.SynString
	case RoleComment:
		return th.SynComment
	case RoleNumber:
		return th.SynNumber
	case RoleFunction:
		return th.SynFunction
	case RoleType:
		return th.SynType
	case RoleOperator:
		return th.SynOperator
	case RoleTag:
		return th.SynTag
	case RoleAttr:
		return th.SynAttr
	default:
		return th.Fg
	}
}

// Tokenize synchronously tokenizes code for language into styled lines.
func Tokenize(language, code string) []Line {
	if code == "" {
		return nil
	}
	var lexer chroma.Lexer
	if language != "" {
		lexer = lexers.Get(language)
	}
	if lexer == nil {
		return plainLines(code)
	}
	lexer = chroma.Coalesce(lexer)
	iter, err := lexer.Tokenise(nil, code)
	if err != nil {
		return plainLines(code)
	}

	var lines []Line
	var cur []Token
	for tok := iter(); tok != chroma.EOF; tok = iter() {
		role := classify(tok.Type)
		parts := strings.Split(tok.Value, "\n")
		for i, part := range parts {
			if part != "" {
				cur = append(cur, Token{Text: part, Role: role})
			}
			if i < len(parts)-1 {
				lines = append(lines, Line{Tokens: cur})
				cur = nil
			}
		}
	}
	if len(cur) > 0 || len(lines) == 0 {
		lines = append(lines, Line{Tokens: cur})
	}
	return lines
}

func plainLines(code string) []Line {
	raw := strings.Split(code, "\n")
	lines := make([]Line, len(raw))
	for i, l := range raw {
		lines[i] = Line{Tokens: []Token{{Text: l, Role: RolePlain}}}
	}
	return lines
}

func classify(t chroma.TokenType) TokenRole {
	switch {
	case t.InCategory(chroma.Comment):
		return RoleComment
	case t.InSubCategory(chroma.LiteralString) || t == chroma.LiteralString:
		return RoleString
	case t.InSubCategory(chroma.LiteralNumber) || t == chroma.LiteralNumber:
		return RoleNumber
	case t.InCategory(chroma.Keyword):
		if t == chroma.KeywordType {
			return RoleType
		}
		return RoleKeyword
	case t.InCategory(chroma.Operator):
		return RoleOperator
	case t == chroma.NameFunction || t == chroma.NameFunctionMagic || t == chroma.NameBuiltin:
		return RoleFunction
	case t == chroma.NameClass || t == chroma.NameNamespace || t == chroma.NameException:
		return RoleType
	case t == chroma.NameTag:
		return RoleTag
	case t == chroma.NameAttribute || t == chroma.NameDecorator:
		return RoleAttr
	default:
		return RolePlain
	}
}

// Cache performs lazy, asynchronous syntax highlighting so Frame 1 never stalls.
type Cache struct {
	mu      sync.RWMutex
	entries map[string][]Line
	pending map[string]bool
	onReady func()
}

// NewCache creates an async syntax highlight cache. onReady is invoked whenever
// a background highlight completes (e.g. window.Invalidate).
func NewCache(onReady func()) *Cache {
	return &Cache{
		entries: make(map[string][]Line),
		pending: make(map[string]bool),
		onReady: onReady,
	}
}

// Get returns cached highlighted lines if ready. Otherwise it schedules async
// tokenization and returns nil so the caller can paint fast monochrome fallback on Frame 1.
func (c *Cache) Get(language, code string) []Line {
	if language == "" || code == "" {
		return nil
	}
	key := cacheKey(language, code)

	c.mu.RLock()
	if lines, ok := c.entries[key]; ok {
		c.mu.RUnlock()
		return lines
	}
	alreadyPending := c.pending[key]
	c.mu.RUnlock()

	if alreadyPending {
		return nil
	}

	c.mu.Lock()
	if lines, ok := c.entries[key]; ok {
		c.mu.Unlock()
		return lines
	}
	if c.pending[key] {
		c.mu.Unlock()
		return nil
	}
	c.pending[key] = true
	c.mu.Unlock()

	go func() {
		lines := Tokenize(language, code)
		c.mu.Lock()
		c.entries[key] = lines
		delete(c.pending, key)
		c.mu.Unlock()
		if c.onReady != nil {
			c.onReady()
		}
	}()
	return nil
}

func cacheKey(language, code string) string {
	h := sha256.New()
	h.Write([]byte(strings.ToLower(language)))
	h.Write([]byte{0})
	h.Write([]byte(code))
	return hex.EncodeToString(h.Sum(nil)[:12])
}
