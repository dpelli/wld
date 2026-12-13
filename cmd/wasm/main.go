//go:build js && wasm

// Command wasm exposes the wetland engine to the browser through syscall/js.
//
// Global functions (all take and return JSON strings; failures return
// {"error": "..."} instead of throwing):
//
//	initReferenceData(plantsJson, munsellJson, subregionsJson) -> {ok, counts}
//	searchPlants(query, region, limit)                         -> [{name, common, status, sel, ...}]
//	evaluateWetlandSheet(stateJson)                            -> Result
//	applyToggle(stateJson, actionJson)                         -> {hydrologyOverrides, soilOverrides, vegetation, warnings}
//	getCatalog()                                               -> colors (with approxHex), lists, indicator catalogs
package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"

	"wetland/internal/engine"
	"wetland/internal/model"
)

var eng *engine.Engine

func reply(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return errorJSON(err)
	}
	return string(b)
}

func errorJSON(err error) any {
	b, _ := json.Marshal(map[string]string{"error": err.Error()})
	return string(b)
}

// guard wraps a handler so a Go panic becomes a JSON error instead of killing the runtime.
func guard(name string, fn func(args []js.Value) any) js.Func {
	return js.FuncOf(func(this js.Value, args []js.Value) (out any) {
		defer func() {
			if r := recover(); r != nil {
				out = errorJSON(fmt.Errorf("%s: %v", name, r))
			}
		}()
		return fn(args)
	})
}

func needEngine() error {
	if eng == nil {
		return fmt.Errorf("reference data not loaded: call initReferenceData first")
	}
	return nil
}

func decodeSheet(s string) (*model.Sheet, error) {
	var sheet model.Sheet
	if err := json.Unmarshal([]byte(s), &sheet); err != nil {
		return nil, fmt.Errorf("invalid sheet JSON: %w", err)
	}
	return &sheet, nil
}

func main() {
	g := js.Global()

	g.Set("initReferenceData", guard("initReferenceData", func(a []js.Value) any {
		if len(a) < 3 {
			return errorJSON(fmt.Errorf("initReferenceData needs 3 JSON strings"))
		}
		e, err := engine.LoadJSON([]byte(a[0].String()), []byte(a[1].String()), []byte(a[2].String()))
		if err != nil {
			return errorJSON(err)
		}
		eng = e
		return reply(map[string]any{"ok": true, "counts": e.Counts()})
	}))

	g.Set("searchPlants", guard("searchPlants", func(a []js.Value) any {
		if err := needEngine(); err != nil {
			return errorJSON(err)
		}
		q, region, limit := "", "", 30
		if len(a) > 0 {
			q = a[0].String()
		}
		if len(a) > 1 && a[1].Type() == js.TypeString {
			region = a[1].String()
		}
		if len(a) > 2 && a[2].Type() == js.TypeNumber {
			limit = a[2].Int()
		}
		return reply(eng.SearchPlants(q, region, limit))
	}))

	g.Set("evaluateWetlandSheet", guard("evaluateWetlandSheet", func(a []js.Value) any {
		if err := needEngine(); err != nil {
			return errorJSON(err)
		}
		if len(a) < 1 {
			return errorJSON(fmt.Errorf("evaluateWetlandSheet needs the sheet JSON"))
		}
		s, err := decodeSheet(a[0].String())
		if err != nil {
			return errorJSON(err)
		}
		return reply(eng.Evaluate(s))
	}))

	g.Set("applyToggle", guard("applyToggle", func(a []js.Value) any {
		if err := needEngine(); err != nil {
			return errorJSON(err)
		}
		if len(a) < 2 {
			return errorJSON(fmt.Errorf("applyToggle needs the sheet JSON and an action JSON"))
		}
		s, err := decodeSheet(a[0].String())
		if err != nil {
			return errorJSON(err)
		}
		var act engine.ToggleAction
		if err := json.Unmarshal([]byte(a[1].String()), &act); err != nil {
			return errorJSON(fmt.Errorf("invalid action JSON: %w", err))
		}
		return reply(eng.ApplyToggle(s, act))
	}))

	g.Set("getCatalog", guard("getCatalog", func(a []js.Value) any {
		if err := needEngine(); err != nil {
			return errorJSON(err)
		}
		return reply(eng.Catalog())
	}))

	g.Set("wasmEngineReady", true)
	if cb := g.Get("onWasmEngineReady"); cb.Type() == js.TypeFunction {
		cb.Invoke()
	}
	select {} // keep the Go runtime alive for callbacks
}
