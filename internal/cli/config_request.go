package cli

import (
	"fmt"
	"sort"
)

// The verbs of the configuration commands. "garage config" and the local web
// interface express every change as one of them, so both apply the same rules.
const (
	verbSet    = "set"
	verbUnset  = "unset"
	verbAdd    = "add"
	verbRemove = "remove"
)

// configRequest is one configuration command: a verb, the settings it names,
// its value, and, for set, the values of the settings set together with it.
type configRequest struct {
	Verb     string   `json:"verb"`
	Settings []string `json:"settings"`
	// Value is the new value for set and add, and the item name for remove.
	Value string `json:"value"`
	// Companions maps a companion setting's name to its values; only
	// discovery-trigger and suggestions-category take more than one.
	Companions map[string][]string `json:"companions,omitempty"`
}

// buildConfigChange checks a request as the configuration commands do and
// returns the change it makes. It refuses what the commands refuse, with the
// same messages, before anything is read or written.
func buildConfigChange(req configRequest) (configChange, error) {
	if req.Verb == verbUnset {
		if len(req.Settings) == 0 {
			return configChange{}, fmt.Errorf("unset needs at least one setting")
		}
		var options []configOption
		for _, name := range req.Settings {
			o, err := lookupOption(name)
			if err != nil {
				return configChange{}, err
			}
			if o.required {
				return configChange{}, fmt.Errorf("%s is required and cannot be unset; give it a new value with \"garage config set %s\" instead",
					o.name, o.name)
			}
			options = append(options, o)
		}
		if len(req.Companions) > 0 {
			return configChange{}, fmt.Errorf("unset takes no companion settings")
		}
		retired := len(options) == 1 && options[0].kind == optionRetired
		return configChange{retiredUnset: retired, apply: func(c *projectConfig) error {
			for _, o := range options {
				o.unset(c)
			}
			return nil
		}}, nil
	}

	if len(req.Settings) != 1 {
		return configChange{}, fmt.Errorf("%s takes exactly one setting", req.Verb)
	}
	o, err := lookupOption(req.Settings[0])
	if err != nil {
		return configChange{}, err
	}
	value := req.Value
	switch req.Verb {
	case verbSet:
		if o.kind != optionValue {
			return configChange{}, wrongVerb(o, verbSet)
		}
		companions, err := companionChanges(o, req.Companions)
		if err != nil {
			return configChange{}, err
		}
		return configChange{apply: func(c *projectConfig) error {
			if err := o.set(c, value); err != nil {
				return err
			}
			for _, apply := range companions {
				if err := apply(c); err != nil {
					return err
				}
			}
			return nil
		}}, nil
	case verbAdd, verbRemove:
		if o.kind != optionList {
			return configChange{}, wrongVerb(o, req.Verb)
		}
		if len(req.Companions) > 0 {
			return configChange{}, fmt.Errorf("%s takes no companion settings", req.Verb)
		}
		if req.Verb == verbAdd {
			return configChange{apply: func(c *projectConfig) error { return o.add(c, value) }}, nil
		}
		return configChange{apply: func(c *projectConfig) error { return o.remove(c, value) }}, nil
	default:
		return configChange{}, fmt.Errorf("unknown change %q; use set, unset, add, or remove", req.Verb)
	}
}

// maxConfigBatch bounds the commands one consolidated change may hold.
const maxConfigBatch = 64

// buildConfigChanges builds a consolidated change: each request is checked by
// buildConfigChange, and the returned change applies them in order. Only the
// combined result is validated, when the change is planned. The retired
// setting's exception applies only to a change that is exactly its unset, as
// in "garage config unset conditional-guidance".
func buildConfigChanges(reqs []configRequest) (configChange, error) {
	switch {
	case len(reqs) == 0:
		return configChange{}, fmt.Errorf("there are no changes to make")
	case len(reqs) > maxConfigBatch:
		return configChange{}, fmt.Errorf("at most %d changes can be made together, not %d", maxConfigBatch, len(reqs))
	case len(reqs) == 1:
		return buildConfigChange(reqs[0])
	}
	var batch configChange
	for _, req := range reqs {
		change, err := buildConfigChange(req)
		if err != nil {
			return configChange{}, err
		}
		batch.steps = append(batch.steps, change.apply)
	}
	return batch, nil
}

// companionChanges returns the changes that set each companion with owner,
// in a fixed order, refusing a companion that belongs to another setting.
func companionChanges(owner configOption, companions map[string][]string) ([]func(*projectConfig) error, error) {
	names := make([]string, 0, len(companions))
	for name := range companions {
		names = append(names, name)
	}
	sort.Strings(names)
	var changes []func(*projectConfig) error
	for _, name := range names {
		values := companions[name]
		ownerName, ok := setCompanions[name]
		if !ok {
			return nil, fmt.Errorf("%s is not set together with another setting", name)
		}
		if ownerName != owner.name {
			return nil, fmt.Errorf("--%s is set together with %s, not %s", name, ownerName, owner.name)
		}
		companion, _ := optionByName(name)
		if companion.kind == optionList {
			changes = append(changes, func(c *projectConfig) error {
				companion.unset(c)
				for _, v := range values {
					if err := companion.add(c, v); err != nil {
						return err
					}
				}
				return nil
			})
			continue
		}
		if len(values) != 1 {
			return nil, fmt.Errorf("%s takes one value", name)
		}
		value := values[0]
		changes = append(changes, func(c *projectConfig) error { return companion.set(c, value) })
	}
	return changes, nil
}
