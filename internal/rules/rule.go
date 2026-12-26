package rules

type Decision string

const (
	DecisionDeny   Decision = "deny"
	DecisionAdvise Decision = "advise"
)

// Rule matches a single tool invocation. Matchers are ANDed; a rule with no
// matcher fields matches every invocation of the listed tools.
type Rule struct {
	ID              string   `json:"id"`
	Tools           []string `json:"tools,omitempty"`
	CommandRegex    string   `json:"command_regex,omitempty"`
	CommandNotRegex string   `json:"command_not_regex,omitempty"`
	FileRegex       string   `json:"file_regex,omitempty"`
	Decision        Decision `json:"decision"`
	Reason          string   `json:"reason"`
	TranslateTo     string   `json:"translate_to,omitempty"`
	Once            bool     `json:"once,omitempty"`
	Disabled        bool     `json:"disabled,omitempty"`

	// Source records where the rule came from ("default", "project rules",
	// "user config"). Not part of the rule file format.
	Source string `json:"-"`
}

type Input struct {
	SessionID string
	ToolName  string
	Command   string
	FilePath  string
}
