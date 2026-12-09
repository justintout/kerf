package highlight

import (
	"sync"
	"testing"
	"time"
)

func TestTokenizeGo(t *testing.T) {
	code := "package main\n// greet\nfunc main() { println(\"hi\", 42) }"
	lines := Tokenize("go", code)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	hasKeyword := false
	hasComment := false
	hasString := false
	hasNumber := false
	for _, l := range lines {
		for _, tok := range l.Tokens {
			switch tok.Role {
			case RoleKeyword:
				hasKeyword = true
			case RoleComment:
				hasComment = true
			case RoleString:
				hasString = true
			case RoleNumber:
				hasNumber = true
			}
		}
	}
	if !hasKeyword || !hasComment || !hasString || !hasNumber {
		t.Fatalf("missing roles: kw=%v comment=%v str=%v num=%v", hasKeyword, hasComment, hasString, hasNumber)
	}
}

func TestAsyncCache(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	var once sync.Once
	cache := NewCache(func() {
		once.Do(wg.Done)
	})

	if got := cache.Get("go", "func f() {}"); got != nil {
		t.Fatalf("expected nil on cold cache miss")
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for async highlight")
	}

	if got := cache.Get("go", "func f() {}"); len(got) == 0 {
		t.Fatalf("expected cached lines after ready callback")
	}
}

func BenchmarkTokenizeGo(b *testing.B) {
	code := "package main\nimport \"fmt\"\nfunc fib(n int) int {\n\tif n <= 1 { return n }\n\treturn fib(n-1) + fib(n-2)\n}\nfunc main() { fmt.Println(fib(10)) }\n"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Tokenize("go", code)
	}
}
