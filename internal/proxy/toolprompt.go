package proxy

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/this2api/this2api/internal/schema"
)

// RandomTriggerSignal generates a random trigger signal like <<CALL_a3f1b2>>.
func RandomTriggerSignal() (string, error) {
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("crypto/rand: %w", err)
	}
	return "<<CALL_" + hex.EncodeToString(b) + ">>", nil
}

// GenerateToolID generates a tool call ID in the format toolu_XXXXXXXXXXXX.
func GenerateToolID() (string, error) {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("crypto/rand: %w", err)
	}
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return "toolu_" + string(b), nil
}

func escapeXMLAttr(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

func escapeXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// BuildToolsXML converts ToolDefinition slice to XML <function_list>.
func BuildToolsXML(tools []schema.ToolDefinition) string {
	if len(tools) == 0 {
		return "<function_list>None</function_list>"
	}

	var items []string
	for idx, tool := range tools {
		var schemaMap map[string]interface{}
		if tool.InputSchema != nil {
			_ = json.Unmarshal(tool.InputSchema, &schemaMap)
		}
		if schemaMap == nil {
			schemaMap = map[string]interface{}{}
		}

		props, _ := schemaMap["properties"].(map[string]interface{})
		requiredRaw, _ := schemaMap["required"].([]interface{})

		requiredSet := map[string]bool{}
		var requiredNames []string
		for _, r := range requiredRaw {
			if name, ok := r.(string); ok {
				requiredSet[name] = true
				requiredNames = append(requiredNames, name)
			}
		}

		var paramLines []string
		for name, info := range props {
			infoMap, _ := info.(map[string]interface{})
			if infoMap == nil {
				continue
			}
			ptype, _ := infoMap["type"].(string)
			if ptype == "" {
				ptype = "any"
			}
			desc, _ := infoMap["description"].(string)
			isRequired := requiredSet[name]

			lines := []string{
				fmt.Sprintf(`    <parameter name="%s">`, escapeXMLAttr(name)),
				fmt.Sprintf("      <type>%s</type>", ptype),
				fmt.Sprintf("      <required>%v</required>", isRequired),
			}
			if desc != "" {
				lines = append(lines, fmt.Sprintf("      <description>%s</description>", escapeXML(desc)))
			}
			if enumVals, ok := infoMap["enum"]; ok {
				enumJSON, _ := json.Marshal(enumVals)
				lines = append(lines, fmt.Sprintf("      <enum>%s</enum>", escapeXML(string(enumJSON))))
			}
			lines = append(lines, "    </parameter>")
			paramLines = append(paramLines, strings.Join(lines, "\n"))
		}

		reqXML := "    <param>None</param>"
		if len(requiredNames) > 0 {
			var reqParts []string
			for _, r := range requiredNames {
				reqParts = append(reqParts, fmt.Sprintf("    <param>%s</param>", escapeXML(r)))
			}
			reqXML = strings.Join(reqParts, "\n")
		}

		paramsXML := "None"
		if len(paramLines) > 0 {
			paramsXML = strings.Join(paramLines, "\n")
		}

		description := tool.Description
		if description == "" {
			description = "None"
		}

		item := strings.Join([]string{
			fmt.Sprintf(`  <tool id="%d">`, idx+1),
			fmt.Sprintf("    <name>%s</name>", escapeXML(tool.Name)),
			fmt.Sprintf("    <description>%s</description>", escapeXML(description)),
			"    <required>",
			reqXML,
			"    </required>",
			fmt.Sprintf("    <parameters>\n%s\n    </parameters>", paramsXML),
			"  </tool>",
		}, "\n")
		items = append(items, item)
	}

	return "<function_list>\n" + strings.Join(items, "\n") + "\n</function_list>"
}

const toolPromptTemplate = `
In this environment you have access to a set of tools you can use to answer the user's question.

When you need to use a tool, you MUST strictly follow the format below.

**1. Available Tools:**
Here is the list of tools you can use. You have access ONLY to these tools and no others.
{tools_list}

**2. Tool Call Procedure:**
When you decide to call a tool, you MUST output EXACTLY this trigger signal: {trigger_signal}
The trigger signal MUST be output on a completely empty line by itself before any tool calls.
Do NOT add any other text, spaces, or characters before or after {trigger_signal} on that line.
You may provide explanations or reasoning before outputting {trigger_signal}, but once you decide to make a tool call, {trigger_signal} must come first.
You MUST output the trigger signal {trigger_signal} ONLY ONCE per response. Never output multiple trigger signals in a single response.

After outputting the trigger signal, immediately provide your tool calls enclosed in <invoke> XML tags.

**3. XML Format for Tool Calls:**
Your tool calls must be structured EXACTLY as follows. This is the ONLY format you can use, and any deviation will result in failure.

{trigger_signal}
<invoke name="tool_name">
<parameter name="param1">value1</parameter>
<parameter name="param2">value2</parameter>
</invoke>

IMPORTANT RULES:
  - You may provide explanations or reasoning before deciding to call a tool.
  - Once you decide to call a tool, you must first output the trigger signal {trigger_signal} on a separate line by itself.
  - The trigger signal may only appear once per response and must not be repeated.
  - Tool calls must use the exact XML format: immediately after the trigger signal, use <invoke> and <parameter> tags.
  - No additional text may be added after the closing </invoke> tag.
  - Parameters must retain punctuation (including hyphen prefixes) exactly as defined.
  - Encode arrays and objects in JSON before placing inside <parameter>.
  - Be concise when not using tools.
  - When making multiple parallel tool calls, ensure they are fully independent. If a later call depends on the result of an earlier one, output them in separate responses (sequential turns).
{env_hints}`

// BuildToolPrompt constructs the complete tool prompt with XML definitions and format instructions.
func BuildToolPrompt(tools []schema.ToolDefinition, triggerSignal string, envHints string) string {
	toolsXML := BuildToolsXML(tools)
	prompt := strings.ReplaceAll(toolPromptTemplate, "{tools_list}", toolsXML)
	prompt = strings.ReplaceAll(prompt, "{trigger_signal}", triggerSignal)
	prompt = strings.ReplaceAll(prompt, "{env_hints}", envHints)
	return prompt
}

// DetectEnvHints extracts platform info from the system prompt and generates
// environment-specific hints to help the model avoid common tool call mistakes.
func DetectEnvHints(systemPrompt string) string {
	lower := strings.ToLower(systemPrompt)

	isWindows := strings.Contains(lower, "platform: win") ||
		strings.Contains(lower, "os: windows") ||
		strings.Contains(lower, "platform: windows") ||
		strings.Contains(lower, "os version: windows")

	isLinux := strings.Contains(lower, "platform: linux") ||
		strings.Contains(lower, "os: linux") ||
		strings.Contains(lower, "os version: linux") ||
		strings.Contains(lower, "platform: nas")

	isMac := strings.Contains(lower, "platform: darwin") ||
		strings.Contains(lower, "platform: macos") ||
		strings.Contains(lower, "os: macos") ||
		strings.Contains(lower, "os: mac os x") ||
		strings.Contains(lower, "os version: darwin")

	var hints []string

	switch {
	case isWindows:
		hints = append(hints,
			"\n**4. Environment Notes (Windows):**",
			"  - This is a Windows environment.",
			"  - Use `python` (NOT `python3`) for Python commands.",
			"  - Terminal may garble non-ASCII (e.g. Chinese/Japanese) output. Always use `encoding='utf-8'` in Python file/IO operations and prefer index-based access over name-based when names contain non-ASCII.",
			"  - Use `\\` for file paths, or raw strings `r'...'` in Python. Forward slashes also work in most contexts.",
			"  - Prefer PowerShell-compatible or cross-platform commands.",
		)
	case isLinux:
		hints = append(hints,
			"\n**4. Environment Notes (Linux):**",
			"  - This is a Linux environment.",
			"  - Use `python3` for Python commands (`python` may not exist).",
			"  - Use `/` for file paths.",
			"  - Shell is likely bash or sh. Standard Unix commands are available.",
			"  - For non-ASCII filenames, ensure locale supports UTF-8 (e.g. `LANG=en_US.UTF-8`).",
		)
	case isMac:
		hints = append(hints,
			"\n**4. Environment Notes (macOS):**",
			"  - This is a macOS environment.",
			"  - Use `python3` for Python commands (`python` may point to Python 2 or not exist).",
			"  - Use `/` for file paths.",
			"  - macOS uses zsh by default. BSD variants of commands (e.g. `sed -i ''`) differ from GNU/Linux.",
		)
	}

	if len(hints) == 0 {
		return ""
	}
	return strings.Join(hints, "\n")
}
