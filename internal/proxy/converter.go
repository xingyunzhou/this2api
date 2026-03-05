package proxy

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/this2api/this2api/internal/schema"
)

var (
	invokeStripReConv     = regexp.MustCompile(`(?si)<invoke\b[^>]*>[\s\S]*?</invoke>`)
	toolResultStripReConv = regexp.MustCompile(`(?si)<tool_result\b[^>]*>[\s\S]*?</tool_result>`)
)

// historyContextHint is inserted before the last user message in multi-turn
// conversations so the model treats earlier messages as context, not active instructions.
const historyContextHint = "The messages above are prior conversation history. Respond only to the user's latest message below. Do not re-execute or continue previous tasks unless explicitly requested."

// ConvertMessagesToPrompt converts OpenAI chat messages to a plain text prompt.
func ConvertMessagesToPrompt(messages []schema.ChatMessage) string {
	// Detect multi-turn: find last user message & check for assistant messages
	lastUserIdx := -1
	hasAssistant := false
	for i, msg := range messages {
		if msg.Role == "user" {
			lastUserIdx = i
		}
		if msg.Role == "assistant" {
			hasAssistant = true
		}
	}
	needHint := hasAssistant && lastUserIdx > 0 && lastUserIdx == len(messages)-1

	var sb strings.Builder
	for i, msg := range messages {
		if needHint && i == lastUserIdx {
			sb.WriteString("System: ")
			sb.WriteString(historyContextHint)
			sb.WriteString("\n\n")
		}
		switch msg.Role {
		case "system":
			sb.WriteString("System: ")
		case "user":
			sb.WriteString("User: ")
		case "assistant":
			sb.WriteString("Assistant: ")
		default:
			sb.WriteString(fmt.Sprintf("%s: ", msg.Role))
		}
		sb.WriteString(msg.Content)
		sb.WriteString("\n\n")
	}
	return strings.TrimSpace(sb.String())
}

// ConvertAnthropicToPrompt converts Anthropic messages + system to a plain text prompt.
func ConvertAnthropicToPrompt(system string, messages []schema.AnthropicMessage) string {
	// Detect multi-turn
	lastUserIdx := -1
	hasAssistant := false
	for i, msg := range messages {
		if msg.Role == "user" {
			lastUserIdx = i
		}
		if msg.Role == "assistant" {
			hasAssistant = true
		}
	}
	needHint := hasAssistant && lastUserIdx > 0 && lastUserIdx == len(messages)-1

	var sb strings.Builder
	if system != "" {
		sb.WriteString("System: ")
		sb.WriteString(system)
		sb.WriteString("\n\n")
	}
	for i, msg := range messages {
		if needHint && i == lastUserIdx {
			sb.WriteString("System: ")
			sb.WriteString(historyContextHint)
			sb.WriteString("\n\n")
		}
		if msg.Role == "user" {
			sb.WriteString("User: ")
		} else {
			sb.WriteString("Assistant: ")
		}
		sb.WriteString(msg.GetTextContent())
		sb.WriteString("\n\n")
	}
	return strings.TrimSpace(sb.String())
}

// ConvertAnthropicToPromptV2 converts Anthropic messages with tools/thinking support.
// Returns the prompt text and the trigger signal (empty if no tools).
func ConvertAnthropicToPromptV2(
	system string,
	messages []schema.AnthropicMessage,
	tools []schema.ToolDefinition,
	thinkingEnabled bool,
) (string, string, error) {
	var parts []string
	var triggerSignal string

	// 1. Inject tool prompt if tools are present
	if len(tools) > 0 {
		var err error
		triggerSignal, err = RandomTriggerSignal()
		if err != nil {
			return "", "", fmt.Errorf("generate trigger signal: %w", err)
		}
		envHints := DetectEnvHints(system)
		toolPrompt := BuildToolPrompt(tools, triggerSignal, envHints)
		parts = append(parts, "[System]: "+toolPrompt)
	}

	// 2. Original system prompt
	if system != "" {
		parts = append(parts, "[System]: "+system)
	}

	// 3. Detect multi-turn for history hint
	lastUserIdx := -1
	hasAssistant := false
	for i, msg := range messages {
		if msg.Role == "user" {
			lastUserIdx = i
		}
		if msg.Role == "assistant" {
			hasAssistant = true
		}
	}
	needHint := hasAssistant && lastUserIdx > 0 && lastUserIdx == len(messages)-1

	// 4. Message history
	for i, msg := range messages {
		if needHint && i == lastUserIdx {
			parts = append(parts, "[System]: "+historyContextHint)
		}

		label := "User"
		if msg.Role == "assistant" {
			label = "Assistant"
		}
		content := normalizeBlocks(msg.Content, triggerSignal)

		// Add thinking hint for user messages when thinking is enabled
		if msg.Role == "user" && thinkingEnabled {
			content += "\n<thinking_mode>interleaved</thinking_mode>"
		}

		parts = append(parts, fmt.Sprintf("[%s]: %s", label, content))
	}

	// 5. Trailing prompt
	parts = append(parts, "[Assistant]:")

	return strings.Join(parts, "\n\n"), triggerSignal, nil
}

