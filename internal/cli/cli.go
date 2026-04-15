package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ikardanov/tgbot-go/internal/client"
	"github.com/ikardanov/tgbot-go/internal/schema"
)

var version = "0.1.0"

// Root builds the root cobra command. It panics if the embedded schema fails
// to parse — that would be a build-time bug, not a runtime condition.
func Root() *cobra.Command {
	spec, err := schema.Load()
	if err != nil {
		panic(err)
	}

	var (
		token   string
		baseURL string
		pretty  bool
	)

	root := &cobra.Command{
		Use:   "tgbot",
		Short: "LLM-friendly CLI for the Telegram Bot API",
		Long: `tgbot invokes Telegram Bot API methods. Every subcommand maps 1:1 to an
API method. Output is JSON on stdout. Exit code is 0 on HTTP 2xx with ok=true,
non-zero otherwise.

Auth:    set TELEGRAM_BOT_TOKEN or pass --token.
Files:   for file parameters, pass @/path/to/file to upload; plain strings are
         treated as file_id or URL.
JSON:    array/object parameters accept raw JSON strings, e.g.
         --reply-markup '{"inline_keyboard":[[{"text":"OK","callback_data":"ok"}]]}'

Run 'tgbot methods' for a machine-readable list of all supported methods.`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&token, "token", "", "Bot token (default: $TELEGRAM_BOT_TOKEN)")
	root.PersistentFlags().StringVar(&baseURL, "base-url", spec.BaseURL, "Bot API base URL")
	root.PersistentFlags().BoolVar(&pretty, "pretty", true, "Pretty-print JSON output")

	ctx := &runCtx{token: &token, baseURL: &baseURL, pretty: &pretty}

	for i := range spec.Methods {
		root.AddCommand(buildMethodCmd(&spec.Methods[i], ctx))
	}
	root.AddCommand(methodsCmd(spec))
	return root
}

type runCtx struct {
	token   *string
	baseURL *string
	pretty  *bool
}

func methodsCmd(spec *schema.Spec) *cobra.Command {
	return &cobra.Command{
		Use:   "methods",
		Short: "List all supported methods as JSON",
		Long:  "Emit the embedded schema: method names, parameters, types, and descriptions. Intended for programmatic discovery.",
		RunE: func(cmd *cobra.Command, args []string) error {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(spec)
		},
	}
}

func buildMethodCmd(m *schema.Method, ctx *runCtx) *cobra.Command {
	cmd := &cobra.Command{
		Use:   kebab(m.Name),
		Short: firstLine(m.Description),
		Long:  renderLong(m),
	}

	rawValues := map[string]*string{}
	for _, p := range m.Parameters {
		flag := kebab(p.Name)
		rawValues[p.Name] = cmd.Flags().String(flag, "", paramHelp(p))
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		tok := *ctx.token
		if tok == "" {
			tok = os.Getenv("TELEGRAM_BOT_TOKEN")
		}
		if tok == "" {
			return fmt.Errorf("no token: set --token or TELEGRAM_BOT_TOKEN")
		}

		params := map[string]any{}
		for _, p := range m.Parameters {
			flag := kebab(p.Name)
			if !cmd.Flags().Changed(flag) {
				if p.Required {
					return fmt.Errorf("missing required --%s (%s)", flag, p.Type)
				}
				continue
			}
			raw := *rawValues[p.Name]
			val, err := convertValue(raw, p.Type)
			if err != nil {
				return fmt.Errorf("--%s: %w", flag, err)
			}
			params[p.Name] = val
		}

		c := client.New(tok, *ctx.baseURL)
		body, status, err := c.Call(m.Name, params)
		if err != nil {
			return err
		}

		writeOutput(body, *ctx.pretty)

		if status < 200 || status >= 300 {
			os.Exit(2)
		}
		// Inspect ok flag if present.
		var env struct {
			OK bool `json:"ok"`
		}
		if json.Unmarshal(body, &env) == nil && !env.OK {
			os.Exit(2)
		}
		return nil
	}
	return cmd
}

func writeOutput(body []byte, pretty bool) {
	if !pretty {
		os.Stdout.Write(body)
		if len(body) > 0 && body[len(body)-1] != '\n' {
			os.Stdout.Write([]byte{'\n'})
		}
		return
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		// Not JSON — emit raw.
		os.Stdout.Write(body)
		if len(body) > 0 && body[len(body)-1] != '\n' {
			os.Stdout.Write([]byte{'\n'})
		}
		return
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func convertValue(raw, typ string) (any, error) {
	switch typ {
	case "integer":
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("expected integer, got %q", raw)
		}
		return n, nil
	case "boolean":
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("expected boolean (true/false), got %q", raw)
		}
		return b, nil
	case "float":
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("expected float, got %q", raw)
		}
		return f, nil
	case "string":
		return raw, nil
	case "file":
		// Pass through: @path (upload), URL, or file_id — client handles each.
		return raw, nil
	case "array", "object":
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, fmt.Errorf("expected JSON %s: %w", typ, err)
		}
		return v, nil
	default:
		return raw, nil
	}
}

func paramHelp(p schema.Parameter) string {
	var b strings.Builder
	if p.Required {
		b.WriteString("[required] ")
	}
	b.WriteString("(")
	b.WriteString(p.Type)
	b.WriteString(") ")
	b.WriteString(p.Description)
	return b.String()
}

func renderLong(m *schema.Method) string {
	var b strings.Builder
	b.WriteString(m.Description)
	if len(m.Parameters) > 0 {
		b.WriteString("\n\nParameters:\n")
		for _, p := range m.Parameters {
			req := "optional"
			if p.Required {
				req = "required"
			}
			fmt.Fprintf(&b, "  --%-34s %s, %s — %s\n", kebab(p.Name), p.Type, req, p.Description)
		}
	}
	return b.String()
}

func kebab(s string) string {
	var out strings.Builder
	out.Grow(len(s) + 4)
	for i, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			if i > 0 {
				out.WriteByte('-')
			}
			out.WriteRune(r + 32)
		case r == '_':
			out.WriteByte('-')
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	if i := strings.IndexByte(s, '.'); i >= 0 && i < 120 {
		return s[:i+1]
	}
	return s
}
