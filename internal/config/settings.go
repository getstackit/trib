package config

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// settings has every setting there is, and whether a version of trib that doesn't know it
// may go on without it if trib.yaml says so. It may if that only costs time or information.
// It may not if work could then land, or a stage pass, that shouldn't.
//
// The settings of a check, of a stage and so on have the name of that section in front,
// and not the name of the check or stage.
var settings = map[string]bool{
	"predict_checks":       true, // without this, the same checks start later
	"announce":             true, // people announce their work with trib start
	"checks":               false,
	"packs":                false,
	"checks.packs":         false,
	"checks.depot":         false,
	"checks.mise":          false,
	"checks.run":           false,
	"checks.files":         true, // it sees all of them
	"checks.env":           false,
	"checks.secrets":       false, // a check must get its requested credentials
	"checks.needs":         false, // it would check something else
	"checks.limit":         true,
	"checks.with":          false, // the command would run without them
	"checks.anywhere":      true,  // it runs checks again, or it always believed any machine
	"checks.tests":         true,  // it names no tests
	"checks.runs_on":       false, // the execution environment is mandatory
	"stages":               false,
	"stages.name":          false,
	"stages.checks":        false,
	"stages.after":         false, // it would wait for another stage
	"stages.environment":   false,
	"stages.deploy":        true,
	"stages.automatic":     true,  // people promote, as without it
	"stages.asks":          false, // it would release without what somebody has to say
	"stages.notice":        true,
	"stages.hotfix":        false, // nobody would have to answer its questions
	"stages.hotfix.checks": false,
	"stages.hotfix.attest": false,
	"steps":                false, // it would look for adapters with those names
	"ignore":               true,
	"adapters":             false,
	"adapters.graph":       true, // local advice only
	"adapters.stacks":      true,
	"adapters.forge":       false, // pull requests wait for an approval
	"adapters.merge":       true,  // conflicts are handed back
	"evidence":             true,  // it runs checks again, or it always believed anyone
	"approval":             false,
	"cleanup":              true, // it doesn't delete any branches
	"dials":                true, // it goes by what is usual
	"dials.time-to-land":   true,
	"hooks":                true,
	"optional":             false,

	"hooks.risk.use":      false, // it would be a mapping where a name is expected
	"hooks.risk.required": false, // work could land before the hook has answered

	"stages.promotion":          false,
	"stages.promotion.required": false,
	"stages.promotion.advisory": true,
}

func init() {
	for _, event := range append(HookEvents, RiskHook) {
		settings["hooks."+event] = true
	}
}

// commandsOnly has the settings that only trib's commands use, so that trib watch misses
// nothing if it doesn't know them. trib status doesn't warn about these. Add a new one here if
// trib watch never reads it.
var commandsOnly = []string{"announce", "adapters.graph"}

// MissedByWatch returns the settings that matter to trib watch, out of those that it doesn't
// know. One that is new here too may matter.
func MissedByWatch(unknown []string) (missed []string) {
	for _, name := range unknown {
		if !slices.Contains(commandsOnly, name) {
			missed = append(missed, name)
		}
	}
	return missed
}

// sections are the settings that hold others.
var sections = []string{"checks", "stages", "stages.hotfix", "stages.promotion", "adapters", "dials", "hooks", "hooks.risk"}

