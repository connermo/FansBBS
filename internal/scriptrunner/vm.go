package scriptrunner

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// The pinned, trusted engine is not supplied by users. See third_party/PROVENANCE.txt.
//
//go:embed quickjs.wasm
var engine []byte
var compiledCache = wazero.NewCompilationCache()
var compileOnce sync.Once
var compiledEngine wazero.CompiledModule
var compilerRuntime wazero.Runtime
var compileError error
var engineReady = make(chan struct{})
var engineConfig = wazero.NewRuntimeConfig().WithMemoryLimitPages(MemoryPages).WithCloseOnContextDone(true).WithCompilationCache(compiledCache).WithDebugInfoEnabled(false)

func prepareEngine(ctx context.Context) error {
	compileOnce.Do(func() {
		go func() {
			compilerRuntime = wazero.NewRuntimeWithConfig(context.Background(), engineConfig)
			compiledEngine, compileError = compilerRuntime.CompileModule(context.Background(), engine)
			close(engineReady)
		}()
	})
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-engineReady:
		return compileError
	}
}

type vm struct {
	ctx        context.Context
	cancel     context.CancelFunc
	runtime    wazero.Runtime
	module     api.Module
	rt, js     uint32
	tool       Tool
	calls      int
	toolErrors []string
	logs       strings.Builder
	budgetMu   sync.Mutex
	budget     time.Duration
	active     time.Time
	timer      *time.Timer
}

