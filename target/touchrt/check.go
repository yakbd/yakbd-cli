package touchrt

import "fmt"

// Check returns the reference rules of targets/touch-runtime.md §8 that f breaks (none for a compiler's output).
func Check(f *File) []string {
	var errs []string
	bad := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }
	key := func(id, where string) {
		if f.Keys[id] == nil {
			bad("%s names the key %q, which is not in keys", where, id)
		}
	}
	dead := func(id, where string) {
		if id != "" && f.DeadKeys[id] == nil {
			bad("%s names the dead key %q, which is not in deadKeys", where, id)
		}
	}
	input := func(in *Input, where string) {
		if in != nil {
			dead(in.DeadKey, where)
		}
	}
	for _, id := range sortedKeys(f.Keys) {
		k := f.Keys[id]
		w := "key " + id
		for _, g := range k.LongPress {
			key(g, w+" longPress")
		}
		for _, g := range k.MultiTap {
			key(g, w+" multiTap")
		}
		for _, fl := range k.Flicks {
			key(fl.Key, w+" flick")
		}
		if k.LongPressDefault != nil && (*k.LongPressDefault < 0 || *k.LongPressDefault >= len(k.LongPress)) {
			bad("%s: longPressDefault %d is not an index of longPress", w, *k.LongPressDefault)
		}
		input(k.Input, w)
	}
	for _, id := range sortedKeys(f.DeadKeys) {
		for i, e := range f.DeadKeys[id].Entries {
			dead(e.Base.DeadKey, fmt.Sprintf("dead key %s entry %d", id, i))
			dead(e.Result.DeadKey, fmt.Sprintf("dead key %s entry %d", id, i))
		}
	}
	for si, s := range f.Sets {
		ids := map[string]bool{}
		for _, ly := range s.Layers {
			if ids[ly.ID] {
				bad("set %d: the layer id %q twice", si, ly.ID)
			}
			ids[ly.ID] = true
		}
		if !ids["base"] {
			bad("set %d has no layer base", si)
		}
		for _, ly := range s.Layers {
			if ly.ReturnLayer != "" && !ids[ly.ReturnLayer] {
				bad("set %d layer %s: returnLayer %q is not in the set", si, ly.ID, ly.ReturnLayer)
			}
			pids := map[string]bool{}
			for _, r := range ly.Rows {
				for _, p := range r.Keys {
					w := fmt.Sprintf("set %d layer %s placement %s", si, ly.ID, p.ID)
					if pids[p.ID] {
						bad("%s: placement id twice", w)
					}
					pids[p.ID] = true
					key(p.Key, w)
					if k := f.Keys[p.Key]; k != nil && k.Layer != "" && !ids[k.Layer] {
						bad("%s: the key switches to %q, not a layer of the set", w, k.Layer)
					}
				}
			}
		}
	}
	if f.Hardware != nil {
		if f.Target == "ios" {
			bad("an ios file has hardware")
		}
		mods := map[string]bool{}
		for i, st := range f.Hardware.States {
			m := fmt.Sprint(st.Mods)
			if mods[m] {
				bad("hardware state %d: mods %s twice", i, m)
			}
			mods[m] = true
			for _, code := range sortedKeys(st.Keys) {
				input(st.Keys[code], fmt.Sprintf("hardware state %s %s", m, code))
			}
		}
	}
	return errs
}
