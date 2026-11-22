// SPDX-License-Identifier: Apache-2.0

package render

import (
	"encoding/json"
	"slices"

	"github.com/chromedp/cdproto/accessibility"
)

// AXTree is the stored accessibility tree (handoff section 9): the nodes a
// browsing agent can see, without ignored nodes, each pointing at its
// nearest visible ancestor, plus the DOM nodes that have click listeners
// (for the "click handler on a non-interactive element" check of Phase 3).
type AXTree struct {
	Nodes []AXNode `json:"nodes"`
	// ClickListeners are backend DOM node ids with a click listener.
	ClickListeners []int64 `json:"click_listeners,omitempty"`
	// ClickTags maps those ids to their element names (upper case, as the
	// DOM reports them; "#document" for the document), so checks can skip
	// listeners on the document, html and body, where frameworks attach
	// delegated handlers.
	ClickTags map[int64]string `json:"click_tags,omitempty"`
	// Truncated reports that the tree had more than MaxAXNodes nodes.
	Truncated bool `json:"truncated,omitempty"`
}

// AXNode is one accessibility node.
type AXNode struct {
	ID     string `json:"id"`
	Parent string `json:"parent,omitempty"`
	Role   string `json:"role,omitempty"`
	Name   string `json:"name,omitempty"`
	// Props holds the properties checks need (focusable, disabled,
	// required, checked, expanded, level, url, invalid, editable,
	// haspopup); values are as the browser reports them.
	Props map[string]json.RawMessage `json:"props,omitempty"`
	// DOM is the backend DOM node id, when the node has one.
	DOM int64 `json:"dom,omitempty"`
}

// MaxAXNodes caps the nodes kept per page.
const MaxAXNodes = 20000

var axProps = []string{"focusable", "disabled", "required", "checked", "expanded", "level", "url", "invalid",
	"editable", "hasPopup", "settable", "multiline", "readonly"}

func axString(v *accessibility.Value) string {
	if v == nil || len(v.Value) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal([]byte(v.Value), &s) == nil {
		return s
	}
	return string(v.Value)
}

// compactAXTree turns the protocol's full tree into an AXTree. tags
// names the click-listener nodes it knows.
func compactAXTree(nodes []*accessibility.Node, clicks []int64, tags map[int64]string) AXTree {
	byID := make(map[accessibility.NodeID]*accessibility.Node, len(nodes))
	for _, n := range nodes {
		if n != nil {
			byID[n.NodeID] = n
		}
	}
	// visibleParent walks up past ignored nodes.
	visibleParent := func(n *accessibility.Node) string {
		seen := 0
		for p := byID[n.ParentID]; p != nil && seen < 1000; p = byID[p.ParentID] {
			if !p.Ignored {
				return string(p.NodeID)
			}
			seen++
		}
		return ""
	}
	out := AXTree{Nodes: []AXNode{}}
	for _, n := range nodes {
		if n == nil || n.Ignored {
			continue
		}
		if len(out.Nodes) >= MaxAXNodes {
			out.Truncated = true
			break
		}
		a := AXNode{ID: string(n.NodeID), Parent: visibleParent(n), Role: axString(n.Role), Name: axString(n.Name),
			DOM: int64(n.BackendDOMNodeID)}
		for _, p := range n.Properties {
			if p == nil || p.Value == nil || !slices.Contains(axProps, string(p.Name)) || len(p.Value.Value) == 0 {
				continue
			}
			if a.Props == nil {
				a.Props = map[string]json.RawMessage{}
			}
			a.Props[string(p.Name)] = json.RawMessage([]byte(p.Value.Value))
		}
		out.Nodes = append(out.Nodes, a)
	}
	slices.Sort(clicks)
	out.ClickListeners = slices.Compact(clicks)
	for _, id := range out.ClickListeners {
		if t, ok := tags[id]; ok {
			if out.ClickTags == nil {
				out.ClickTags = map[int64]string{}
			}
			out.ClickTags[id] = t
		}
	}
	return out
}
