package main

import "testing"

// TestBideval_LCGDeterministic 评测集必须完全可复现：同种子两次序列逐项一致。
func TestBideval_LCGDeterministic(t *testing.T) {
	a, b := lcg(42), lcg(42)
	for i := 0; i < 100; i++ {
		if x, y := a(), b(); x != y {
			t.Fatalf("第 %d 项不一致：%d != %d", i, x, y)
		}
	}
}

// TestBideval_SeedChangesSequence 不同种子必须产生不同序列，避免评测集恒等。
func TestBideval_SeedChangesSequence(t *testing.T) {
	a, b := lcg(42), lcg(43)
	same := true
	for i := 0; i < 20; i++ {
		if a() != b() {
			same = false
			break
		}
	}
	if same {
		t.Fatal("不同种子产生了相同序列")
	}
}
