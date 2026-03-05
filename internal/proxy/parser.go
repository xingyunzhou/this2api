package proxy

import (
	"encoding/json"
	"regexp"
	"strings"
)

// unescapeXML reverses common XML entity escapes in parameter values.
func unescapeXML(s string) string {
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&quot;", "\"")
	s = strings.ReplaceAll(s, "&apos;", "'")
	// &amp; must be last to avoid double-unescape
	s = strings.ReplaceAll(s, "&amp;", "&")
	return s
}

// ParsedBlock represents a parsed segment of the response text.
type ParsedBlock struct {
	Type     string                 // "text", "thinking", "tool_call"
	Text     string                 // for text blocks
	Thinking string                 // for thinking blocks
	ToolName string                 // for tool_call blocks
	ToolArgs map[string]interface{} // for tool_call blocks
}

var (
	invokeRe      = regexp.MustCompile(`(?s)<invoke[^>]*name="([^"]+)"[^>]*>(.*?)</invoke>`)
	paramRe       = regexp.MustCompile(`(?s)<parameter[^>]*name="([^"]+)"[^>]*>(.*?)</parameter>`)
	thinkingRe    = regexp.MustCompile(`(?s)<thinking>(.*?)</thinking>`)
	invokeStripRe = regexp.MustCompile(`(?si)<invoke\b[^>]*>[\s\S]*?</invoke>`)
)

// ParseResponseText parses the complete response text into structured blocks.
// It detects trigger signals, thinking tags, and invoke XML.
func ParseResponseText(text, triggerSignal string, thinkingEnabled bool) []ParsedBlock {
	if text == "" {
		return nil
	}

	// If we have a trigger signal present in the text, split on it
	if triggerSignal != "" && strings.Contains(text, triggerSignal) {
		parts := strings.SplitN(text, triggerSignal, 2)
		beforeSignal := strings.TrimRight(parts[0], "\n\r ")
		afterSignal := ""
		if len(parts) > 1 {
			afterSignal = strings.TrimLeft(parts[1], "\n\r ")
		}

		var blocks []ParsedBlock

		// Parse text before signal (may contain thinking blocks)
		if beforeSignal != "" {
			if thinkingEnabled {
				blocks = append(blocks, parseThinkingBlocks(beforeSignal)...)
			} else {
				blocks = append(blocks, ParsedBlock{Type: "text", Text: beforeSignal})
			}
		}

		// Parse text after signal (should contain invoke XML)
		if afterSignal != "" {
			toolBlocks := parseInvokeXML(afterSignal)
			blocks = append(blocks, toolBlocks...)
		}

		return blocks
	}

	// Trigger signal expected but not found — still try to detect <invoke> tags
	// (model may have omitted the signal but still produced tool call XML)
	if triggerSignal != "" && invokeRe.MatchString(text) {
		return parseTextWithInvokes(text, thinkingEnabled)
	}

	// No tools involved — just check for thinking blocks
	if thinkingEnabled {
		return parseThinkingBlocks(text)
	}

	return []ParsedBlock{{Type: "text", Text: text}}
}

// parseThinkingBlocks splits text by <thinking> tags into text and thinking blocks.
func parseThinkingBlocks(text string) []ParsedBlock {
	var blocks []ParsedBlock

	matches := thinkingRe.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		cleaned := strings.TrimSpace(text)
		if cleaned != "" {
			return []ParsedBlock{{Type: "text", Text: cleaned}}
		}
		return nil
	}

	lastEnd := 0
	for _, match := range matches {
		// Text before thinking block
		before := strings.TrimSpace(text[lastEnd:match[0]])
		if before != "" {
			blocks = append(blocks, ParsedBlock{Type: "text", Text: before})
		}

		// Thinking content
		thinking := strings.TrimSpace(text[match[2]:match[3]])
		if thinking != "" {
			blocks = append(blocks, ParsedBlock{Type: "thinking", Thinking: thinking})
		}

		lastEnd = match[1]
	}

	// Text after last thinking block
	after := strings.TrimSpace(text[lastEnd:])
	if after != "" {
		blocks = append(blocks, ParsedBlock{Type: "text", Text: after})
	}

	return blocks
}

// parseInvokeXML extracts invoke XML blocks and returns tool_call ParsedBlocks.
func parseInvokeXML(text string) []ParsedBlock {
	var blocks []ParsedBlock

	matches := invokeRe.FindAllStringSubmatch(text, -1)
	for _, match := range matches {
		toolName := match[1]
		body := match[2]

		args := make(map[string]interface{})
		paramMatches := paramRe.FindAllStringSubmatch(body, -1)
		for _, pm := range paramMatches {
			key := pm[1]
			raw := strings.TrimSpace(pm[2])
			// Unescape XML entities that may have been introduced by
			// the prompt converter or by the model imitating escaped history.
			raw = unescapeXML(raw)
			if raw == "" {
				args[key] = ""
				continue
			}
			// Try JSON parse
			var parsed interface{}
			if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
				args[key] = parsed
			} else {
				args[key] = raw
			}
		}

		blocks = append(blocks, ParsedBlock{
			Type:     "tool_call",
			ToolName: toolName,
			ToolArgs: args,
		})
	}

	// If no invokes found, treat as text
	if len(blocks) == 0 {
		cleaned := invokeStripRe.ReplaceAllString(text, "")
		cleaned = strings.TrimSpace(cleaned)
		if cleaned != "" {
			blocks = append(blocks, ParsedBlock{Type: "text", Text: cleaned})
		}
	}

	return blocks
}

// parseTextWithInvokes handles the case where <invoke> tags appear without a trigger signal.
// It splits text into text blocks and tool_call blocks.
func parseTextWithInvokes(text string, thinkingEnabled bool) []ParsedBlock {
	var blocks []ParsedBlock

	matchIndices := invokeRe.FindAllStringIndex(text, -1)
	if len(matchIndices) == 0 {
		if thinkingEnabled {
			return parseThinkingBlocks(text)
		}
		return []ParsedBlock{{Type: "text", Text: text}}
	}

	lastEnd := 0
	for _, loc := range matchIndices {
		// Text before this invoke
		before := strings.TrimSpace(text[lastEnd:loc[0]])
		if before != "" {
			if thinkingEnabled {
				blocks = append(blocks, parseThinkingBlocks(before)...)
			} else {
				blocks = append(blocks, ParsedBlock{Type: "text", Text: before})
			}
		}

		// Parse the invoke itself
		invokeText := text[loc[0]:loc[1]]
		toolBlocks := parseInvokeXML(invokeText)
		blocks = append(blocks, toolBlocks...)

		lastEnd = loc[1]
	}

	// Text after last invoke
	after := strings.TrimSpace(text[lastEnd:])
	if after != "" {
		if thinkingEnabled {
			blocks = append(blocks, parseThinkingBlocks(after)...)
		} else {
			blocks = append(blocks, ParsedBlock{Type: "text", Text: after})
		}
	}

	return blocks
}
