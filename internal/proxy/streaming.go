package proxy

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ChunkText splits text at word boundaries, ~chunkSize chars per chunk.
func ChunkText(text string, chunkSize int) []string {
	if chunkSize <= 0 {
		chunkSize = 20
	}
	runes := []rune(text)
	var chunks []string
	var current []rune

	breakChars := " \n\t.,;:!?、。，；：！？)）]】}"

	for _, r := range runes {
		current = append(current, r)
		if len(current) >= chunkSize && containsRune(breakChars, r) {
			chunks = append(chunks, string(current))
			current = nil
		}
	}
	if len(current) > 0 {
		chunks = append(chunks, string(current))
	}
	if len(chunks) == 0 {
		return []string{text}
	}
	return chunks
}

func containsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}
	return false
}

// OpenAIStreamEvents generates SSE events for OpenAI streaming format.
func OpenAIStreamEvents(content string, model string, truncated bool) []string {
	completionID := "chatcmpl-" + uuid.New().String()[:8]
	created := time.Now().Unix()

	var events []string

	// First chunk: role
	first := map[string]interface{}{
		"id": completionID, "object": "chat.completion.chunk", "created": created, "model": model,
		"choices": []map[string]interface{}{
			{"index": 0, "delta": map[string]interface{}{"role": "assistant", "content": ""}, "finish_reason": nil},
		},
	}
	b, _ := json.Marshal(first)
	events = append(events, fmt.Sprintf("data: %s\n\n", b))

	// Content chunks
	for _, chunk := range ChunkText(content, 20) {
		data := map[string]interface{}{
			"id": completionID, "object": "chat.completion.chunk", "created": created, "model": model,
			"choices": []map[string]interface{}{
				{"index": 0, "delta": map[string]interface{}{"content": chunk}, "finish_reason": nil},
			},
		}
		b, _ := json.Marshal(data)
		events = append(events, fmt.Sprintf("data: %s\n\n", b))
	}

	// Final chunk: stop or length
	finishReason := "stop"
	if truncated {
		finishReason = "length"
	}
	last := map[string]interface{}{
		"id": completionID, "object": "chat.completion.chunk", "created": created, "model": model,
		"choices": []map[string]interface{}{
			{"index": 0, "delta": map[string]interface{}{}, "finish_reason": &finishReason},
		},
	}
	b, _ = json.Marshal(last)
	events = append(events, fmt.Sprintf("data: %s\n\n", b))
	events = append(events, "data: [DONE]\n\n")

	return events
}

// AnthropicStreamEvents generates SSE events for Anthropic streaming format (simple text).
func AnthropicStreamEvents(content string, model string, outputTokens, inputTokens int, truncated bool) []string {
	msgID := "msg_" + uuid.New().String()[:24]

	var events []string

	// message_start
	msgStart := map[string]interface{}{
		"type": "message_start",
		"message": map[string]interface{}{
			"id": msgID, "type": "message", "role": "assistant",
			"content": []interface{}{}, "model": model,
			"stop_reason": nil, "stop_sequence": nil,
			"usage": map[string]interface{}{"input_tokens": inputTokens, "output_tokens": 0},
		},
	}
	b, _ := json.Marshal(msgStart)
	events = append(events, fmt.Sprintf("event: message_start\ndata: %s\n\n", b))

	// content_block_start
	blockStart := map[string]interface{}{
		"type": "content_block_start", "index": 0,
		"content_block": map[string]interface{}{"type": "text", "text": ""},
	}
	b, _ = json.Marshal(blockStart)
	events = append(events, fmt.Sprintf("event: content_block_start\ndata: %s\n\n", b))

	// ping
	ping := map[string]interface{}{"type": "ping"}
	b, _ = json.Marshal(ping)
	events = append(events, fmt.Sprintf("event: ping\ndata: %s\n\n", b))

	// content_block_delta
	for _, chunk := range ChunkText(content, 20) {
		delta := map[string]interface{}{
			"type": "content_block_delta", "index": 0,
			"delta": map[string]interface{}{"type": "text_delta", "text": chunk},
		}
		b, _ = json.Marshal(delta)
		events = append(events, fmt.Sprintf("event: content_block_delta\ndata: %s\n\n", b))
	}

	// content_block_stop
	blockStop := map[string]interface{}{"type": "content_block_stop", "index": 0}
	b, _ = json.Marshal(blockStop)
	events = append(events, fmt.Sprintf("event: content_block_stop\ndata: %s\n\n", b))

	// message_delta
	anthropicStopReason := "end_turn"
	if truncated {
		anthropicStopReason = "max_tokens"
	}
	msgDelta := map[string]interface{}{
		"type": "message_delta",
		"delta": map[string]interface{}{"stop_reason": anthropicStopReason, "stop_sequence": nil},
		"usage": map[string]interface{}{"output_tokens": outputTokens},
	}
	b, _ = json.Marshal(msgDelta)
	events = append(events, fmt.Sprintf("event: message_delta\ndata: %s\n\n", b))

	// message_stop
	msgStop := map[string]interface{}{"type": "message_stop"}
	b, _ = json.Marshal(msgStop)
	events = append(events, fmt.Sprintf("event: message_stop\ndata: %s\n\n", b))

	return events
}

