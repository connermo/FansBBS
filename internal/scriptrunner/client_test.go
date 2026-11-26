package scriptrunner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestJavaScriptSandbox(t *testing.T) {
	client := &Client{}
	result, err := client.Run(context.Background(), Request{Code: `function run(data){ return {data:data.value+2,errors:[],state:{n:1}}; }`, Input: json.RawMessage(`{"value":3}`)}, nil)
	if err != nil || string(result.Output.Data) != "5" || string(result.Output.State) != `{"n":1}` || result.MemoryBytes > MemoryPages*65536 {
		t.Fatalf("result %+v, error %v", result, err)
	}
	result, err = client.Run(context.Background(), Request{Code: `async function run(data){const r=await tools.fetch_json("https://example.org");return {data:r.n,errors:[]};}`, Input: json.RawMessage(`{}`)}, func(ctx context.Context, name string, args json.RawMessage) (any, error) {
		if name != "fetch_json" {
			t.Fatalf("unexpected %s", name)
		}
		return map[string]int{"n": 7}, nil
	})
	if err != nil || string(result.Output.Data) != "7" || result.ToolCalls != 1 {
		t.Fatalf("bridge %+v, %v", result, err)
	}
	// Host failures cannot be silently swallowed by generated JavaScript.
	result, err = client.Run(context.Background(), Request{Code: `function run(){try{tools.call("create_post",{});}catch(e){}return {data:1,errors:[]};}`, Input: json.RawMessage(`{}`)}, func(context.Context, string, json.RawMessage) (any, error) { return nil, fmt.Errorf("forbidden") })
	if err != nil || len(result.Output.Errors) != 1 || result.Output.Errors[0] != "forbidden" {
		t.Fatalf("hidden error %+v, %v", result, err)
	}
}
func TestNoAmbientAuthority(t *testing.T) {
	result, err := (&Client{}).Run(context.Background(), Request{Code: `function run(){return {data:[typeof process,typeof require,typeof fetch,typeof std,typeof os,typeof Deno],errors:[]};}`, Input: json.RawMessage(`{}`)}, nil)
	if err != nil || string(result.Output.Data) != `["undefined","undefined","undefined","undefined","undefined","undefined"]` {
		t.Fatalf("ambient access %+v, %v", result, err)
	}
	for _, code := range []string{
		`function run(){return {data:process.env,errors:[]};}`,
		`function run(){return {data:require("fs").readFileSync("/etc/passwd"),errors:[]};}`,
		`async function run(){const s=await import("std");return {data:s.loadFile("/etc/passwd"),errors:[]};}`,
		`function run(){return {data:new Uint8Array(256*1024*1024),errors:[]};}`,
		`function f(){return f();}function run(){return {data:f(),errors:[]};}`,
		`function run(){return {data:1};}`,
		`function run(){return new Promise(()=>{});}`,
		`bad syntax !!!`,
	} {
		if _, err := (&Client{}).Run(context.Background(), Request{Code: code, Input: json.RawMessage(`{}`)}, nil); err == nil {
			t.Fatalf("accepted %s", code)
		}
	}
	// Each execution gets fresh globals, even after traps/out-of-memory.
	_, err = (&Client{}).Run(context.Background(), Request{Code: `globalThis.secret=123;function run(){return {data:1,errors:[]};}`, Input: json.RawMessage(`{}`)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err = (&Client{}).Run(context.Background(), Request{Code: `function run(){return {data:typeof globalThis.secret,errors:[]};}`, Input: json.RawMessage(`{}`)}, nil)
	if err != nil || string(result.Output.Data) != `"undefined"` {
		t.Fatalf("cross-run state %+v, %v", result, err)
	}
}
func TestCancellationAndLimits(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := (&Client{}).Run(ctx, Request{Code: `function run(){while(true){}}`, Input: json.RawMessage(`{}`)}, nil)
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("runaway script: %v", err)
	}
	_, err = (&Client{}).Run(context.Background(), Request{Code: strings.Repeat("x", MaxSource+1), Input: json.RawMessage(`{}`)}, nil)
	if err == nil {
		t.Fatal("oversized source accepted")
	}
	_, err = (&Client{}).Run(context.Background(), Request{Code: `function run(){while(true){try{tools.fetch_json("https://example.org")}catch(e){}}}`, Input: json.RawMessage(`{}`)}, func(context.Context, string, json.RawMessage) (any, error) { return 1, nil })
	if err == nil || !strings.Contains(err.Error(), "40") {
		t.Fatalf("call budget: %v", err)
	}
	// Exercise the CPU-time watchdog without waiting ten seconds in a test.
	vm, err := newVM(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer vm.close()
	vm.budget = 20 * time.Millisecond
	vm.startBudget()
	if _, err := vm.eval(`while(true){}`); err == nil {
		t.Fatal("active execution budget not enforced")
	}
}
func BenchmarkJavaScriptSandbox(b *testing.B) {
	client := &Client{}
	in := Request{Code: `function run(data){return {data:data.value+1,errors:[]}}`, Input: json.RawMessage(`{"value":3}`)}
	if _, err := client.Run(context.Background(), in, nil); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := client.Run(context.Background(), in, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func TestConcurrentInstances(t *testing.T) {
	ready := make(chan struct{}, 2)
	release := make(chan struct{})
	failures := make(chan error, 2)
	for tenant := 1; tenant <= 2; tenant++ {
		go func(tenant int) {
			config, _ := json.Marshal(map[string]int{"tenant": tenant})
			result, err := (&Client{}).Run(context.Background(), Request{Code: `function run(data){globalThis.tenant=data.tenant;const result=tools.fetch_json("https://example.org");return {data:[tenant,result.tenant],errors:[]};}`, Input: config}, func(context.Context, string, json.RawMessage) (any, error) {
				ready <- struct{}{}
				<-release
				return map[string]int{"tenant": tenant}, nil
			})
			if err == nil && string(result.Output.Data) != fmt.Sprintf("[%d,%d]", tenant, tenant) {
				err = fmt.Errorf("cross-tenant result %s", result.Output.Data)
			}
			failures <- err
		}(tenant)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-ready:
		case <-time.After(10 * time.Second):
			close(release)
			t.Fatal("concurrent instances did not reach bridge")
		}
	}
	close(release)
	for i := 0; i < 2; i++ {
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
	}
}

func TestJavaScriptResultSize(t *testing.T) {
	client := &Client{}
	run := func(dataSize, stateSize int) (*Result, error) {
		code := fmt.Sprintf(`function run(){return {data:"x".repeat(%d),errors:[],state:"x".repeat(%d)};}`, dataSize, stateSize)
		return client.Run(context.Background(), Request{Code: code, Input: json.RawMessage(`{}`)}, nil)
	}
	const stateSize = 32<<10 - len(`""`)
	const dataSize = 128<<10 - stateSize - len(`{"data":"","errors":[],"state":""}`)
	result, err := run(dataSize, stateSize)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(result.Output)
	if err != nil || len(encoded) != 128<<10 || len(result.Output.State) != 32<<10 {
		t.Fatalf("output = %d bytes, state = %d bytes, error = %v", len(encoded), len(result.Output.State), err)
	}
	if _, err := run(dataSize+1, stateSize); err == nil || !strings.Contains(err.Error(), "128 KiB") {
		t.Fatalf("oversized output error = %v", err)
	}
	if _, err := run(0, stateSize+1); err == nil || !strings.Contains(err.Error(), "32 KiB") {
		t.Fatalf("oversized state error = %v", err)
	}
}
