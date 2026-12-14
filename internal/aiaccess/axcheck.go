// SPDX-License-Identifier: Apache-2.0

package aiaccess

import (
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/render"
)

// Accessibility-tree checks (handoff section 9, G7). Browsing agents find
// and operate controls through the accessibility tree, so the same
// problems that hide a control from assistive technology hide it from an
// agent. The checks read the tree the renderer captured through the
// Chrome DevTools Protocol:
//
//   - AXUnnamed: a control (button, link, menu item, tab, tree item,
//     option) with no accessible name (WCAG 2.2 success criterion 4.1.2,
//     Name, Role, Value).
//   - AXUnlabelled: a form field (text box, search box, combo box, list
//     box, check box, radio button, switch, slider, spin button) with no
//     accessible name, so it has no label (WCAG 2.2 success criteria 1.3.1
//     and 3.3.2, and 4.1.2).
//   - AXClick: an element with a click listener whose role is not
//     interactive, so the tree does not expose it as something that can
//     be activated (WCAG 2.2 success criteria 2.1.1 Keyboard and 4.1.2).
//
// Limitations: listeners on the document, html and body elements are
// skipped, because frameworks attach delegated handlers there for the
// whole page, and handlers delegated that way hide which element really
// reacts to clicks; such pages show no click finding even when a
// non-interactive element is clickable. Controls inside cross-origin
// frames are seen only when the browser reports them in the page's tree.
const (
	AXUnnamed    = "unnamed_control"
	AXUnlabelled = "unlabelled_field"
	AXClick      = "click_on_non_interactive"
)

// AXIssue is one problem in a page's accessibility tree.
type AXIssue struct {
	Kind string `json:"kind"`
	Role string `json:"role,omitempty"`
	Name string `json:"name,omitempty"`
	// Tag is the element name, known for click-listener nodes.
	Tag string `json:"tag,omitempty"`
	DOM int64  `json:"dom,omitempty"`
}

// AXReport counts the problems of one tree; Issues holds the first
// MaxAXIssues.
type AXReport struct {
	Unnamed    int       `json:"unnamed"`
	Unlabelled int       `json:"unlabelled"`
	Click      int       `json:"click"`
	Issues     []AXIssue `json:"issues,omitempty"`
	// Truncated reports that the tree itself was cut at render.MaxAXNodes.
	Truncated bool `json:"truncated,omitempty"`
}

// MaxAXIssues bounds AXReport.Issues.
const MaxAXIssues = 50

var (
	axControls = map[string]bool{"button": true, "link": true, "menuitem": true, "menuitemcheckbox": true,
		"menuitemradio": true, "tab": true, "treeitem": true, "option": true}
	axFields = map[string]bool{"textbox": true, "searchbox": true, "combobox": true, "listbox": true, "checkbox": true,
		"radio": true, "switch": true, "slider": true, "spinbutton": true}
	// axInteractive adds composite widgets and other roles that expose an
	// element as operable.
	axInteractive = map[string]bool{"menu": true, "menubar": true, "tablist": true, "tree": true, "treegrid": true,
		"grid": true, "gridcell": true, "radiogroup": true, "scrollbar": true, "PopUpButton": true, "video": true, "audio": true,
		"Video": true, "Audio": true, "DisclosureTriangle": true}
	// interactiveTags are elements that are interactive by HTML's own
	// definition, whatever role the tree gives them.
	interactiveTags = map[string]bool{"A": true, "BUTTON": true, "INPUT": true, "SELECT": true, "TEXTAREA": true,
		"SUMMARY": true, "LABEL": true, "OPTION": true, "DETAILS": true, "AREA": true, "VIDEO": true, "AUDIO": true}
	// delegationTags are where frameworks attach page-wide handlers.
	delegationTags = map[string]bool{"#document": true, "HTML": true, "BODY": true}
)

func interactiveRole(role string) bool {
	return axControls[role] || axFields[role] || axInteractive[role]
}

// CheckAXTree runs the three checks on a captured tree.
func CheckAXTree(t render.AXTree) AXReport {
	r := AXReport{Truncated: t.Truncated}
	add := func(i AXIssue) {
		if len(r.Issues) < MaxAXIssues {
			r.Issues = append(r.Issues, i)
		}
	}
	byDOM := map[int64]render.AXNode{}
	for _, n := range t.Nodes {
		if n.DOM != 0 {
			byDOM[n.DOM] = n
		}
		name := strings.TrimSpace(n.Name)
		switch {
		case axControls[n.Role] && name == "":
			r.Unnamed++
			add(AXIssue{Kind: AXUnnamed, Role: n.Role, DOM: n.DOM})
		case axFields[n.Role] && name == "":
			r.Unlabelled++
			add(AXIssue{Kind: AXUnlabelled, Role: n.Role, DOM: n.DOM})
		}
	}
	for _, id := range t.ClickListeners {
		tag, known := t.ClickTags[id]
		if delegationTags[tag] {
			continue
		}
		n, inTree := byDOM[id]
		if !known && !inTree {
			// Neither named nor in the tree: it may be the document or a
			// hidden element; nothing can be said about it.
			continue
		}
		if interactiveTags[tag] || (inTree && interactiveRole(n.Role)) {
			continue
		}
		if inTree && n.Role == "RootWebArea" {
			continue
		}
		r.Click++
		add(AXIssue{Kind: AXClick, Role: n.Role, Name: n.Name, Tag: tag, DOM: id})
	}
	return r
}