// AnthropicStreamEventsV2 generates SSE events for multi-block responses
// (text, thinking, tool_use).
func AnthropicStreamEventsV2(blocks []ParsedBlock, model string, outputTokens, inputTokens int, truncated bool) []string {
	msgID := "msg_" + uuid.New().String()[:24]

	var events []string
	blockIndex := 0
	hasToolCall := false

	// message_start
	msgStart := map[string]interface{}{
		"type": "message_start",
		"message": map[string]interface{}{
			"id": msgID, "type": "message", "role": "assistant",
			"content": []interface{}{}, "model": model,
			"stop_reason": nil, "stop_sequence": nil,
			"usage": map[string]interface{}{
				"input_tokens":  inputTokens,
				"output_tokens": 0,
			},
		},
	}
	b, _ := json.Marshal(msgStart)
	events = append(events, fmt.Sprintf("event: message_start\ndata: %s\n\n", b))

	// ping
	ping := map[string]interface{}{"type": "ping"}
	b, _ = json.Marshal(ping)
	events = append(events, fmt.Sprintf("event: ping\ndata: %s\n\n", b))

	for _, block := range blocks {
		switch block.Type {
		case "text":
			// content_block_start
			start := map[string]interface{}{
				"type": "content_block_start", "index": blockIndex,
				"content_block": map[string]interface{}{"type": "text", "text": ""},
			}
			b, _ = json.Marshal(start)
			events = append(events, fmt.Sprintf("event: content_block_start\ndata: %s\n\n", b))

			// content_block_delta (chunked)
			for _, chunk := range ChunkText(block.Text, 20) {
				delta := map[string]interface{}{
					"type": "content_block_delta", "index": blockIndex,
					"delta": map[string]interface{}{"type": "text_delta", "text": chunk},
				}
				b, _ = json.Marshal(delta)
				events = append(events, fmt.Sprintf("event: content_block_delta\ndata: %s\n\n", b))
			}

			// content_block_stop
			stop := map[string]interface{}{"type": "content_block_stop", "index": blockIndex}
			b, _ = json.Marshal(stop)
			events = append(events, fmt.Sprintf("event: content_block_stop\ndata: %s\n\n", b))
			blockIndex++

		case "thinking":
			// content_block_start
			start := map[string]interface{}{
				"type": "content_block_start", "index": blockIndex,
				"content_block": map[string]interface{}{"type": "thinking", "thinking": ""},
			}
			b, _ = json.Marshal(start)
			events = append(events, fmt.Sprintf("event: content_block_start\ndata: %s\n\n", b))

			// content_block_delta (chunked)
			for _, chunk := range ChunkText(block.Thinking, 20) {
				delta := map[string]interface{}{
					"type": "content_block_delta", "index": blockIndex,
					"delta": map[string]interface{}{"type": "thinking_delta", "thinking": chunk},
				}
				b, _ = json.Marshal(delta)
				events = append(events, fmt.Sprintf("event: content_block_delta\ndata: %s\n\n", b))
			}

			// content_block_stop
			stop := map[string]interface{}{"type": "content_block_stop", "index": blockIndex}
			b, _ = json.Marshal(stop)
			events = append(events, fmt.Sprintf("event: content_block_stop\ndata: %s\n\n", b))
			blockIndex++

		case "tool_call":
			hasToolCall = true
			toolID, err := GenerateToolID()
			if err != nil {
				toolID = fmt.Sprintf("toolu_%012d", time.Now().UnixNano()%1000000000000)
			}

			// content_block_start
			start := map[string]interface{}{
				"type": "content_block_start", "index": blockIndex,
				"content_block": map[string]interface{}{
					"type":  "tool_use",
					"id":    toolID,
					"name":  block.ToolName,
					"input": map[string]interface{}{},
				},
			}
			b, _ = json.Marshal(start)
			events = append(events, fmt.Sprintf("event: content_block_start\ndata: %s\n\n", b))

			// content_block_delta (input JSON)
			inputJSON, _ := json.Marshal(block.ToolArgs)
			delta := map[string]interface{}{
				"type": "content_block_delta", "index": blockIndex,
				"delta": map[string]interface{}{"type": "input_json_delta", "partial_json": string(inputJSON)},
			}
			b, _ = json.Marshal(delta)
			events = append(events, fmt.Sprintf("event: content_block_delta\ndata: %s\n\n", b))

			// content_block_stop
			stop := map[string]interface{}{"type": "content_block_stop", "index": blockIndex}
			b, _ = json.Marshal(stop)
			events = append(events, fmt.Sprintf("event: content_block_stop\ndata: %s\n\n", b))
			blockIndex++
		}
	}

	// message_delta
	v2StopReason := "end_turn"
	if hasToolCall {
		v2StopReason = "tool_use"
	} else if truncated {
		v2StopReason = "max_tokens"
	}
	msgDelta := map[string]interface{}{
		"type": "message_delta",
		"delta": map[string]interface{}{"stop_reason": v2StopReason, "stop_sequence": nil},
		"usage": map[string]interface{}{"output_tokens": outputTokens},
	}
	b, _ = json.Marshal(msgDelta)
	events = append(events, fmt.Sprintf("event: message_delta\ndata: %s\n\n", b))

	// message_stop
	msgStop := map[string]interface{}{"type": "message_stop"}
	b, _ = json.Marshal(msgStop)
	events = append(events, fmt.Sprintf("event: message_stop\ndata: %s\n\n", b))

	return events
}
