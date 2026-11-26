// Package scriptrunner runs JavaScript inside a fresh, memory-limited QuickJS
// WebAssembly instance. Guests get no host filesystem, environment or sockets.
package scriptrunner

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

const MaxSource = 16 << 10
const MaxOutput = 128 << 10
const MaxInput = 64 << 10
const MaxState = 32 << 10
const MemoryPages = 512 // 32 MiB maximum guest linear memory, not host RSS.

type Request struct {
	Code  string          `json:"code"`
	Input json.RawMessage `json:"input"`
}
type Output struct {
	Data   json.RawMessage `json:"data"`
	Errors []string        `json:"errors"`
	State  json.RawMessage `json:"state,omitempty"`
}
type Result struct {
	Output       Output `json:"output"`
	Logs         string `json:"logs,omitempty"`
	ToolCalls    int    `json:"tool_calls"`
	Milliseconds int64  `json:"ms"`
	MemoryBytes  uint32 `json:"memory_bytes"`
}
type Client struct{}
type Tool func(context.Context, string, json.RawMessage) (any, error)

var executionSlots = make(chan struct{}, 2)

func (c *Client) Run(ctx context.Context, in Request, tool Tool) (*Result, error) {
	if len(in.Code) == 0 || len(in.Code) > MaxSource || len(in.Input) > MaxInput || !json.Valid(in.Input) {
		return nil, fmt.Errorf("脚本最多 16 KB，输入须为最多 64 KB 的 JSON")
	}
	select {
	case executionSlots <- struct{}{}:
		defer func() { <-executionSlots }()
	default:
		return nil, fmt.Errorf("脚本沙箱正忙，请稍后再试")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	start := time.Now()
	vm, err := newVM(ctx, tool)
	if err != nil {
		return nil, err
	}
	defer vm.close()
	encodedInput := string(in.Input)
	program := prelude + "\n" + in.Code + "\n" + `if(typeof run!=="function")throw new Error("请定义 run(data)");
Promise.resolve(run(` + encodedInput + `)).then(value=>{
 if(!value || typeof value!=="object" || !("data" in value) || !Array.isArray(value.errors) || value.errors.some(x=>typeof x!=="string")) throw new Error("run(data) 须返回 data 和 errors 字符串列表，可选 state");
 globalThis.__script_output=JSON.stringify(value);
},error=>{globalThis.__script_error=String(error);}).catch(error=>{globalThis.__script_error=String(error);});`
	vm.startBudget()
	if _, err := vm.eval(program); err != nil {
		return nil, vm.problem(err)
	}
	if _, err := vm.call("qjs_execute_pending_jobs", uint64(vm.rt)); err != nil {
		return nil, vm.problem(err)
	}
	value, err := vm.eval(`if(globalThis.__script_error)throw new Error(globalThis.__script_error); globalThis.__script_output`)
	if err != nil {
		return nil, vm.problem(err)
	}
	raw, err := vm.stringValue(value, MaxOutput)
	if err != nil {
		return nil, fmt.Errorf("脚本须返回最多 %d KiB 的 JSON 结果：%w", MaxOutput>>10, err)
	}
	var output Output
	if json.Unmarshal([]byte(raw), &output) != nil || output.Data == nil || output.Errors == nil || len(output.State) > MaxState {
		return nil, fmt.Errorf("脚本须返回 data、errors 列表和可选 state（最多 %d KiB）", MaxState>>10)
	}
	for _, problem := range vm.toolErrors {
		found := false
		for _, existing := range output.Errors {
			if existing == problem {
				found = true
				break
			}
		}
		if !found {
			output.Errors = append(output.Errors, problem)
		}
	}
	checked, _ := json.Marshal(output)
	if len(checked) > MaxOutput {
		return nil, fmt.Errorf("包含真实工具错误后的结果超过 %d KiB", MaxOutput>>10)
	}
	return &Result{Output: output, Logs: vm.logs.String(), ToolCalls: vm.calls, Milliseconds: time.Since(start).Milliseconds(), MemoryBytes: vm.module.Memory().Size()}, nil
}
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xc0 == 0x80 {
		n--
	}
	return s[:n]
}

const prelude = `
"use strict";
const tools=Object.freeze((()=>{
 const bridge=globalThis.__script_bridge;
 const call=(name,args)=>{
  const reply=JSON.parse(bridge(String(name),JSON.stringify(args)));
  if(reply.error)throw new Error(reply.error);
  return reply.result;
 };
 return {
  call,
  fetch_json:url=>call("fetch_json",{url}),
  fetch_text:url=>call("fetch_text",{url}),
  fetch_many:(urls,format="json")=>call("fetch_many",{urls,format}),
  github_updates:(repositories,days=3)=>call("github_updates",{repositories,days}),
  web_search:(query,topic="general",time_range="")=>call("web_search",{query,topic,time_range})
 };
})());
delete globalThis.__script_bridge;
`