func newVM(ctx context.Context, tool Tool) (v *vm, err error) {
	ctx, cancel := context.WithCancel(ctx)
	v = &vm{ctx: ctx, cancel: cancel, tool: tool, budget: 10 * time.Second}
	allocated := v
	defer func() {
		if err != nil {
			allocated.close()
		}
	}()
	if err = prepareEngine(ctx); err != nil {
		return nil, fmt.Errorf("初始化脚本引擎失败：%w", err)
	}
	v.runtime = wazero.NewRuntimeWithConfig(ctx, engineConfig)
	// No FSConfig, env variables, args, stdin, stdout, network or preopened files.
	if _, err = wasi_snapshot_preview1.Instantiate(ctx, v.runtime); err != nil {
		return nil, err
	}
	if _, err = v.runtime.NewHostModuleBuilder("env").NewFunctionBuilder().WithFunc(v.hostLog).Export("host_log").NewFunctionBuilder().WithFunc(v.hostTool).Export("host_call_go").Instantiate(ctx); err != nil {
		return nil, err
	}
	v.module, err = v.runtime.InstantiateModule(ctx, compiledEngine, wazero.NewModuleConfig().WithName("").WithSysWalltime().WithSysNanotime())
	if err != nil {
		return nil, fmt.Errorf("初始化脚本实例失败：%w", err)
	}
	raw, err := v.call("qjs_new_runtime")
	if err != nil {
		return nil, err
	}
	v.rt = uint32(raw)
	if v.rt == 0 {
		return nil, fmt.Errorf("脚本运行时内存不足")
	}
	if _, err = v.call("qjs_set_memory_limit", raw, 16<<20); err != nil {
		return nil, err
	}
	if _, err = v.call("qjs_set_max_stack_size", raw, 256<<10); err != nil {
		return nil, err
	}
	raw, err = v.call("qjs_new_context", raw)
	if err != nil {
		return nil, err
	}
	v.js = uint32(raw)
	if v.js == 0 {
		return nil, fmt.Errorf("脚本上下文内存不足")
	}
	if _, err = v.call("qjs_std_add_console", raw); err != nil {
		return nil, err
	}
	name, err := v.writeString("__script_bridge")
	if err != nil {
		return nil, err
	}
	fn, err := v.call("qjs_new_c_function", uint64(v.js), 1, uint64(name), 2)
	if err != nil {
		return nil, err
	}
	global, err := v.call("qjs_get_global_object", uint64(v.js))
	if err != nil {
		return nil, err
	}
	if _, err = v.call("qjs_set_property", uint64(v.js), global, uint64(name), fn); err != nil {
		return nil, err
	}
	v.call("qjs_free_value", uint64(v.js), fn)
	v.call("qjs_free_value", uint64(v.js), global)
	return v, nil
}
func (v *vm) call(name string, args ...uint64) (uint64, error) {
	fn := v.module.ExportedFunction(name)
	if fn == nil {
		return 0, fmt.Errorf("脚本引擎缺少 %s", name)
	}
	values, err := fn.Call(v.ctx, args...)
	if err != nil {
		return 0, err
	}
	if len(values) == 0 {
		return 0, nil
	}
	return values[0], nil
}
func (v *vm) writeString(s string) (uint32, error) {
	p, err := v.call("qjs_alloc", uint64(len(s)+1))
	if err != nil || p == 0 {
		return 0, fmt.Errorf("脚本分配内存失败")
	}
	raw := append([]byte(s), 0)
	if !v.module.Memory().Write(uint32(p), raw) {
		return 0, fmt.Errorf("脚本内存写入越界")
	}
	return uint32(p), nil
}
func (v *vm) eval(code string) (uint32, error) {
	p, err := v.writeString(code)
	if err != nil {
		return 0, err
	}
	value, err := v.call("qjs_eval", uint64(v.js), uint64(p), uint64(len(code)), 0, 0)
	if err != nil {
		return 0, err
	}
	bad, err := v.call("qjs_is_exception", value)
	if err != nil {
		return 0, err
	}
	if bad != 0 {
		ex, e := v.call("qjs_get_exception", uint64(v.js))
		if e != nil {
			return 0, e
		}
		buf, e := v.call("qjs_alloc", 1201)
		if e != nil {
			return 0, e
		}
		n, e := v.call("qjs_get_error_message", uint64(v.js), ex, buf, 1200)
		if e != nil {
			return 0, e
		}
		data, ok := v.module.Memory().Read(uint32(buf), uint32(n))
		if !ok {
			return 0, fmt.Errorf("脚本异常")
		}
		return 0, fmt.Errorf("脚本执行失败：%s", string(data))
	}
	return uint32(value), nil
}
func (v *vm) stringValue(slot uint32, limit uint32) (string, error) {
	valid, err := v.call("qjs_is_string", uint64(slot))
	if err != nil || valid == 0 {
		return "", fmt.Errorf("没有返回字符串结果（Promise 可能未完成）")
	}
	lenPtr, err := v.call("qjs_alloc", 4)
	if err != nil {
		return "", err
	}
	ptr, err := v.call("qjs_to_cstring_len", uint64(v.js), uint64(slot), lenPtr)
	if err != nil {
		return "", err
	}
	n, ok := v.module.Memory().ReadUint32Le(uint32(lenPtr))
	if !ok || n > limit {
		return "", fmt.Errorf("字符串或结果超过限制")
	}
	data, ok := v.module.Memory().Read(uint32(ptr), n)
	if !ok {
		return "", fmt.Errorf("脚本内存读取越界")
	}
	out := string(data)
	v.call("qjs_free_cstring", uint64(v.js), ptr)
	return out, nil
}
func (v *vm) jsString(s string) uint32 {
	p, err := v.writeString(s)
	if err != nil {
		return 0
	}
	value, err := v.call("qjs_new_string_len", uint64(v.js), uint64(p), uint64(len(s)))
	if err != nil {
		return 0
	}
	return uint32(value)
}
func (v *vm) hostLog(ctx context.Context, m api.Module, ptr, n uint32) {
	remaining := 8192 - v.logs.Len()
	if remaining <= 0 {
		return
	}
	n = min(n, uint32(remaining))
	if raw, ok := m.Memory().Read(ptr, n); ok {
		v.logs.Write(raw)
	}
}
func (v *vm) hostTool(ctx context.Context, m api.Module, js, fn uint32, argc int32, argv uint32) uint32 {
	v.pauseBudget()
	defer v.startBudget()
	v.calls++
	if v.calls > 40 {
		v.cancel()
		return 0
	} // Hard stop: JS cannot swallow the limit.
	var value any
	var err error
	if fn != 1 || js != v.js || argc != 2 {
		err = fmt.Errorf("无效工具桥接参数")
	} else {
		first, ok := m.Memory().ReadUint32Le(argv)
		second, ok2 := m.Memory().ReadUint32Le(argv + 4)
		if !ok || !ok2 {
			err = fmt.Errorf("工具参数越界")
		} else {
			name, e := v.stringValue(first, 64)
			arguments, e2 := v.stringValue(second, MaxInput)
			if e != nil || e2 != nil || !json.Valid([]byte(arguments)) {
				err = fmt.Errorf("工具参数须为有效 JSON")
			} else if v.tool == nil {
				err = fmt.Errorf("本次不允许调用工具")
			} else {
				value, err = v.tool(ctx, name, json.RawMessage(arguments))
			}
		}
	}
	reply := map[string]any{"result": value}
	if err != nil {
		problem := clip(err.Error(), 600)
		v.toolErrors = append(v.toolErrors, problem)
		reply = map[string]any{"error": problem}
	}
	raw, e := json.Marshal(reply)
	if e != nil || len(raw) > 190000 {
		problem := "工具结果过大，请缩小查询范围"
		v.toolErrors = append(v.toolErrors, problem)
		raw, _ = json.Marshal(map[string]string{"error": problem})
	}
	return v.jsString(string(raw))
}
func (v *vm) startBudget() {
	v.budgetMu.Lock()
	defer v.budgetMu.Unlock()
	if v.ctx.Err() != nil {
		return
	}
	if v.budget <= 0 {
		v.cancel()
		return
	}
	v.active = time.Now()
	v.timer = time.AfterFunc(v.budget, v.cancel)
}
func (v *vm) pauseBudget() {
	v.budgetMu.Lock()
	defer v.budgetMu.Unlock()
	if v.timer != nil {
		v.timer.Stop()
		v.timer = nil
		if !v.active.IsZero() {
			v.budget -= time.Since(v.active)
			v.active = time.Time{}
		}
	}
}
func (v *vm) problem(err error) error {
	if v.calls > 40 {
		return fmt.Errorf("脚本工具调用超过 40 次限制")
	}
	if v.ctx.Err() != nil {
		return fmt.Errorf("脚本已取消或超过执行时间限制")
	}
	return fmt.Errorf("脚本执行失败或超过内存/栈限制：%s", clip(err.Error(), 1200))
}
func (v *vm) close() {
	if v == nil {
		return
	}
	v.pauseBudget()
	v.cancel()
	if v.runtime != nil {
		v.runtime.Close(context.Background())
	}
}