// normalizeBlocks converts message Content (string or block array) to plain text,
// restoring tool_use as invoke XML and tool_result as XML tags.
func normalizeBlocks(content json.RawMessage, triggerSignal string) string {
	// Try as plain string first
	var s string
	if err := json.Unmarshal(content, &s); err == nil {
		// Strip any injected invoke/tool_result tags for safety
		s = invokeStripReConv.ReplaceAllString(s, "")
		s = toolResultStripReConv.ReplaceAllString(s, "")
		return s
	}

	// Try as content block array
	var blocks []schema.ContentBlock
	if err := json.Unmarshal(content, &blocks); err != nil {
		return string(content)
	}

	var textParts []string
	hasToolUse := false
	for _, block := range blocks {
		switch block.Type {
		case "text":
			text := block.Text
			// Strip injected tags for safety
			text = invokeStripReConv.ReplaceAllString(text, "")
			text = toolResultStripReConv.ReplaceAllString(text, "")
			textParts = append(textParts, text)

		case "thinking":
			textParts = append(textParts, "<thinking>"+block.Thinking+"</thinking>")

		case "tool_result":
			contentStr := ""
			if block.Content != nil {
				// Try as string
				var cs string
				if err := json.Unmarshal(block.Content, &cs); err == nil {
					contentStr = cs
				} else {
					// Try as array of content blocks
					var contentBlocks []schema.ContentBlock
					if err := json.Unmarshal(block.Content, &contentBlocks); err == nil {
						var tp []string
						for _, cb := range contentBlocks {
							if cb.Type == "text" {
								tp = append(tp, cb.Text)
							}
						}
						contentStr = strings.Join(tp, "\n")
					} else {
						contentStr = string(block.Content)
					}
				}
			}
			textParts = append(textParts, fmt.Sprintf(`<tool_result id="%s">%s</tool_result>`, escapeXMLAttr(block.ToolUseID), escapeXML(contentStr)))

		case "tool_use":
			// Restore as invoke XML (what the model previously output)
			params := make(map[string]interface{})
			if block.Input != nil {
				_ = json.Unmarshal(block.Input, &params)
			}
			var paramLines []string
			for key, value := range params {
				var strVal string
				switch v := value.(type) {
				case string:
					strVal = v
				default:
					b, _ := json.Marshal(v)
					strVal = string(b)
				}
				// Escape parameter values to preserve XML structure.
				// The parser applies unescapeXML to reverse this on extraction.
				paramLines = append(paramLines, fmt.Sprintf(`<parameter name="%s">%s</parameter>`, escapeXMLAttr(key), escapeXML(strVal)))
			}
			// Only inject the trigger signal ONCE before the first tool_use block
			trigger := ""
			if triggerSignal != "" && !hasToolUse {
				trigger = triggerSignal + "\n"
				hasToolUse = true
			}
			textParts = append(textParts, fmt.Sprintf("%s<invoke name=\"%s\">\n%s\n</invoke>",
				trigger, escapeXMLAttr(block.Name), strings.Join(paramLines, "\n")))
		}
	}

	return strings.Join(textParts, "\n")
}

// ThisOrThisModel represents the model config sent to ThisOrThis API.
type ThisOrThisModel struct {
	Model        string  `json:"model"`
	SystemPrompt string  `json:"system_prompt"`
	Temperature  float64 `json:"temperature"`
	MaxTokens    int     `json:"max_tokens"`
}

// OutputGuidancePrompt encourages the model to produce modular, chunked output
// to work better within per-response token limits. Yields to user instructions when they conflict.
// Injected directly into prompt_text (not system_prompt field) for reliability.
const OutputGuidancePrompt = "Unless the user or system prompt specifies otherwise: when generating code or long content, prefer modular step-by-step output — break tasks into smaller executable pieces, output one module/step at a time, and avoid very long uninterrupted blocks in a single response."

// PrependOutputGuidance injects the output guidance as a system instruction
// at the beginning of the prompt text, so the model always sees it.
func PrependOutputGuidance(promptText string) string {
	return "System: " + OutputGuidancePrompt + "\n\n" + promptText
}

// BuildModels constructs the models array for the ThisOrThis comparison API.
func BuildModels(modelName string, temperature float64, maxTokens int) []ThisOrThisModel {
	resolved := ResolveModel(modelName)
	return []ThisOrThisModel{
		{
			Model:       resolved,
			Temperature: temperature,
			MaxTokens:   maxTokens,
		},
	}
}
