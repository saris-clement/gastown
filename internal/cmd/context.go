package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

var (
	contextUsage bool
	contextJSON  bool
)

var contextCmd = &cobra.Command{
	Use:     "context",
	GroupID: GroupDiag,
	Short:   "Show Claude session context information",
	Long: `Display context window usage for the current Claude Code session.

The --usage flag shows what percentage of the model's context window
has been consumed by the conversation so far.

Examples:
  gt context --usage        # Show context usage percentage
  gt context --usage --json # Output as JSON`,
	RunE: runContext,
}

func init() {
	contextCmd.Flags().BoolVar(&contextUsage, "usage", false, "Show context window usage")
	contextCmd.Flags().BoolVar(&contextJSON, "json", false, "Output as JSON")
	rootCmd.AddCommand(contextCmd)
}

// ContextUsageOutput is the JSON output for context usage.
type ContextUsageOutput struct {
	UsedTokens   int     `json:"used_tokens"`
	TotalTokens  int     `json:"total_tokens"`
	Percentage   float64 `json:"percentage"`
	Model        string  `json:"model,omitempty"`
	Formatted    string  `json:"formatted"`
}

// modelContextWindows maps model IDs to their context window size in tokens.
var modelContextWindows = map[string]int{
	// Claude Opus 4.6 (1M context)
	"claude-opus-4-6-20250918":  1000000,
	// Claude Opus 4.5
	"claude-opus-4-5-20251101":  200000,
	// Claude Sonnet 4.6
	"claude-sonnet-4-6-20250918": 200000,
	// Claude Sonnet 4
	"claude-sonnet-4-20250514":  200000,
	// Claude Haiku 4.5
	"claude-haiku-4-5-20251001": 200000,
	// Claude Haiku 3.5
	"claude-3-5-haiku-20241022": 200000,
}

// defaultContextWindow is the fallback context window size.
const defaultContextWindow = 200000

func runContext(cmd *cobra.Command, args []string) error {
	if !contextUsage {
		return cmd.Help()
	}

	// Determine working directory for finding the transcript
	workDir := os.Getenv("GT_CWD")
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			return fmt.Errorf("getting working directory: %w", err)
		}
	}

	// Find Claude project directory and latest transcript
	projectDir, err := getClaudeProjectDir(workDir)
	if err != nil {
		return fmt.Errorf("getting Claude project directory: %w", err)
	}

	transcriptPath, err := findLatestTranscript(projectDir)
	if err != nil {
		return fmt.Errorf("finding transcript: %w", err)
	}

	// Parse the last assistant turn to get context usage
	model, inputTokens, err := parseLastAssistantContext(transcriptPath)
	if err != nil {
		return fmt.Errorf("parsing context usage: %w", err)
	}

	if inputTokens == 0 {
		return fmt.Errorf("no context usage data found in transcript")
	}

	// Determine context window size
	totalTokens := contextWindowForModel(model)

	percentage := float64(inputTokens) / float64(totalTokens) * 100
	if percentage > 100 {
		percentage = 100
	}

	formatted := fmt.Sprintf("%.0f%% (%d/%d tokens)", percentage, inputTokens, totalTokens)

	if contextJSON {
		output := ContextUsageOutput{
			UsedTokens:  inputTokens,
			TotalTokens: totalTokens,
			Percentage:  percentage,
			Model:       model,
			Formatted:   formatted,
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(output)
	}

	fmt.Println(formatted)
	return nil
}

// parseLastAssistantContext reads a transcript and returns the model and
// input_tokens from the most recent assistant message with usage data.
// The input_tokens value represents the total prompt size for that turn,
// which is the best proxy for context window usage.
func parseLastAssistantContext(transcriptPath string) (model string, inputTokens int, err error) {
	file, err := os.Open(transcriptPath)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	buf := make([]byte, 0, 256*1024)
	scanner.Buffer(buf, 1024*1024)

	var lastModel string
	var lastInputTokens int

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var msg TranscriptMessage
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}

		if msg.Type != "assistant" || msg.Message == nil || msg.Message.Usage == nil {
			continue
		}

		if msg.Message.Model != "" {
			lastModel = msg.Message.Model
		}

		// input_tokens represents the full prompt size for this turn
		if msg.Message.Usage.InputTokens > 0 {
			lastInputTokens = msg.Message.Usage.InputTokens
		}
		// Also consider cache_read_input_tokens — when caching is active,
		// input_tokens may be small while cache_read is large. The total
		// context consumed is input_tokens + cache_read_input_tokens.
		cacheRead := msg.Message.Usage.CacheReadInputTokens
		if cacheRead > 0 {
			total := msg.Message.Usage.InputTokens + cacheRead
			if total > lastInputTokens {
				lastInputTokens = total
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return "", 0, err
	}

	return lastModel, lastInputTokens, nil
}

// contextWindowForModel returns the context window size for the given model.
// It tries exact match first, then prefix matching for version-suffixed models.
func contextWindowForModel(model string) int {
	if size, ok := modelContextWindows[model]; ok {
		return size
	}

	// Try prefix matching (model IDs may have different date suffixes)
	for knownModel, size := range modelContextWindows {
		// Strip the date suffix for comparison
		knownBase := strings.TrimRight(knownModel, "0123456789-")
		modelBase := strings.TrimRight(model, "0123456789-")
		if knownBase != "" && modelBase != "" && knownBase == modelBase {
			return size
		}
	}

	return defaultContextWindow
}