// skipUnknown takes the settings that this version doesn't know out of a trib.yaml, and
// returns their names. Each has to be in the file's list of optional ones: this version
// can't tell a typo from something newer, or what going without it would allow.
func skipUnknown(file *yaml.Node, deployment bool) (skipped []string, err error) {
	root := resolve(file)
	if root == nil || root.Kind != yaml.MappingNode {
		return nil, nil // decoding it says what is wrong
	}
	var optional []string
	if list := field(root, "optional"); list != nil {
		if err := list.Decode(&optional); err != nil {
			return nil, err
		}
	}
	for _, name := range optional {
		if skippable, known := settings[name]; known && !skippable {
			return nil, fmt.Errorf("optional can't have %q: versions of trib that don't know it must not go on without it", name)
		}
		if !has(root, strings.Split(name, ".")) {
			return nil, fmt.Errorf("optional has %q, but nothing here sets that", name)
		}
	}
	prune := func(node *yaml.Node, section string) error {
		kept := node.Content[:0:0]
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i]
			name := section + key.Value
			if deployment && name == "stages.lands" {
				continue // retired stage requirement, never part of how to deploy
			}
			if _, known := settings[name]; !known && key.Tag != mergeTag {
				if !slices.Contains(optional, name) {
					return fmt.Errorf("line %d: this version of trib doesn't know the setting %q. If it isn't a typo, update trib, "+
						"or add it to optional if versions that don't know it can go on without it", key.Line, name)
				}
				if !slices.Contains(skipped, name) {
					skipped = append(skipped, name)
				}
				continue
			}
			kept = append(kept, key, node.Content[i+1])
		}
		node.Content = kept
		return nil
	}
	for _, node := range withMerged([]*yaml.Node{root}) {
		if err := prune(node, ""); err != nil {
			return nil, err
		}
	}
	for _, section := range sections {
		for _, node := range holders(root, section) {
			if err := prune(node, section+"."); err != nil {
				return nil, err
			}
		}
	}
	slices.Sort(skipped)
	return skipped, nil
}

// holders returns the mappings that have the settings of a section: one for each check
// that isn't only a command, one for each stage, or else the section itself.
func holders(root *yaml.Node, section string) (nodes []*yaml.Node) {
	if outer, inner, nested := strings.Cut(section, "."); nested {
		for _, holder := range holders(root, outer) {
			if node := field(holder, inner); node != nil {
				nodes = append(nodes, node)
			}
		}
		return withMerged(nodes)
	}
	node := field(root, section)
	if node == nil {
		return nil
	}
	switch {
	case section == "checks" && node.Kind == yaml.MappingNode:
		for i := 1; i < len(node.Content); i += 2 {
			nodes = append(nodes, resolve(node.Content[i]))
		}
	case section == "stages" && node.Kind == yaml.SequenceNode:
		for _, stage := range node.Content {
			nodes = append(nodes, resolve(stage))
		}
	case section != "checks" && section != "stages":
		nodes = append(nodes, node)
	}
	return withMerged(nodes)
}

// mergeTag is what a key called << gets, which brings in the settings of other mappings.
const mergeTag = "!!merge"

// withMerged returns the mappings among some nodes, and those that they bring in.
func withMerged(nodes []*yaml.Node) (all []*yaml.Node) {
	for i := 0; i < len(nodes); i++ {
		node := nodes[i]
		if slices.Contains(all, node) {
			continue
		}
		if node.Kind == yaml.MappingNode {
			all = append(all, node)
		}
		for j := 0; node.Kind == yaml.MappingNode && j+1 < len(node.Content); j += 2 {
			if node.Content[j].Tag != mergeTag {
				continue
			}
			from := resolve(node.Content[j+1])
			nodes = append(nodes, from)
			if from.Kind == yaml.SequenceNode {
				for _, one := range from.Content {
					nodes = append(nodes, resolve(one))
				}
			}
		}
	}
	return all
}

// has says whether a file sets something, going by its name.
func has(root *yaml.Node, name []string) bool {
	if len(name) == 1 {
		return field(root, name[0]) != nil
	}
	nodes := []*yaml.Node{field(root, name[0])}
	if slices.Contains(sections, name[0]) {
		nodes = holders(root, name[0])
	}
	for _, part := range name[1:] {
		var next []*yaml.Node
		for _, node := range nodes {
			if node == nil {
				continue
			}
			if node.Kind == yaml.SequenceNode {
				for _, item := range node.Content {
					next = append(next, field(resolve(item), part))
				}
			} else {
				next = append(next, field(node, part))
			}
		}
		nodes = slices.DeleteFunc(next, func(n *yaml.Node) bool { return n == nil })
	}
	return len(nodes) > 0
}

// field returns the value of a key, or nil if the node has none.
func field(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return resolve(node.Content[i+1])
		}
	}
	return nil
}

// resolve returns what a node stands for: the top of a file, or the target of an alias.
func resolve(node *yaml.Node) *yaml.Node {
	switch {
	case node.Kind == yaml.DocumentNode && len(node.Content) > 0:
		return resolve(node.Content[0])
	case node.Kind == yaml.AliasNode:
		return node.Alias
	}
	return node
}
