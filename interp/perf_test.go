package interp

import (
	"testing"

	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/parser"
)

func benchProg(src string) func() {
	prog := parser.New(lexer.New(src)).ParseProgram()
	return func() { New().Run(prog) }
}

func BenchmarkFib(b *testing.B) {
	run := benchProg(`func fib(n int) int { if n < 2 { return n; } return fib(n-1)+fib(n-2); } print(fib(25));`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		run()
	}
}

func BenchmarkLoop(b *testing.B) {
	run := benchProg(`var i=0; var s=0; while i<200000 { s=s+i; i=i+1; } print(s);`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		run()
	}
}
